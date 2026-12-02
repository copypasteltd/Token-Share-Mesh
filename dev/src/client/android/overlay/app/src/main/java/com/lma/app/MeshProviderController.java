package com.lma.app;

import android.os.Build;
import com.lma.app.mesh.*;
import org.json.JSONObject;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicLong;

/** One service-owned control worker. Local UI exposes metadata and choices, never task bodies. */
public final class MeshProviderController implements AutoCloseable {
    private final LmaApp app;
    private final EngineHost resident;
    private final Runnable changed;
    private final ExecutorService worker=Executors.newSingleThreadExecutor(r->{Thread thread=new Thread(r,"Mesh-original-owner");thread.setDaemon(true);return thread;});
    private final AtomicBoolean busy=new AtomicBoolean();
    private final AtomicLong ownerChoice=new AtomicLong();
    private volatile boolean enabled,closed;
    private volatile String state="DISABLED",reason="";
    private MeshDeviceIdentity identity;
    private MeshOwnerConfig config;
    private MeshJournal journal;
    private volatile MeshSharePolicy policy;
    private volatile MeshMediaRunner runner;
    private MeshControlClient control;
    private MeshControlReporter reports;
    private MeshMediaRecovery recovery;
    private volatile MeshRentalStore rentalStore;
    private volatile MeshRentalOwner rentalOwner;
    private MeshRentalRecovery rentalRecovery;
    private final Object rentalReportsLock=new Object();
    private volatile MeshRentalCleanupReporter rentalReports;
    private JSONObject approved;
    public MeshProviderController(LmaApp app,EngineHost resident,Runnable changed){this.app=app;this.resident=resident;this.changed=changed;}
    private interface Action<T>{T run()throws Exception;}
    private <T> CompletableFuture<T> enqueue(Action<T> action){
        CompletableFuture<T> result=new CompletableFuture<>();
        if(closed){result.completeExceptionally(new IOException("MESH_PROVIDER_CLOSED"));return result;}
        try{worker.execute(()->{try{if(closed)throw new IOException("MESH_PROVIDER_CLOSED");result.complete(action.run());}catch(Exception error){reason=safeCode(error);result.completeExceptionally(new IOException(reason));}finally{changed.run();}});}catch(RejectedExecutionException stopped){result.completeExceptionally(new IOException("MESH_PROVIDER_CLOSED"));}
        return result;
    }
    private void openIdentity(boolean initialize)throws Exception{
        if(identity==null)identity=new MeshDeviceIdentity(app.getNoBackupFilesDir(),initialize);
        if(config==null)config=new MeshOwnerConfig(app.getNoBackupFilesDir(),initialize);
    }
    /** Explicit owner action only. Opening the app/service never creates an identity or enables sharing. */
    public CompletableFuture<String> initializeIdentity(){return enqueue(()->{openIdentity(true);return identity.publicKey();});}
    /** Owner action only. This initializes a separate local TLS identity, not a
     * listener, model, rental, payment or hardware-confidentiality label. */
    public CompletableFuture<String> initializeRentalTls(){return enqueue(()->{
        if(enabled||busy.get()||rentalOwner!=null||rentalStore!=null&&rentalStore.held())throw new IOException("MESH_DISABLE_AND_CLEAN_BEFORE_APPROVAL");
        try(MeshRentalTls tls=new MeshRentalTls(app.getNoBackupFilesDir(),true)){return tls.fingerprint();}
    });}
    public CompletableFuture<String> publicKey(){return enqueue(()->{openIdentity(false);return identity.publicKey();});}
    public CompletableFuture<JSONObject> describe(String bundle,String task){return enqueue(()->new MeshLmaDescriptors(app).describe(bundle,task));}
    public CompletableFuture<JSONObject> importApproval(byte[] bytes){
        byte[] own=bytes.clone();return enqueue(()->{try{
            rentalBarrier();
            if(enabled||busy.get()||journal!=null&&journal.held()||rentalOwner!=null||rentalStore!=null&&rentalStore.held())throw new IOException("MESH_DISABLE_AND_CLEAN_BEFORE_APPROVAL");openIdentity(false);
            JSONObject proposed=MeshOwnerConfig.validate(MeshJson.parse(own,65536),identity.publicKey());validateLocal(proposed);new MeshSharePolicy(app,proposed.getJSONObject("conditions"));
            if(journal!=null){journal.close();journal=null;}if(control!=null){control.close();control=null;}reports=null;runner=null;
            config.importApproved(own,identity.publicKey());approved=proposed;recovery=null;state="APPROVED";reason="";return status();
        }finally{Arrays.fill(own,(byte)0);}}).whenComplete((value,error)->Arrays.fill(own,(byte)0));
    }
    private void validateLocal(JSONObject values)throws Exception{
        JSONObject approval=values.getJSONObject("approval"),actual=new MeshLmaDescriptors(app).describe(approval.getString("bundle_id"),approval.getString("task_type"));
        for(String key:new String[]{"bundle_sha256","recipe_sha256","engine_id","engine_build_sha256","backend","task_type"})if(!approval.getString(key).equals(actual.getString(key)))throw new IOException("MESH_LOCAL_KERNEL_APPROVAL_MISMATCH");
    }
    private void openApproved()throws Exception{
        openIdentity(false);approved=config.load(identity.publicKey());validateLocal(approved);JSONObject approval=approved.getJSONObject("approval");
        if(journal==null)journal=new MeshJournal(app.getNoBackupFilesDir(),new JSONObject().put("seller_id",approval.getString("seller_id")).put("device_id",approval.getString("device_id")).put("resource_id",approval.getString("resource_id")),true);
        if(control==null)control=new MeshControlClient(approved,identity);if(reports==null)reports=new MeshControlReporter(config,identity,control,(original,wire)->renewExecutionLease(original.id,wire));
    }
    public CompletableFuture<JSONObject> enable(){long choice=ownerChoice.incrementAndGet();return enqueue(()->{
        if(choice!=ownerChoice.get())throw new IOException("MESH_OWNER_CHOICE_CHANGED");
        notifications();
        rentalBarrier();
        if(rentalOwner!=null||rentalStore!=null&&rentalStore.held())throw new IOException("MESH_RENTAL_ORIGINAL_OWNER_REQUIRES_RECOVERY");
        if(busy.get())throw new IOException("MESH_PHONE_SLOT_BUSY");openApproved();if(journal.held()){state="QUARANTINED";throw new IOException("MESH_ORIGINAL_OWNER_REQUIRES_RECOVERY");}
        if(runner!=null)runner.close();policy=new MeshSharePolicy(app,approved.getJSONObject("conditions"));runner=new MeshMediaRunner(app,resident,journal,policy);
        if(choice!=ownerChoice.get()){runner.close();throw new IOException("MESH_OWNER_CHOICE_CHANGED");}
        enabled=true;policy.ownerEnabled(true);state="READY";reason="";return status();
    });}
    public CompletableFuture<JSONObject> disable(){
        ownerChoice.incrementAndGet();enabled=false;MeshSharePolicy current=policy;if(current!=null)current.ownerEnabled(false);
        MeshRentalOwner rental=rentalOwner;if(rental!=null)rental.requestStop();MeshRentalCleanupReporter reporter=rentalReports;if(reporter!=null)reporter.cancelInflight();
        return enqueue(()->{closeRental();if(runner!=null)runner.close();state=journal!=null&&journal.held()?"QUARANTINED":"DISABLED";return status();});
    }
    /** Called by the private control/data adapter, never by an exported Intent or a WebView bridge. */
    public CompletableFuture<JSONObject> execute(byte[] rawLease,byte[] rawManifest,byte[] request,byte[] recipientKey,MeshMediaAssets.Source inputs){
        CompletableFuture<JSONObject> rejected=new CompletableFuture<>();
        if(closed||!enabled||rentalOwner!=null||rentalStore!=null&&rentalStore.held()||recipientKey==null||recipientKey.length!=32||rawLease==null||rawManifest==null||request==null||rawLease.length>16384||rawManifest.length>16384||request.length>256*1024||!busy.compareAndSet(false,true)){
            if(recipientKey!=null)Arrays.fill(recipientKey,(byte)0);rejected.completeExceptionally(new IOException("MESH_ADMISSION_NOT_READY"));return rejected;
        }
        byte[] leaseBytes=rawLease.clone(),manifestBytes=rawManifest.clone(),body=request.clone(),key=recipientKey.clone();Arrays.fill(recipientKey,(byte)0);
        CompletableFuture<JSONObject> future=enqueue(()->{
            MeshLease lease=null;
            try{
                if(!enabled||runner==null)throw new IOException("MESH_OWNER_SHARING_DISABLED");
                byte[] pin=MeshDeviceIdentity.decoded(approved.getString("issuer_public_key"),32);
                try{lease=MeshLease.verify(leaseBytes,manifestBytes,pin,new MeshLease.Approval(approved.getJSONObject("approval")));}finally{Arrays.fill(pin,(byte)0);}
                if(lease.revision()!=1)throw new IOException("MESH_FIRST_SUBMISSION_REVISION");
                final MeshLease original=lease;state="EXECUTING";changed.run();
                // ACK follows durable local ownership, before the first model submission.
                final boolean[] admitted={false};
                MeshResultCipher.Result result;
                try(MeshProgressPump progress=new MeshProgressPump(original,reports,control,()->runner.cancel(original.id))){
                    result=runner.execute(original,body,key,inputs,(id,stage,fraction)->{
                        if(!admitted[0]){reports.progress(original,"ACKED",null);admitted[0]=true;progress.admitted();}else progress.changed(fraction);
                    });progress.check();
                }
                return new JSONObject().put("lease_id",original.id).put("attempt_id",original.attempt).put("ciphertext_sha256",result.ciphertextSha256).put("ciphertext_bytes",result.ciphertextBytes).put("charge_authority",false);
            }finally{
                Arrays.fill(body,(byte)0);Arrays.fill(key,(byte)0);Arrays.fill(leaseBytes,(byte)0);Arrays.fill(manifestBytes,(byte)0);
                if(lease!=null){try{JSONObject receipt=journal.receipt(lease.id);reports.cleanup(lease,receipt);}catch(Exception pending){reason=safeCode(pending);}}
                state=journal!=null&&journal.held()?"QUARANTINED":enabled?"READY":"DISABLED";
            }
        });
        future.whenComplete((value,error)->{Arrays.fill(body,(byte)0);Arrays.fill(key,(byte)0);Arrays.fill(leaseBytes,(byte)0);Arrays.fill(manifestBytes,(byte)0);busy.set(false);changed.run();});return future;
    }
    /** Private control transport continuation. Never callable as a UI Intent action or a second model submission. */
    public void renewExecutionLease(String originalLease,byte[] signedLease)throws Exception{
        MeshMediaRunner current=runner;JSONObject approval=approved;
        if(closed||!enabled||!busy.get()||current==null||approval==null)throw new IOException("MESH_RENEWAL_ORIGINAL_OWNER");
        byte[] pin=MeshDeviceIdentity.decoded(approval.getString("issuer_public_key"),32),wire=signedLease==null?null:signedLease.clone();
        try{if(wire==null||wire.length>16384)throw new IOException("MESH_RENEWAL_BODY");current.renew(originalLease,wire,pin,new MeshLease.Approval(approval.getJSONObject("approval")));}finally{Arrays.fill(pin,(byte)0);if(wire!=null)Arrays.fill(wire,(byte)0);}
    }
    public CompletableFuture<JSONObject> recoverAfterReboot(){return enqueue(()->{
        if(enabled||busy.get())throw new IOException("MESH_DISABLE_BEFORE_RECOVERY");openApproved();if(recovery==null)recovery=new MeshMediaRecovery(app,resident,journal);recovery.afterReboot();runner=null;state="DISABLED";reason="";reports.recoverCleaned(journal,approved.getJSONObject("approval").getString("device_id"));return status();
    });}
    public CompletableFuture<JSONObject> retryOwnedCleanup(){return enqueue(()->{
        if(enabled||busy.get()||runner==null)throw new IOException("MESH_DISABLE_BEFORE_RECOVERY");runner.retryCleanup();state="DISABLED";reason="";reports.recoverCleaned(journal,approved.getJSONObject("approval").getString("device_id"));return status();
    });}
    public CompletableFuture<JSONObject> retryReports(){return enqueue(()->{openApproved();JSONObject pending=reports.retryPending();pending.put("cleanup_recovery",reports.recoverCleaned(journal,approved.getJSONObject("approval").getString("device_id")));return pending;});}
    private void openRental(boolean initialize)throws Exception{openIdentity(false);if(rentalStore==null)rentalStore=new MeshRentalStore(app.getNoBackupFilesDir(),initialize);}
    private void notifications()throws Exception{if(!app.getSystemService(android.app.NotificationManager.class).areNotificationsEnabled()||Build.VERSION.SDK_INT>=33&&app.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS)!=android.content.pm.PackageManager.PERMISSION_GRANTED)throw new IOException("MESH_NOTIFICATIONS_REQUIRED");}
    private void rentalBarrier()throws Exception{java.io.File root=new java.io.File(app.getNoBackupFilesDir(),"share-mesh-rental");if(java.nio.file.Files.exists(root.toPath(),java.nio.file.LinkOption.NOFOLLOW_LINKS)){openRental(false);if(rentalStore.held())throw new IOException("MESH_RENTAL_ORIGINAL_OWNER_REQUIRES_RECOVERY");}}
    private void legacyBarrier()throws Exception{java.io.File root=new java.io.File(app.getNoBackupFilesDir(),"share-mesh");if(journal==null&&java.nio.file.Files.exists(root.toPath(),java.nio.file.LinkOption.NOFOLLOW_LINKS)){openIdentity(false);JSONObject saved=config.load(identity.publicKey()).getJSONObject("approval");journal=new MeshJournal(app.getNoBackupFilesDir(),new JSONObject().put("seller_id",saved.getString("seller_id")).put("device_id",saved.getString("device_id")).put("resource_id",saved.getString("resource_id")),false);}if(journal!=null&&journal.held())throw new IOException("MESH_ORIGINAL_OWNER_REQUIRES_RECOVERY");}
    public CompletableFuture<JSONObject> importRentalApproval(byte[] bytes){byte[] own=bytes.clone();return enqueue(()->{try{
        legacyBarrier();
        if(enabled||busy.get()||journal!=null&&journal.held()||rentalOwner!=null)throw new IOException("MESH_DISABLE_AND_CLEAN_BEFORE_APPROVAL");openRental(true);MeshRentalPreparation prepared=new MeshRentalPreparation(own,identity.publicKey());if(prepared.ingress()!=null)try(MeshRentalTls tls=new MeshRentalTls(app.getNoBackupFilesDir(),false)){tls.matches(prepared.ingress());}MeshRentalOwner.installed(app,prepared);new MeshSharePolicy(app,prepared.config().getJSONObject("conditions"));rentalStore.approve(own,identity.publicKey());rentalRecovery=null;state="RENTAL_APPROVED";return rentalStore.snapshot();
    }finally{Arrays.fill(own,(byte)0);}}).whenComplete((value,error)->Arrays.fill(own,(byte)0));}
    public CompletableFuture<JSONObject> prepareRental(){long choice=ownerChoice.incrementAndGet();return enqueue(()->{
        notifications();
        legacyBarrier();
        if(choice!=ownerChoice.get()||enabled||busy.get()||journal!=null&&journal.held()||rentalOwner!=null)throw new IOException("MESH_DISABLE_AND_CLEAN_BEFORE_APPROVAL");openRental(false);if(rentalStore.held())throw new IOException("MESH_RENTAL_ORIGINAL_OWNER_REQUIRES_RECOVERY");MeshRentalPreparation prepared=rentalStore.approval(identity.publicKey());
        MeshRentalOwner owner=new MeshRentalOwner(app,resident,rentalStore,prepared,identity,()->{try{worker.execute(()->{try{closeRental();state="DISABLED";}catch(Exception unknown){state="QUARANTINED";reason=safeCode(unknown);}finally{changed.run();}});}catch(RejectedExecutionException stopped){state="QUARANTINED";}});rentalOwner=owner;
        if(choice!=ownerChoice.get()){owner.requestStop();throw new IOException("MESH_OWNER_CHOICE_CHANGED");}state="RENTAL_PREPARED";return owner.snapshot();
    });}
    /** Same-UID adapter only; UI/Intent receives no Bearer or customer content. */
    public CompletableFuture<JSONObject> activateRental(String originalGrant,byte[] credential){byte[] own=credential==null?null:credential.clone();if(credential!=null)Arrays.fill(credential,(byte)0);return enqueue(()->{try{MeshRentalOwner owner=rentalOwner;if(owner==null||own==null||own.length>4096)throw MeshRentalCodec.reject();JSONObject result=owner.activate(originalGrant,own);state="RENTAL_CONTROLLED";return result;}finally{if(own!=null)Arrays.fill(own,(byte)0);}}).whenComplete((value,error)->{if(own!=null)Arrays.fill(own,(byte)0);});}
    public CompletableFuture<JSONObject> refreshRentalControl(){return enqueue(()->{MeshRentalOwner owner=rentalOwner;if(owner==null)throw MeshRentalCodec.reject();JSONObject result=owner.refreshFirst();state="RENTAL_CONTROLLED";return result;});}
    /** Same-UID data adapter. Actual execution stays in the original rental
     * owner; it never acquires a second slot or creates a per-result payment. */
    public CompletableFuture<JSONObject> invokeRental(String invocation,byte[] request,byte[] recipientKey){
        CompletableFuture<JSONObject> rejected=new CompletableFuture<>();
        if(closed||request==null||request.length<1||request.length>16384||recipientKey==null||recipientKey.length!=32||rentalOwner==null||!busy.compareAndSet(false,true)){
            if(recipientKey!=null)Arrays.fill(recipientKey,(byte)0);rejected.completeExceptionally(new IOException("MESH_RENTAL_ADMISSION_NOT_READY"));return rejected;
        }
        byte[] body=request.clone(),key=recipientKey.clone();Arrays.fill(recipientKey,(byte)0);long choice=ownerChoice.get();MeshRentalOwner original=rentalOwner;
        CompletableFuture<JSONObject> future=enqueue(()->{try{
            if(closed||choice!=ownerChoice.get()||original!=rentalOwner)throw new IOException("MESH_OWNER_CHOICE_CHANGED");
            state="RENTAL_EXECUTING";changed.run();return original.invoke(invocation,body,key);
        }finally{Arrays.fill(body,(byte)0);Arrays.fill(key,(byte)0);state=original==rentalOwner?"RENTAL_CONTROLLED":"DISABLED";}});
        future.whenComplete((value,error)->{Arrays.fill(body,(byte)0);Arrays.fill(key,(byte)0);busy.set(false);changed.run();});return future;
    }
    /** Ciphertext-only bounded range. No customer bytes or credential travel
     * through exported Intents, notifications, public activities or WebViews. */
    public byte[] readRentalResult(String invocation,long offset,int maximum)throws Exception{
        MeshRentalOwner original=rentalOwner;if(closed||original==null||busy.get())throw new IOException("MESH_RENTAL_ADMISSION_NOT_READY");
        return original.readResult(invocation,offset,maximum);
    }
    private void closeRental()throws Exception{MeshRentalOwner owner=rentalOwner;if(owner!=null){owner.close();rentalOwner=null;tryReportCleanedRental();}}
    public CompletableFuture<JSONObject> recoverRentalAfterReboot(){return enqueue(()->{legacyBarrier();if(enabled||busy.get()||rentalOwner!=null)throw new IOException("MESH_DISABLE_BEFORE_RECOVERY");openRental(false);if(rentalRecovery==null)rentalRecovery=new MeshRentalRecovery(app,resident,rentalStore);rentalRecovery.afterReboot(rentalStore.approval(identity.publicKey()));state="DISABLED";tryReportCleanedRental();return rentalStore.snapshot();});}
    private MeshRentalCleanupReporter rentalReporter()throws Exception{
        synchronized(rentalReportsLock){if(closed||rentalStore==null||identity==null)throw new IOException("MESH_PROVIDER_CLOSED");if(rentalReports==null)rentalReports=new MeshRentalCleanupReporter(rentalStore,identity);return rentalReports;}
    }
    /** A network failure never turns actual local cleanup into remote success. */
    private void tryReportCleanedRental(){
        if(closed||rentalStore==null)return;
        try{JSONObject original=rentalStore.snapshot();if("CLEANED".equals(original.optString("phase")))rentalReporter().report(original.getString("session_id"),original.getString("local_generation"),false);}
        catch(Exception pending){reason="MESH_RENTAL_CLEANUP_REPORT_PENDING";}
    }
    public CompletableFuture<JSONObject> rentalCleanupStatus(){return enqueue(()->{openRental(false);return rentalStore.cleanupSummary();});}
    public CompletableFuture<JSONObject> retryRentalCleanupReports(){return enqueue(()->{
        if(enabled||busy.get()||rentalOwner!=null)throw new IOException("MESH_DISABLE_BEFORE_RECOVERY");openRental(false);JSONObject result=rentalReporter().recoverOne();reason="";return result;
    });}
    public CompletableFuture<JSONObject> retryOriginalRentalCleanup(String session,String local){return enqueue(()->{
        if(enabled||busy.get()||rentalOwner!=null)throw new IOException("MESH_DISABLE_BEFORE_RECOVERY");openRental(false);JSONObject result=rentalReporter().report(session,local,false);reason="";return result;
    });}
    public CompletableFuture<JSONObject> retryRejectedRentalCleanup(String session,String local){return enqueue(()->{
        if(enabled||busy.get()||rentalOwner!=null)throw new IOException("MESH_DISABLE_BEFORE_RECOVERY");openRental(false);JSONObject result=rentalReporter().report(session,local,true);reason="";return result;
    });}
    public boolean keepAlive(){MeshRentalCleanupReporter reporter=rentalReports;return enabled||busy.get()||rentalOwner!=null||reporter!=null&&reporter.busy();}
    public JSONObject status(){
        try{JSONObject result=new JSONObject().put("profile","P11_ANDROID_PROVIDER_STATUS_1").put("model_name",Build.MANUFACTURER+" "+Build.MODEL).put("state",state).put("sharing_enabled",enabled).put("busy",busy.get()).put("safe_reason_code",reason).put("content_preview_available",false).put("market_qualified",false);MeshRentalOwner rental=rentalOwner;if(rental!=null)try{JSONObject actual=rental.snapshot();result.put("rental",actual);if(!"QUARANTINED".equals(state)){if(actual.optBoolean("invocation_busy"))result.put("state","RENTAL_EXECUTING").put("busy",true);else if(actual.optBoolean("live_control"))result.put("state","RENTAL_CONTROLLED");}}catch(Exception unavailable){result.put("state","QUARANTINED").put("safe_reason_code","MESH_RENTAL_ORIGINAL_STORE_UNAVAILABLE");}MeshRentalStore store=rentalStore;if(store!=null)try{result.put("rental_cleanup",store.cleanupSummary());}catch(Exception pending){result.put("cleanup_status_unavailable",true);}MeshRentalCleanupReporter reporter=rentalReports;result.put("cleanup_report_busy",reporter!=null&&reporter.busy());return result;}
        catch(Exception impossible){throw new IllegalStateException("MESH_STATUS");}
    }
    private static String safeCode(Exception error){String value=error.getMessage();return value!=null&&value.matches("MESH_[A-Z0-9_]{1,96}")?value:"MESH_CONTROL_ACTION_FAILED";}
    @Override public void close(){
        if(closed)return;closed=true;synchronized(rentalReportsLock){if(rentalReports!=null)rentalReports.beginClose();}ownerChoice.incrementAndGet();enabled=false;MeshSharePolicy current=policy;if(current!=null)current.ownerEnabled(false);MeshControlClient connection=control;if(connection!=null)connection.close();
        MeshRentalOwner rental=rentalOwner;if(rental!=null)rental.requestStop();
        try{worker.execute(()->{try{
            closeRental();MeshRentalCleanupReporter reporter=rentalReports;if(reporter!=null){reporter.close();rentalReports=null;}if(rentalStore!=null){if(rentalStore.held()){state="QUARANTINED";return;}rentalStore.close();rentalStore=null;}
            if(runner!=null)runner.close();if(journal!=null&&journal.held()){state="QUARANTINED";return;}
            if(journal!=null)journal.close();if(config!=null)config.close();if(identity!=null)identity.close();state="DISABLED";
        }catch(Exception error){state="QUARANTINED";reason=safeCode(error);}finally{changed.run();}});}catch(RejectedExecutionException stopped){state="QUARANTINED";}
        worker.shutdown();
    }
}
