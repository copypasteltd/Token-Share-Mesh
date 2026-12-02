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
        MeshJson.fields(o,"session_id","resource_id","resource_lock_generation","local_generation","manifest_hash","connection_ref","physical_digest","boot_count","phase","window","cleanup_hash","invocations","active_invocation");for(String required:new String[]{"session_id","resource_id","resource_lock_generation","local_generation","manifest_hash","connection_ref","physical_digest","boot_count","phase","window","cleanup_hash"})if(!o.has(required))throw MeshRentalCodec.reject();if(!o.isNull("window")&&!(o.get("window") instanceof JSONObject))throw MeshRentalCodec.reject();
        for(String name:new String[]{"session_id","resource_id","connection_ref"})MeshRentalCodec.id(o,name);for(String name:new String[]{"resource_lock_generation","local_generation"})MeshRentalCodec.sqlCounter(o,name,false);for(String name:new String[]{"manifest_hash","physical_digest"})MeshRentalCodec.hash(o,name);MeshRentalCodec.integer(o,"boot_count",0,Integer.MAX_VALUE);
        if(!Arrays.asList("PREPARED","CONTROLLED","STOPPING","CLEANED").contains(o.getString("phase")))throw MeshRentalCodec.reject();String cleanup=MeshJson.string(o,"cleanup_hash");if("CLEANED".equals(o.getString("phase"))?!cleanup.matches("[a-f0-9]{64}"):!cleanup.isEmpty())throw MeshRentalCodec.reject();
        validateInvocations(o);
        JSONObject window=o.optJSONObject("window");if(window!=null){MeshRentalCodec.fields(window,"profile_id","grant_id","grant_digest","session_version","requested_sequence","accepted_sequence","reply_identity","stopped");if(!"P11_ANDROID_RENTAL_WINDOW_1".equals(window.getString("profile_id")))throw MeshRentalCodec.reject();MeshRentalCodec.id(window,"grant_id");MeshRentalCodec.hash(window,"grant_digest");MeshRentalCodec.integer(window,"session_version",1,Long.MAX_VALUE);long requested=MeshRentalCodec.sqlCounter(window,"requested_sequence",true),accepted=MeshRentalCodec.sqlCounter(window,"accepted_sequence",true);String identity=MeshJson.string(window,"reply_identity");if(accepted>requested||requested-accepted>1||!(window.get("stopped") instanceof Boolean)||accepted==0&&!identity.isEmpty()||accepted>0&&!identity.matches("[a-f0-9]{64}"))throw MeshRentalCodec.reject();}
    }
    private static void validateInvocations(JSONObject o)throws Exception{
        boolean rowsPresent=o.has("invocations"),activePresent=o.has("active_invocation");if(rowsPresent!=activePresent)throw MeshRentalCodec.reject();if(!rowsPresent)return;
        JSONObject rows=o.getJSONObject("invocations");String active=MeshJson.string(o,"active_invocation");if(rows.length()>16||!active.isEmpty()&&!rows.has(active))throw MeshRentalCodec.reject();
        for(java.util.Iterator<String> it=rows.keys();it.hasNext();){String id=it.next();if(!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();JSONObject r=rows.getJSONObject(id);
            MeshJson.fields(r,"phase","input_identity","private_directory","engine_workspaces","result_name","ciphertext_sha256","ciphertext_bytes","plaintext_bytes","cleanup_hash","path_conflict","cancel_requested","input_upload");
            for(String name:new String[]{"phase","input_identity","private_directory","engine_workspaces","result_name","ciphertext_sha256","ciphertext_bytes","plaintext_bytes","cleanup_hash","path_conflict"})if(!r.has(name)||r.isNull(name))throw MeshRentalCodec.reject();
            if(!MeshJson.string(r,"input_identity").matches("[A-Za-z0-9_-]{43}")||!MeshJson.string(r,"private_directory").matches("[a-f0-9-]{36}")||!MeshJson.string(r,"result_name").matches("[a-f0-9]{32}\\.aead"))throw MeshRentalCodec.reject();
            if(!(r.get("path_conflict") instanceof Boolean)||r.has("cancel_requested")&&!(r.get("cancel_requested") instanceof Boolean))throw MeshRentalCodec.reject();
            String phase=MeshJson.string(r,"phase");boolean terminal=Arrays.asList("SUCCEEDED","FAILED","RETIRED").contains(phase);if(!terminal&&!Arrays.asList("INPUT_PENDING","RESERVED","RUNNING","RESULT_WRITTEN").contains(phase)||terminal&&id.equals(active)||!terminal&&!id.equals(active))throw MeshRentalCodec.reject();
            if(terminal?!MeshJson.string(r,"cleanup_hash").matches("[a-f0-9]{64}"):!MeshJson.string(r,"cleanup_hash").isEmpty())throw MeshRentalCodec.reject();if(terminal&&r.getBoolean("path_conflict"))throw MeshRentalCodec.reject();
            boolean result=Arrays.asList("RESULT_WRITTEN","SUCCEEDED").contains(phase);long cipher=MeshRentalCodec.integer(r,"ciphertext_bytes",0,65L*1024*1024),plain=MeshRentalCodec.integer(r,"plaintext_bytes",0,64L*1024*1024);String hash=MeshJson.string(r,"ciphertext_sha256");
            if(result?cipher<1||plain<1||!hash.matches("[a-f0-9]{64}"):cipher!=0||plain!=0||!hash.isEmpty())throw MeshRentalCodec.reject();
            JSONArray paths=r.getJSONArray("engine_workspaces");if(paths.length()>32)throw MeshRentalCodec.reject();Set<String> seen=new HashSet<>();for(int i=0;i<paths.length();i++){String path=paths.getString(i);if(!path.matches("work-[a-f0-9-]{36}")||!seen.add(path))throw MeshRentalCodec.reject();}
            if(r.has("input_upload")){JSONObject upload=r.getJSONObject("input_upload");validateUpload(upload);if(Arrays.asList("RESERVED","RUNNING","RESULT_WRITTEN","SUCCEEDED").contains(phase)){if(!upload.getBoolean("request_ready"))throw MeshRentalCodec.reject();MeshRentalInputs inputs=new MeshRentalInputs(upload.getJSONArray("assets"));for(java.util.Iterator<String> names=upload.getJSONObject("received").keys();names.hasNext();){String name=names.next();if(upload.getJSONObject("received").getLong(name)!=inputs.asset(name).getLong("bytes"))throw MeshRentalCodec.reject();}}}else if("INPUT_PENDING".equals(phase))throw MeshRentalCodec.reject();
            if("CLEANED".equals(o.getString("phase"))&&!Arrays.asList("FAILED","RETIRED").contains(phase))throw MeshRentalCodec.reject();
        }
    }
    private static void validateUpload(JSONObject upload)throws Exception{
        MeshRentalCodec.fields(upload,"profile_id","directory","request_bytes","assets","received","request_ready","directory_created","reserved_bytes","key_identity");
        if(!MeshRentalInputs.PROFILE.equals(upload.getString("profile_id"))||!MeshJson.string(upload,"directory").matches("[a-f0-9-]{36}")||!(upload.get("request_ready") instanceof Boolean)||!(upload.get("directory_created") instanceof Boolean)||upload.getBoolean("request_ready")&&!upload.getBoolean("directory_created"))throw MeshRentalCodec.reject();
        if(!MeshJson.string(upload,"key_identity").matches("[A-Za-z0-9_-]{43}"))throw MeshRentalCodec.reject();
        MeshRentalInputs inputs=new MeshRentalInputs(upload.getJSONArray("assets"));int request=(int)MeshRentalCodec.integer(upload,"request_bytes",1,8192);if(MeshRentalCodec.integer(upload,"reserved_bytes",1,MeshRentalInputs.MAXIMUM_BYTES+131072)!=inputs.encryptedBytes(request))throw MeshRentalCodec.reject();
        JSONObject received=upload.getJSONObject("received");if(received.length()!=inputs.descriptors().length())throw MeshRentalCodec.reject();
        for(java.util.Iterator<String> it=received.keys();it.hasNext();){String id=it.next();JSONObject asset=inputs.asset(id);long n=MeshRentalCodec.integer(received,id,0,asset.getLong("bytes"));if(n!=asset.getLong("bytes")&&n%MeshRentalInputs.CHUNK!=0||n>0&&!upload.getBoolean("request_ready"))throw MeshRentalCodec.reject();}
    }
    private void persist()throws Exception{
        check();byte[] clear=null;try{validate(state.getString("installation_id"));clear=state.toString().getBytes(StandardCharsets.UTF_8);if(clear.length>131072)throw MeshRentalCodec.reject();MeshJson.parse(clear,131072);MeshDeviceIdentity.write(file,wrapping.seal(clear,aad));}catch(Exception error){poisoned=true;throw new IOException("MESH_RENTAL_UNKNOWN_COMMIT_RETAINED");}finally{if(clear!=null)Arrays.fill(clear,(byte)0);}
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
        JSONObject o=owner(p,local);if("CLEANED".equals(o.getString("phase"))||"STOPPING".equals(o.getString("phase"))&&!next.getBoolean("stopped"))throw MeshRentalCodec.reject();JSONObject prior=o.optJSONObject("window");if(prior!=null){if(!prior.getString("grant_id").equals(next.getString("grant_id"))||!prior.getString("grant_digest").equals(next.getString("grant_digest"))||prior.getLong("session_version")!=next.getLong("session_version")||prior.getBoolean("stopped")&&!next.getBoolean("stopped")||MeshRentalCodec.sqlCounter(next,"requested_sequence",true)<MeshRentalCodec.sqlCounter(prior,"requested_sequence",true)||MeshRentalCodec.sqlCounter(next,"accepted_sequence",true)<MeshRentalCodec.sqlCounter(prior,"accepted_sequence",true))throw MeshRentalCodec.reject();}
        o.put("window",MeshJson.copy(next));validateOwner(o);persist();
    }
    public synchronized void controlled(MeshRentalPreparation p,String local)throws Exception{JSONObject o=owner(p,local);if(!"PREPARED".equals(o.getString("phase"))||o.optJSONObject("window")==null||o.getJSONObject("window").getBoolean("stopped"))throw MeshRentalCodec.reject();o.put("phase","CONTROLLED");persist();}
    public synchronized void stopping(MeshRentalPreparation p,String local)throws Exception{JSONObject o=owner(p,local);if("CLEANED".equals(o.getString("phase")))return;o.put("phase","STOPPING");JSONObject window=o.optJSONObject("window");if(window!=null)window.put("stopped",true);persist();}
    public synchronized void cleaned(MeshRentalPreparation p,String local,String hash)throws Exception{JSONObject o=owner(p,local);if(!"STOPPING".equals(o.getString("phase"))||!hash.matches("[a-f0-9]{64}"))throw MeshRentalCodec.reject();invocationCleanupSummary(p,local);o.put("cleanup_hash",hash).put("phase","CLEANED");persist();}
    /** Original-session inbox. HMAC binds request bytes and the receiver-owned
     * result key inside encrypted metadata; no request hash is published. */
    private JSONObject invocations(JSONObject owner)throws Exception{
        JSONObject rows=owner.optJSONObject("invocations");
        if(rows==null){rows=new JSONObject();owner.put("invocations",rows).put("active_invocation","");}
        return rows;
    }
    private static String fingerprint(byte[] body,byte[] key)throws Exception{
        if(body==null||body.length<1||body.length>16384||key==null||key.length!=32)throw new IOException("MESH_RENTAL_INPUT_LIMIT");
        javax.crypto.Mac mac=javax.crypto.Mac.getInstance("HmacSHA256");mac.init(new javax.crypto.spec.SecretKeySpec(key,"HmacSHA256"));
        mac.update("P11_ANDROID_RENTAL_INPUT_1\n".getBytes(StandardCharsets.US_ASCII));
        return MeshDeviceIdentity.encoded(mac.doFinal(body));
    }
    private JSONObject invocation(MeshRentalPreparation p,String local,String id)throws Exception{
        JSONObject o=owner(p,local);if("CLEANED".equals(o.getString("phase")))throw MeshRentalCodec.reject();JSONObject rows=invocations(o);if(id==null||!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}")||!rows.has(id))throw MeshRentalCodec.reject();return rows.getJSONObject(id);
    }
    /** Must precede ACK, file creation and the first model submit. A replay is
     * read-only; unfinished prior work never implicitly resubmits a model. */
    public synchronized JSONObject reserveInvocation(MeshRentalPreparation p,String local,String id,byte[] body,byte[] resultKey)throws Exception{return reserveRecord(p,local,id,body,resultKey,null);}
    public synchronized JSONObject reserveInputInvocation(MeshRentalPreparation p,String local,String id,byte[] body,byte[] resultKey,MeshRentalInputs inputs)throws Exception{
        byte[] bound=inputs.identity(body);try{return reserveRecord(p,local,id,bound,resultKey,inputs.upload(body.length));}finally{Arrays.fill(bound,(byte)0);}
    }
    private JSONObject reserveRecord(MeshRentalPreparation p,String local,String id,byte[] body,byte[] resultKey,JSONObject upload)throws Exception{
        current(p,local);JSONObject o=owner(p,local);if(!"CONTROLLED".equals(o.getString("phase"))||id==null||!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();
        JSONObject rows=invocations(o);String identity=fingerprint(body,resultKey);JSONObject prior=rows.optJSONObject(id);
        if(prior!=null){if(!identity.equals(prior.getString("input_identity")))throw new IOException("MESH_RENTAL_ORIGINAL_REQUEST_CHANGED");return MeshJson.copy(prior).put("new_submission",false);}
        if(rows.length()>=16||!o.getString("active_invocation").isEmpty())throw new IOException("MESH_RENTAL_INVOCATION_CAPACITY");
        long maximum=p.kernel().getLong("maximum_result_bytes"),reserved=Math.addExact(32,Math.addExact(maximum,Math.multiplyExact(33,(maximum+65535)/65536)));
        for(java.util.Iterator<String> it=rows.keys();it.hasNext();)reserved=Math.addExact(reserved,rows.getJSONObject(it.next()).getLong("ciphertext_bytes"));
        if(reserved>64L*1024*1024)throw new IOException("MESH_RENTAL_RESULT_CAPACITY");
        String directory=UUID.randomUUID().toString(),result=UUID.randomUUID().toString().replace("-","")+".aead";
        JSONObject record=new JSONObject().put("phase","RESERVED").put("input_identity",identity).put("private_directory",directory).put("engine_workspaces",new JSONArray()).put("result_name",result)
                .put("ciphertext_sha256","").put("ciphertext_bytes",0).put("plaintext_bytes",0).put("cleanup_hash","").put("path_conflict",false).put("cancel_requested",false);
        if(upload!=null){upload.put("key_identity",keyIdentity(resultKey,identity));record.put("input_upload",upload).put("phase","INPUT_PENDING");}
        rows.put(id,record);o.put("active_invocation",id);persist();return MeshJson.copy(record).put("new_submission",true);
    }
    private static String keyIdentity(byte[] key,String inputIdentity)throws Exception{
        if(key==null||key.length!=32)throw MeshRentalCodec.reject();javax.crypto.Mac mac=javax.crypto.Mac.getInstance("HmacSHA256");mac.init(new javax.crypto.spec.SecretKeySpec(key,"HmacSHA256"));return MeshDeviceIdentity.encoded(mac.doFinal(("P11_ANDROID_RENTAL_INPUT_KEY_1\n"+inputIdentity+"\n").getBytes(StandardCharsets.US_ASCII)));
    }
    public synchronized JSONObject matchInputKey(MeshRentalPreparation p,String local,String id,byte[] key)throws Exception{
        current(p,local);JSONObject r=invocation(p,local,id);if(!r.has("input_upload")||!keyIdentity(key,r.getString("input_identity")).equals(r.getJSONObject("input_upload").getString("key_identity")))throw MeshRentalCodec.reject();return MeshJson.copy(r);
    }
    private JSONObject liveUpload(MeshRentalPreparation p,String local,String id)throws Exception{
        current(p,local);JSONObject r=invocation(p,local,id);if(r.getBoolean("path_conflict")||r.optBoolean("cancel_requested",false)||!Arrays.asList("INPUT_PENDING","RESERVED","RUNNING").contains(r.getString("phase"))||!r.has("input_upload"))throw MeshRentalCodec.reject();return r;
    }
    public synchronized JSONObject pendingInputs(MeshRentalPreparation p,String local,String id)throws Exception{
        JSONObject r=liveUpload(p,local,id);if(!"INPUT_PENDING".equals(r.getString("phase")))throw MeshRentalCodec.reject();return MeshJson.copy(r);
    }
    public synchronized void inputDirectoryCreated(MeshRentalPreparation p,String local,String id)throws Exception{JSONObject u=liveUpload(p,local,id).getJSONObject("input_upload");if(u.getBoolean("directory_created"))throw MeshRentalCodec.reject();u.put("directory_created",true);persist();}
    public synchronized void inputRequestReady(MeshRentalPreparation p,String local,String id)throws Exception{JSONObject u=liveUpload(p,local,id).getJSONObject("input_upload");if(!u.getBoolean("request_ready")){u.put("request_ready",true);persist();}}
    public synchronized void inputChunkCommitted(MeshRentalPreparation p,String local,String id,String asset,long offset,int bytes)throws Exception{
        JSONObject r=liveUpload(p,local,id);if(!"INPUT_PENDING".equals(r.getString("phase")))throw MeshRentalCodec.reject();JSONObject u=r.getJSONObject("input_upload"),a=new MeshRentalInputs(u.getJSONArray("assets")).asset(asset),received=u.getJSONObject("received");long total=a.getLong("bytes"),prior=received.getLong(asset);
        if(!u.getBoolean("request_ready")||!u.getBoolean("directory_created")||offset!=prior||offset%MeshRentalInputs.CHUNK!=0||bytes!=Math.min(MeshRentalInputs.CHUNK,total-prior)||bytes<1)throw MeshRentalCodec.reject();received.put(asset,Math.addExact(prior,bytes));persist();
    }
    public synchronized JSONObject claimInputExecution(MeshRentalPreparation p,String local,String id,byte[] body,byte[] key)throws Exception{
        JSONObject r=liveUpload(p,local,id);if(!"INPUT_PENDING".equals(r.getString("phase")))throw MeshRentalCodec.reject();JSONObject u=r.getJSONObject("input_upload");MeshRentalInputs inputs=new MeshRentalInputs(u.getJSONArray("assets"));byte[] bound=inputs.identity(body);
        try{if(!fingerprint(bound,key).equals(r.getString("input_identity"))||!u.getBoolean("request_ready"))throw MeshRentalCodec.reject();}finally{Arrays.fill(bound,(byte)0);}
        JSONArray assets=inputs.descriptors();for(int i=0;i<assets.length();i++){JSONObject a=assets.getJSONObject(i);if(u.getJSONObject("received").getLong(a.getString("asset_ref"))!=a.getLong("bytes"))throw new IOException("MESH_RENTAL_INPUT_INCOMPLETE");}
        r.put("phase","RESERVED");persist();return MeshJson.copy(r);
    }
    private byte[] inputAAD(MeshRentalPreparation p,String local,String id,String asset,long offset,int bytes,JSONObject row)throws Exception{
        return ("P11_ANDROID_RENTAL_INPUT_SEGMENT_1\n"+p.order+"\n"+p.session+"\n"+p.resource+"\n"+p.generation+"\n"+local+"\n"+p.manifestHash+"\n"+id+"\n"+row.getString("input_identity")+"\n"+asset+"\n"+offset+"\n"+bytes+"\n").getBytes(StandardCharsets.US_ASCII);
    }
    private static void inputSegment(JSONObject row,String asset,long offset,int bytes)throws Exception{
        JSONObject u=row.getJSONObject("input_upload");if(asset==null||offset<0||bytes<1||bytes>MeshRentalInputs.CHUNK)throw MeshRentalCodec.reject();
        if(asset.equals("request")){if(offset!=0||bytes!=u.getInt("request_bytes"))throw MeshRentalCodec.reject();return;}
        if(!asset.startsWith("asset:"))throw MeshRentalCodec.reject();JSONObject original=new MeshRentalInputs(u.getJSONArray("assets")).asset(asset.substring(6));long length=original.getLong("bytes");if(offset>=length||offset%MeshRentalInputs.CHUNK!=0||bytes!=Math.min(MeshRentalInputs.CHUNK,length-offset))throw MeshRentalCodec.reject();
    }
    public synchronized byte[] sealInput(MeshRentalPreparation p,String local,String id,String asset,long offset,byte[] body)throws Exception{
        JSONObject r=liveUpload(p,local,id);if(body==null||body.length<1||body.length>MeshRentalInputs.CHUNK||!asset.matches("request|asset:[A-Za-z][A-Za-z0-9_-]{2,127}")||offset<0)throw MeshRentalCodec.reject();if(!"INPUT_PENDING".equals(r.getString("phase")))throw MeshRentalCodec.reject();inputSegment(r,asset,offset,body.length);return wrapping.seal(body,inputAAD(p,local,id,asset,offset,body.length,r));
    }
    public synchronized byte[] openInput(MeshRentalPreparation p,String local,String id,String asset,long offset,int bytes,byte[] encrypted)throws Exception{
        JSONObject r=liveUpload(p,local,id);if(bytes<1||bytes>MeshRentalInputs.CHUNK||encrypted==null||encrypted.length!=bytes+28||!asset.matches("request|asset:[A-Za-z][A-Za-z0-9_-]{2,127}")||offset<0)throw MeshRentalCodec.reject();inputSegment(r,asset,offset,bytes);byte[] result=wrapping.open(encrypted,inputAAD(p,local,id,asset,offset,bytes,r));if(result.length!=bytes){Arrays.fill(result,(byte)0);throw MeshRentalCodec.reject();}return result;
    }
    public synchronized void invocationWorkspace(MeshRentalPreparation p,String local,String id,String name)throws Exception{
        current(p,local);JSONObject r=invocation(p,local,id);if(!"RUNNING".equals(r.getString("phase"))||!name.matches("work-[a-f0-9-]{36}"))throw MeshRentalCodec.reject();
        JSONArray paths=r.getJSONArray("engine_workspaces");for(int i=0;i<paths.length();i++)if(name.equals(paths.getString(i)))throw MeshRentalCodec.reject();if(paths.length()>=32)throw MeshRentalCodec.reject();paths.put(name);persist();
    }
    public synchronized void invocationStarted(MeshRentalPreparation p,String local,String id)throws Exception{
        current(p,local);JSONObject r=invocation(p,local,id);if(!"RESERVED".equals(r.getString("phase")))throw MeshRentalCodec.reject();r.put("phase","RUNNING");persist();
    }
    public synchronized void invocationResult(MeshRentalPreparation p,String local,String id,MeshResultCipher.Result result)throws Exception{
        current(p,local);JSONObject r=invocation(p,local,id);if(r.optBoolean("cancel_requested",false)||!"RUNNING".equals(r.getString("phase"))||result==null||!r.getString("result_name").equals(result.ciphertext.getName())||result.ciphertextBytes<1||result.plaintextBytes>p.kernel().getLong("maximum_result_bytes"))throw MeshRentalCodec.reject();
        r.put("phase","RESULT_WRITTEN").put("ciphertext_sha256",result.ciphertextSha256).put("ciphertext_bytes",result.ciphertextBytes).put("plaintext_bytes",result.plaintextBytes);persist();
    }
    public synchronized void invocationCleaned(MeshRentalPreparation p,String local,String id,String cleanupHash,boolean successful)throws Exception{
        JSONObject o=owner(p,local),r=invocation(p,local,id);if(r.getBoolean("path_conflict")||!id.equals(o.getString("active_invocation"))||!cleanupHash.matches("[a-f0-9]{64}")||successful&&(r.optBoolean("cancel_requested",false)||!"RESULT_WRITTEN".equals(r.getString("phase"))))throw MeshRentalCodec.reject();
        r.put("cleanup_hash",cleanupHash).put("phase",successful?"SUCCEEDED":"FAILED");if(!successful)r.put("ciphertext_sha256","").put("ciphertext_bytes",0).put("plaintext_bytes",0);o.put("active_invocation","");persist();
    }
    public synchronized JSONObject cancelInvocation(MeshRentalPreparation p,String local,String id)throws Exception{
        current(p,local);JSONObject row=invocation(p,local,id);if(!Arrays.asList("SUCCEEDED","FAILED","RETIRED").contains(row.getString("phase"))&&!row.optBoolean("cancel_requested",false)){row.put("cancel_requested",true);persist();}return MeshJson.copy(row);
    }
    public synchronized void invocationPathConflict(MeshRentalPreparation p,String local,String id)throws Exception{JSONObject row=invocation(p,local,id);row.put("path_conflict",true);persist();}
    /** No reservation or execution side effect: verify an already saved request. */
    public synchronized JSONObject matchInvocation(MeshRentalPreparation p,String local,String id,byte[] body,byte[] key)throws Exception{
        current(p,local);JSONObject r=invocation(p,local,id);if(!fingerprint(body,key).equals(r.getString("input_identity")))throw new IOException("MESH_RENTAL_ORIGINAL_REQUEST_CHANGED");return MeshJson.copy(r);
    }
    public synchronized JSONObject invocationRecord(MeshRentalPreparation p,String local,String id)throws Exception{return MeshJson.copy(invocation(p,local,id));}
    public synchronized void retireInvocation(MeshRentalPreparation p,String local,String id)throws Exception{
        JSONObject r=invocation(p,local,id);if(r.getBoolean("path_conflict")||!Arrays.asList("SUCCEEDED","FAILED","RETIRED").contains(r.getString("phase")))throw MeshRentalCodec.reject();r.put("phase","RETIRED").put("ciphertext_sha256","").put("ciphertext_bytes",0).put("plaintext_bytes",0);persist();
    }
    public synchronized String invocationCleanupSummary(MeshRentalPreparation p,String local)throws Exception{
        JSONObject o=owner(p,local);if(!"STOPPING".equals(o.getString("phase")))throw MeshRentalCodec.reject();JSONObject rows=invocations(o);if(!o.getString("active_invocation").isEmpty())throw new IOException("MESH_RENTAL_INVOCATION_OWNER_RETAINED");
        for(java.util.Iterator<String> it=rows.keys();it.hasNext();)if(!Arrays.asList("FAILED","RETIRED").contains(rows.getJSONObject(it.next()).getString("phase")))throw new IOException("MESH_RENTAL_RESULT_RETIRE_REQUIRED");
        return MeshJournal.sha(MeshJson.canonical(rows).getBytes(StandardCharsets.UTF_8));
    }
    public synchronized JSONObject snapshot()throws Exception{check();JSONObject o=state.optJSONObject("owner");JSONObject out=new JSONObject().put("profile_id",PROFILE).put("held",held()).put("local_generation",state.getString("local_generation")).put("history_count",state.getJSONArray("history").length()).put("invocation_enabled",false).put("billing_authority",false);if(o!=null)for(String name:new String[]{"session_id","resource_id","resource_lock_generation","phase","cleanup_hash"})out.put(name,o.get(name));return out;}
    public synchronized JSONObject recoverable()throws Exception{check();if(!held())throw MeshRentalCodec.reject();return MeshJson.copy(state.getJSONObject("owner"));}
    @Override public synchronized void close()throws Exception{if(closed)return;if(held())throw new IOException("MESH_RENTAL_OWNER_RETAINED");closed=true;Arrays.fill(aad,(byte)0);guard.close();}
    private static final class InstantNow{static java.time.Instant wall(){return java.time.Instant.now();}}
}
