package com.lma.app;

import android.provider.Settings;
import com.lma.app.core.ExecutionGate;
import com.lma.app.mesh.*;
import org.json.JSONObject;
import java.io.IOException;
import java.nio.charset.StandardCharsets;

/** Recovery of PREPARATION-only owners after an advanced physical boot count.
 * No task execution, output directory inference, forced FREE or new authority. */
public final class MeshRentalRecovery {
    private final LmaApp app;private final EngineHost resident;private final MeshRentalStore store;private ExecutionGate.Ticket retained;private boolean parked;
    public MeshRentalRecovery(LmaApp app,EngineHost resident,MeshRentalStore store){this.app=app;this.resident=resident;this.store=store;}
    public synchronized void afterReboot(MeshRentalPreparation p)throws Exception{
        JSONObject owner=store.recoverable();int boot=Settings.Global.getInt(app.getContentResolver(),Settings.Global.BOOT_COUNT,-1);long original=MeshRentalCodec.integer(owner,"boot_count",0,Integer.MAX_VALUE);
        if(boot<0||boot<=original)throw new IOException("MESH_RENTAL_RECOVERY_REBOOT_REQUIRED");if(!p.session.equals(owner.getString("session_id"))||!p.manifestHash.equals(owner.getString("manifest_hash"))||!p.physicalHash.equals(owner.getString("physical_digest"))||!MeshRentalOwner.physicalDigest().equals(p.physicalHash))throw MeshRentalCodec.reject();
        if(retained==null)retained=app.execution.enqueueIfIdle("mesh_recovery","");if(retained==null)throw new IOException("MESH_PHONE_SLOT_BUSY");retained.await(()->{});if(!parked){resident.park(retained);parked=true;}retained.checkOwner();String local=owner.getString("local_generation");store.stopping(p,local);
        String hash=MeshJournal.sha(("P11_ANDROID_RENTAL_PREPARATION_REBOOT_CLEANUP_1\n"+p.session+"\n"+p.resource+"\n"+p.generation+"\n"+local+"\n"+p.manifestHash+"\n"+original+"\n"+boot+"\nNO_INVOCATION_STARTED\n").getBytes(StandardCharsets.US_ASCII));store.cleaned(p,local,hash);retained.close();retained=null;if(parked){parked=false;resident.resumeIfIdle();}
    }
}
