package com.lma.app.mesh;

import android.util.AtomicFile;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.*;

/** Dedicated original rental owner journal. No legacy attempt/fence is invented.
 * Unknown staging, lost Keystore keys and held restart owners fail closed. */
public final class MeshRentalStore implements AutoCloseable {
    private static final String PROFILE="P11_ANDROID_RENTAL_STORE_1";
    private final File root;
    private final AtomicFile file;
    private final MeshJournalGuard guard;
    private final MeshKeystore wrapping;
    private final byte[] aad;
    private JSONObject state;
    private boolean closed,poisoned;
    public MeshRentalStore(File noBackup,boolean initialize)throws Exception{
        root=new File(noBackup,"share-mesh-rental");if(Files.isSymbolicLink(root.toPath())||!root.getCanonicalFile().equals(new File(noBackup.getCanonicalFile(),root.getName())))throw MeshRentalCodec.reject();
        if(!root.exists()&&!initialize)throw new IOException("MESH_RENTAL_NOT_INITIALIZED");Files.createDirectories(root.toPath());guard=MeshJournalGuard.acquire(root);
        try{
            for(String name:new String[]{"anchor.json.new","anchor.json.bak","state.aead.new","state.aead.bak"})if(new File(root,name).exists())throw new IOException("MESH_RENTAL_UNKNOWN_COMMIT_RETAINED");
            AtomicFile anchor=new AtomicFile(new File(root,"anchor.json"));file=new AtomicFile(new File(root,"state.aead"));boolean fresh=!anchor.getBaseFile().exists();
            if(fresh){String[] names=root.list();if(!initialize||names==null||Arrays.stream(names).anyMatch(n->!n.equals("owner.lock")))throw MeshRentalCodec.reject();JSONObject created=new JSONObject().put("profile_id",PROFILE).put("installation_id",UUID.randomUUID().toString().replace("-",""));MeshDeviceIdentity.write(anchor,created.toString().getBytes(StandardCharsets.UTF_8));new MeshKeystore("p11_mesh_"+created.getString("installation_id")).create();}
            JSONObject record=MeshJson.parse(MeshDeviceIdentity.read(anchor,4096),4096);MeshRentalCodec.fields(record,"profile_id","installation_id");String id=MeshJson.string(record,"installation_id");if(!PROFILE.equals(record.getString("profile_id"))||!id.matches("[a-f0-9]{32}"))throw MeshRentalCodec.reject();
            wrapping=new MeshKeystore("p11_mesh_"+id);if(!wrapping.exists())throw new IOException("MESH_RENTAL_KEY_LOST");aad=(PROFILE+"\n"+id+"\n").getBytes(StandardCharsets.US_ASCII);
            if(fresh){state=new JSONObject().put("profile_id",PROFILE).put("installation_id",id).put("approval",JSONObject.NULL).put("local_generation","0").put("owner",JSONObject.NULL).put("history",new JSONArray());persist();}
            else{byte[] clear=wrapping.open(MeshDeviceIdentity.read(file,131100),aad);try{state=MeshJson.parse(clear,131072);}finally{Arrays.fill(clear,(byte)0);}}
            validate(id);
        }catch(Exception error){guard.close();throw error;}
    }
    private void check()throws Exception{if(closed||poisoned)throw new IOException("MESH_RENTAL_ORIGINAL_STORE_UNAVAILABLE");}
    private void validate(String id)throws Exception{
        MeshRentalCodec.fieldsPresent(state,"profile_id","installation_id","approval","local_generation","owner","history");if(!PROFILE.equals(state.getString("profile_id"))||!id.equals(state.getString("installation_id"))||!state.isNull("approval")&&!(state.get("approval") instanceof JSONObject)||!state.isNull("owner")&&!(state.get("owner") instanceof JSONObject))throw MeshRentalCodec.reject();long generation=MeshRentalCodec.sqlCounter(state,"local_generation",true);JSONArray rows=state.getJSONArray("history");if(rows.length()>16)throw MeshRentalCodec.reject();long prior=0;
        for(int at=0;at<rows.length();at++){JSONObject row=rows.getJSONObject(at);validateOwner(row);long n=MeshRentalCodec.sqlCounter(row,"local_generation",false);if(n!=prior+1||!"CLEANED".equals(row.getString("phase")))throw MeshRentalCodec.reject();prior=n;}
        JSONObject current=state.optJSONObject("owner");if(current!=null){validateOwner(current);if(MeshRentalCodec.sqlCounter(current,"local_generation",false)!=prior+1||generation!=prior+1)throw MeshRentalCodec.reject();}else if(generation!=0||prior!=0)throw MeshRentalCodec.reject();
    }
    private static void validateOwner(JSONObject o)throws Exception{
        MeshRentalCodec.fieldsPresent(o,"session_id","resource_id","resource_lock_generation","local_generation","manifest_hash","connection_ref","physical_digest","boot_count","phase","window","cleanup_hash");if(!o.isNull("window")&&!(o.get("window") instanceof JSONObject))throw MeshRentalCodec.reject();
        for(String name:new String[]{"session_id","resource_id","connection_ref"})MeshRentalCodec.id(o,name);for(String name:new String[]{"resource_lock_generation","local_generation"})MeshRentalCodec.sqlCounter(o,name,false);for(String name:new String[]{"manifest_hash","physical_digest"})MeshRentalCodec.hash(o,name);MeshRentalCodec.integer(o,"boot_count",0,Integer.MAX_VALUE);
        if(!Arrays.asList("PREPARED","CONTROLLED","STOPPING","CLEANED").contains(o.getString("phase")))throw MeshRentalCodec.reject();String cleanup=MeshJson.string(o,"cleanup_hash");if("CLEANED".equals(o.getString("phase"))?!cleanup.matches("[a-f0-9]{64}"):!cleanup.isEmpty())throw MeshRentalCodec.reject();
        JSONObject window=o.optJSONObject("window");if(window!=null){MeshRentalCodec.fields(window,"profile_id","grant_id","grant_digest","session_version","requested_sequence","accepted_sequence","reply_identity","stopped");if(!"P11_ANDROID_RENTAL_WINDOW_1".equals(window.getString("profile_id")))throw MeshRentalCodec.reject();MeshRentalCodec.id(window,"grant_id");MeshRentalCodec.hash(window,"grant_digest");MeshRentalCodec.integer(window,"session_version",1,Long.MAX_VALUE);long requested=MeshRentalCodec.sqlCounter(window,"requested_sequence",true),accepted=MeshRentalCodec.sqlCounter(window,"accepted_sequence",true);String identity=MeshJson.string(window,"reply_identity");if(accepted>requested||requested-accepted>1||!(window.get("stopped") instanceof Boolean)||accepted==0&&!identity.isEmpty()||accepted>0&&!identity.matches("[a-f0-9]{64}"))throw MeshRentalCodec.reject();}
    }
    private void persist()throws Exception{
        check();byte[] clear=state.toString().getBytes(StandardCharsets.UTF_8);try{if(clear.length>131072)throw MeshRentalCodec.reject();MeshDeviceIdentity.write(file,wrapping.seal(clear,aad));}catch(Exception error){poisoned=true;throw new IOException("MESH_RENTAL_UNKNOWN_COMMIT_RETAINED");}finally{Arrays.fill(clear,(byte)0);}
    }
    public synchronized boolean held(){if(poisoned)return true;JSONObject o=state.optJSONObject("owner");return o!=null&&!"CLEANED".equals(o.optString("phase"));}
    public synchronized void approve(byte[] raw,String deviceKey)throws Exception{check();if(held())throw new IOException("MESH_RENTAL_ORIGINAL_OWNER_REQUIRES_RECOVERY");MeshRentalPreparation p=new MeshRentalPreparation(raw,deviceKey);p.prepareAt(InstantNow.wall());JSONObject prior=state.optJSONObject("owner");if(prior!=null&&state.getJSONArray("history").length()>=16)throw new IOException("MESH_RENTAL_HISTORY_LIMIT");state.put("approval",p.config());persist();}
    public synchronized MeshRentalPreparation approval(String deviceKey)throws Exception{check();JSONObject approval=state.optJSONObject("approval");if(approval==null)throw new IOException("MESH_RENTAL_NOT_APPROVED");return new MeshRentalPreparation(approval.toString().getBytes(StandardCharsets.UTF_8),deviceKey);}
    public synchronized String reserve(MeshRentalPreparation p,int boot)throws Exception{
        check();p.prepareAt(InstantNow.wall());if(boot<0||held()||state.optJSONObject("approval")==null||!MeshRentalCodec.same(state.getJSONObject("approval"),p.config()))throw MeshRentalCodec.reject();
        JSONObject prior=state.optJSONObject("owner");if(prior!=null){JSONArray history=state.getJSONArray("history");if(history.length()>=16)throw new IOException("MESH_RENTAL_HISTORY_LIMIT");history.put(MeshJson.copy(prior));}
        long generation=Math.addExact(MeshRentalCodec.sqlCounter(state,"local_generation",true),1);String local=Long.toString(generation);
        state.put("owner",new JSONObject().put("session_id",p.session).put("resource_id",p.resource).put("resource_lock_generation",p.generation).put("local_generation",local).put("manifest_hash",p.manifestHash).put("connection_ref",p.connection).put("physical_digest",p.physicalHash).put("boot_count",boot).put("phase","PREPARED").put("window",JSONObject.NULL).put("cleanup_hash",""));state.put("local_generation",local);persist();return local;
    }
    private JSONObject owner(MeshRentalPreparation p,String local)throws Exception{check();JSONObject o=state.optJSONObject("owner");if(o==null||!p.session.equals(o.getString("session_id"))||!p.resource.equals(o.getString("resource_id"))||!p.generation.equals(o.getString("resource_lock_generation"))||!p.manifestHash.equals(o.getString("manifest_hash"))||!local.equals(o.getString("local_generation")))throw MeshRentalCodec.reject();return o;}
    public synchronized void current(MeshRentalPreparation p,String local)throws Exception{JSONObject o=owner(p,local);if(!Arrays.asList("PREPARED","CONTROLLED").contains(o.getString("phase")))throw MeshRentalCodec.reject();}
    public synchronized void window(MeshRentalPreparation p,String local,JSONObject next)throws Exception{
        JSONObject o=owner(p,local);if("CLEANED".equals(o.getString("phase")))throw MeshRentalCodec.reject();JSONObject prior=o.optJSONObject("window");if(prior!=null){if(!prior.getString("grant_id").equals(next.getString("grant_id"))||!prior.getString("grant_digest").equals(next.getString("grant_digest"))||prior.getLong("session_version")!=next.getLong("session_version")||prior.getBoolean("stopped")&&!next.getBoolean("stopped")||MeshRentalCodec.sqlCounter(next,"requested_sequence",true)<MeshRentalCodec.sqlCounter(prior,"requested_sequence",true)||MeshRentalCodec.sqlCounter(next,"accepted_sequence",true)<MeshRentalCodec.sqlCounter(prior,"accepted_sequence",true))throw MeshRentalCodec.reject();}
        o.put("window",MeshJson.copy(next));validateOwner(o);persist();
    }
    public synchronized void controlled(MeshRentalPreparation p,String local)throws Exception{JSONObject o=owner(p,local);if(!"PREPARED".equals(o.getString("phase"))||o.optJSONObject("window")==null||o.getJSONObject("window").getBoolean("stopped"))throw MeshRentalCodec.reject();o.put("phase","CONTROLLED");persist();}
    public synchronized void stopping(MeshRentalPreparation p,String local)throws Exception{JSONObject o=owner(p,local);if("CLEANED".equals(o.getString("phase")))return;o.put("phase","STOPPING");JSONObject window=o.optJSONObject("window");if(window!=null)window.put("stopped",true);persist();}
    public synchronized void cleaned(MeshRentalPreparation p,String local,String hash)throws Exception{JSONObject o=owner(p,local);if(!"STOPPING".equals(o.getString("phase"))||!hash.matches("[a-f0-9]{64}"))throw MeshRentalCodec.reject();o.put("cleanup_hash",hash).put("phase","CLEANED");persist();}
    public synchronized JSONObject snapshot()throws Exception{check();JSONObject o=state.optJSONObject("owner");JSONObject out=new JSONObject().put("profile_id",PROFILE).put("held",held()).put("local_generation",state.getString("local_generation")).put("history_count",state.getJSONArray("history").length()).put("invocation_enabled",false).put("billing_authority",false);if(o!=null)for(String name:new String[]{"session_id","resource_id","resource_lock_generation","phase","cleanup_hash"})out.put(name,o.get(name));return out;}
    public synchronized JSONObject recoverable()throws Exception{check();if(!held())throw MeshRentalCodec.reject();return MeshJson.copy(state.getJSONObject("owner"));}
    @Override public synchronized void close()throws Exception{if(closed)return;if(held())throw new IOException("MESH_RENTAL_OWNER_RETAINED");closed=true;Arrays.fill(aad,(byte)0);guard.close();}
    private static final class InstantNow{static java.time.Instant wall(){return java.time.Instant.now();}}
}
