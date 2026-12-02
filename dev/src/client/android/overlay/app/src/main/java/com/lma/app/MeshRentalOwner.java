package com.lma.app;

import android.os.Build;
import android.provider.Settings;
import com.lma.app.core.ExecutionGate;
import com.lma.app.mesh.*;
import com.lma.app.core.BundleStore;
import org.json.JSONObject;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

/** A real shared-phone rental owner with bounded private media invocations.
 * Never masquerades as a T1 attempt, claims availability or releases funds. */
public final class MeshRentalOwner implements AutoCloseable {
    private final LmaApp app;
    private final EngineHost resident;
    private final MeshRentalStore store;
    private final MeshRentalPreparation preparation;
    private final MeshSharePolicy policy;
    private final MeshDeviceIdentity identity;
    private final Runnable stopped;
    private final String local;
    private final AtomicBoolean stopping=new AtomicBoolean(),notified=new AtomicBoolean();
    private final ScheduledExecutorService watch=Executors.newSingleThreadScheduledExecutor(r->{Thread t=new Thread(r,"Mesh-rental-deadline");t.setDaemon(true);return t;});
    private final ScheduledExecutorService poll=Executors.newSingleThreadScheduledExecutor(r->{Thread t=new Thread(r,"Mesh-rental-control");t.setDaemon(true);return t;});
    private volatile MeshRentalControlChannel control;
    private volatile MeshRentalMediaRunner media;
    private volatile MeshRentalLocalGateway ingress;
    private MeshRentalTls tls;
    private final Object closingLock=new Object();
    private final java.util.Set<MeshControlClient> ownedControlClients=new java.util.HashSet<>();
    private final MeshRentalControlChannel.IOOwner controlIO=new MeshRentalControlChannel.IOOwner(){
        public void retain(MeshControlClient client)throws Exception{synchronized(ownedControlClients){if(stopping.get()){client.close();throw MeshRentalCodec.reject();}ownedControlClients.add(client);}}
        public void release(MeshControlClient client){synchronized(ownedControlClients){ownedControlClients.remove(client);}}
    };
    private void cancelControlIO(){MeshControlClient[] clients;synchronized(ownedControlClients){clients=ownedControlClients.toArray(new MeshControlClient[0]);}for(MeshControlClient client:clients)client.close();}
    private volatile boolean live,cleaned;
    private ExecutionGate.Ticket ticket;
    private BundleStore.Selection selection;
    private boolean parked;

    public static String physicalDigest()throws Exception{return MeshJournal.sha(("P11_ANDROID_PHYSICAL_1\n"+Build.MANUFACTURER+"\n"+Build.MODEL+"\n"+Build.HARDWARE+"\n"+Build.BOARD+"\n").getBytes(StandardCharsets.UTF_8));}
    public static void installed(LmaApp app,MeshRentalPreparation p)throws Exception{
        if(!physicalDigest().equals(p.physicalHash))throw MeshRentalCodec.reject();JSONObject actual=new MeshLmaDescriptors(app).describe(p.bundle,p.task),approved=p.kernel();for(String key:new String[]{"bundle_sha256","recipe_sha256","engine_id","engine_build_sha256","backend","task_type"})if(!approved.getString(key).equals(actual.getString(key)))throw new IOException("MESH_LOCAL_KERNEL_APPROVAL_MISMATCH");
    }
    public MeshRentalOwner(LmaApp app,EngineHost resident,MeshRentalStore store,MeshRentalPreparation p,MeshDeviceIdentity identity,Runnable onStop)throws Exception{
        this.app=app;this.resident=resident;this.store=store;preparation=p;this.identity=identity;stopped=onStop;installed(app,p);p.prepareAt(java.time.Instant.now());policy=new MeshSharePolicy(app,p.config().getJSONObject("conditions"));policy.ownerEnabled(true);policy.admit();
        local=store.reserve(p,Settings.Global.getInt(app.getContentResolver(),Settings.Global.BOOT_COUNT,-1));
        try{
            ticket=app.execution.enqueueIfIdle("mesh_rental",p.bundle);if(ticket==null)throw new IOException("MESH_PHONE_SLOT_BUSY");ticket.await(()->{if(stopping.get())throw MeshRentalCodec.reject();p.prepareAt(java.time.Instant.now());policy.check();});resident.park(ticket);parked=true;selection=app.bundles.acquireAll(java.util.Collections.singletonList(p.bundle));installed(app,p);checkPhysical();
            media=new MeshRentalMediaRunner(app,p,store,local,ticket,selection.models.get(0),policy,scope->{checkPhysical();MeshRentalControlChannel c=control;if(!live||c==null)throw MeshRentalCodec.reject();c.check(scope);});
            MeshRentalIngressPolicy ingressPolicy=p.ingress();if(ingressPolicy!=null){tls=new MeshRentalTls(app.getNoBackupFilesDir(),false);tls.matches(ingressPolicy);ingress=new MeshRentalLocalGateway(this,p,ingressPolicy,tls.context());}
            watch.scheduleWithFixedDelay(()->{try{checkPhysical();MeshRentalControlChannel c=control;if(live&&c!=null)c.check("INVOKE");else preparation.prepareAt(java.time.Instant.now());}catch(Exception expired){requestStop();}},200,200,TimeUnit.MILLISECONDS);
        }catch(Exception failure){requestStop();try{close();}catch(Exception unknown){throw new IOException("MESH_RENTAL_CLEANUP_UNKNOWN_OWNER_RETAINED");}throw failure;}
    }
    private void checkPhysical()throws Exception{if(stopping.get()||cleaned||ticket==null)throw MeshRentalCodec.reject();store.current(preparation,local);ticket.checkOwner();policy.check();}
    /** Called by the same-UID private control adapter. Token bytes are consumed
     * in memory; original metadata comes from a separately signed device read. */
    public synchronized JSONObject activate(String grant,byte[] bearer)throws Exception{
        if(bearer==null)throw MeshRentalCodec.reject();byte[] own=bearer.clone();Arrays.fill(bearer,(byte)0);
        try{
            checkPhysical();if(control!=null){control.requireCredential(grant,own);if(live){control.authenticate(own,"INVOKE");return snapshot();}return refreshFirst();}
            preparation.prepareAt(java.time.Instant.now());installed(app,preparation);
            control=MeshRentalControlChannel.open(preparation,grant,own,identity,anchor->store.window(preparation,local,anchor),this::checkPhysical,controlIO);
            return refreshFirst();
        }finally{Arrays.fill(own,(byte)0);}
    }
    public synchronized JSONObject refreshFirst()throws Exception{
        checkPhysical();if(!live)preparation.prepareAt(java.time.Instant.now());if(control==null)throw MeshRentalCodec.reject();control.refresh();control.check("INVOKE");if(!live){store.controlled(preparation,local);live=true;poll.scheduleWithFixedDelay(()->{try{MeshRentalControlChannel c=control;if(!stopping.get()&&c!=null)c.refresh();}catch(Exception pending){/* The independent deadline watchdog closes only the original window. */}},2,2,TimeUnit.SECONDS);}return snapshot();
    }
    public void requestStop(){if(stopping.compareAndSet(false,true)){cancelControlIO();MeshRentalLocalGateway gateway=ingress;if(gateway!=null)gateway.cancel();live=false;policy.ownerEnabled(false);MeshRentalControlChannel c=control;if(c!=null)c.cancel();MeshRentalMediaRunner m=media;if(m!=null)m.cancel();}if(notified.compareAndSet(false,true))stopped.run();}
    /** Same-UID data adapter; one approved session, no T1 lease or per-result fee. */
    public JSONObject invoke(String invocation,byte[] body,byte[] recipientKey)throws Exception{
        MeshRentalMediaRunner m=media;try{checkPhysical();if(!live||m==null)throw MeshRentalCodec.reject();return m.execute(invocation,body,recipientKey);}finally{if(recipientKey!=null)Arrays.fill(recipientKey,(byte)0);}
    }
    public byte[] readResult(String invocation,long offset,int maximum)throws Exception{checkPhysical();MeshRentalMediaRunner m=media;if(!live||m==null)throw MeshRentalCodec.reject();return m.readCiphertextChunk(invocation,offset,maximum);}
    public void authenticate(byte[] bearer,String scope)throws Exception{checkPhysical();MeshRentalControlChannel c=control;if(!live||c==null)throw MeshRentalCodec.reject();c.authenticate(bearer,scope);}
    public JSONObject submit(byte[] bearer,String invocation,byte[] request,byte[] key)throws Exception{
        try{authenticate(bearer,"INVOKE");authenticate(bearer,"QUEUE_SELF");authenticate(bearer,"EXPORT_SELF");MeshRentalMediaRunner m=media;if(m==null)throw MeshRentalCodec.reject();return m.submit(invocation,request,key);}finally{if(key!=null)Arrays.fill(key,(byte)0);}
    }
    public JSONObject prepareInputs(byte[] bearer,String invocation,byte[] body,byte[] key,MeshRentalInputs inputs)throws Exception{
        try{authenticate(bearer,"INVOKE");authenticate(bearer,"QUEUE_SELF");authenticate(bearer,"EXPORT_SELF");MeshRentalMediaRunner m=media;if(m==null)throw MeshRentalCodec.reject();return m.prepareInputs(invocation,body,key,inputs);}finally{if(key!=null)Arrays.fill(key,(byte)0);}
    }
    public JSONObject inputChunk(byte[] bearer,String invocation,String asset,long offset,byte[] body)throws Exception{authenticate(bearer,"INVOKE");MeshRentalMediaRunner m=media;if(m==null)throw MeshRentalCodec.reject();return m.inputChunk(invocation,asset,offset,body);}
    public JSONObject commitInputs(byte[] bearer,String invocation,byte[] key)throws Exception{try{authenticate(bearer,"INVOKE");authenticate(bearer,"QUEUE_SELF");authenticate(bearer,"EXPORT_SELF");MeshRentalMediaRunner m=media;if(m==null)throw MeshRentalCodec.reject();return m.commitInputs(invocation,key);}finally{if(key!=null)Arrays.fill(key,(byte)0);}}
    public JSONObject invocationStatus(byte[] bearer,String invocation)throws Exception{authenticate(bearer,"QUEUE_SELF");MeshRentalMediaRunner m=media;if(m==null)throw MeshRentalCodec.reject();return m.status(invocation);}
    public JSONObject cancelInvocation(byte[] bearer,String invocation)throws Exception{authenticate(bearer,"CANCEL_SELF");MeshRentalMediaRunner m=media;if(m==null)throw MeshRentalCodec.reject();return m.cancelInvocation(invocation);}
    public byte[] readResult(byte[] bearer,String invocation,long offset,int maximum)throws Exception{authenticate(bearer,"EXPORT_SELF");return readResult(invocation,offset,maximum);}
    public JSONObject snapshot()throws Exception{MeshRentalIngressPolicy approved=preparation.ingress();return store.snapshot().put("order_id",preparation.order).put("manifest_hash",preparation.manifestHash).put("local_data_origin",approved!=null&&ingress!=null&&!stopping.get()?approved.origin():"").put("live_control",live&&!stopping.get()).put("actual_model",Build.MANUFACTURER+" "+Build.MODEL).put("resource_scope","APP_EXECUTION_SLOT").put("dedicated_gpu",false).put("backend",preparation.kernel().getString("backend")).put("content_preview_available",false).put("market_qualified",false).put("invocation_busy",media!=null&&media.busy()).put("invocation_enabled",live&&!stopping.get()&&media!=null&&media.accepting()).put("billing_authority",false);}
    @Override public void close()throws Exception{synchronized(closingLock){
        if(cleaned)return;stopping.set(true);cancelControlIO();MeshRentalLocalGateway gateway=ingress;if(gateway!=null)gateway.cancel();live=false;policy.ownerEnabled(false);MeshRentalMediaRunner cancelMedia=media;if(cancelMedia!=null)cancelMedia.cancel();MeshRentalControlChannel c=control;if(c!=null)c.cancel();watch.shutdownNow();poll.shutdownNow();store.stopping(preparation,local);
        if(!watch.awaitTermination(12,TimeUnit.SECONDS)||!poll.awaitTermination(12,TimeUnit.SECONDS))throw new IOException("MESH_RENTAL_WORKER_EXIT_UNKNOWN_OWNER_RETAINED");if(c!=null)c.close();
        if(gateway!=null){gateway.close();ingress=null;}
        if(tls!=null){tls.close();tls=null;}
        // Join any same-owner activation/refresh monitor without holding it
        // while HTTP handlers are being canceled and joined. A late control
        // creation must be closed before model/slot/root release.
        synchronized(this){MeshRentalControlChannel late=control;if(late!=null&&late!=c)late.close();}
        MeshRentalMediaRunner m=media;if(m!=null){m.close();media=null;}
        if(ticket!=null)ticket.checkCleanupOwner();if(selection!=null){selection.close();selection=null;}String invocations=store.invocationCleanupSummary(preparation,local);String hash=MeshJournal.sha(("P11_ANDROID_RENTAL_SESSION_CLEANUP_1\n"+preparation.session+"\n"+preparation.resource+"\n"+preparation.generation+"\n"+local+"\n"+preparation.manifestHash+"\n"+invocations+"\nCONTROL_STOPPED\nCHILDREN_JOINED\n").getBytes(StandardCharsets.US_ASCII));store.cleaned(preparation,local,hash);
        if(ticket!=null){ticket.close();ticket=null;}cleaned=true;if(parked){parked=false;resident.resumeIfIdle();}
    }}
}
