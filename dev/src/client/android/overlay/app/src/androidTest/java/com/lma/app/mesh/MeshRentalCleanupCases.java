package com.lma.app.mesh;

// SOURCE_ONLY / NOT_EXECUTED. Real Android journal/Keystore and loopback HTTP
// fixtures use synthetic cleanup observations. No engine, funds or proof of
// independent physical cleanup is produced by these definitions.
import android.util.AtomicFile;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicInteger;

public final class MeshRentalCleanupCases {
    private interface Case{void run(File root)throws Exception;}
    private interface Failing{void run()throws Exception;}
    private static void require(boolean value)throws Exception{if(!value)throw new IOException("ANDROID_RENTAL_CLEANUP_ASSERTION");}
    private static void rejected(Failing action)throws Exception{boolean failed=false;try{action.run();}catch(Exception expected){failed=true;}require(failed);}
    private static byte[] bytes(String text){return text.getBytes(StandardCharsets.UTF_8);}
    private static String hash(char c){char[] raw=new char[64];Arrays.fill(raw,c);return new String(raw);}
    public static void run(File root,JSONArray rows)throws Exception{
        item(root,rows,"ACR-001",MeshRentalCleanupCases::fixedMessageAndWire);
        item(root,rows,"ACR-002",MeshRentalCleanupCases::allScopeBound);
        item(root,rows,"ACR-003",MeshRentalCleanupCases::strictReceipt);
        item(root,rows,"ACR-004",MeshRentalCleanupCases::encryptedOriginalReopen);
        item(root,rows,"ACR-005",MeshRentalCleanupCases::rejectedVersionChain);
        item(root,rows,"ACR-006",MeshRentalCleanupCases::historyNotNextOwner);
        item(root,rows,"ACR-007",MeshRentalCleanupCases::onlyLocalCleaned);
        item(root,rows,"ACR-008",MeshRentalCleanupCases::lostReplyOriginalNetwork);
        item(root,rows,"ACR-009",MeshRentalCleanupCases::closeCancelsAndJoins);
        item(root,rows,"ACR-010",MeshRentalCleanupCases::legacyScopeUnavailable);
        item(root,rows,"ACR-011",MeshRentalCleanupCases::capacityRetainsHealthyJournal);
        item(root,rows,"ACR-012",MeshRentalCleanupCases::sameSessionCannotReadmit);
        item(root,rows,"ACR-013",MeshRentalCleanupCases::immutableTerminalReceipt);
        item(root,rows,"ACR-014",MeshRentalCleanupCases::invalidContextAndUnknownJournal);
        item(root,rows,"ACR-015",MeshRentalCleanupCases::reservedReceiptSpace);
        item(root,rows,"ACR-016",MeshRentalCleanupCases::retryUnknownUsesOriginalReport);
    }
    private static void item(File root,JSONArray rows,String id,Case action)throws Exception{
        File scratch=new File(root,id);Files.createDirectory(scratch.toPath());
        try{action.run(scratch);rows.put(new JSONObject().put("id",id).put("status","PASS"));}
        catch(Exception failure){rows.put(new JSONObject().put("id",id).put("status","FAIL"));throw failure;}
        finally{
            java.security.KeyStore keys=java.security.KeyStore.getInstance("AndroidKeyStore");keys.load(null);
            for(String folder:new String[]{"share-mesh-rental","share-mesh-identity"}){File record=new File(scratch,folder+"/anchor.json");if(record.isFile()){JSONObject anchor=MeshJson.parse(Files.readAllBytes(record.toPath()),4096);String id=MeshJson.string(anchor,"share-mesh-rental".equals(folder)?"installation_id":"installation");if(!id.matches("[a-f0-9]{32}"))throw new IOException("FIXTURE_IDENTITY_SCOPE");keys.deleteEntry("p11_mesh_"+id);}}
        }
    }
    private static final class Fixture implements AutoCloseable {
        final File root;final MeshDeviceIdentity identity;final JSONObject config;final MeshRentalPreparation p;final String local;
        MeshRentalStore store;MeshRentalPreparation current;String currentLocal;
        Fixture(File root,String origin,boolean clean)throws Exception{
            this.root=root;identity=new MeshDeviceIdentity(root,true);config=MeshRentalBoundaryCases.cleanupApproval(identity.publicKey());config.put("control_origin",origin);
            p=new MeshRentalPreparation(bytes(config.toString()),identity.publicKey());store=new MeshRentalStore(root,true);store.approve(bytes(config.toString()),identity.publicKey());local=store.reserve(p,7);current=p;currentLocal=local;if(clean)clean();
        }
        Fixture(File root)throws Exception{this(root,"http://127.0.0.1:1",true);}
        void clean()throws Exception{store.stopping(current,currentLocal);store.cleaned(current,currentLocal,hash('c'));}
        JSONObject binding()throws Exception{return store.cleanupOriginal(p.session,local).getJSONObject("cleanup_binding");}
        byte[] body(long version)throws Exception{return body(p,version);}
        byte[] body(MeshRentalPreparation original,long version)throws Exception{return MeshRentalCleanup.requestBytes(MeshRentalCleanup.sign(identity,MeshRentalCleanup.scope(original),version,hash('c')));}
        void reopen()throws Exception{store.close();store=new MeshRentalStore(root,false);}
        MeshRentalPreparation next()throws Exception{return next(1);}
        MeshRentalPreparation next(int number)throws Exception{
            JSONObject next=MeshJson.copy(config),m=MeshJson.parse(bytes(config.getString("original_manifest_utf8")),16384);m.put("session_id",number==1?"session_next":"session_next_"+number).put("resource_lock_generation",Long.toString(3L+number));String raw=m.toString();next.put("original_manifest_utf8",raw).put("manifest_hash",MeshJournal.sha(bytes(raw)));
            current=new MeshRentalPreparation(bytes(next.toString()),identity.publicKey());store.approve(bytes(next.toString()),identity.publicKey());currentLocal=store.reserve(current,7);return current;
        }
        @Override public void close()throws Exception{try{if(store.held())clean();store.close();}finally{identity.close();}}
    }
    private static JSONObject receipt(JSONObject binding,byte[] body,String state)throws Exception{
        JSONObject scope=binding.getJSONObject("scope"),assertion=MeshRentalCleanup.verifyBody(body,binding);long version=assertion.getLong("expected_version")+("PENDING".equals(state)?1:2);
        JSONObject session=new JSONObject();for(String name:new String[]{"session_id","order_id","seller_id","device_id","environment_revision"})session.put(name,scope.get(name));
        session.put("version",version).put("state","CONFIRMED".equals(state)?"CLOSED":"REJECTED".equals(state)?"QUARANTINED":"CLEANING").put("confirmed_budget_fen",500).put("cleanup_state","CONFIRMED".equals(state)?"ACKED":"REJECTED".equals(state)?"FAILED":"PENDING");
        JSONObject result=new JSONObject().put("profile_id",MeshRentalCleanup.RECEIPT).put("report_id","report_original_"+assertion.getLong("expected_version")).put("scope",scope).put("session",session).put("verification_state",state).put("cleanup_manifest_hash",assertion.getString("cleanup_manifest_hash")).put("report_digest",MeshJournal.sha(body)).put("reported_at","2026-12-02T01:00:00Z").put("physical_released","CONFIRMED".equals(state)).put("budget_released",false);
        if(!"PENDING".equals(state))result.put("decision_id","decision_original_"+assertion.getLong("expected_version"));return result;
    }
    private static void fixedMessageAndWire(File root)throws Exception{try(Fixture f=new Fixture(root)){
        JSONObject scope=MeshRentalCleanup.scope(f.p),in=MeshRentalCleanup.sign(f.identity,scope,9,hash('c'));byte[] body=MeshRentalCleanup.requestBytes(in);
        String expected=MeshRentalCleanup.SIGNATURE+"\n"+f.p.session+"\n"+f.p.order+"\n"+f.p.buyer+"\n"+f.p.seller+"\n"+f.p.device+"\n"+f.p.resource+"\n3\n"+f.p.manifest().getString("environment_revision")+"\n"+f.p.manifest().getString("kernel_environment_digest")+"\n"+f.p.manifestHash+"\n9\nWORK_STOPPED\nTOKENS_REVOKED\nWORKSPACE_CLEARED\n"+hash('c')+"\n";
        require(Arrays.equals(MeshRentalCleanup.message(scope,in),expected.getBytes(StandardCharsets.US_ASCII)));
        String wire="{\"expected_version\":9,\"resource_lock_generation\":\"3\",\"work_stopped\":true,\"tokens_revoked\":true,\"workspace_cleared\":true,\"cleanup_manifest_hash\":\""+hash('c')+"\",\"signature_profile_id\":\""+MeshRentalCleanup.SIGNATURE+"\",\"signature\":\""+in.getString("signature")+"\"}";
        require(Arrays.equals(body,wire.getBytes(StandardCharsets.US_ASCII)));require(Arrays.equals(body,f.body(9)));MeshRentalCleanup.verifyBody(body,f.binding());
    }}
    private static void allScopeBound(File root)throws Exception{try(Fixture f=new Fixture(root)){
        byte[] body=f.body(9);JSONObject binding=f.binding();
        for(String field:new String[]{"session_id","order_id","buyer_id","seller_id","device_id","resource_id","resource_lock_generation","environment_revision","kernel_environment_digest","execution_manifest_hash"}){
            JSONObject changed=MeshJson.copy(binding);changed.getJSONObject("scope").put(field,field.endsWith("digest")||field.endsWith("hash")?hash('f'):"resource_lock_generation".equals(field)?"4":"other_original");rejected(()->MeshRentalCleanup.verifyBody(body,changed));
        }
        for(String field:new String[]{"expected_version","work_stopped","tokens_revoked","workspace_cleared","cleanup_manifest_hash"}){JSONObject in=MeshJson.parse(body,4096);in.put(field,"expected_version".equals(field)?10:field.endsWith("hash")?hash('d'):false);rejected(()->MeshRentalCleanup.verifyBody(MeshRentalCleanup.requestBytes(in),binding));}
    }}
    private static void strictReceipt(File root)throws Exception{try(Fixture f=new Fixture(root)){
        byte[] body=f.body(9);JSONObject binding=f.binding(),pending=receipt(binding,body,"PENDING");MeshRentalCleanup.receipt(bytes(pending.toString()),binding,body);
        for(String field:new String[]{"budget_released","physical_released","report_digest","scope","reported_at"}){JSONObject changed=MeshJson.copy(pending);changed.remove(field);rejected(()->MeshRentalCleanup.receipt(bytes(changed.toString()),binding,body));}
        JSONObject changed=MeshJson.copy(pending);changed.put("budget_released",true);rejected(()->MeshRentalCleanup.receipt(bytes(changed.toString()),binding,body));JSONObject physical=MeshJson.copy(pending);physical.put("physical_released",true);rejected(()->MeshRentalCleanup.receipt(bytes(physical.toString()),binding,body));
        JSONObject usage=MeshJson.copy(pending);usage.getJSONObject("session").put("verified_available_ms",0);rejected(()->MeshRentalCleanup.receipt(bytes(usage.toString()),binding,body));
        String duplicate=pending.toString().replace("\"budget_released\":false","\"budget_released\":false,\"budget_released\":false");rejected(()->MeshRentalCleanup.receipt(bytes(duplicate),binding,body));
    }}
    private static void encryptedOriginalReopen(File root)throws Exception{try(Fixture f=new Fixture(root)){
        byte[] body=f.body(9);f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false);JSONObject record=f.store.cleanupReport(f.p.session,f.local);require(record.getString("original_receipt_utf8").isEmpty());
        byte[] disk=Files.readAllBytes(new File(root,"share-mesh-rental/state.aead").toPath());String ciphertext=new String(disk,StandardCharsets.ISO_8859_1);require(!ciphertext.contains(new String(body,StandardCharsets.US_ASCII))&&!ciphertext.contains("cleanup_original"));
        f.reopen();JSONObject restored=f.store.cleanupReport(f.p.session,f.local);require(Arrays.equals(body,MeshRentalCodec.ascii(restored.getString("original_body_utf8")))&&"cleanup_original".equals(restored.getString("original_key")));
        rejected(()->f.store.saveCleanupReport(f.p.session,f.local,"cleanup_other",body,false));require(!f.store.held());
    }}
    private static void rejectedVersionChain(File root)throws Exception{try(Fixture f=new Fixture(root)){
        byte[] body=f.body(9);f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false);JSONObject rejected=receipt(f.binding(),body,"REJECTED");f.store.saveCleanupReceipt(f.p.session,f.local,"cleanup_original",body,bytes(rejected.toString()));
        byte[] stale=f.body(10);rejected(()->f.store.saveCleanupReport(f.p.session,f.local,"cleanup_stale",stale,true));
        byte[] next=f.body(11);f.store.saveCleanupReport(f.p.session,f.local,"cleanup_next",next,true);f.reopen();JSONObject owner=f.store.cleanupOriginal(f.p.session,f.local);require(owner.getJSONArray("cleanup_reports").length()==2&&"cleanup_next".equals(f.store.cleanupReport(f.p.session,f.local).getString("original_key")));
    }}
    private static void historyNotNextOwner(File root)throws Exception{try(Fixture f=new Fixture(root)){
        byte[] body=f.body(9);JSONObject binding=f.binding();f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false);f.config.put("control_origin","http://127.0.0.1:2");f.next();require(f.store.held());
        require(f.store.cleanupOriginal(f.p.session,f.local).getJSONObject("cleanup_binding").getJSONObject("transport").getString("control_origin").equals("http://127.0.0.1:1"));
        f.store.saveCleanupReceipt(f.p.session,f.local,"cleanup_original",body,bytes(receipt(binding,body,"CONFIRMED").toString()));
        require(f.store.held()&&"session_next".equals(f.store.snapshot().getString("session_id")));require(f.store.cleanupOriginal(f.p.session,f.local).getString("phase").equals("CLEANED"));
    }}
    private static void onlyLocalCleaned(File root)throws Exception{try(Fixture f=new Fixture(root,"http://127.0.0.1:1",false)){
        byte[] body=f.body(9);rejected(()->f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false));require(f.store.held());f.clean();f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false);
    }}
    private interface Handler{void handle(Socket socket,Request request)throws Exception;}
    private static final class Request{
        String method,path;final Map<String,String> headers=new HashMap<>();byte[] body;
    }
    private static final class Wire implements AutoCloseable{
        final ServerSocket server=new ServerSocket(0,3,InetAddress.getByName("127.0.0.1"));final Thread worker;
        volatile Socket active;volatile boolean closed;volatile Exception failure;volatile Handler handler;
        final CountDownLatch release=new CountDownLatch(1);
        Wire()throws Exception{worker=new Thread(()->{try{while(!closed){try(Socket socket=server.accept()){active=socket;socket.setSoTimeout(5000);Request request=read(socket);if(handler==null)throw new IOException("TEST_HANDLER_MISSING");handler.handle(socket,request);}finally{active=null;}}}catch(Exception e){if(!closed)failure=e;}},"Mesh-cleanup-test-server");worker.start();}
        String origin(){return "http://127.0.0.1:"+server.getLocalPort();}
        private Request read(Socket socket)throws Exception{
            InputStream in=socket.getInputStream();ByteArrayOutputStream out=new ByteArrayOutputStream();int end=0;
            while(end!=4){int c=in.read();if(c<0||out.size()>=16384)throw new IOException("TEST_HEADER_LIMIT");out.write(c);end=(end==0||end==2)?(c=='\r'?end+1:0):(c=='\n'?end+1:0);}
            String[] lines=out.toString("US-ASCII").split("\r\n");String[] first=lines[0].split(" ");Request request=new Request();request.method=first[0];request.path=first[1];
            for(int i=1;i<lines.length;i++){int colon=lines[i].indexOf(':');if(colon<1)throw new IOException("TEST_HEADER");String name=lines[i].substring(0,colon).toLowerCase(Locale.ROOT),value=lines[i].substring(colon+1).trim();if(request.headers.put(name,value)!=null)throw new IOException("TEST_DUPLICATE_HEADER");}
            int count=Integer.parseInt(request.headers.getOrDefault("content-length","0"));if(count<0||count>4096)throw new IOException("TEST_BODY_LIMIT");request.body=new byte[count];for(int at=0;at<count;){int n=in.read(request.body,at,count-at);if(n<1)throw new IOException("TEST_BODY_TRUNCATED");at+=n;}return request;
        }
        @Override public void close()throws Exception{closed=true;release.countDown();server.close();Socket socket=active;if(socket!=null)socket.close();worker.join(8000);require(!worker.isAlive());if(failure!=null)throw failure;}
    }
    private static void response(Socket socket,JSONObject value)throws Exception{
        byte[] body=bytes(value.toString());OutputStream out=socket.getOutputStream();out.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: "+body.length+"\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.US_ASCII));out.write(body);out.flush();
    }
    private static JSONObject context(JSONObject binding,long version)throws Exception{return new JSONObject().put("profile_id",MeshRentalCleanup.CONTEXT).put("scope",binding.getJSONObject("scope")).put("session_version",version).put("state",version==9?"STOPPING":"QUARANTINED").put("cleanup_state",version==9?"PENDING":"FAILED").put("stopped_at","2026-12-02T01:00:00Z");}
    private static void lostReplyOriginalNetwork(File root)throws Exception{try(Wire wire=new Wire();Fixture f=new Fixture(root,wire.origin(),true)){
        JSONObject binding=f.binding();AtomicInteger contexts=new AtomicInteger(),posts=new AtomicInteger(),gets=new AtomicInteger();List<String> proofs=Collections.synchronizedList(new ArrayList<>());List<byte[]> bodies=Collections.synchronizedList(new ArrayList<>());List<String> keys=Collections.synchronizedList(new ArrayList<>());
        wire.handler=(socket,request)->{
            require(request.headers.get("authorization").startsWith("Bearer p11d."));
            if(request.path.endsWith("/cleanup-context")){contexts.incrementAndGet();response(socket,context(binding,9));}
            else if("POST".equals(request.method)){
                MeshRentalCleanup.verifyBody(request.body,binding);JSONObject saved=f.store.cleanupReport(f.p.session,f.local);require(Arrays.equals(request.body,MeshRentalCodec.ascii(saved.getString("original_body_utf8")))&&saved.getString("original_key").equals(request.headers.get("idempotency-key")));
                bodies.add(request.body.clone());keys.add(request.headers.get("idempotency-key"));proofs.add(request.headers.get("authorization"));
                if(posts.incrementAndGet()==1){byte[] body=bytes(receipt(binding,request.body,"PENDING").toString());OutputStream out=socket.getOutputStream();out.write(("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: "+body.length+"\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.US_ASCII));out.write(body,0,5);out.flush();}
                else response(socket,receipt(binding,request.body,"PENDING"));
            }else{gets.incrementAndGet();response(socket,receipt(binding,bodies.get(0),"CONFIRMED"));}
        };
        try(MeshRentalCleanupReporter reporter=new MeshRentalCleanupReporter(f.store,f.identity)){rejected(()->reporter.report(f.p.session,f.local,false));}
        f.reopen();try(MeshRentalCleanupReporter reporter=new MeshRentalCleanupReporter(f.store,f.identity)){require("PENDING".equals(reporter.report(f.p.session,f.local,false).getString("verification_state")));require("CONFIRMED".equals(reporter.report(f.p.session,f.local,false).getString("verification_state")));}
        require(contexts.get()==1&&posts.get()==2&&gets.get()==1&&Arrays.equals(bodies.get(0),bodies.get(1))&&keys.get(0).equals(keys.get(1))&&!proofs.get(0).equals(proofs.get(1)));require(!f.store.held());
    }}
    private static void closeCancelsAndJoins(File root)throws Exception{try(Wire wire=new Wire();Fixture f=new Fixture(root,wire.origin(),true)){
        JSONObject binding=f.binding();CountDownLatch entered=new CountDownLatch(1);
        wire.handler=(socket,request)->{if(request.path.endsWith("/cleanup-context"))response(socket,context(binding,9));else{entered.countDown();require(wire.release.await(8,TimeUnit.SECONDS));}};
        MeshRentalCleanupReporter reporter=new MeshRentalCleanupReporter(f.store,f.identity);ExecutorService worker=Executors.newSingleThreadExecutor();
        try{Future<?> running=worker.submit(()->{try{rejected(()->reporter.report(f.p.session,f.local,false));}catch(Exception e){throw new RuntimeException(e);}});require(entered.await(4,TimeUnit.SECONDS));reporter.close();running.get(4,TimeUnit.SECONDS);require(!reporter.busy()&&f.store.cleanupReport(f.p.session,f.local).getString("original_receipt_utf8").isEmpty());rejected(()->reporter.recoverOne());}
        finally{reporter.beginClose();wire.release.countDown();reporter.close();worker.shutdownNow();require(worker.awaitTermination(5,TimeUnit.SECONDS));}
    }}
    private static void rewriteLegacy(File root,boolean duplicate)throws Exception{
        File directory=new File(root,"share-mesh-rental");JSONObject anchor=MeshJson.parse(Files.readAllBytes(new File(directory,"anchor.json").toPath()),4096);String id=anchor.getString("installation_id");MeshKeystore key=new MeshKeystore("p11_mesh_"+id);byte[] aad=("P11_ANDROID_RENTAL_STORE_1\n"+id+"\n").getBytes(StandardCharsets.US_ASCII),clear=key.open(Files.readAllBytes(new File(directory,"state.aead").toPath()),aad);
        try{JSONObject state=MeshJson.parse(clear,131072);state.getJSONObject("owner").remove("cleanup_binding");if(duplicate)state.getJSONObject("owner").put("cleanup_reports",JSONObject.NULL);MeshDeviceIdentity.write(new AtomicFile(new File(directory,"state.aead")),key.seal(bytes(state.toString()),aad));}finally{Arrays.fill(clear,(byte)0);Arrays.fill(aad,(byte)0);}
    }
    private static void legacyScopeUnavailable(File root)throws Exception{try(Fixture f=new Fixture(root)){
        f.store.close();rewriteLegacy(root,false);f.store=new MeshRentalStore(root,false);require(!f.store.held());rejected(()->f.store.cleanupOriginal(f.p.session,f.local));
        try(MeshRentalCleanupReporter reporter=new MeshRentalCleanupReporter(f.store,f.identity)){JSONObject result=reporter.recoverOne();require(!result.getBoolean("processed")&&result.getInt("legacy_scope_unavailable")==1);}
    }}
    private static void capacityRetainsHealthyJournal(File root)throws Exception{try(Fixture f=new Fixture(root)){
        for(int i=0;i<4;i++){long version=9+2L*i;byte[] body=f.body(version);String key="cleanup_original_"+i;f.store.saveCleanupReport(f.p.session,f.local,key,body,i>0);f.store.saveCleanupReceipt(f.p.session,f.local,key,body,bytes(receipt(f.binding(),body,"REJECTED").toString()));}
        byte[] excess=f.body(17);rejected(()->f.store.saveCleanupReport(f.p.session,f.local,"cleanup_excess",excess,true));require(!f.store.held()&&f.store.cleanupOriginal(f.p.session,f.local).getJSONArray("cleanup_reports").length()==4);f.reopen();require(!f.store.held());
    }}
    private static void reservedReceiptSpace(File root)throws Exception{try(Fixture f=new Fixture(root)){
        List<String> sessions=new ArrayList<>(),locals=new ArrayList<>();List<byte[]> bodies=new ArrayList<>();boolean full=false;
        for(int i=0;i<5;i++){
            if(i>0){f.next(i);f.clean();}MeshRentalPreparation original=f.current;byte[] body=f.body(original,9);String key="cleanup_reserve_"+i;
            try{f.store.saveCleanupReport(original.session,f.currentLocal,key,body,false);sessions.add(original.session);locals.add(f.currentLocal);bodies.add(body);}
            catch(IOException capacity){require("MESH_RENTAL_HISTORY_LIMIT".equals(capacity.getMessage()));full=true;break;}
        }
        require(full&&sessions.size()>0&&!f.store.held());
        JSONObject owner=f.store.cleanupOriginal(sessions.get(0),locals.get(0)),binding=owner.getJSONObject("cleanup_binding");byte[] body=bodies.get(0);
        f.store.saveCleanupReceipt(sessions.get(0),locals.get(0),"cleanup_reserve_0",body,bytes(receipt(binding,body,"CONFIRMED").toString()));
        f.reopen();require(!f.store.held()&&"CONFIRMED".equals(f.store.cleanupSummary().getJSONArray("items").getJSONObject(0).getString("verification_state")));
    }}
    private static void retryUnknownUsesOriginalReport(File root)throws Exception{try(Wire wire=new Wire();Fixture f=new Fixture(root,wire.origin(),true)){
        byte[] first=f.body(9);JSONObject binding=f.binding();f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",first,false);f.store.saveCleanupReceipt(f.p.session,f.local,"cleanup_original",first,bytes(receipt(binding,first,"REJECTED").toString()));
        AtomicInteger contexts=new AtomicInteger(),posts=new AtomicInteger();List<String> keys=new ArrayList<>();List<byte[]> bodies=new ArrayList<>();
        wire.handler=(socket,request)->{if(request.path.endsWith("/cleanup-context")){contexts.incrementAndGet();response(socket,context(binding,11));}else{posts.incrementAndGet();keys.add(request.headers.get("idempotency-key"));bodies.add(request.body.clone());if(posts.get()==1){socket.getOutputStream().write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 10\r\nConnection: close\r\n\r\n{}".getBytes(StandardCharsets.US_ASCII));socket.getOutputStream().flush();}else response(socket,receipt(binding,request.body,"PENDING"));}};
        try(MeshRentalCleanupReporter reporter=new MeshRentalCleanupReporter(f.store,f.identity)){
            rejected(()->reporter.report(f.p.session,f.local,true));require("UNKNOWN".equals(f.store.cleanupSummary().getJSONArray("items").getJSONObject(0).getString("verification_state")));
            JSONObject recovered=reporter.report(f.p.session,f.local,false);require("PENDING".equals(recovered.getString("verification_state")));
        }
        require(contexts.get()==1&&posts.get()==2&&keys.get(0).equals(keys.get(1))&&Arrays.equals(bodies.get(0),bodies.get(1))&&f.store.cleanupOriginal(f.p.session,f.local).getJSONArray("cleanup_reports").length()==2);
    }}
    private static void sameSessionCannotReadmit(File root)throws Exception{try(Fixture f=new Fixture(root)){rejected(()->f.store.reserve(f.p,7));require(!f.store.held()&&f.store.snapshot().getString("local_generation").equals(f.local));}}
    private static void immutableTerminalReceipt(File root)throws Exception{try(Fixture f=new Fixture(root)){
        byte[] body=f.body(9);JSONObject binding=f.binding(),confirmed=receipt(binding,body,"CONFIRMED");f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false);f.store.saveCleanupReceipt(f.p.session,f.local,"cleanup_original",body,bytes(confirmed.toString()));
        JSONObject changed=MeshJson.copy(confirmed);changed.put("decision_id","decision_other");rejected(()->f.store.saveCleanupReceipt(f.p.session,f.local,"cleanup_original",body,bytes(changed.toString())));rejected(()->f.store.saveCleanupReceipt(f.p.session,f.local,"cleanup_original",body,bytes(receipt(binding,body,"PENDING").toString())));require(!f.store.held());
    }}
    private static void invalidContextAndUnknownJournal(File root)throws Exception{try(Fixture f=new Fixture(root)){
        JSONObject binding=f.binding(),scope=binding.getJSONObject("scope"),context=context(binding,9);require(MeshRentalCleanup.context(bytes(context.toString()),scope)==9);
        for(String phase:new String[]{"ACTIVE","PREPARING","CLEANING","CLOSED"}){JSONObject changed=MeshJson.copy(context);changed.put("state",phase);rejected(()->MeshRentalCleanup.context(bytes(changed.toString()),scope));}
        byte[] body=f.body(9);f.store.saveCleanupReport(f.p.session,f.local,"cleanup_original",body,false);f.store.close();Files.write(new File(root,"share-mesh-rental/state.aead.new").toPath(),new byte[]{1},StandardOpenOption.CREATE_NEW);rejected(()->new MeshRentalStore(root,false));Files.delete(new File(root,"share-mesh-rental/state.aead.new").toPath());f.store=new MeshRentalStore(root,false);require(f.store.cleanupReport(f.p.session,f.local).getString("original_key").equals("cleanup_original"));
    }}
}
