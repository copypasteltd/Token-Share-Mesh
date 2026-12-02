package com.lma.app;

import com.lma.app.core.*;
import com.lma.app.mesh.*;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.*;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;

/** Serial child invocations inside a real rental owner. Does not acquire or
 * release a second phone slot, fabricate T1 attempts, log input or bill usage.
 * STANDARD only: installed engines may write registered app-private files. */
public final class MeshRentalMediaRunner implements AutoCloseable {
    public interface Check { void run(String scope)throws Exception; }
    private final LmaApp app;
    private final MeshRentalPreparation prepared;
    private final MeshRentalStore store;
    private final String local;
    private final ExecutionGate.Ticket parent;
    private final BundleStore.Lease model;
    private final Check authority;
    private final MeshSharePolicy policy;
    private final File workRoot,resultRoot;
    private final AtomicReference<Active> active=new AtomicReference<>();
    private final AtomicBoolean closing=new AtomicBoolean();
    private final Object closeLock=new Object();
    private final java.util.concurrent.ExecutorService stopper=java.util.concurrent.Executors.newSingleThreadExecutor(r->{Thread t=new Thread(r,"Mesh-rental-child-stop");t.setDaemon(true);return t;});
    private final java.util.concurrent.ExecutorService invocations=java.util.concurrent.Executors.newSingleThreadExecutor(r->{Thread t=new Thread(r,"Mesh-rental-invocation");t.setDaemon(true);return t;});
    private final Map<String,ResultIndex> resultIndexes=new HashMap<>();
    private static final class ResultIndex {
        final File file;final String digest;final long length;final List<byte[]> blocks;
        ResultIndex(File file,String digest,long length,List<byte[]> blocks){this.file=file;this.digest=digest;this.length=length;this.blocks=blocks;}
    }
    private final class Active {
        final String id;
        final AtomicBoolean canceled=new AtomicBoolean(),cancelQueued=new AtomicBoolean();
        byte[] body,key;
        boolean newSubmission;
        volatile Exception stopFailure;
        final CountDownLatch done=new CountDownLatch(1),stopDone=new CountDownLatch(1);
        volatile boolean finalizing;
        final List<Process> children=new ArrayList<>();
        final Set<Path> workspaces=new LinkedHashSet<>();
        File directory,result;
        JSONObject record;
        boolean successful,cleanupDone,workspaceOwned,resultOwned;
        Active(String id){this.id=id;}
        void check()throws Exception{
            if(closing.get()||canceled.get())throw new IOException("MESH_RENTAL_STOP_REQUIRED");
            parent.checkOwner();authority.run("INVOKE");
        }
        synchronized void child(Process process)throws Exception{
            if(process==null||children.size()>=128)throw new IOException("MESH_RENTAL_CHILD_LIMIT");
            for(Process old:children)if(old!=process&&old.isAlive())throw new IOException("MESH_RENTAL_PREVIOUS_CHILD_LIVE");
            children.add(process);
            if(closing.get()||canceled.get()){process.destroy();throw new IOException("MESH_RENTAL_STOP_REQUIRED");}
        }
        void cancel(){
            canceled.set(true);List<Process> owned;synchronized(this){owned=new ArrayList<>(children);}
            for(Process p:owned)p.destroy();
        }
        void stopChildren()throws Exception{
            List<Process> owned;synchronized(this){owned=new ArrayList<>(children);}
            for(Process p:owned)ProcessControl.stop(p);
            for(Process p:owned)if(p.isAlive())throw new IOException("MESH_RENTAL_CHILD_EXIT_UNKNOWN");
        }
    }
    MeshRentalMediaRunner(LmaApp app,MeshRentalPreparation p,MeshRentalStore store,String local,ExecutionGate.Ticket slot,BundleStore.Lease model,MeshSharePolicy policy,Check check)throws Exception{
        this.app=Objects.requireNonNull(app);prepared=Objects.requireNonNull(p);this.store=Objects.requireNonNull(store);this.local=Objects.requireNonNull(local);parent=Objects.requireNonNull(slot);this.model=Objects.requireNonNull(model);this.policy=Objects.requireNonNull(policy);authority=Objects.requireNonNull(check);
        workRoot=directory(new File(app.getNoBackupFilesDir(),"share-mesh-rental-work"));resultRoot=directory(new File(app.getNoBackupFilesDir(),"share-mesh-rental-results"));
    }
    private static File directory(File path)throws Exception{
        File expected=new File(path.getAbsoluteFile().getParentFile().getCanonicalFile(),path.getName());
        if(Files.isSymbolicLink(path.toPath())||!path.getCanonicalFile().equals(expected))throw new IOException("MESH_RENTAL_PRIVATE_PATH");
        Files.createDirectories(path.toPath());if(!path.isDirectory())throw new IOException("MESH_RENTAL_PRIVATE_PATH");return path;
    }
    /** Save original admission before returning any queued response. A replay
     * can query an active original, but never acquires a new execution claim. */
    private synchronized Active admit(String invocation,byte[] input,byte[] resultKey)throws Exception{
        byte[] body=null,key=null;boolean retained=false;
        try{
            if(input==null||input.length<1||input.length>16384||resultKey==null||resultKey.length!=32)throw new IOException("MESH_RENTAL_INPUT_LIMIT");
            Active run=new Active(invocation);run.check();body=input.clone();key=resultKey.clone();Active existing=active.get();
            if(existing!=null){if(!existing.id.equals(invocation))throw new IOException("MESH_RENTAL_INVOCATION_BUSY");run.record=store.matchInvocation(prepared,local,invocation,body,key);return run;}
            MeshRentalOwner.installed(app,prepared);run.check();run.record=store.reserveInvocation(prepared,local,invocation,body,key);
            if(!run.record.getBoolean("new_submission")){if("SUCCEEDED".equals(run.record.getString("phase")))verifyResult(run.record);return run;}
            run.body=body;run.key=key;run.newSubmission=true;active.set(run);retained=true;return run;
        }finally{if(resultKey!=null)Arrays.fill(resultKey,(byte)0);if(!retained){if(body!=null)Arrays.fill(body,(byte)0);if(key!=null)Arrays.fill(key,(byte)0);}}
    }
    public JSONObject execute(String invocation,byte[] input,byte[] resultKey)throws Exception{
        Active run=admit(invocation,input,resultKey);return run.newSubmission?perform(run):receipt(invocation,run.record);
    }
    /** HTTP disconnect never restarts or cancels accepted generation. The
     * service owns the worker and the persistent original inbox owns recovery. */
    public JSONObject submit(String invocation,byte[] input,byte[] resultKey)throws Exception{
        Active run=admit(invocation,input,resultKey);
        if(run.newSubmission){try{invocations.execute(()->{try{perform(run);}catch(Exception failed){/* Original private record remains authoritative; no raw diagnostic log. */}});}
            catch(java.util.concurrent.RejectedExecutionException stopped){run.cancel();Arrays.fill(run.body,(byte)0);Arrays.fill(run.key,(byte)0);try{cleanup(run);run.cleanupDone=true;}finally{run.done.countDown();if(run.cleanupDone)active.compareAndSet(run,null);}throw new IOException("MESH_RENTAL_INVOCATION_CLOSED");}}
        authority.run("INVOKE");return receipt(invocation,store.invocationRecord(prepared,local,invocation));
    }
    private JSONObject perform(Active run)throws Exception{
        String invocation=run.id;byte[] body=run.body,key=run.key;Exception failure=null;
        try{
            run.check();MeshRentalOwner.installed(app,prepared);policy.admit();
            JSONObject request=MeshMediaRequests.normalizeRental(app,prepared,body);
            LocalEngine engine=app.localEngines.require(model.bundle,prepared.task);
            engine.inputs(model.bundle,prepared.task).validate(new JSONArray(),request.getJSONObject("input"));
            JSONObject frozen=MeshJson.copy(engine.prepare(model.bundle,request));
            for(String field:new String[]{"bundleId","type","input","parameters"})if(!MeshJson.canonical(frozen.get(field)).equals(MeshJson.canonical(request.get(field))))throw new IOException("MESH_RENTAL_FROZEN_INPUT_CHANGED");
            run.directory=new File(workRoot,run.record.getString("private_directory"));
            if(Files.exists(run.directory.toPath(),LinkOption.NOFOLLOW_LINKS)){store.invocationPathConflict(prepared,local,invocation);throw new IOException("MESH_RENTAL_WORKSPACE_ALREADY_EXISTS");}
            Files.createDirectory(run.directory.toPath());run.workspaceOwned=true;store.invocationStarted(prepared,local,invocation);run.check();
            final File privateWork=run.directory;File output;
            try(MeshWorkspaceOwnership ownership=MeshWorkspaceOwnership.bind(planned->{
                run.check();Path root=new File(app.getFilesDir(),"engine-work").getCanonicalFile().toPath(),path=planned.toPath().toAbsolutePath().normalize();
                if(!root.equals(path.getParent())||Files.isSymbolicLink(path)||Files.exists(path,LinkOption.NOFOLLOW_LINKS))throw new IOException("MESH_RENTAL_ENGINE_WORKSPACE_OWNER");
                store.invocationWorkspace(prepared,local,invocation,planned.getName());run.workspaces.add(path);
            })){
                output=engine.generate(new LocalEngine.Context(){
                    @Override public BundleStore.Lease model(){return model;}
                    @Override public JSONObject request(){try{return MeshJson.copy(frozen);}catch(Exception e){throw new IllegalStateException("MESH_RENTAL_REQUEST_COPY");}}
                    @Override public File output(String suffix)throws Exception{
                        check();if(suffix==null||!suffix.matches("[A-Za-z0-9][A-Za-z0-9_.-]{0,31}")||suffix.contains(".."))throw new IOException("MESH_RENTAL_OUTPUT_SUFFIX");
                        File file=new File(privateWork,UUID.randomUUID()+"."+suffix);if(file.exists())throw new IOException("MESH_RENTAL_OUTPUT_COLLISION");return file;
                    }
                    @Override public void check()throws Exception{run.check();}
                    @Override public void progress(String stage,Double fraction)throws Exception{check();if(fraction!=null&&(!Double.isFinite(fraction)||fraction<0||fraction>1))throw new IOException("MESH_RENTAL_PROGRESS_RANGE");}
                    @Override public void process(Process process)throws Exception{try{run.child(process);parent.watchProcess(process);check();}catch(Exception e){if(process!=null)ProcessControl.stop(process);throw e;}}
                    @Override public void execution(JSONObject raw)throws Exception{check();/* No worker paths or raw diagnostics in public status. */}
                });
            }
            run.check();run.stopChildren();
            if(output==null||Files.isSymbolicLink(output.toPath())||!output.isFile()||!output.getCanonicalFile().getParentFile().equals(privateWork.getCanonicalFile()))throw new IOException("MESH_RENTAL_OUTPUT_OWNER");
            JSONObject actual=new MediaInspector().inspect(output),k=prepared.kernel(),params=frozen.getJSONObject("parameters");
            String mime=prepared.task.equals("image.generate")?"image/png":"video/mp4";
            if(!mime.equals(actual.getString("mime"))||actual.getLong("width")!=params.getLong("width")||actual.getLong("height")!=params.getLong("height")||output.length()>k.getLong("maximum_result_bytes"))throw new IOException("MESH_RENTAL_OUTPUT_CONTRACT");
            if(prepared.task.equals("video.generate")){
                long frames=MeshJson.integer(actual,"frames",1,k.getLong("maximum_frames")),duration=MeshJson.integer(actual,"durationMs",1,k.getLong("maximum_seconds")*1000+1000);
                if(frames!=params.getLong("frames")||params.getLong("frames")>params.getLong("fps")*5&&duration<=5000)throw new IOException("MESH_RENTAL_VIDEO_INCOMPLETE");
            }
            // Joining a completed child never clears a concurrent cancellation.
            run.check();
            run.result=new File(resultRoot,run.record.getString("result_name"));
            if(Files.exists(run.result.toPath(),LinkOption.NOFOLLOW_LINKS)){store.invocationPathConflict(prepared,local,invocation);throw new IOException("MESH_RENTAL_UNKNOWN_RESULT_RETAINED");}
            MeshResultCipher.Result encrypted=MeshResultCipher.encryptRental(output,run.result,key,prepared,local,invocation,run::check);run.resultOwned=true;
            run.check();store.invocationResult(prepared,local,invocation,encrypted);run.successful=true;
        }catch(Exception error){failure=error;}
        finally{
            Arrays.fill(body,(byte)0);Arrays.fill(key,(byte)0);
            try{cleanup(run);run.cleanupDone=true;}
            catch(Exception unknown){failure=new IOException("MESH_RENTAL_INVOCATION_CLEANUP_UNKNOWN");}
            finally{run.done.countDown();if(run.cleanupDone)active.compareAndSet(run,null);}
        }
        if(failure!=null)throw new IOException(safe(failure));
        authority.run("INVOKE");return receipt(invocation,store.invocationRecord(prepared,local,invocation));
    }
    private void cleanup(Active run)throws Exception{
        run.cancel();run.stopChildren();synchronized(run){run.finalizing=true;}
        if(run.cancelQueued.get()&&!run.stopDone.await(12,TimeUnit.SECONDS))throw new IOException("MESH_RENTAL_CHILD_REAPER_RETAINED");
        parent.checkCleanupOwner();
        synchronized(this){
        JSONObject current=store.invocationRecord(prepared,local,run.id);if(current.optBoolean("cancel_requested",false))run.successful=false;if(current.getBoolean("path_conflict"))throw new IOException("MESH_RENTAL_UNKNOWN_PATH_RETAINED");
        if(!run.successful){File result=run.result!=null?run.result:new File(resultRoot,run.record.getString("result_name"));if(Files.exists(result.toPath(),LinkOption.NOFOLLOW_LINKS)&&!run.resultOwned){store.invocationPathConflict(prepared,local,run.id);throw new IOException("MESH_RENTAL_UNKNOWN_RESULT_RETAINED");}if(run.resultOwned)removeResult(result);}
        if(run.directory!=null){if(Files.exists(run.directory.toPath(),LinkOption.NOFOLLOW_LINKS)&&!run.workspaceOwned){store.invocationPathConflict(prepared,local,run.id);throw new IOException("MESH_RENTAL_UNKNOWN_WORKSPACE_RETAINED");}if(run.workspaceOwned)MeshMediaRunner.removeOwnedTree(run.directory.toPath(),workRoot.toPath());}
        for(Path path:run.workspaces)MeshMediaRunner.removeOwnedTree(path,new File(app.getFilesDir(),"engine-work").toPath());
        String hash=MeshJournal.sha(("P11_ANDROID_RENTAL_INVOCATION_CLEANUP_1\n"+prepared.session+"\n"+prepared.resource+"\n"+prepared.generation+"\n"+local+"\n"+run.id+"\nSTOPPED\nCLEARED\n").getBytes(StandardCharsets.US_ASCII));
        store.invocationCleaned(prepared,local,run.id,hash,run.successful);
        }
    }
    private static String safe(Exception error){String code=error.getMessage();return code!=null&&code.matches("MESH_[A-Z0-9_]{1,96}")?code:"MESH_RENTAL_INVOCATION_FAILED";}
    private JSONObject receipt(String id,JSONObject record)throws Exception{
        return new JSONObject().put("profile_id","P11_ANDROID_RENTAL_INVOCATION_RECEIPT_1").put("order_id",prepared.order).put("session_id",prepared.session).put("resource_id",prepared.resource).put("resource_lock_generation",prepared.generation).put("local_generation",local).put("manifest_hash",prepared.manifestHash).put("invocation_id",id).put("phase",record.getString("phase"))
                .put("ciphertext_sha256",record.getString("ciphertext_sha256")).put("ciphertext_bytes",record.getLong("ciphertext_bytes")).put("cancel_requested",record.optBoolean("cancel_requested",false)).put("billing_authority",false).put("acceptance_authority",false);
    }
    private File verifyResult(JSONObject r)throws Exception{
        File f=new File(resultRoot,r.getString("result_name"));if(Files.isSymbolicLink(f.toPath())||!f.isFile()||f.length()!=r.getLong("ciphertext_bytes"))throw new IOException("MESH_RENTAL_RESULT_UNAVAILABLE");
        MessageDigest sha=MessageDigest.getInstance("SHA-256");byte[] buffer=new byte[65536];
        try(java.nio.channels.FileChannel channel=java.nio.channels.FileChannel.open(f.toPath(),StandardOpenOption.READ,LinkOption.NOFOLLOW_LINKS);InputStream in=java.nio.channels.Channels.newInputStream(channel)){int n;while((n=in.read(buffer))!=-1){if(closing.get())throw new IOException("MESH_RENTAL_STOP_REQUIRED");authority.run("EXPORT_SELF");sha.update(buffer,0,n);}}finally{Arrays.fill(buffer,(byte)0);}
        StringBuilder text=new StringBuilder();for(byte b:sha.digest())text.append(String.format(Locale.ROOT,"%02x",b&255));if(!text.toString().equals(r.getString("ciphertext_sha256")))throw new IOException("MESH_RENTAL_RESULT_CHANGED");return f;
    }
    /** One bounded ciphertext read for the same-UID transport. No unbounded
     * caller-owned OutputStream can pin the rental owner or its close monitor. */
    public synchronized byte[] readCiphertextChunk(String id,long offset,int maximum)throws Exception{
        if(closing.get()||active.get()!=null||offset<0||maximum<1||maximum>65536)throw new IOException("MESH_RENTAL_RESULT_BUSY");
        authority.run("EXPORT_SELF");JSONObject row=store.invocationRecord(prepared,local,id);if(!"SUCCEEDED".equals(row.getString("phase")))throw new IOException("MESH_RENTAL_RESULT_UNAVAILABLE");
        ResultIndex index=resultIndex(row);long length=index.length;if(offset>length)throw new IOException("MESH_RENTAL_RESULT_RANGE");
        byte[] block=new byte[(int)Math.min(maximum,length-offset)],scratch=new byte[65536];boolean delivered=false;
        try(java.nio.channels.FileChannel file=java.nio.channels.FileChannel.open(index.file.toPath(),StandardOpenOption.READ,LinkOption.NOFOLLOW_LINKS)){
            if(file.size()!=length)throw new IOException("MESH_RENTAL_RESULT_CHANGED");int copied=0;
            while(copied<block.length){
                int number=(int)((offset+copied)/65536),within=(int)((offset+copied)%65536),bytes=(int)Math.min(65536,length-number*65536L);
                java.nio.ByteBuffer target=java.nio.ByteBuffer.wrap(scratch,0,bytes);file.position(number*65536L);while(target.hasRemaining())if(file.read(target)<0)throw new IOException("MESH_RENTAL_RESULT_CHANGED");
                MessageDigest hash=MessageDigest.getInstance("SHA-256");hash.update(scratch,0,bytes);if(!MessageDigest.isEqual(hash.digest(),index.blocks.get(number)))throw new IOException("MESH_RENTAL_RESULT_CHANGED");
                int count=Math.min(block.length-copied,bytes-within);System.arraycopy(scratch,within,block,copied,count);copied+=count;Arrays.fill(scratch,(byte)0);authority.run("EXPORT_SELF");
            }
            if(closing.get()||file.size()!=length)throw new IOException("MESH_RENTAL_RESULT_CHANGED");delivered=true;return block;
        }finally{Arrays.fill(scratch,(byte)0);if(!delivered)Arrays.fill(block,(byte)0);}
    }
    /** Once per live original result, bind a bounded ciphertext-block index to
     * the authenticated journal digest. Later range reads authenticate only the
     * touched blocks, avoiding a full video scan for every 64 KiB response. */
    private ResultIndex resultIndex(JSONObject r)throws Exception{
        String name=r.getString("result_name"),expected=r.getString("ciphertext_sha256");long length=r.getLong("ciphertext_bytes");ResultIndex known=resultIndexes.get(name);
        if(known!=null){if(known.length!=length||!known.digest.equals(expected)||!known.file.isFile()||Files.isSymbolicLink(known.file.toPath())||known.file.length()!=length)throw new IOException("MESH_RENTAL_RESULT_CHANGED");return known;}
        File f=new File(resultRoot,name);if(Files.isSymbolicLink(f.toPath())||!f.isFile()||f.length()!=length||length<1||length>65L*1024*1024)throw new IOException("MESH_RENTAL_RESULT_UNAVAILABLE");
        List<byte[]> blocks=new ArrayList<>();byte[] buffer=new byte[65536];long read=0;MessageDigest whole=MessageDigest.getInstance("SHA-256");
        try(java.nio.channels.FileChannel channel=java.nio.channels.FileChannel.open(f.toPath(),StandardOpenOption.READ,LinkOption.NOFOLLOW_LINKS)){
            while(read<length){authority.run("EXPORT_SELF");if(closing.get()||blocks.size()>=1040)throw new IOException("MESH_RENTAL_RESULT_INDEX_LIMIT");int wanted=(int)Math.min(buffer.length,length-read);java.nio.ByteBuffer target=java.nio.ByteBuffer.wrap(buffer,0,wanted);while(target.hasRemaining())if(channel.read(target)<0)throw new IOException("MESH_RENTAL_RESULT_CHANGED");whole.update(buffer,0,wanted);MessageDigest part=MessageDigest.getInstance("SHA-256");part.update(buffer,0,wanted);blocks.add(part.digest());read+=wanted;Arrays.fill(buffer,(byte)0);}
            if(channel.size()!=length)throw new IOException("MESH_RENTAL_RESULT_CHANGED");
        }finally{Arrays.fill(buffer,(byte)0);}
        StringBuilder digest=new StringBuilder();for(byte b:whole.digest())digest.append(String.format(Locale.ROOT,"%02x",b&255));if(!digest.toString().equals(expected))throw new IOException("MESH_RENTAL_RESULT_CHANGED");
        ResultIndex result=new ResultIndex(f,expected,length,blocks);resultIndexes.put(name,result);return result;
    }
    private void removeResult(File f)throws Exception{if(Files.isSymbolicLink(f.toPath())||!f.getCanonicalFile().getParentFile().equals(resultRoot.getCanonicalFile()))throw new IOException("MESH_RENTAL_RESULT_PATH_OWNER");Files.deleteIfExists(f.toPath());ResultIndex retired=resultIndexes.remove(f.getName());if(retired!=null)for(byte[] digest:retired.blocks)Arrays.fill(digest,(byte)0);}
    public JSONObject status(String id)throws Exception{authority.run("QUEUE_SELF");return receipt(id,store.invocationRecord(prepared,local,id));}
    public synchronized JSONObject cancelInvocation(String id)throws Exception{
        if(closing.get())throw new IOException("MESH_RENTAL_STOP_REQUIRED");authority.run("CANCEL_SELF");JSONObject row=store.cancelInvocation(prepared,local,id);Active run=active.get();if(row.optBoolean("cancel_requested",false)&&run!=null&&id.equals(run.id))stopRun(run);return receipt(id,row);
    }
    private void stopRun(Active run){
        run.cancel();synchronized(run){if(run.finalizing||!run.cancelQueued.compareAndSet(false,true))return;}
        try{stopper.execute(()->{try{run.stopChildren();}catch(Exception error){run.stopFailure=error;}finally{run.stopDone.countDown();}});}catch(java.util.concurrent.RejectedExecutionException stopped){run.stopFailure=stopped;run.stopDone.countDown();}
    }
    public boolean busy(){return active.get()!=null;}
    public boolean accepting(){return !closing.get()&&active.get()==null;}
    public void cancel(){
        closing.set(true);Active run=active.get();if(run!=null)stopRun(run);
    }
    public void join()throws Exception{
        cancel();
        // Wait for any admission that entered before closing. Do not retain
        // the admission monitor while joining its cleanup callback.
        synchronized(this){}
        invocations.shutdown();stopper.shutdown();
        if(!stopper.awaitTermination(12,TimeUnit.SECONDS))throw new IOException("MESH_RENTAL_STOP_WORKER_OWNER_RETAINED");
        Active run=active.get();if(run!=null){if(!run.done.await(12,TimeUnit.SECONDS))throw new IOException("MESH_RENTAL_INVOCATION_OWNER_RETAINED");
            // A previously failed reaper is not cleanup proof. Retry exact owned
            // children synchronously, then the original filesystem/journal step.
            if(run.stopFailure!=null)run.stopChildren();
            if(!run.cleanupDone){cleanup(run);run.cleanupDone=true;active.compareAndSet(run,null);}
        }
        if(!invocations.awaitTermination(12,TimeUnit.SECONDS))throw new IOException("MESH_RENTAL_INVOCATION_WORKER_RETAINED");
    }
    /** Retires only registered results belonging to this original session. */
    @Override public void close()throws Exception{synchronized(closeLock){
        join();JSONObject owner=store.recoverable(),rows=owner.optJSONObject("invocations");if(rows==null)return;
        for(Iterator<String> names=rows.keys();names.hasNext();){String id=names.next();JSONObject r=rows.getJSONObject(id);if(!Arrays.asList("SUCCEEDED","FAILED","RETIRED").contains(r.getString("phase")))throw new IOException("MESH_RENTAL_INVOCATION_OWNER_RETAINED");removeResult(new File(resultRoot,r.getString("result_name")));store.retireInvocation(prepared,local,id);}
    }}
}
