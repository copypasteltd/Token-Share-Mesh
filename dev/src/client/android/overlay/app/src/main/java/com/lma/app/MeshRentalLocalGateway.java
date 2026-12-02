package com.lma.app;

import com.lma.app.core.LocalHttp;
import com.lma.app.mesh.*;
import org.json.JSONObject;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

/** Owner-opted-in STANDARD loopback data transport. This is an explicit
 * original-session dispatch API, not an OpenAI image response or an E2E tunnel.
 * Long model execution belongs to the session worker, never the HTTP connection.
 * No LAN, public activity/Intent payload, model history or automatic charging. */
public final class MeshRentalLocalGateway implements AutoCloseable {
    interface Operations {
        JSONObject activate(String grant,byte[] credential)throws Exception;
        void authenticate(byte[] credential,String scope)throws Exception;
        JSONObject submit(byte[] credential,String id,byte[] body,byte[] key)throws Exception;
        JSONObject prepareInputs(byte[] credential,String id,byte[] body,byte[] key,MeshRentalInputs inputs)throws Exception;
        JSONObject inputChunk(byte[] credential,String id,String asset,long offset,byte[] body)throws Exception;
        JSONObject commitInputs(byte[] credential,String id,byte[] key)throws Exception;
        JSONObject status(byte[] credential,String id)throws Exception;
        JSONObject cancel(byte[] credential,String id)throws Exception;
        byte[] read(byte[] credential,String id,long offset,int maximum)throws Exception;
    }
    private final Operations operations;
    private final MeshRentalIngressPolicy policy;
    private final LocalHttp server;
    private final AtomicBoolean closing=new AtomicBoolean();
    private final Semaphore requests=new Semaphore(3),activation=new Semaphore(1);
    private final String prefix;
    private long minute=-1;
    private int requestCount,contentCount;
    private long contentBytes;

    MeshRentalLocalGateway(MeshRentalOwner owner,MeshRentalPreparation p,MeshRentalIngressPolicy policy,javax.net.ssl.SSLContext tls)throws Exception{
        this(p.session,policy,tls,new Operations(){
            public JSONObject activate(String grant,byte[] credential)throws Exception{return owner.activate(grant,credential);}
            public void authenticate(byte[] credential,String scope)throws Exception{owner.authenticate(credential,scope);}
            public JSONObject submit(byte[] credential,String id,byte[] body,byte[] key)throws Exception{return owner.submit(credential,id,body,key);}
            public JSONObject prepareInputs(byte[] credential,String id,byte[] body,byte[] key,MeshRentalInputs inputs)throws Exception{return owner.prepareInputs(credential,id,body,key,inputs);}
            public JSONObject inputChunk(byte[] credential,String id,String asset,long offset,byte[] body)throws Exception{return owner.inputChunk(credential,id,asset,offset,body);}
            public JSONObject commitInputs(byte[] credential,String id,byte[] key)throws Exception{return owner.commitInputs(credential,id,key);}
            public JSONObject status(byte[] credential,String id)throws Exception{return owner.invocationStatus(credential,id);}
            public JSONObject cancel(byte[] credential,String id)throws Exception{return owner.cancelInvocation(credential,id);}
            public byte[] read(byte[] credential,String id,long offset,int maximum)throws Exception{return owner.readResult(credential,id,offset,maximum);}
        });
    }
    /** Package-private deterministic transport fixture boundary. Production
     * construction always binds the original owner above. */
    MeshRentalLocalGateway(String session,MeshRentalIngressPolicy policy,javax.net.ssl.SSLContext tls,Operations operations)throws Exception{
        if(session==null||!session.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();
        this.operations=java.util.Objects.requireNonNull(operations);this.policy=java.util.Objects.requireNonNull(policy);prefix="/v1/p11/local/rental-sessions/"+session;
        server=new LocalHttp("127.0.0.1",policy.port,16384,3,java.util.Objects.requireNonNull(tls),this::handle);
        if(server.port()!=policy.port){server.close();throw new IOException("MESH_RENTAL_APPROVED_PORT_REQUIRED");}
    }
    private synchronized boolean budget(boolean content,int maximum){
        long now=android.os.SystemClock.elapsedRealtimeNanos();if(now<0)return false;long window=TimeUnit.NANOSECONDS.toMinutes(now);
        if(window<minute)return false;if(window!=minute){minute=window;requestCount=0;contentCount=0;contentBytes=0;}
        if(content){if(contentCount>=2048||maximum<1||maximum>65536||contentBytes+maximum>128L*1024*1024)return false;contentCount++;contentBytes+=maximum;return true;}
        if(requestCount>=120)return false;requestCount++;return true;
    }
    private static byte[] bearer(String value)throws Exception{
        if(value==null||!value.startsWith("Bearer ")||value.length()<10||value.length()>4103)throw MeshRentalCodec.reject();
        String token=value.substring(7);for(int i=0;i<token.length();i++){char c=token.charAt(i);if(c<0x21||c>0x7e)throw MeshRentalCodec.reject();}
        return token.getBytes(StandardCharsets.US_ASCII);
    }
    private LocalHttp.Response json(int status,JSONObject value)throws Exception{
        return bytes(status,"application/json",value.toString().getBytes(StandardCharsets.UTF_8));
    }
    private LocalHttp.Response bytes(int status,String mime,byte[] bytes){
        return new LocalHttp.Response(status,mime,bytes.length,new LocalHttp.Body(){
            @Override public void write(java.io.OutputStream output)throws Exception{if(closing.get())throw new IOException("MESH_RENTAL_LOCAL_CLOSED");output.write(bytes);}
            @Override public void close(){Arrays.fill(bytes,(byte)0);}
        }).header("Cache-Control","no-store").header("Content-Security-Policy","default-src 'none'; frame-ancestors 'none'").header("Referrer-Policy","no-referrer");
    }
    /** Retain an independently owned credential only until this response is
     * closed. Recheck scope at the actual write, not merely at dispatch time. */
    private LocalHttp.Response authorized(int status,String mime,byte[] bytes,byte[] credential,String scope){
        byte[] token=credential.clone();
        return new LocalHttp.Response(status,mime,bytes.length,new LocalHttp.Body(){
            @Override public void write(java.io.OutputStream output)throws Exception{
                if(closing.get())throw new IOException("MESH_RENTAL_LOCAL_CLOSED");operations.authenticate(token,scope);output.write(bytes);
            }
            @Override public void close(){Arrays.fill(bytes,(byte)0);Arrays.fill(token,(byte)0);}
        }).header("Cache-Control","no-store").header("Content-Security-Policy","default-src 'none'; frame-ancestors 'none'").header("Referrer-Policy","no-referrer");
    }
    private LocalHttp.Response authorizedJson(int status,JSONObject value,byte[] credential,String scope)throws Exception{return authorized(status,"application/json",value.toString().getBytes(StandardCharsets.UTF_8),credential,scope);}
    private LocalHttp.Response fail(int status,String code)throws Exception{
        return json(status,new JSONObject().put("error",new JSONObject().put("code",code).put("message","Original approved rental operation unavailable")));
    }
    private static long offset(String text)throws Exception{
        if(text==null||!text.matches("0|[1-9][0-9]{0,18}"))throw MeshRentalCodec.reject();try{return Long.parseLong(text);}catch(NumberFormatException bad){throw MeshRentalCodec.reject();}
    }
    private LocalHttp.Response handle(LocalHttp.Request r)throws Exception{
        byte[] credential=null,key=null;boolean entered=false;
        try{
            if(closing.get())return fail(503,"original_listener_closed");
            if(!requests.tryAcquire())return fail(429,"original_listener_capacity");entered=true;
            policy.requestAuthority(r.header("Host"),r.header("Origin"),r.header("Referer"),r.header("Cookie"));
            for(String forbidden:new String[]{"origin","referer","cookie","proxy-authorization","forwarded","x-forwarded-for","range"})if(r.headers.containsKey(forbidden))return fail(403,"original_native_transport_required");
            if(!r.header("Content-Encoding").isEmpty()&&!r.header("Content-Encoding").equals("identity"))return fail(400,"original_content_encoding");
            if(r.path.contains("%")||r.path.contains("..")||!r.path.startsWith(prefix+"/")||!r.header("Proxy-Authorization").isEmpty()||!r.header("Forwarded").isEmpty()||!r.header("X-Forwarded-For").isEmpty())return fail(400,"original_request_shape");
            credential=bearer(r.header("Authorization"));
            if(!r.path.endsWith("/ciphertext")&&!r.path.contains("/inputs/")&&!budget(false,0))return fail(429,"original_listener_capacity");
            if(r.path.equals(prefix+"/activate")){
                if(!r.method.equals("POST")||!r.query.isEmpty()||!r.header("Content-Type").equals("application/json")||r.body.length>1024||!r.header("Idempotency-Key").isEmpty()||!r.header("X-P11-Result-Key").isEmpty())return fail(400,"original_activation_shape");
                JSONObject body=MeshJson.parse(r.body,1024);MeshRentalCodec.fields(body,"grant_id");String grant=MeshRentalCodec.id(body,"grant_id");
                if(!activation.tryAcquire())return fail(429,"original_activation_busy");
                byte[] original=credential.clone();try{JSONObject result=operations.activate(grant,original);return authorizedJson(200,result,credential,"INVOKE");}finally{Arrays.fill(original,(byte)0);activation.release();}
            }
            String start=prefix+"/invocations/";if(!r.path.startsWith(start))return fail(404,"original_endpoint_unknown");
            String tail=r.path.substring(start.length());int slash=tail.indexOf('/');String id=slash<0?tail:tail.substring(0,slash),operation=slash<0?"":tail.substring(slash);boolean content=operation.equals("/ciphertext");
            if(!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))return fail(400,"original_invocation_id");
            if(content){
                if(!r.method.equals("GET")||r.body.length!=0||r.query.size()!=2||!r.query.containsKey("offset")||!r.query.containsKey("maximum")||!r.header("X-P11-Result-Key").isEmpty()||!r.header("Idempotency-Key").isEmpty())return fail(400,"original_cipher_range");
                long at=offset(r.query("offset")),maximum=offset(r.query("maximum"));if(maximum<1||maximum>65536)return fail(400,"original_cipher_range");
                operations.authenticate(credential,"EXPORT_SELF");if(!budget(true,(int)maximum))return fail(429,"original_cipher_capacity");
                byte[] part=operations.read(credential,id,at,(int)maximum);return authorized(200,"application/octet-stream",part,credential,"EXPORT_SELF").header("X-P11-Cipher-Offset",Long.toString(at));
            }
            if(operation.equals("/prepare-inputs")){
                operations.authenticate(credential,"INVOKE");
                if(!r.method.equals("POST")||!r.query.isEmpty()||!r.header("Content-Type").equals("application/json")||!id.equals(r.header("Idempotency-Key"))||r.body.length<1||r.body.length>16384)return fail(400,"original_input_preparation_shape");
                JSONObject body=MeshJson.parse(r.body,16384);MeshRentalCodec.fields(body,"profile_id","original_request_utf8","input_assets");if(!MeshRentalInputs.PROFILE.equals(body.getString("profile_id")))return fail(400,"original_input_profile");
                byte[] input=MeshJson.string(body,"original_request_utf8").getBytes(StandardCharsets.UTF_8);
                try{key=MeshDeviceIdentity.decoded(r.header("X-P11-Result-Key"),32);return authorizedJson(202,operations.prepareInputs(credential,id,input,key,new MeshRentalInputs(body.getJSONArray("input_assets"))),credential,"INVOKE");}finally{Arrays.fill(input,(byte)0);}
            }
            if(operation.startsWith("/inputs/")){
                operations.authenticate(credential,"INVOKE");String asset=operation.substring(8);
                if(!r.method.equals("POST")||!asset.matches("[A-Za-z][A-Za-z0-9_-]{2,127}")||r.query.size()!=1||!r.query.containsKey("offset")||!r.header("Content-Type").equals("application/octet-stream")||!r.header("X-P11-Result-Key").isEmpty()||!r.header("Idempotency-Key").isEmpty()||r.body.length<1||r.body.length>MeshRentalInputs.CHUNK)return fail(400,"original_input_chunk_shape");
                long at=offset(r.query("offset"));if(!budget(true,r.body.length))return fail(429,"original_input_capacity");return authorizedJson(200,operations.inputChunk(credential,id,asset,at,r.body),credential,"INVOKE");
            }
            if(operation.equals("/commit-inputs")){
                operations.authenticate(credential,"INVOKE");if(!r.method.equals("POST")||!r.query.isEmpty()||r.body.length!=0||!r.header("Idempotency-Key").equals(id))return fail(400,"original_input_commit_shape");
                key=MeshDeviceIdentity.decoded(r.header("X-P11-Result-Key"),32);return authorizedJson(202,operations.commitInputs(credential,id,key),credential,"INVOKE");
            }
            if(!operation.isEmpty())return fail(404,"original_endpoint_unknown");
            if(!r.query.isEmpty())return fail(400,"original_query_forbidden");
            if(r.method.equals("POST")){
                operations.authenticate(credential,"INVOKE");
                if(!r.header("Content-Type").equals("application/json")||!id.equals(r.header("Idempotency-Key"))||r.body.length<1||r.body.length>16384)return fail(400,"original_invocation_shape");
                key=MeshDeviceIdentity.decoded(r.header("X-P11-Result-Key"),32);
                JSONObject accepted=operations.submit(credential,id,r.body,key);return authorizedJson(202,accepted,credential,"INVOKE").header("Location",start+id);
            }
            if(!r.header("Idempotency-Key").isEmpty()||!r.header("X-P11-Result-Key").isEmpty()||r.body.length!=0)return fail(400,"original_request_shape");
            if(r.method.equals("GET"))return authorizedJson(200,operations.status(credential,id),credential,"QUEUE_SELF");
            if(r.method.equals("DELETE"))return authorizedJson(200,operations.cancel(credential,id),credential,"CANCEL_SELF");
            return fail(405,"original_method_not_allowed");
        }catch(Exception rejected){return fail(403,"original_scope_unavailable");}
        finally{if(credential!=null)Arrays.fill(credential,(byte)0);if(key!=null)Arrays.fill(key,(byte)0);Arrays.fill(r.body,(byte)0);if(entered)requests.release();}
    }
    /** Cancel sockets and reject new work before waiting for handler ownership. */
    public void cancel(){closing.set(true);server.close();}
    @Override public void close()throws Exception{cancel();server.closeAndJoin(12000);}
}
