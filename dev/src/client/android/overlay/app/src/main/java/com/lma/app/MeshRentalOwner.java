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

/** A real shared-phone rental preparation owner. It never masquerades as a
 * T1 attempt, claims availability, launches inference, or releases funds. */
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
    private volatile boolean live,cleaned;
    private ExecutionGate.Ticket ticket;
    private BundleStore.Selection selection;
    private boolean parked;

    public static String physicalDigest(){return MeshJournal.sha(("P11_ANDROID_PHYSICAL_1\n"+Build.MANUFACTURER+"\n"+Build.MODEL+"\n"+Build.HARDWARE+"\n"+Build.BOARD+"\n").getBytes(StandardCharsets.UTF_8));}
    public static void installed(LmaApp app,MeshRentalPreparation p)throws Exception{
        if(!physicalDigest().equals(p.physicalHash))throw MeshRentalCodec.reject();JSONObject actual=new MeshLmaDescriptors(app).describe(p.bundle,p.task),approved=p.kernel();for(String key:new String[]{"bundle_sha256","recipe_sha256","engine_id","engine_build_sha256","backend","task_type"})if(!approved.getString(key).equals(actual.getString(key)))throw new IOException("MESH_LOCAL_KERNEL_APPROVAL_MISMATCH");
    }
    public MeshRentalOwner(LmaApp app,EngineHost resident,MeshRentalStore store,MeshRentalPreparation p,MeshDeviceIdentity identity,Runnable onStop)throws Exception{
        this.app=app;this.resident=resident;this.store=store;preparation=p;this.identity=identity;stopped=onStop;installed(app,p);p.prepareAt(java.time.Instant.now());policy=new MeshSharePolicy(app,p.config().getJSONObject("conditions"));policy.ownerEnabled(true);policy.admit();
        local=store.reserve(p,Settings.Global.getInt(app.getContentResolver(),Settings.Global.BOOT_COUNT,-1));
        try{
            ticket=app.execution.enqueueIfIdle("mesh_rental",p.bundle);if(ticket==null)throw new IOException("MESH_PHONE_SLOT_BUSY");ticket.await(()->{if(stopping.get())throw MeshRentalCodec.reject();p.prepareAt(java.time.Instant.now());policy.check();});resident.park(ticket);parked=true;selection=app.bundles.acquireAll(java.util.Collections.singletonList(p.bundle));installed(app,p);checkPhysical();
            watch.scheduleWithFixedDelay(()->{try{checkPhysical();MeshRentalControlChannel c=control;if(live&&c!=null)c.check("INVOKE");else preparation.prepareAt(java.time.Instant.now());}catch(Exception expired){requestStop();}},200,200,TimeUnit.MILLISECONDS);
        }catch(Exception failure){requestStop();try{close();}catch(Exception unknown){throw new IOException("MESH_RENTAL_CLEANUP_UNKNOWN_OWNER_RETAINED");}throw failure;}
    }
    private void checkPhysical()throws Exception{if(stopping.get()||cleaned||ticket==null)throw MeshRentalCodec.reject();store.current(preparation,local);ticket.checkOwner();policy.check();}
    /** Called by the same-UID private control adapter. Token bytes are consumed
     * in memory; original metadata comes from a separately signed device read. */
    public synchronized JSONObject activate(String grant,byte[] bearer)throws Exception{
        if(bearer==null)throw MeshRentalCodec.reject();byte[] own=bearer.clone();Arrays.fill(bearer,(byte)0);
        try{
            checkPhysical();preparation.prepareAt(java.time.Instant.now());if(control!=null)throw new IOException("MESH_RENTAL_ORIGINAL_CONTROL_ALREADY_OPEN");installed(app,preparation);
            control=MeshRentalControlChannel.open(preparation,grant,own,identity,anchor->store.window(preparation,local,anchor),this::checkPhysical);
            return refreshFirst();
        }finally{Arrays.fill(own,(byte)0);}
    }
    public synchronized JSONObject refreshFirst()throws Exception{
        checkPhysical();if(!live)preparation.prepareAt(java.time.Instant.now());if(control==null)throw MeshRentalCodec.reject();control.refresh();control.check("INVOKE");if(!live){store.controlled(preparation,local);live=true;poll.scheduleWithFixedDelay(()->{try{MeshRentalControlChannel c=control;if(!stopping.get()&&c!=null)c.refresh();}catch(Exception pending){/* The independent deadline watchdog closes only the original window. */}},2,2,TimeUnit.SECONDS);}return snapshot();
    }
    public void requestStop(){if(stopping.compareAndSet(false,true)){live=false;policy.ownerEnabled(false);MeshRentalControlChannel c=control;if(c!=null)c.cancel();}if(notified.compareAndSet(false,true))stopped.run();}
    public JSONObject snapshot()throws Exception{return store.snapshot().put("live_control",live&&!stopping.get()).put("actual_model",Build.MANUFACTURER+" "+Build.MODEL).put("resource_scope","APP_EXECUTION_SLOT").put("dedicated_gpu",false).put("backend",preparation.kernel().getString("backend")).put("content_preview_available",false).put("market_qualified",false).put("invocation_enabled",false);}
    @Override public synchronized void close()throws Exception{
        if(cleaned)return;stopping.set(true);live=false;policy.ownerEnabled(false);MeshRentalControlChannel c=control;if(c!=null)c.cancel();watch.shutdownNow();poll.shutdownNow();store.stopping(preparation,local);
        if(!watch.awaitTermination(12,TimeUnit.SECONDS)||!poll.awaitTermination(12,TimeUnit.SECONDS))throw new IOException("MESH_RENTAL_WORKER_EXIT_UNKNOWN_OWNER_RETAINED");if(c!=null)c.close();
        if(ticket!=null)ticket.checkOwner();if(selection!=null){selection.close();selection=null;}String hash=MeshJournal.sha(("P11_ANDROID_RENTAL_PREPARATION_CLEANUP_1\n"+preparation.session+"\n"+preparation.resource+"\n"+preparation.generation+"\n"+local+"\n"+preparation.manifestHash+"\nCONTROL_STOPPED\nNO_INVOCATION_STARTED\n").getBytes(StandardCharsets.US_ASCII));store.cleaned(preparation,local,hash);
        if(ticket!=null){ticket.close();ticket=null;}cleaned=true;if(parked){parked=false;resident.resumeIfIdle();}
    }
}
