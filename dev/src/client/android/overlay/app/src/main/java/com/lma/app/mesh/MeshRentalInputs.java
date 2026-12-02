package com.lma.app.mesh;

import org.json.JSONArray;
import org.json.JSONObject;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.*;

/** Original rental upload descriptor, never a T1 lease, arbitrary path/URL or
 * reference into the owner's model-workbench history. Body identity includes
 * exact request UTF-8 and the complete ordered media descriptor list. */
public final class MeshRentalInputs {
    public static final String PROFILE="P11_ANDROID_RENTAL_INPUT_UPLOAD_1";
    public static final int CHUNK=16384,MAXIMUM_ASSETS=4;
    public static final long MAXIMUM_BYTES=32L*1024*1024;
    private final JSONArray assets;
    public final long total;
    public MeshRentalInputs(JSONArray proposed)throws Exception{
        if(proposed==null||proposed.length()<1||proposed.length()>MAXIMUM_ASSETS)throw MeshRentalCodec.reject();
        assets=new JSONArray();Set<String> ids=new HashSet<>(),roles=new HashSet<>();long size=0;
        for(int i=0;i<proposed.length();i++){
            JSONObject a=proposed.getJSONObject(i);MeshRentalCodec.fields(a,"asset_ref","role","payload_sha256","bytes");String id=MeshRentalCodec.id(a,"asset_ref"),role=MeshJson.string(a,"role"),hash=MeshRentalCodec.hash(a,"payload_sha256");long bytes=MeshRentalCodec.integer(a,"bytes",1,MAXIMUM_BYTES);
            if(!role.matches("[a-z][a-z0-9_]{0,31}")||!ids.add(id)||!roles.add(role))throw MeshRentalCodec.reject();size=Math.addExact(size,bytes);if(size>MAXIMUM_BYTES)throw new IOException("MESH_RENTAL_INPUT_CAPACITY");
            assets.put(new JSONObject().put("asset_ref",id).put("role",role).put("payload_sha256",hash).put("bytes",bytes));
        }total=size;
    }
    public JSONObject upload(int requestBytes)throws Exception{
        JSONObject received=new JSONObject();for(int i=0;i<assets.length();i++)received.put(assets.getJSONObject(i).getString("asset_ref"),0);
        return new JSONObject().put("profile_id",PROFILE).put("directory",UUID.randomUUID().toString()).put("request_bytes",requestBytes).put("assets",descriptors()).put("received",received).put("request_ready",false).put("directory_created",false).put("reserved_bytes",encryptedBytes(requestBytes));
    }
    public JSONArray descriptors()throws Exception{return new JSONArray(assets.toString());}
    public List<MeshLease.InputAsset> media()throws Exception{
        List<MeshLease.InputAsset> out=new ArrayList<>();for(int i=0;i<assets.length();i++)out.add(MeshLease.InputAsset.parse(assets.getJSONObject(i)));return Collections.unmodifiableList(out);
    }
    public JSONObject asset(String id)throws Exception{for(int i=0;i<assets.length();i++){JSONObject a=assets.getJSONObject(i);if(a.getString("asset_ref").equals(id))return MeshJson.copy(a);}throw MeshRentalCodec.reject();}
    public byte[] identity(byte[] request)throws Exception{
        if(request==null||request.length<1||request.length>8192)throw MeshRentalCodec.reject();MeshJson.parse(request,8192);
        byte[] prefix=("P11_ANDROID_RENTAL_INPUTS_1\n"+MeshJson.canonical(assets)+"\n").getBytes(StandardCharsets.UTF_8),bound=Arrays.copyOf(prefix,prefix.length+request.length);System.arraycopy(request,0,bound,prefix.length,request.length);return bound;
    }
    public long encryptedBytes(int requestBytes)throws Exception{
        long total=requestBytes+28;for(int i=0;i<assets.length();i++){long bytes=assets.getJSONObject(i).getLong("bytes");total=Math.addExact(total,Math.addExact(bytes,Math.multiplyExact(28,(bytes+CHUNK-1)/CHUNK)));}return total;
    }
}
