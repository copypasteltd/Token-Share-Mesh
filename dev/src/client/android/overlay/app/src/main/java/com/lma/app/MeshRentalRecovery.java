package com.lma.app;

import android.provider.Settings;
import com.lma.app.core.ExecutionGate;
import com.lma.app.mesh.*;
import org.json.JSONObject;
import java.io.IOException;
import java.io.File;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import org.json.JSONArray;
import java.util.Arrays;
import java.util.Iterator;
import java.nio.charset.StandardCharsets;

/** After an advanced physical boot count, remove only registered original
 * invocation paths. Never resumes a model, resets a grant, or releases funds. */
public final class MeshRentalRecovery {
    private final LmaApp app;private final EngineHost resident;private final MeshRentalStore store;private ExecutionGate.Ticket retained;private boolean parked;
    public MeshRentalRecovery(LmaApp app,EngineHost resident,MeshRentalStore store){this.app=app;this.resident=resident;this.store=store;}
    public synchronized void afterReboot(MeshRentalPreparation p)throws Exception{
        JSONObject owner=store.recoverable();int boot=Settings.Global.getInt(app.getContentResolver(),Settings.Global.BOOT_COUNT,-1);long original=MeshRentalCodec.integer(owner,"boot_count",0,Integer.MAX_VALUE);
        if(boot<0||boot<=original)throw new IOException("MESH_RENTAL_RECOVERY_REBOOT_REQUIRED");if(!p.session.equals(owner.getString("session_id"))||!p.manifestHash.equals(owner.getString("manifest_hash"))||!p.physicalHash.equals(owner.getString("physical_digest"))||!MeshRentalOwner.physicalDigest().equals(p.physicalHash))throw MeshRentalCodec.reject();
        if(retained==null)retained=app.execution.enqueueIfIdle("mesh_recovery","");if(retained==null)throw new IOException("MESH_PHONE_SLOT_BUSY");retained.await(()->{});if(!parked){resident.park(retained);parked=true;}retained.checkCleanupOwner();String local=owner.getString("local_generation");store.stopping(p,local);
        JSONObject rows=owner.optJSONObject("invocations");
        if(rows!=null){
            File workRoot=new File(app.getNoBackupFilesDir(),"share-mesh-rental-work"),resultRoot=new File(app.getNoBackupFilesDir(),"share-mesh-rental-results"),engineRoot=new File(app.getFilesDir(),"engine-work");
            for(Iterator<String> names=rows.keys();names.hasNext();){
                retained.checkCleanupOwner();String id=names.next();JSONObject row=store.invocationRecord(p,local,id);if(row.getBoolean("path_conflict"))throw new IOException("MESH_RENTAL_UNKNOWN_PATH_RETAINED");String phase=row.getString("phase");
                String name=row.getString("private_directory");if(!name.matches("[a-f0-9-]{36}"))throw MeshRentalCodec.reject();
                removeIfParentExists(new File(workRoot,name),workRoot);
                if(row.has("input_upload")){JSONObject upload=row.getJSONObject("input_upload");File inputRoot=new File(app.getNoBackupFilesDir(),"share-mesh-rental-inputs"),input=new File(inputRoot,upload.getString("directory"));if(Files.exists(input.toPath(),LinkOption.NOFOLLOW_LINKS)&&!upload.getBoolean("directory_created")){store.invocationPathConflict(p,local,id);throw new IOException("MESH_RENTAL_INPUT_PATH_UNKNOWN");}removeIfParentExists(input,inputRoot);}
                JSONArray paths=row.getJSONArray("engine_workspaces");for(int i=0;i<paths.length();i++){String path=paths.getString(i);if(!path.matches("work-[a-f0-9-]{36}"))throw MeshRentalCodec.reject();removeIfParentExists(new File(engineRoot,path),engineRoot);}
                String result=row.getString("result_name");if(!result.matches("[a-f0-9]{32}\\.aead"))throw MeshRentalCodec.reject();File file=new File(resultRoot,result);
                if(Files.isSymbolicLink(resultRoot.toPath())||Files.isSymbolicLink(file.toPath())||!file.getCanonicalFile().getParentFile().equals(resultRoot.getCanonicalFile()))throw MeshRentalCodec.reject();
                if(Files.exists(file.toPath(),LinkOption.NOFOLLOW_LINKS)&&!file.isFile())throw MeshRentalCodec.reject();Files.deleteIfExists(file.toPath());
                if(!Arrays.asList("SUCCEEDED","FAILED","RETIRED").contains(phase)){
                    String childHash=MeshJournal.sha(("P11_ANDROID_RENTAL_REBOOT_INVOCATION_CLEANUP_1\n"+p.session+"\n"+local+"\n"+id+"\n"+original+"\n"+boot+"\nSTOPPED_BY_REBOOT\n").getBytes(StandardCharsets.US_ASCII));
                    store.invocationCleaned(p,local,id,childHash,false);
                }
                store.retireInvocation(p,local,id);
            }
        }
        String summary=store.invocationCleanupSummary(p,local);
        String hash=MeshJournal.sha(("P11_ANDROID_RENTAL_SESSION_REBOOT_CLEANUP_1\n"+p.session+"\n"+p.resource+"\n"+p.generation+"\n"+local+"\n"+p.manifestHash+"\n"+original+"\n"+boot+"\n"+summary+"\nSTOPPED_BY_REBOOT\n").getBytes(StandardCharsets.US_ASCII));
        store.cleaned(p,local,hash);retained.close();retained=null;if(parked){parked=false;resident.resumeIfIdle();}
    }
    private static void removeIfParentExists(File exact,File parent)throws Exception{
        if(Files.isSymbolicLink(parent.toPath())||Files.isSymbolicLink(exact.toPath()))throw MeshRentalCodec.reject();
        if(Files.exists(parent.toPath(),LinkOption.NOFOLLOW_LINKS)){if(!parent.isDirectory())throw MeshRentalCodec.reject();MeshMediaRunner.removeOwnedTree(exact.toPath(),parent.toPath());}
        else if(Files.exists(exact.toPath(),LinkOption.NOFOLLOW_LINKS))throw MeshRentalCodec.reject();
    }
}
