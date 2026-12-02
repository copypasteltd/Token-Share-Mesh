package com.lma.app;

import com.lma.app.mesh.*;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.*;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

/** Actual bounded loopback-transport fixtures, no model, merchant or device
 * qualification. Not run during CODE_FIRST; the instrumentation owns cleanup. */
public final class MeshRentalIngressCases {
    private static final InheritableThreadLocal<MeshRentalTls> FIXTURE=new InheritableThreadLocal<>();
    private interface Case { void run(File scratch)throws Exception; }
    private static void require(boolean condition)throws Exception{if(!condition)throw new IOException("ANDROID_INGRESS_BOUNDARY_ASSERTION");}
    public static void run(File root,JSONArray rows)throws Exception{
        item(root,rows,"AIG-001",MeshRentalIngressCases::authentication);
        item(root,rows,"AIG-002",MeshRentalIngressCases::requestShape);
        item(root,rows,"AIG-003",MeshRentalIngressCases::dispatchAndRange);
        item(root,rows,"AIG-004",MeshRentalIngressCases::ownedClose);
        item(root,rows,"AIG-005",MeshRentalIngressCases::duplicateHeader);
        item(root,rows,"AIG-006",MeshRentalIngressCases::writeTimeRevocation);
        item(root,rows,"AIG-007",MeshRentalIngressCases::bodyLimit);
        item(root,rows,"AIG-008",MeshRentalIngressCases::clientRoundtrip);
        item(root,rows,"AIG-009",MeshRentalIngressCases::wrongPin);
        item(root,rows,"AIG-010",MeshRentalIngressCases::originalTlsRoot);
        item(root,rows,"AIG-011",MeshRentalIngressCases::clientResultReceive);
        item(root,rows,"AIG-012",MeshRentalIngressCases::clientCloseDuringRead);
        item(root,rows,"ARI-007",MeshRentalIngressCases::clientInputUpload);
        item(root,rows,"ARI-008",MeshRentalIngressCases::inputHttpShape);
    }
    private static void item(File root,JSONArray rows,String id,Case test)throws Exception{
        File scratch=new File(root,id);Files.createDirectory(scratch.toPath());
        try(MeshRentalTls tls=new MeshRentalTls(scratch,true)){FIXTURE.set(tls);test.run(scratch);rows.put(new JSONObject().put("id",id).put("status","PASS"));}
        catch(Exception failure){rows.put(new JSONObject().put("id",id).put("status","FAIL"));throw failure;}
        finally{FIXTURE.remove();File record=new File(scratch,"share-mesh-rental-tls/identity.json");if(record.isFile()){JSONObject identity=MeshJson.parse(Files.readAllBytes(record.toPath()),4096);String installation=identity.getString("installation_id");if(!installation.matches("[a-f0-9]{32}"))throw new IOException("FIXTURE_IDENTITY_SCOPE");java.security.KeyStore keys=java.security.KeyStore.getInstance("AndroidKeyStore");keys.load(null);keys.deleteEntry("p11_rental_tls_"+installation);}}
    }
    private static int port()throws Exception{try(ServerSocket reserve=new ServerSocket(0,1,InetAddress.getByName("127.0.0.1"))){int port=reserve.getLocalPort();require(port>=1024);return port;}}
    private static MeshRentalIngressPolicy policy(int port)throws Exception{
        return MeshRentalIngressPolicy.optional(new JSONObject().put("local_ingress",new JSONObject().put("profile_id",MeshRentalIngressPolicy.PROFILE).put("enabled",true).put("host","127.0.0.1").put("port",port).put("certificate_sha256",FIXTURE.get().fingerprint())));
    }
    private static class Original implements MeshRentalLocalGateway.Operations {
        final AtomicInteger activates=new AtomicInteger(),submits=new AtomicInteger(),reads=new AtomicInteger(),cancels=new AtomicInteger(),statuses=new AtomicInteger();
        void credential(byte[] token)throws Exception{require(Arrays.equals(token,"synthetic.original.token".getBytes(StandardCharsets.US_ASCII)));}
        public JSONObject activate(String grant,byte[] token)throws Exception{credential(token);require(grant.equals("grant_original"));activates.incrementAndGet();return new JSONObject().put("live_control",true).put("market_qualified",false);}
        public void authenticate(byte[] token,String scope)throws Exception{credential(token);require(Arrays.asList("INVOKE","QUEUE_SELF","CANCEL_SELF","EXPORT_SELF").contains(scope));}
        public JSONObject submit(byte[] token,String id,byte[] body,byte[] key)throws Exception{authenticate(token,"INVOKE");require(id.equals("invoke_original")&&body.length>1&&key.length==32);submits.incrementAndGet();return new JSONObject().put("phase","RESERVED").put("invocation_id",id).put("billing_authority",false);}
        public JSONObject prepareInputs(byte[] token,String id,byte[] body,byte[] key,MeshRentalInputs inputs)throws Exception{throw new IOException("SYNTHETIC_INPUT_PROFILE_UNAVAILABLE");}
        public JSONObject inputChunk(byte[] token,String id,String asset,long offset,byte[] body)throws Exception{throw new IOException("SYNTHETIC_INPUT_PROFILE_UNAVAILABLE");}
        public JSONObject commitInputs(byte[] token,String id,byte[] key)throws Exception{throw new IOException("SYNTHETIC_INPUT_PROFILE_UNAVAILABLE");}
        public JSONObject status(byte[] token,String id)throws Exception{authenticate(token,"QUEUE_SELF");require(id.equals("invoke_original"));statuses.incrementAndGet();return new JSONObject().put("phase","RUNNING").put("invocation_id",id);}
        public JSONObject cancel(byte[] token,String id)throws Exception{authenticate(token,"CANCEL_SELF");require(id.equals("invoke_original"));cancels.incrementAndGet();return new JSONObject().put("cancel_requested",true).put("billing_authority",false);}
        public byte[] read(byte[] token,String id,long offset,int maximum)throws Exception{authenticate(token,"EXPORT_SELF");require(id.equals("invoke_original")&&offset==3&&maximum==4);reads.incrementAndGet();return new byte[]{10,11,12,13};}
    }
    private static final String BASE="/v1/p11/local/rental-sessions/session_original";
    private static String exchange(int port,String method,String path,Map<String,String> extra,byte[] body)throws Exception{
        Map<String,String> h=new LinkedHashMap<>();h.put("Host","127.0.0.1:"+port);h.put("Authorization","Bearer synthetic.original.token");h.put("Content-Length",Integer.toString(body.length));h.putAll(extra);
        StringBuilder head=new StringBuilder(method+" "+path+" HTTP/1.1\r\n");for(Map.Entry<String,String> e:h.entrySet())head.append(e.getKey()).append(": ").append(e.getValue()).append("\r\n");head.append("\r\n");
        try(Socket socket=socket(port)){OutputStream out=socket.getOutputStream();out.write(head.toString().getBytes(StandardCharsets.US_ASCII));out.write(body);out.flush();return read(socket);}
    }
    private static javax.net.ssl.SSLSocket socket(int port)throws Exception{
        javax.net.ssl.SSLSocket s=(javax.net.ssl.SSLSocket)MeshRentalTls.clientContext(FIXTURE.get().fingerprint()).getSocketFactory().createSocket();boolean open=false;try{s.connect(new InetSocketAddress("127.0.0.1",port),3000);s.setSoTimeout(5000);MeshRentalTls.modern(s);s.startHandshake();open=true;return s;}finally{if(!open)s.close();}
    }
    private static String read(Socket socket)throws Exception{try(ByteArrayOutputStream bytes=new ByteArrayOutputStream()){byte[] b=new byte[4096];int n;while((n=socket.getInputStream().read(b))!=-1){if(bytes.size()+n>131072)throw new IOException("FIXTURE_REPLY_LIMIT");bytes.write(b,0,n);}return new String(bytes.toByteArray(),StandardCharsets.ISO_8859_1);}}
    private static Map<String,String> headers(String...values){Map<String,String> result=new LinkedHashMap<>();for(int i=0;i<values.length;i+=2)result.put(values[i],values[i+1]);return result;}
    private static void status(String wire,int code)throws Exception{require(wire.startsWith("HTTP/1.1 "+code+" "));}
    private static void authentication(File scratch)throws Exception{
        int port=port();Original original=new Original();try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original)){
            String path=BASE+"/invocations/invoke_original";status(exchange(port,"GET",path,headers("Authorization","Bearer wrong.credential"),new byte[0]),403);
            status(exchange(port,"GET",path,headers("Origin","null"),new byte[0]),403);status(exchange(port,"GET",path,headers("Cookie","other=value"),new byte[0]),403);status(exchange(port,"GET",path,headers("Host","localhost:"+port),new byte[0]),403);require(original.statuses.get()==0);
            String ok=exchange(port,"GET",path,headers(),new byte[0]);status(ok,200);require(ok.contains("Cache-Control: no-store")&&!ok.contains("Access-Control-Allow-Origin")&&original.statuses.get()==1);
        }
    }
    private static void requestShape(File scratch)throws Exception{
        int port=port();Original original=new Original();try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original)){
            byte[] body="{\"model\":\"m\",\"prompt\":\"synthetic\"}".getBytes(StandardCharsets.US_ASCII);String path=BASE+"/invocations/invoke_original";
            status(exchange(port,"POST",path,headers("Content-Type","application/json","Idempotency-Key","different"),body),400);
            status(exchange(port,"POST",path,headers("Content-Type","text/plain","Idempotency-Key","invoke_original"),body),400);
            status(exchange(port,"GET",path+"?secret=not-allowed",headers(),new byte[0]),400);
            status(exchange(port,"GET",path+"/ciphertext?offset=0&maximum=65537",headers(),new byte[0]),400);require(original.submits.get()==0&&original.reads.get()==0);
        }
    }
    private static void dispatchAndRange(File scratch)throws Exception{
        int port=port();Original original=new Original();try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original)){
            String path=BASE+"/invocations/invoke_original";byte[] key=new byte[32];Arrays.fill(key,(byte)17);
            String activated=exchange(port,"POST",BASE+"/activate",headers("Content-Type","application/json"),"{\"grant_id\":\"grant_original\"}".getBytes(StandardCharsets.US_ASCII));status(activated,200);
            String result=exchange(port,"POST",path,headers("Content-Type","application/json","Idempotency-Key","invoke_original","X-P11-Result-Key",MeshDeviceIdentity.encoded(key)),"{\"model\":\"m\",\"prompt\":\"synthetic\"}".getBytes(StandardCharsets.US_ASCII));status(result,202);require(result.contains("RESERVED")&&result.contains("Location: "+path)&&original.submits.get()==1);
            String part=exchange(port,"GET",path+"/ciphertext?offset=3&maximum=4",headers(),new byte[0]);status(part,200);require(part.endsWith(new String(new byte[]{10,11,12,13},StandardCharsets.ISO_8859_1))&&original.reads.get()==1);
            String cancel=exchange(port,"DELETE",path,headers(),new byte[0]);status(cancel,200);require(cancel.contains("cancel_requested")&&original.cancels.get()==1);
        }
    }
    private static void ownedClose(File scratch)throws Exception{
        int port=port();CountDownLatch entered=new CountDownLatch(1),done=new CountDownLatch(1);Original blocked=new Original(){@Override public JSONObject status(byte[] token,String id)throws Exception{credential(token);entered.countDown();try{new CountDownLatch(1).await();throw new IOException("UNREACHABLE");}finally{done.countDown();}}};
        MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),blocked);Thread client=new Thread(()->{try{exchange(port,"GET",BASE+"/invocations/invoke_original",headers(),new byte[0]);}catch(Exception expected){/* Task-owned socket is interrupted by listener close. */}},"ingress-owned-close-fixture");client.start();
        try{require(entered.await(5,TimeUnit.SECONDS));server.close();require(done.getCount()==0);client.join(6000);require(!client.isAlive());try(ServerSocket rebound=new ServerSocket()){rebound.setReuseAddress(true);rebound.bind(new InetSocketAddress("127.0.0.1",port));}}
        finally{server.cancel();client.interrupt();client.join(6000);server.close();}
    }
    private static void writeTimeRevocation(File scratch)throws Exception{
        int port=port();java.util.concurrent.atomic.AtomicBoolean revoked=new java.util.concurrent.atomic.AtomicBoolean();
        Original original=new Original(){
            @Override public JSONObject status(byte[] token,String id)throws Exception{credential(token);revoked.set(true);return new JSONObject().put("private_marker","must_not_be_written");}
            @Override public void authenticate(byte[] token,String scope)throws Exception{super.authenticate(token,scope);if(revoked.get())throw new IOException("SYNTHETIC_ORIGINAL_SCOPE_REVOKED");}
        };
        try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original)){
            String wire=exchange(port,"GET",BASE+"/invocations/invoke_original",headers(),new byte[0]);require(!wire.contains("must_not_be_written")&&!wire.contains("private_marker"));
            // HTTP headers can already be sent, but no authenticated success
            // body is fabricated after revocation. Content-Length stays unmet.
            int header=wire.indexOf("\r\n\r\n");require(header>=0&&wire.length()==header+4);
        }
    }
    private static void bodyLimit(File scratch)throws Exception{
        int port=port();Original original=new Original();try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original);Socket socket=socket(port)){
            socket.setSoTimeout(5000);String head="POST "+BASE+"/invocations/invoke_original HTTP/1.1\r\nHost: 127.0.0.1:"+port+"\r\nAuthorization: Bearer synthetic.original.token\r\nContent-Type: application/json\r\nContent-Length: 16385\r\n\r\n";socket.getOutputStream().write(head.getBytes(StandardCharsets.US_ASCII));socket.getOutputStream().flush();
            // No oversized body is sent: rejection must precede allocation/read.
            status(read(socket),413);require(original.submits.get()==0);
        }
    }
    private static MeshRentalResultReceiver.Scope clientScope()throws Exception{return new MeshRentalResultReceiver.Scope("order_original","session_original","resource_original","1","1",String.join("",Collections.nCopies(64,"a")),"invoke_original");}
    private static JSONObject receipt(String phase)throws Exception{
        MeshRentalResultReceiver.Scope s=clientScope();return new JSONObject().put("profile_id","P11_ANDROID_RENTAL_INVOCATION_RECEIPT_1").put("order_id",s.order).put("session_id",s.session).put("resource_id",s.resource).put("resource_lock_generation",s.generation).put("local_generation",s.local).put("manifest_hash",s.manifest).put("invocation_id",s.invocation).put("phase",phase).put("ciphertext_sha256","").put("ciphertext_bytes",0).put("cancel_requested",false).put("billing_authority",false).put("acceptance_authority",false);
    }
    private static void clientRoundtrip(File scratch)throws Exception{
        int port=port();Original operations=new Original(){
            @Override public JSONObject activate(String grant,byte[] token)throws Exception{super.activate(grant,token);return new JSONObject().put("profile_id","P11_ANDROID_RENTAL_STORE_1").put("order_id","order_original").put("manifest_hash",clientScope().manifest).put("session_id","session_original").put("resource_id","resource_original").put("resource_lock_generation","1").put("local_generation","1").put("live_control",true).put("market_qualified",false).put("billing_authority",false);}
            @Override public JSONObject submit(byte[] token,String id,byte[] body,byte[] key)throws Exception{super.submit(token,id,body,key);return receipt("RESERVED");}
            @Override public JSONObject status(byte[] token,String id)throws Exception{super.status(token,id);return receipt("RUNNING");}
            @Override public JSONObject cancel(byte[] token,String id)throws Exception{super.cancel(token,id);return receipt("RUNNING").put("cancel_requested",true);}
        };
        MeshRentalLocalClient client;
        try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),operations)){
            client=new MeshRentalLocalClient(policy(port),clientScope(),"synthetic.original.token".getBytes(StandardCharsets.US_ASCII),()->{});
            try{require(client.activate("grant_original").getBoolean("live_control"));byte[] key=new byte[32];require(client.submit("{\"model\":\"m\",\"prompt\":\"synthetic\"}".getBytes(StandardCharsets.US_ASCII),key).getString("phase").equals("RESERVED"));require(client.status().getString("phase").equals("RUNNING"));require(client.cancel().getBoolean("cancel_requested"));require(Arrays.equals(client.ciphertext(3,4),new byte[]{10,11,12,13}));require(operations.submits.get()==1&&operations.activates.get()==1);}
            finally{client.close();}
            boolean rejected=false;try{client.status();}catch(Exception expected){rejected=true;}require(rejected);
        }
    }
    private static void wrongPin(File scratch)throws Exception{
        int port=port();Original original=new Original();MeshRentalIngressPolicy pinned=policy(port);
        String wrong=pinned.certificateSha256.charAt(0)=='a'?"b":"a";wrong+=pinned.certificateSha256.substring(1);
        MeshRentalIngressPolicy other=MeshRentalIngressPolicy.optional(new JSONObject().put("local_ingress",new JSONObject().put("profile_id",MeshRentalIngressPolicy.PROFILE).put("enabled",true).put("host","127.0.0.1").put("port",port).put("certificate_sha256",wrong)));
        try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",pinned,FIXTURE.get().context(),original);MeshRentalLocalClient client=new MeshRentalLocalClient(other,clientScope(),"synthetic.original.token".getBytes(StandardCharsets.US_ASCII),()->{})){
            boolean rejected=false;try{client.status();}catch(Exception expected){rejected=true;}require(rejected&&original.activates.get()==0&&original.submits.get()==0&&original.statuses.get()==0&&original.reads.get()==0);
        }
    }
    private static void originalTlsRoot(File scratch)throws Exception{
        File missing=new File(scratch,"missing");Files.createDirectory(missing.toPath());boolean rejected=false;try(MeshRentalTls ignored=new MeshRentalTls(missing,false)){}catch(Exception expected){rejected=true;}require(rejected&&!new File(missing,"share-mesh-rental-tls").exists());
        rejected=false;try(MeshRentalTls ignored=new MeshRentalTls(scratch,false)){}catch(Exception expected){rejected=true;}require(rejected);require(FIXTURE.get().fingerprint().equals(policy(port()).certificateSha256));
    }
    /** Independent byte-level fixture, not a call to production encryption. */
    private static byte[] resultWire(byte[] plain,byte[] root)throws Exception{
        MeshRentalResultReceiver.Scope s=clientScope();byte[] context=("P11_ANDROID_RENTAL_RESULT_AESGCM_1\n"+s.order+"\n"+s.session+"\n"+s.resource+"\n"+s.generation+"\n"+s.local+"\n"+s.manifest+"\n"+s.invocation+"\n").getBytes(StandardCharsets.US_ASCII);
        javax.crypto.Mac derive=javax.crypto.Mac.getInstance("HmacSHA256");derive.init(new javax.crypto.spec.SecretKeySpec(root,"HmacSHA256"));byte[] key=derive.doFinal(context),prefix={1,3,5,7,9,11,13,15};int chunks=(plain.length+65535)/65536;
        try(ByteArrayOutputStream wire=new ByteArrayOutputStream()){
            wire.write(java.nio.ByteBuffer.allocate(32).put("MESHRES1".getBytes(StandardCharsets.US_ASCII)).putInt(65536).putLong(plain.length).put(prefix).putInt(chunks).array());
            for(int seq=0,at=0;seq<chunks;seq++){
                int size=Math.min(65536,plain.length-at);byte[] index=java.nio.ByteBuffer.allocate(17).putInt(seq).putInt(size).put((byte)(seq==chunks-1?1:0)).putLong(plain.length).array();
                javax.crypto.Cipher cipher=javax.crypto.Cipher.getInstance("AES/GCM/NoPadding");cipher.init(javax.crypto.Cipher.ENCRYPT_MODE,new javax.crypto.spec.SecretKeySpec(key,"AES"),new javax.crypto.spec.GCMParameterSpec(128,java.nio.ByteBuffer.allocate(12).put(prefix).putInt(seq).array()));cipher.updateAAD(context);cipher.updateAAD(index);wire.write(index);wire.write(cipher.doFinal(plain,at,size));at+=size;
            }return wire.toByteArray();
        }finally{Arrays.fill(key,(byte)0);}
    }
    private static void clientResultReceive(File scratch)throws Exception{
        int port=port();byte[] plain=new byte[65543],key=new byte[32];new Random(268011L).nextBytes(plain);Arrays.fill(key,(byte)47);byte[] wire=resultWire(plain,key);String hash=MeshJournal.sha(wire);
        Original original=new Original(){
            @Override public JSONObject status(byte[] token,String id)throws Exception{super.status(token,id);return receipt("SUCCEEDED").put("ciphertext_bytes",wire.length).put("ciphertext_sha256",hash);}
            @Override public byte[] read(byte[] token,String id,long at,int maximum)throws Exception{authenticate(token,"EXPORT_SELF");require(id.equals("invoke_original")&&at>=0&&at<wire.length&&maximum<=65536);reads.incrementAndGet();return Arrays.copyOfRange(wire,(int)at,(int)Math.min(at+maximum,wire.length));}
        };
        try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original);MeshRentalLocalClient client=new MeshRentalLocalClient(policy(port),clientScope(),"synthetic.original.token".getBytes(StandardCharsets.US_ASCII),()->{})){
            File target=new File(scratch,"complete-private-stage");MeshRentalResultReceiver.Result read=client.receive(target,key,plain.length);require(read.plaintextBytes==plain.length&&read.plaintextSha256.equals(MeshJournal.sha(plain))&&Arrays.equals(Files.readAllBytes(target.toPath()),plain)&&original.reads.get()>=2&&original.statuses.get()==2&&original.submits.get()==0);
        }finally{Arrays.fill(plain,(byte)0);Arrays.fill(key,(byte)0);Arrays.fill(wire,(byte)0);}
    }
    private static void clientCloseDuringRead(File scratch)throws Exception{
        int port=port();CountDownLatch entered=new CountDownLatch(1),allow=new CountDownLatch(1),finished=new CountDownLatch(1);java.util.concurrent.atomic.AtomicReference<Throwable> error=new java.util.concurrent.atomic.AtomicReference<>();
        Original original=new Original(){@Override public JSONObject status(byte[] token,String id)throws Exception{credential(token);entered.countDown();allow.await(5,TimeUnit.SECONDS);return receipt("RUNNING");}};
        try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original)){
            MeshRentalLocalClient client=new MeshRentalLocalClient(policy(port),clientScope(),"synthetic.original.token".getBytes(StandardCharsets.US_ASCII),()->{});Thread worker=new Thread(()->{try{client.status();error.set(new IOException("SYNTHETIC_LATE_SUCCESS"));}catch(Exception expected){}finally{finished.countDown();}},"original-client-read-fixture");worker.start();
            try{require(entered.await(5,TimeUnit.SECONDS));client.close();require(finished.await(1,TimeUnit.SECONDS)&&error.get()==null);}
            finally{client.cancelLocal();allow.countDown();worker.join(6000);require(!worker.isAlive());client.close();}
        }
    }
    private static void clientInputUpload(File scratch)throws Exception{
        int port=port();byte[] original=new byte[MeshRentalInputs.CHUNK+9],resultKey=new byte[32];new Random(268031L).nextBytes(original);Arrays.fill(resultKey,(byte)31);
        MeshRentalInputs descriptor=new MeshRentalInputs(new JSONArray().put(new JSONObject().put("asset_ref","asset_original").put("role","image").put("payload_sha256",MeshJournal.sha(original)).put("bytes",original.length)));
        class Upload extends Original {
            long received;String phase="INPUT_PENDING";byte[] exact;int commits;
            JSONObject progress()throws Exception{return receipt(phase).put("input_progress",new JSONObject().put("request_ready",true).put("received",new JSONObject().put("asset_original",received)));}
            @Override public JSONObject prepareInputs(byte[] token,String id,byte[] body,byte[] key,MeshRentalInputs inputs)throws Exception{
                authenticate(token,"INVOKE");require(id.equals("invoke_original")&&Arrays.equals(key,resultKey)&&MeshRentalCodec.same(new JSONObject().put("v",inputs.descriptors()),new JSONObject().put("v",descriptor.descriptors())));if(exact==null)exact=body.clone();else require(Arrays.equals(body,exact));return progress();
            }
            @Override public JSONObject inputChunk(byte[] token,String id,String asset,long offset,byte[] body)throws Exception{
                authenticate(token,"INVOKE");require(phase.equals("INPUT_PENDING")&&id.equals("invoke_original")&&asset.equals("asset_original")&&offset<=received&&Arrays.equals(body,Arrays.copyOfRange(original,(int)offset,(int)offset+body.length)));received=Math.max(received,offset+body.length);return progress();
            }
            @Override public JSONObject commitInputs(byte[] token,String id,byte[] key)throws Exception{authenticate(token,"INVOKE");require(Arrays.equals(key,resultKey)&&received==original.length&&id.equals("invoke_original"));if(phase.equals("INPUT_PENDING")){commits++;phase="RUNNING";}return progress();}
            @Override public JSONObject status(byte[] token,String id)throws Exception{authenticate(token,"QUEUE_SELF");return progress();}
        }
        Upload upload=new Upload();try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),upload);MeshRentalLocalClient client=new MeshRentalLocalClient(policy(port),clientScope(),"synthetic.original.token".getBytes(StandardCharsets.US_ASCII),()->{})){
            byte[] body="{\"model\":\"m\",\"prompt\":\"reference\",\"image\":{\"file_id\":\"asset_original\"}}".getBytes(StandardCharsets.US_ASCII);require(client.prepareInputs(body,resultKey,descriptor).getString("phase").equals("INPUT_PENDING"));
            byte[] first=Arrays.copyOf(original,MeshRentalInputs.CHUNK);client.inputChunk("asset_original",0,first);client.inputChunk("asset_original",0,first);require(client.status().getJSONObject("input_progress").getJSONObject("received").getLong("asset_original")==MeshRentalInputs.CHUNK);
            client.inputChunk("asset_original",MeshRentalInputs.CHUNK,Arrays.copyOfRange(original,MeshRentalInputs.CHUNK,original.length));require(client.commitInputs(resultKey).getString("phase").equals("RUNNING"));client.commitInputs(resultKey);require(upload.commits==1&&upload.submits.get()==0);require(client.prepareInputs(body,resultKey,descriptor).getString("phase").equals("RUNNING"));
        }finally{Arrays.fill(resultKey,(byte)0);Arrays.fill(original,(byte)0);if(upload.exact!=null)Arrays.fill(upload.exact,(byte)0);}
    }
    private static void inputHttpShape(File scratch)throws Exception{
        int port=port();AtomicInteger calls=new AtomicInteger();Original original=new Original(){@Override public JSONObject inputChunk(byte[] token,String id,String asset,long offset,byte[] body)throws Exception{calls.incrementAndGet();return receipt("INPUT_PENDING");}};
        try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original)){
            String path=BASE+"/invocations/invoke_original/inputs/asset_original";
            status(exchange(port,"POST",path+"?offset=0",headers("Content-Type","application/json"),new byte[]{1}),400);
            status(exchange(port,"POST",path+"?offset=0&unknown=1",headers("Content-Type","application/octet-stream"),new byte[]{1}),400);
            status(exchange(port,"POST",path+"?offset=0",headers("Content-Type","application/octet-stream","X-P11-Result-Key",MeshDeviceIdentity.encoded(new byte[32])),new byte[]{1}),400);
            status(exchange(port,"POST",BASE+"/invocations/invoke_original/commit-inputs",headers("Idempotency-Key","other"),new byte[0]),400);require(calls.get()==0);
        }
    }
    private static void duplicateHeader(File scratch)throws Exception{
        int port=port();Original original=new Original();try(MeshRentalLocalGateway server=new MeshRentalLocalGateway("session_original",policy(port),FIXTURE.get().context(),original);Socket socket=socket(port)){
            socket.setSoTimeout(5000);socket.getOutputStream().write(("GET "+BASE+"/invocations/invoke_original HTTP/1.1\r\nHost: 127.0.0.1:"+port+"\r\nAuthorization: Bearer synthetic.original.token\r\nAuthorization: Bearer other\r\n\r\n").getBytes(StandardCharsets.US_ASCII));socket.getOutputStream().flush();status(read(socket),400);require(original.statuses.get()==0);
        }
    }
}
