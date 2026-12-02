package com.lma.app.mesh;

import org.json.JSONArray;
import org.json.JSONObject;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.UUID;
import java.util.concurrent.*;

/** Service-owned control-only reporting after the original local CLEANED fact.
 * Exact signed business bytes are durable before POST; UNKNOWN never rotates
 * their key. Close cancels and joins network uses before the journal/key close. */
public final class MeshRentalCleanupReporter implements AutoCloseable {
    private final MeshRentalStore store;
    private final MeshDeviceIdentity identity;
    private final Object lock=new Object();
    private final ScheduledExecutorService deadlines=Executors.newSingleThreadScheduledExecutor(r->{Thread t=new Thread(r,"Mesh-rental-cleanup-deadline");t.setDaemon(true);return t;});
    private boolean closed;
    private Use active;
    private static final class Use {
        final long until=System.nanoTime()+TimeUnit.SECONDS.toNanos(35);
        volatile boolean cancelled;
        MeshControlClient client;
        ScheduledFuture<?> deadline;
        void check()throws Exception{if(cancelled||System.nanoTime()-until>=0)throw MeshRentalCleanup.pending();}
    }
    public MeshRentalCleanupReporter(MeshRentalStore store,MeshDeviceIdentity identity){this.store=java.util.Objects.requireNonNull(store);this.identity=java.util.Objects.requireNonNull(identity);}
    private Use begin()throws Exception {
        synchronized(lock){if(closed||active!=null)throw new IOException("MESH_RENTAL_CLEANUP_REPORT_BUSY");Use use=new Use();active=use;
            try{use.deadline=deadlines.schedule(()->cancel(use),35,TimeUnit.SECONDS);}catch(RejectedExecutionException stopped){active=null;throw MeshRentalCleanup.pending();}return use;}
    }
    private void cancel(Use use){MeshControlClient client;synchronized(lock){use.cancelled=true;client=use.client;}if(client!=null)client.close();}
    public boolean busy(){synchronized(lock){return active!=null;}}
    public void cancelInflight(){Use use;synchronized(lock){use=active;}if(use!=null)cancel(use);}
    private void finish(Use use){if(use.deadline!=null)use.deadline.cancel(false);MeshControlClient client;synchronized(lock){client=use.client;}if(client!=null)client.close();synchronized(lock){if(active==use)active=null;lock.notifyAll();}}
    private void connect(Use use,JSONObject binding)throws Exception{
        use.check();if(!identity.publicKey().equals(binding.getJSONObject("transport").getString("device_public_key")))throw MeshRentalCodec.reject();
        MeshControlClient client=new MeshControlClient(binding.getJSONObject("transport"),identity);
        synchronized(lock){if(closed||active!=use||use.cancelled){client.close();throw MeshRentalCleanup.pending();}use.client=client;}use.check();
    }
    private byte[] request(Use use,String method,String path,String key,byte[] body,int maximum)throws Exception{
        use.check();MeshControlClient.Reply reply=use.client.request(method,path,key,body,maximum);
        try{use.check();if(reply.status!=200)throw MeshRentalCleanup.pending();byte[] raw=reply.body.clone();return raw;}finally{Arrays.fill(reply.body,(byte)0);}
    }
    public JSONObject report(String session,String local,boolean retryRejected)throws Exception{
        Use use=begin();try{return report(use,session,local,retryRejected);}finally{finish(use);}
    }
    private JSONObject report(Use use,String session,String local,boolean retryRejected)throws Exception{
        use.check();byte[] body=null,reply=null;
        try{
            JSONObject original=store.cleanupOriginal(session,local),binding=original.getJSONObject("cleanup_binding"),scope=binding.getJSONObject("scope"),report=store.cleanupReport(session,local);
            MeshRentalCleanup.validateBinding(binding);if(!identity.publicKey().equals(binding.getJSONObject("transport").getString("device_public_key")))throw MeshRentalCodec.reject();use.check();
            JSONObject retained=null;
            if(report!=null){body=MeshRentalCodec.ascii(report.getString("original_body_utf8"));MeshRentalCleanup.verifyBody(body,binding);String receipt=report.getString("original_receipt_utf8");if(!receipt.isEmpty()){byte[] raw=receipt.getBytes(StandardCharsets.UTF_8);try{retained=MeshRentalCleanup.receipt(raw,binding,body);}finally{Arrays.fill(raw,(byte)0);}}}
            if(retryRejected&&(retained==null||!"REJECTED".equals(retained.getString("verification_state"))))throw MeshRentalCodec.reject();
            if(!retryRejected&&retained!=null&&!"PENDING".equals(retained.getString("verification_state"))){use.check();return retained;}
            connect(use,binding);
            if(report==null||retryRejected){
                reply=request(use,"GET","/v1/p11/runner/rental-sessions/"+session+"/cleanup-context","",null,8192);
                long version=MeshRentalCleanup.context(reply,scope);
                if(retryRejected){JSONObject current=MeshJson.parse(reply,8192);if(version!=retained.getJSONObject("session").getLong("version")||!"QUARANTINED".equals(current.getString("state")))throw MeshRentalCodec.reject();}
                Arrays.fill(reply,(byte)0);reply=null;use.check();JSONObject assertion=MeshRentalCleanup.sign(identity,scope,version,original.getString("cleanup_hash"));
                if(body!=null)Arrays.fill(body,(byte)0);body=MeshRentalCleanup.requestBytes(assertion);String key="rcleanup_"+UUID.randomUUID().toString().replace("-","");
                use.check();store.saveCleanupReport(session,local,key,body,retryRejected);use.check();report=store.cleanupReport(session,local);
            }
            String key=report.getString("original_key");boolean received=!report.getString("original_receipt_utf8").isEmpty();
            reply=request(use,received?"GET":"POST","/v1/p11/rental-sessions/"+session+"/cleanup",received?"":key,received?null:body,16384);
            JSONObject receipt=MeshRentalCleanup.receipt(reply,binding,body);use.check();store.saveCleanupReceipt(session,local,key,body,reply);use.check();return receipt;
        }finally{if(body!=null)Arrays.fill(body,(byte)0);if(reply!=null)Arrays.fill(reply,(byte)0);}
    }
    /** One unresolved original at a time; no polling loop or silent new report
     * after rejection. Unsupported historical rows remain explicitly listed. */
    public JSONObject recoverOne()throws Exception{
        Use use=begin();try{return recoverOne(use);}finally{finish(use);}
    }
    private JSONObject recoverOne(Use use)throws Exception{
        use.check();JSONArray owners=store.cleanupSummary().getJSONArray("items");int unavailable=0;JSONObject candidate=null,pending=null;
        for(int i=0;i<owners.length();i++){
            use.check();JSONObject row=owners.getJSONObject(i);String state=row.getString("verification_state");
            if("LEGACY_SCOPE_UNAVAILABLE".equals(state)){unavailable++;continue;}
            if(candidate==null&&("UNKNOWN".equals(state)||"NOT_REPORTED".equals(state)))candidate=row;
            if(pending==null&&"PENDING".equals(state))pending=row;
        }
        if(candidate==null)candidate=pending;use.check();
        JSONObject result=new JSONObject().put("processed",candidate!=null).put("legacy_scope_unavailable",unavailable).put("billing_authority",false);
        if(candidate!=null)result.put("receipt",report(use,candidate.getString("session_id"),candidate.getString("local_generation"),false));return result;
    }
    public void beginClose(){Use use;synchronized(lock){closed=true;use=active;}if(use!=null)cancel(use);deadlines.shutdownNow();}
    @Override public void close(){
        beginClose();boolean interrupted=false;
        synchronized(lock){while(active!=null){try{lock.wait();}catch(InterruptedException stop){interrupted=true;}}}
        while(!deadlines.isTerminated()){try{deadlines.awaitTermination(1,TimeUnit.SECONDS);}catch(InterruptedException stop){interrupted=true;}}
        if(interrupted)Thread.currentThread().interrupt();
    }
}
