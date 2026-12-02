package com.lma.app.mesh;

import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

/** Bounded native original-session client. No browser cookies, ambient proxy,
 * authentication retry, SDK auto-payment, model resubmission or global key.
 * The literal loopback transport and full scope are explicitly provisioned.
 * This library does not install a buyer UI or make a public SDK compatible. */
public final class MeshRentalLocalClient implements AutoCloseable {
    private final MeshRentalIngressPolicy approved;
    private final MeshRentalResultReceiver.Scope scope;
    private final MeshRentalResultReceiver.Check policy;
    private final Set<Socket> sockets=new HashSet<>();
    private final Map<Thread,Integer> uses=new HashMap<>();
    private final javax.net.ssl.SSLContext transport;
    private final java.util.concurrent.ScheduledThreadPoolExecutor deadlines=new java.util.concurrent.ScheduledThreadPoolExecutor(1,r->{Thread t=new Thread(r,"Mesh-rental-client-deadline");t.setDaemon(true);return t;});
    private byte[] credential;
    private volatile boolean closed;
    public MeshRentalLocalClient(MeshRentalIngressPolicy approved,MeshRentalResultReceiver.Scope scope,byte[] credential,MeshRentalResultReceiver.Check policy)throws Exception{
        this.approved=Objects.requireNonNull(approved);this.scope=Objects.requireNonNull(scope);this.policy=Objects.requireNonNull(policy);
        if(credential==null||credential.length<3||credential.length>4096)throw MeshRentalCodec.reject();for(byte b:credential)if(b<0x21||b>0x7e)throw MeshRentalCodec.reject();policy.current();transport=MeshRentalTls.clientContext(approved.certificateSha256);this.credential=credential.clone();deadlines.setRemoveOnCancelPolicy(true);
    }
    private final class Use implements AutoCloseable {
        private final Thread owner=Thread.currentThread();private boolean done;
        @Override public void close(){synchronized(sockets){if(done)return;done=true;int left=uses.getOrDefault(owner,0)-1;if(left<=0)uses.remove(owner);else uses.put(owner,left);sockets.notifyAll();}}
    }
    private Use enter()throws Exception{synchronized(sockets){if(closed)throw new IOException("MESH_RENTAL_LOCAL_CLIENT_CLOSED");if(!uses.containsKey(Thread.currentThread())&&uses.size()>=2)throw new IOException("MESH_RENTAL_LOCAL_CLIENT_CAPACITY");uses.put(Thread.currentThread(),uses.getOrDefault(Thread.currentThread(),0)+1);return new Use();}}
    private String base(){return "/v1/p11/local/rental-sessions/"+scope.session;}
    private String original(){return base()+"/invocations/"+scope.invocation;}
    private void current()throws Exception{if(closed)throw new IOException("MESH_RENTAL_LOCAL_CLIENT_CLOSED");policy.current();}
    private byte[] exchange(String method,String path,byte[] body,byte[] key,int success,int maximum,String type)throws Exception{return exchange(method,path,body,key,success,maximum,type,"application/json");}
    private byte[] exchange(String method,String path,byte[] body,byte[] key,int success,int maximum,String type,String requestMime)throws Exception{
        Use use=enter();javax.net.ssl.SSLSocket socket=null;byte[] token=null;boolean sent=false;java.util.concurrent.ScheduledFuture<?> deadline=null;
        try{
            socket=(javax.net.ssl.SSLSocket)transport.getSocketFactory().createSocket();
            current();if(body.length>16384||maximum<1||maximum>65536)throw MeshRentalCodec.reject();
            synchronized(sockets){if(closed||sockets.size()>=2)throw new IOException("MESH_RENTAL_LOCAL_CLIENT_CAPACITY");sockets.add(socket);token=credential.clone();}
            final Socket originalSocket=socket;deadline=deadlines.schedule(()->{try{originalSocket.close();}catch(IOException ignored){}},15000,java.util.concurrent.TimeUnit.MILLISECONDS);
            socket.connect(new InetSocketAddress(InetAddress.getByAddress(new byte[]{127,0,0,1}),approved.port),3000);socket.setSoTimeout(12000);socket.setTcpNoDelay(true);MeshRentalTls.modern(socket);socket.startHandshake();current();
            StringBuilder headers=new StringBuilder(method+" "+path+" HTTP/1.1\r\nHost: "+approved.authority()+"\r\nAuthorization: Bearer "+new String(token,StandardCharsets.US_ASCII)+"\r\nContent-Length: "+body.length+"\r\nAccept-Encoding: identity\r\nConnection: close\r\n");
            if(method.equals("POST"))headers.append("Content-Type: ").append(requestMime).append("\r\n");
            if(key!=null){if(key.length!=32)throw MeshRentalCodec.reject();headers.append("Idempotency-Key: ").append(scope.invocation).append("\r\nX-P11-Result-Key: ").append(MeshDeviceIdentity.encoded(key)).append("\r\n");}
            headers.append("\r\n");byte[] head=headers.toString().getBytes(StandardCharsets.US_ASCII);
            try{if(head.length>8192)throw MeshRentalCodec.reject();current();OutputStream out=socket.getOutputStream();sent=true;out.write(head);out.write(body);out.flush();}finally{Arrays.fill(head,(byte)0);}
            InputStream input=socket.getInputStream();int[] budget={16384};String status=line(input,budget);if(!status.matches("HTTP/1\\.[01] [2-5][0-9]{2} [ -~]*")||Integer.parseInt(status.substring(9,12))!=success)throw new IOException("MESH_RENTAL_ORIGINAL_OPERATION_UNAVAILABLE");
            Map<String,String> response=new HashMap<>();for(int count=0;;count++){String header=line(input,budget);if(header.isEmpty())break;int colon=header.indexOf(':');if(count>=40||colon<1||!header.substring(0,colon).matches("[A-Za-z0-9-]+"))throw MeshRentalCodec.reject();String name=header.substring(0,colon).toLowerCase(Locale.ROOT),value=header.substring(colon+1).trim();if(response.put(name,value)!=null)throw MeshRentalCodec.reject();}
            String length=response.get("content-length");if(length==null||!length.matches("0|[1-9][0-9]{0,7}")||response.containsKey("transfer-encoding")||response.containsKey("set-cookie")||response.containsKey("location")&&!(success==202&&original().equals(response.get("location")))||response.containsKey("content-encoding")&&!response.get("content-encoding").equals("identity")||!type.equals(response.get("content-type")))throw MeshRentalCodec.reject();
            if(path.startsWith(original()+"/ciphertext?")){String offset=path.substring(path.indexOf("offset=")+7,path.indexOf("&maximum="));if(!offset.equals(response.get("x-p11-cipher-offset")))throw MeshRentalCodec.reject();}
            long bytes=Long.parseLong(length);if(bytes>maximum)throw MeshRentalCodec.reject();byte[] value=new byte[(int)bytes];boolean delivered=false;
            try{int at=0;while(at<value.length){current();int n=input.read(value,at,value.length-at);if(n<1)throw new IOException("MESH_RENTAL_LOCAL_RESPONSE_TRUNCATED");at+=n;}current();if(input.read()!=-1)throw MeshRentalCodec.reject();delivered=true;return value;}
            finally{if(!delivered)Arrays.fill(value,(byte)0);}
        }catch(Exception failure){throw new IOException(sent?"MESH_RENTAL_ORIGINAL_RESPONSE_UNKNOWN":"MESH_RENTAL_ORIGINAL_CONNECTION_UNAVAILABLE");}
        finally{if(deadline!=null)deadline.cancel(false);if(token!=null)Arrays.fill(token,(byte)0);if(socket!=null){try{socket.close();}catch(IOException ignored){}synchronized(sockets){sockets.remove(socket);}}use.close();}
    }
    private static String line(InputStream input,int[] budget)throws Exception{
        ByteArrayOutputStream bytes=new ByteArrayOutputStream();for(;;){if(--budget[0]<0)throw MeshRentalCodec.reject();int b=input.read();if(b==13){if(--budget[0]<0||input.read()!=10)throw MeshRentalCodec.reject();return new String(bytes.toByteArray(),StandardCharsets.US_ASCII);}if(b<32||b>126)throw MeshRentalCodec.reject();bytes.write(b);}
    }
    private JSONObject json(String method,String path,byte[] body,byte[] key,int status)throws Exception{
        byte[] reply=exchange(method,path,body,key,status,32768,"application/json");try{return MeshJson.parse(reply,32768);}finally{Arrays.fill(reply,(byte)0);}
    }
    public JSONObject activate(String originalGrant)throws Exception{try(Use operation=enter()){return activateOriginal(originalGrant);}}
    private JSONObject activateOriginal(String originalGrant)throws Exception{
        if(originalGrant==null||!originalGrant.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();byte[] body=new JSONObject().put("grant_id",originalGrant).toString().getBytes(StandardCharsets.US_ASCII);
        try{JSONObject result=json("POST",base()+"/activate",body,null,200);if(!"P11_ANDROID_RENTAL_STORE_1".equals(result.getString("profile_id"))||!scope.order.equals(result.getString("order_id"))||!scope.manifest.equals(result.getString("manifest_hash"))||!scope.session.equals(result.getString("session_id"))||!scope.resource.equals(result.getString("resource_id"))||!scope.generation.equals(result.getString("resource_lock_generation"))||!scope.local.equals(result.getString("local_generation"))||!result.getBoolean("live_control")||result.getBoolean("market_qualified")||result.getBoolean("billing_authority"))throw MeshRentalCodec.reject();current();return result;}
        finally{Arrays.fill(body,(byte)0);}
    }
    private JSONObject bound(JSONObject r)throws Exception{
        MeshJson.fields(r,"profile_id","order_id","session_id","resource_id","resource_lock_generation","local_generation","manifest_hash","invocation_id","phase","ciphertext_sha256","ciphertext_bytes","cancel_requested","billing_authority","acceptance_authority","input_progress");
        for(String required:new String[]{"profile_id","order_id","session_id","resource_id","resource_lock_generation","local_generation","manifest_hash","invocation_id","phase","ciphertext_sha256","ciphertext_bytes","cancel_requested","billing_authority","acceptance_authority"})if(!r.has(required)||r.isNull(required))throw MeshRentalCodec.reject();
        if(!"P11_ANDROID_RENTAL_INVOCATION_RECEIPT_1".equals(r.getString("profile_id"))||!scope.order.equals(r.getString("order_id"))||!scope.session.equals(r.getString("session_id"))||!scope.resource.equals(r.getString("resource_id"))||!scope.generation.equals(r.getString("resource_lock_generation"))||!scope.local.equals(r.getString("local_generation"))||!scope.manifest.equals(r.getString("manifest_hash"))||!scope.invocation.equals(r.getString("invocation_id"))||!(r.get("cancel_requested") instanceof Boolean)||!(r.get("billing_authority") instanceof Boolean)||r.getBoolean("billing_authority")||!(r.get("acceptance_authority") instanceof Boolean)||r.getBoolean("acceptance_authority"))throw MeshRentalCodec.reject();
        String phase=r.getString("phase"),hash=r.getString("ciphertext_sha256");long bytes=MeshRentalCodec.integer(r,"ciphertext_bytes",0,64L*1024*1024);if(!Arrays.asList("INPUT_PENDING","RESERVED","RUNNING","RESULT_WRITTEN","SUCCEEDED","FAILED","RETIRED").contains(phase)||(Arrays.asList("RESULT_WRITTEN","SUCCEEDED").contains(phase)?!hash.matches("[a-f0-9]{64}")||bytes<66:!hash.isEmpty()||bytes!=0))throw MeshRentalCodec.reject();
        if(r.has("input_progress")){JSONObject progress=r.getJSONObject("input_progress");MeshRentalCodec.fields(progress,"request_ready","received");JSONObject received=progress.getJSONObject("received");if(!(progress.get("request_ready") instanceof Boolean)||received.length()<1||received.length()>MeshRentalInputs.MAXIMUM_ASSETS)throw MeshRentalCodec.reject();long total=0;for(Iterator<String> it=received.keys();it.hasNext();){String id=it.next();if(!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();total=Math.addExact(total,MeshRentalCodec.integer(received,id,0,MeshRentalInputs.MAXIMUM_BYTES));}if(total>MeshRentalInputs.MAXIMUM_BYTES)throw MeshRentalCodec.reject();}else if("INPUT_PENDING".equals(phase))throw MeshRentalCodec.reject();
        current();return r;
    }
    public JSONObject submit(byte[] originalBody,byte[] resultRootKey)throws Exception{try(Use operation=enter()){return submitOriginal(originalBody,resultRootKey);}}
    private JSONObject submitOriginal(byte[] originalBody,byte[] resultRootKey)throws Exception{
        if(originalBody==null||originalBody.length<1||originalBody.length>16384||resultRootKey==null||resultRootKey.length!=32)throw MeshRentalCodec.reject();MeshJson.parse(originalBody,16384);
        byte[] body=originalBody.clone(),key=resultRootKey.clone();try{return bound(json("POST",original(),body,key,202));}finally{Arrays.fill(body,(byte)0);Arrays.fill(key,(byte)0);}
    }
    /** This is an explicit internal dispatch preparation, not an SDK JSON field.
     * No upload or execute call is automatically retried by this client. */
    public JSONObject prepareInputs(byte[] originalBody,byte[] resultRootKey,MeshRentalInputs inputs)throws Exception{
        try(Use operation=enter()){
            if(originalBody==null||originalBody.length<1||originalBody.length>8192||resultRootKey==null||resultRootKey.length!=32||inputs==null)throw MeshRentalCodec.reject();
            byte[] request=originalBody.clone(),key=resultRootKey.clone(),body=null;
            try{MeshJson.parse(request,8192);body=new JSONObject().put("profile_id",MeshRentalInputs.PROFILE).put("original_request_utf8",new String(request,StandardCharsets.UTF_8)).put("input_assets",inputs.descriptors()).toString().getBytes(StandardCharsets.UTF_8);if(body.length>16384)throw MeshRentalCodec.reject();JSONObject accepted=bound(json("POST",original()+"/prepare-inputs",body,key,202));JSONObject progress=accepted.getJSONObject("input_progress"),received=progress.getJSONObject("received");org.json.JSONArray assets=inputs.descriptors();if(received.length()!=assets.length()||!progress.getBoolean("request_ready")&&!accepted.getBoolean("cancel_requested")&&!Arrays.asList("FAILED","RETIRED").contains(accepted.getString("phase")))throw MeshRentalCodec.reject();for(int i=0;i<assets.length();i++){JSONObject a=assets.getJSONObject(i);MeshRentalCodec.integer(received,a.getString("asset_ref"),0,a.getLong("bytes"));}return accepted;}
            finally{Arrays.fill(request,(byte)0);Arrays.fill(key,(byte)0);if(body!=null)Arrays.fill(body,(byte)0);}
        }
    }
    public JSONObject inputChunk(String asset,long offset,byte[] originalBytes)throws Exception{
        try(Use operation=enter()){
            if(asset==null||!asset.matches("[A-Za-z][A-Za-z0-9_-]{2,127}")||offset<0||offset%MeshRentalInputs.CHUNK!=0||originalBytes==null||originalBytes.length<1||originalBytes.length>MeshRentalInputs.CHUNK)throw MeshRentalCodec.reject();
            byte[] body=originalBytes.clone(),reply=null;
            try{reply=exchange("POST",original()+"/inputs/"+asset+"?offset="+offset,body,null,200,32768,"application/json","application/octet-stream");JSONObject accepted=bound(MeshJson.parse(reply,32768));JSONObject progress=accepted.getJSONObject("input_progress").getJSONObject("received");if(!progress.has(asset)||MeshRentalCodec.integer(progress,asset,0,MeshRentalInputs.MAXIMUM_BYTES)<Math.addExact(offset,body.length))throw MeshRentalCodec.reject();return accepted;}
            finally{Arrays.fill(body,(byte)0);if(reply!=null)Arrays.fill(reply,(byte)0);}
        }
    }
    public JSONObject commitInputs(byte[] resultRootKey)throws Exception{
        try(Use operation=enter()){
            if(resultRootKey==null||resultRootKey.length!=32)throw MeshRentalCodec.reject();byte[] key=resultRootKey.clone();try{JSONObject accepted=bound(json("POST",original()+"/commit-inputs",new byte[0],key,202));if("INPUT_PENDING".equals(accepted.getString("phase")))throw MeshRentalCodec.reject();return accepted;}finally{Arrays.fill(key,(byte)0);}
        }
    }
    public JSONObject status()throws Exception{try(Use operation=enter()){return bound(json("GET",original(),new byte[0],null,200));}}
    public JSONObject cancel()throws Exception{try(Use operation=enter()){return bound(json("DELETE",original(),new byte[0],null,200));}}
    public byte[] ciphertext(long offset,int maximum)throws Exception{
        if(offset<0||maximum<1||maximum>65536)throw MeshRentalCodec.reject();return exchange("GET",original()+"/ciphertext?offset="+offset+"&maximum="+maximum,new byte[0],null,200,maximum,"application/octet-stream");
    }
    public MeshRentalResultReceiver.Result receive(File unexposedStaging,byte[] resultRootKey,long maximumPlain)throws Exception{
        try(Use operation=enter()){return receiveOriginal(unexposedStaging,resultRootKey,maximumPlain);}
    }
    private MeshRentalResultReceiver.Result receiveOriginal(File unexposedStaging,byte[] resultRootKey,long maximumPlain)throws Exception{
        JSONObject receipt=status();if(!"SUCCEEDED".equals(receipt.getString("phase"))||receipt.getBoolean("cancel_requested"))throw new IOException("MESH_RENTAL_RESULT_NOT_COMPLETE");long expected=receipt.getLong("ciphertext_bytes");String hash=receipt.getString("ciphertext_sha256");
        InputStream input=new InputStream(){long offset;byte[] part;int at;boolean done;
            @Override public int read()throws IOException{byte[] one=new byte[1];int n=read(one,0,1);return n<0?-1:one[0]&255;}
            @Override public int read(byte[] out,int start,int length)throws IOException{
                if(out==null||start<0||length<0||start>out.length-length)throw new IndexOutOfBoundsException();if(length==0)return 0;if(done)throw new IOException("MESH_RENTAL_SOURCE_CLOSED");
                try{current();if(part==null||at==part.length){if(part!=null)Arrays.fill(part,(byte)0);part=null;if(offset==expected)return -1;part=ciphertext(offset,(int)Math.min(65536,expected-offset));at=0;if(part.length<1||part.length>expected-offset)throw MeshRentalCodec.reject();}
                    int n=Math.min(length,part.length-at);System.arraycopy(part,at,out,start,n);at+=n;offset+=n;return n;
                }catch(Exception unknown){throw new IOException("MESH_RENTAL_ORIGINAL_CIPHER_UNAVAILABLE");}
            }
            @Override public void close(){done=true;if(part!=null)Arrays.fill(part,(byte)0);}
        };
        boolean decoded=false,delivered=false;
        try(InputStream owned=input){MeshRentalResultReceiver.Result result=MeshRentalResultReceiver.decode(owned,unexposedStaging,scope,resultRootKey,expected,hash,maximumPlain,this::current);decoded=true;JSONObject finalState=status();if(!"SUCCEEDED".equals(finalState.getString("phase"))||finalState.getBoolean("cancel_requested")||finalState.getLong("ciphertext_bytes")!=expected||!hash.equals(finalState.getString("ciphertext_sha256")))throw MeshRentalCodec.reject();current();delivered=true;return result;}
        finally{if(decoded&&!delivered){if(Files.isSymbolicLink(unexposedStaging.toPath()))throw new IOException("MESH_RENTAL_RECEIVER_CLEANUP_REQUIRED");Files.delete(unexposedStaging.toPath());}}
    }
    /** Explicit lifecycle only; cancellation never sends an automatic remote
     * DELETE or a new generation/payment request. */
    public void cancelLocal(){Socket[] original;synchronized(sockets){closed=true;Arrays.fill(credential,(byte)0);original=sockets.toArray(new Socket[0]);}for(Socket s:original)try{s.close();}catch(IOException ignored){}}
    @Override public void close()throws Exception{
        cancelLocal();long until=System.nanoTime()+java.util.concurrent.TimeUnit.SECONDS.toNanos(15);
        synchronized(sockets){if(uses.containsKey(Thread.currentThread()))throw new IOException("MESH_RENTAL_CLIENT_OWNER_RETAINED");while(!uses.isEmpty()){long left=until-System.nanoTime();if(left<=0)throw new IOException("MESH_RENTAL_CLIENT_OWNER_RETAINED");java.util.concurrent.TimeUnit.NANOSECONDS.timedWait(sockets,left);}}
        deadlines.shutdown();long left=until-System.nanoTime();if(left<=0||!deadlines.awaitTermination(left,java.util.concurrent.TimeUnit.NANOSECONDS))throw new IOException("MESH_RENTAL_CLIENT_DEADLINE_RETAINED");
    }
}
