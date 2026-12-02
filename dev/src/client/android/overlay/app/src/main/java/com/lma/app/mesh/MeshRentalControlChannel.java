package com.lma.app.mesh;

import org.json.JSONObject;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Objects;

/** Original device-signed HTTP, never a Bearer-derived digest or signing pin.
 * Network failures retain only an already authenticated bounded window. */
public final class MeshRentalControlChannel implements AutoCloseable {
    private static final class Unavailable extends java.io.IOException{Unavailable(){super("MESH_RENTAL_CONTROL_TEMPORARILY_UNAVAILABLE");}}
    public interface Current { void check()throws Exception; }
    public interface IOOwner { void retain(MeshControlClient client)throws Exception;void release(MeshControlClient client); }
    private final MeshRentalPreparation prepared;
    private final MeshControlClient client;
    private final MeshRentalAuthority authority;
    private final Current current;
    private final IOOwner ioOwner;
    private volatile boolean closed;
    private MeshRentalControlChannel(MeshRentalPreparation p,MeshControlClient client,MeshRentalAuthority a,Current current,IOOwner ioOwner){prepared=p;this.client=client;authority=a;this.current=current;this.ioOwner=ioOwner;}
    public static MeshRentalControlChannel open(MeshRentalPreparation p,String originalGrant,byte[] bearer,MeshDeviceIdentity identity,MeshRentalAuthority.Save save,Current current,IOOwner ioOwner)throws Exception{
        Objects.requireNonNull(ioOwner);Objects.requireNonNull(current).check();if(originalGrant==null||!originalGrant.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();
        MeshControlClient client=new MeshControlClient(p.transportConfig(),identity);MeshRentalAuthority authority=null;
        try{ioOwner.retain(client);current.check();JSONObject metadata=expectation(client,p,originalGrant);current.check();authority=MeshRentalAuthority.open(p,originalGrant,bearer,metadata,MeshRentalAuthority.SYSTEM,save);return new MeshRentalControlChannel(p,client,authority,current,ioOwner);}catch(Exception error){client.close();try{if(authority!=null)authority.close();}finally{ioOwner.release(client);}throw error;}
    }
    private static JSONObject expectation(MeshControlClient client,MeshRentalPreparation p,String grant)throws Exception{
        MeshControlClient.Reply reply;try{reply=client.request("GET","/v1/p11/runner/rental-sessions/"+p.session+"/access-grants/"+grant,"",null,16384);}catch(java.io.IOException network){throw new Unavailable();}
        try{if(reply.status==429||reply.status==503)throw new Unavailable();if(reply.status!=200)throw MeshRentalCodec.reject();return MeshJson.parse(reply.body,16384);}finally{Arrays.fill(reply.body,(byte)0);}
    }
    public synchronized void refresh()throws Exception{
        if(closed)throw MeshRentalCodec.reject();current.check();JSONObject expected;
        try{expected=expectation(client,prepared,authority.grant);current.check();authority.current(expected);}catch(Unavailable pending){throw pending;}catch(Exception rejected){authority.stop();throw MeshRentalCodec.reject();}
        JSONObject request=authority.request();byte[] raw=requestBytes(request);
        byte[] prefix=("P11_RENTAL_CONTROL_REQUEST_1\n"+prepared.session+"\n").getBytes(StandardCharsets.US_ASCII),bound=Arrays.copyOf(prefix,prefix.length+raw.length);System.arraycopy(raw,0,bound,prefix.length,raw.length);String key="rctrl_"+MeshJournal.sha(bound);
        try{
            MeshControlClient.Reply reply=client.request("POST","/v1/p11/runner/rental-sessions/"+prepared.session+"/control",key,raw,8192);
            try{
                if(reply.status!=200){if(reply.status!=429&&reply.status!=503)authority.stop();throw MeshRentalCodec.reject();}
                current.check();authority.current(expectation(client,prepared,authority.grant));if(closed)throw MeshRentalCodec.reject();authority.accept(reply.body);
            }finally{Arrays.fill(reply.body,(byte)0);}
        }finally{Arrays.fill(raw,(byte)0);}
    }
    /** Same field order and ASCII body as Go devicecontrol.PrepareRentalControl. */
    public static byte[] requestBytes(JSONObject r)throws Exception{
        MeshRentalCodec.fields(r,"expected_version","grant_id","grant_digest","resource_lock_generation","terms_revision","terms_hash","sequence");long version=MeshRentalCodec.integer(r,"expected_version",1,Long.MAX_VALUE);MeshRentalCodec.id(r,"grant_id");for(String name:new String[]{"grant_digest","terms_hash"})MeshRentalCodec.hash(r,name);for(String name:new String[]{"resource_lock_generation","terms_revision","sequence"})MeshRentalCodec.sqlCounter(r,name,false);
        StringBuilder json=new StringBuilder("{\"expected_version\":").append(version);for(String name:new String[]{"grant_id","grant_digest","resource_lock_generation","terms_revision","terms_hash","sequence"})json.append(',').append(JSONObject.quote(name)).append(':').append(JSONObject.quote(r.getString(name)));return (json.append('}').toString()).getBytes(StandardCharsets.US_ASCII);
    }
    public void requireCredential(String grant,byte[] bearer)throws Exception{if(closed||!authority.grant.equals(grant))throw MeshRentalCodec.reject();current.check();authority.requireCredential(bearer);}
    public void authenticate(byte[] bearer,String scope)throws Exception{if(closed)throw MeshRentalCodec.reject();current.check();authority.authenticate(bearer,scope);}
    public String grant(){return authority.grant;}
    public void check(String scope)throws Exception{if(closed)throw MeshRentalCodec.reject();current.check();authority.check(scope);}
    public void cancel(){closed=true;client.cancelInflight();}
    @Override public void close()throws Exception{cancel();client.close();try{synchronized(this){authority.close();}}finally{ioOwner.release(client);}}
}
