package com.lma.app.mesh;

// SOURCE_ONLY / NOT_EXECUTED. Physical Android metadata/Keystore and synthetic
// Ed25519 protocol fixtures. No phone inference, funds, meter or performance proof.
import android.content.Context;
import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters;
import org.bouncycastle.crypto.signers.Ed25519Signer;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.*;

public final class MeshRentalBoundaryCases {
    private interface Case{void run(File root)throws Exception;}
    private interface Failing{void run()throws Exception;}
    private static void require(boolean condition)throws Exception{if(!condition)throw new IOException("ANDROID_RENTAL_BOUNDARY_ASSERTION");}
    private static void rejected(Failing action)throws Exception{boolean failed=false;try{action.run();}catch(Exception expected){failed=true;}require(failed);}
    public void run(File root,JSONArray rows)throws Exception{
        test(root,rows,"AR-T001",this::strictJson);test(root,rows,"AR-T002",this::preparation);test(root,rows,"AR-T003",this::grantBeforeControl);test(root,rows,"AR-T004",this::signatureAndDigest);
        test(root,rows,"AR-T005",this::protectedHeader);test(root,rows,"AR-T006",this::metadataBinding);test(root,rows,"AR-T007",this::requestBeforeNetwork);test(root,rows,"AR-T008",this::duplicateWindow);
        test(root,rows,"AR-T009",this::changedControl);test(root,rows,"AR-T010",this::scope);test(root,rows,"AR-T011",this::clockRollback);test(root,rows,"AR-T012",this::unknownSave);
        test(root,rows,"AR-T013",this::rootLock);test(root,rows,"AR-T014",this::missingAndUnknown);test(root,rows,"AR-T015",this::heldOwner);test(root,rows,"AR-T016",this::requestBytes);
        test(root,rows,"AR-T017",this::invocationInbox);test(root,rows,"AR-T018",this::invocationScope);test(root,rows,"AR-T019",this::rentalResultContext);test(root,rows,"AR-T020",this::invocationCapacity);test(root,rows,"AR-T021",this::invocationResultCommit);test(root,rows,"AR-T022",this::cleanupOwnerGate);test(root,rows,"AR-T023",this::originalDataCredential);test(root,rows,"AR-T024",this::ingressApproval);test(root,rows,"AR-T025",this::cancelIntent);test(root,rows,"AR-T026",this::receiverRoundtrip);test(root,rows,"AR-T027",this::receiverRejectsMutation);test(root,rows,"AR-T028",this::receiverExclusiveAndCancel);
        test(root,rows,"ARI-001",this::inputDescriptors);test(root,rows,"ARI-002",this::inputChunks);test(root,rows,"ARI-003",this::inputOneExecution);test(root,rows,"ARI-004",this::inputMissingAndChanged);test(root,rows,"ARI-005",this::inputCancelAndReopen);test(root,rows,"ARI-006",this::inputPathConflict);test(root,rows,"ARI-009",this::referenceBindings);test(root,rows,"ARI-010",this::privateMediaInput);test(root,rows,"ARI-011",this::diskBeforeInputJournal);test(root,rows,"ARI-012",this::inputCipherScope);
    }
    private static void test(File root,JSONArray rows,String id,Case action)throws Exception{File owned=new File(root,id);Files.createDirectory(owned.toPath());try{action.run(owned);rows.put(new JSONObject().put("id",id).put("status","PASS"));}catch(Exception error){rows.put(new JSONObject().put("id",id).put("status","FAIL"));throw error;}}
    private static final class Clock implements MeshRentalAuthority.Clock{Instant wall=Instant.now().truncatedTo(ChronoUnit.SECONDS);long nano=1000000000L;public Instant wall(){return wall;}public long monotonic(){return nano;}void step(long seconds){wall=wall.plusSeconds(seconds);nano=Math.addExact(nano,Math.multiplyExact(seconds,1000000000L));}}
    static JSONObject cleanupApproval(String deviceKey)throws Exception{return new Fixture().config.put("device_public_key",deviceKey);}
    private static final class Fixture{
        final Clock clock=new Clock();final byte[] seed=new byte[32];final List<JSONObject> saved=new ArrayList<>();final String deviceKey;JSONObject config,claims,expected;
        Fixture()throws Exception{
            Arrays.fill(seed,(byte)7);byte[] other=new byte[32];Arrays.fill(other,(byte)13);deviceKey=MeshDeviceIdentity.encoded(new Ed25519PrivateKeyParameters(other,0).generatePublicKey().getEncoded());
            JSONObject m=new JSONObject().put("profile_id","P11_RENTAL_EXECUTION_MANIFEST_1").put("manifest_ref","manifest_original").put("session_id","session_original").put("order_id","order_original").put("buyer_id","buyer_original").put("seller_id","seller_original").put("device_id","device_original").put("resource_id","resource_original").put("resource_lock_generation","3").put("capability_id","capability_original").put("environment_revision","environment_original").put("kernel_environment_digest",hash('a')).put("contract_hash",hash('b')).put("service_mode","GPU_RENTAL").put("privacy_profile","STANDARD").put("engine_kind","LMA_LOCAL").put("engine_release","LMA-1.0.0-code65").put("model_digest",hash('c')).put("recipe_digest",hash('d')).put("protocol_profile_id","P11_LMA_IMAGES_NATIVE_1").put("public_spec",new JSONObject().put("workflow_id","workflow_original").put("workflow_revision",1).put("duration_ms",60000));
            JSONObject k=new JSONObject().put("bundle_id","bundle_original").put("bundle_sha256",hash('c')).put("recipe_sha256",hash('d')).put("engine_id","sdcpp").put("engine_build_sha256",hash('e')).put("backend","vulkan").put("task_type","image.generate").put("model_alias","model_original").put("operation","OPENAI_IMAGES_GENERATIONS_V1").put("maximum_width",1024).put("maximum_height",1024).put("maximum_frames",1).put("maximum_seconds",1).put("maximum_result_bytes",1048576);
            config=new JSONObject().put("profile_id",MeshRentalPreparation.PROFILE).put("control_origin","http://127.0.0.1:4188").put("allow_development_http",true).put("device_public_key",deviceKey).put("device_version",1).put("issuer_id","issuer_original").put("issuer_key_id","issuer_key").put("issuer_public_key",pin()).put("connection_ref","connection_original").put("physical_digest",hash('f')).put("prepare_until",clock.wall.plusSeconds(90).toString()).put("original_manifest_utf8",m.toString()).put("manifest_hash",MeshJournal.sha(m.toString().getBytes(StandardCharsets.UTF_8))).put("kernel",k).put("conditions",new JSONObject());
            claims=new JSONObject().put("profile_id",MeshRentalAuthority.PROFILE).put("iss","issuer_original").put("sub","buyer_original").put("aud","device_original").put("jti","grant_original").put("iat",clock.wall.getEpochSecond()).put("nbf",clock.wall.getEpochSecond()).put("exp",clock.wall.plusSeconds(120).getEpochSecond()).put("order_id","order_original").put("session_id","session_original").put("seller_id","seller_original").put("device_id","device_original").put("resource_id","resource_original").put("resource_lock_generation","3").put("terms_revision","1").put("terms_hash",hash('a')).put("environment_revision","environment_original").put("kernel_environment_digest",hash('a')).put("manifest_ref","manifest_original").put("manifest_hash",config.getString("manifest_hash")).put("scope",new JSONArray().put("INVOKE").put("EXPORT_SELF")).put("hard_deadline",clock.wall.plusSeconds(120).toString()).put("mode","GPU_RENTAL").put("privacy","STANDARD");updateExpected(token());
        }
        static String hash(char c){char[] raw=new char[64];Arrays.fill(raw,c);return new String(raw);}
        String pin(){return MeshDeviceIdentity.encoded(new Ed25519PrivateKeyParameters(seed,0).generatePublicKey().getEncoded());}
        String sign(byte[] raw){Ed25519Signer s=new Ed25519Signer();s.init(true,new Ed25519PrivateKeyParameters(seed,0));s.update(raw,0,raw.length);return MeshDeviceIdentity.encoded(s.generateSignature());}
        byte[] token()throws Exception{return token(new JSONObject().put("alg","EdDSA").put("typ","p11-rental-access+jwt").put("kid","issuer_key"));}
        byte[] token(JSONObject header)throws Exception{String text=MeshDeviceIdentity.encoded(header.toString().getBytes(StandardCharsets.UTF_8))+"."+MeshDeviceIdentity.encoded(claims.toString().getBytes(StandardCharsets.UTF_8));return(text+"."+sign(text.getBytes(StandardCharsets.US_ASCII))).getBytes(StandardCharsets.US_ASCII);}
        void updateExpected(byte[] token)throws Exception{expected=new JSONObject().put("profile_id","P11_RENTAL_GRANT_EXPECTATION_1").put("session_version",7).put("connection_ref","connection_original").put("grant_metadata",new JSONObject().put("profile_id",MeshRentalAuthority.PROFILE).put("issuer_key_id","issuer_key").put("digest",MeshJournal.sha(token)).put("safe_claims",MeshJson.copy(claims)));}
        MeshRentalPreparation preparation()throws Exception{return new MeshRentalPreparation(config.toString().getBytes(StandardCharsets.UTF_8),deviceKey);}
        MeshRentalAuthority open()throws Exception{return MeshRentalAuthority.open(preparation(),"grant_original",token(),expected,clock,a->saved.add(MeshJson.copy(a)));}
        JSONObject control(long sequence,int seconds)throws Exception{
            JSONObject c=new JSONObject().put("profile_id",MeshRentalAuthority.CONTROL).put("grant_id","grant_original").put("grant_digest",expected.getJSONObject("grant_metadata").getString("digest"));for(String name:new String[]{"order_id","session_id","seller_id","device_id","resource_id","resource_lock_generation","terms_revision","terms_hash","kernel_environment_digest","manifest_hash","hard_deadline"})c.put(name,claims.get(name));c.put("sequence",Long.toString(sequence)).put("decision","ALLOW").put("issued_at",clock.wall.toString()).put("expires_at",clock.wall.plusSeconds(seconds).toString()).put("issuer_key_id","issuer_key");return signed(c);
        }
        JSONObject signed(JSONObject c)throws Exception{StringBuilder m=new StringBuilder();for(String name:new String[]{"profile_id","grant_id","grant_digest","order_id","session_id","seller_id","device_id","resource_id","resource_lock_generation","terms_revision","terms_hash","kernel_environment_digest","manifest_hash","hard_deadline","sequence","decision","issued_at","expires_at","issuer_key_id"})m.append(c.getString(name)).append('\n');c.put("signature",sign(m.toString().getBytes(StandardCharsets.US_ASCII)));return c;}
        byte[] wire(JSONObject c){return c.toString().getBytes(StandardCharsets.UTF_8);}
    }
    private void invocationInbox(File root)throws Exception{
        Fixture f=new Fixture();MeshRentalPreparation p=f.preparation();byte[] request="{\"model\":\"model_original\",\"prompt\":\"synthetic\"}".getBytes(StandardCharsets.UTF_8),key=new byte[32];Arrays.fill(key,(byte)29);
        try(MeshRentalStore store=new MeshRentalStore(root,true)){
            store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);String local=store.reserve(p,4);
            try(MeshRentalAuthority a=MeshRentalAuthority.open(p,"grant_original",f.token(),f.expected,f.clock,v->store.window(p,local,v))){
                rejected(()->store.reserveInvocation(p,local,"invoke_original",request,key));a.request();a.accept(f.wire(f.control(1,10)));store.controlled(p,local);
                JSONObject first=store.reserveInvocation(p,local,"invoke_original",request,key);require(first.getBoolean("new_submission"));JSONObject replay=store.reserveInvocation(p,local,"invoke_original",request,key);require(!replay.getBoolean("new_submission")&&first.getString("private_directory").equals(replay.getString("private_directory")));
                byte[] changed=request.clone();changed[1]^=1;rejected(()->store.reserveInvocation(p,local,"invoke_original",changed,key));byte[] other=key.clone();other[0]^=1;rejected(()->store.reserveInvocation(p,local,"invoke_original",request,other));rejected(()->store.reserveInvocation(p,local,"invoke_other",request,key));
                store.invocationStarted(p,local,"invoke_original");store.stopping(p,local);rejected(()->store.cleaned(p,local,Fixture.hash('a')));store.invocationCleaned(p,local,"invoke_original",Fixture.hash('b'),false);require(store.held());require(!store.invocationCleanupSummary(p,local).isEmpty());a.close();store.cleaned(p,local,Fixture.hash('c'));require(!store.held());
            }
        }
        try(MeshRentalStore reopened=new MeshRentalStore(root,false)){require(!reopened.held());}
    }
    private void invocationScope(File root)throws Exception{
        Fixture f=new Fixture();MeshRentalPreparation p=f.preparation();byte[] body="{\"x\":1}".getBytes(StandardCharsets.US_ASCII),key=new byte[32];
        try(MeshRentalStore store=new MeshRentalStore(root,true)){
            store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);String local=store.reserve(p,4);
            try(MeshRentalAuthority a=MeshRentalAuthority.open(p,"grant_original",f.token(),f.expected,f.clock,v->store.window(p,local,v))){a.request();a.accept(f.wire(f.control(1,10)));store.controlled(p,local);
                store.reserveInvocation(p,local,"invoke_original",body,key);rejected(()->store.invocationStarted(p,"2","invoke_original"));rejected(()->store.invocationWorkspace(p,local,"invoke_original","work-00000000-0000-0000-0000-000000000000"));store.invocationStarted(p,local,"invoke_original");store.invocationWorkspace(p,local,"invoke_original","work-00000000-0000-0000-0000-000000000000");rejected(()->store.invocationWorkspace(p,local,"invoke_original","work-00000000-0000-0000-0000-000000000000"));rejected(()->store.invocationCleaned(p,local,"invoke_original",Fixture.hash('a'),true));store.invocationCleaned(p,local,"invoke_original",Fixture.hash('a'),false);store.stopping(p,local);a.close();store.cleaned(p,local,Fixture.hash('b'));
            }
        }
    }
    private static byte[] decodeRental(byte[] wire,byte[] original,MeshRentalPreparation p,String local,String id)throws Exception{
        java.nio.ByteBuffer input=java.nio.ByteBuffer.wrap(wire);byte[] magic=new byte[8];input.get(magic);require(Arrays.equals(magic,"MESHRES1".getBytes(StandardCharsets.US_ASCII)));int chunk=input.getInt();long size=input.getLong();byte[] prefix=new byte[8];input.get(prefix);int chunks=input.getInt();require(chunk==65536&&size>0&&size<1048576&&chunks==(size+chunk-1)/chunk);
        byte[] context=("P11_ANDROID_RENTAL_RESULT_AESGCM_1\n"+p.order+"\n"+p.session+"\n"+p.resource+"\n"+p.generation+"\n"+local+"\n"+p.manifestHash+"\n"+id+"\n").getBytes(StandardCharsets.US_ASCII);
        javax.crypto.Mac derive=javax.crypto.Mac.getInstance("HmacSHA256");derive.init(new javax.crypto.spec.SecretKeySpec(original,"HmacSHA256"));byte[] key=derive.doFinal(context);
        try(ByteArrayOutputStream clear=new ByteArrayOutputStream()){
            for(int n=0;n<chunks;n++){byte[] index=new byte[17];input.get(index);java.nio.ByteBuffer fields=java.nio.ByteBuffer.wrap(index);require(fields.getInt()==n);int count=fields.getInt();require(fields.get()==(byte)(n==chunks-1?1:0)&&fields.getLong()==size&&count==Math.min(chunk,size-clear.size()));byte[] encrypted=new byte[count+16];input.get(encrypted);javax.crypto.Cipher cipher=javax.crypto.Cipher.getInstance("AES/GCM/NoPadding");cipher.init(javax.crypto.Cipher.DECRYPT_MODE,new javax.crypto.spec.SecretKeySpec(key,"AES"),new javax.crypto.spec.GCMParameterSpec(128,java.nio.ByteBuffer.allocate(12).put(prefix).putInt(n).array()));cipher.updateAAD(context);cipher.updateAAD(index);byte[] bytes=cipher.doFinal(encrypted);try{clear.write(bytes);}finally{Arrays.fill(bytes,(byte)0);}}
            require(!input.hasRemaining()&&clear.size()==size);return clear.toByteArray();
        }finally{Arrays.fill(key,(byte)0);}
    }
    private void rentalResultContext(File root)throws Exception{
        Fixture f=new Fixture();MeshRentalPreparation p=f.preparation();byte[] plain=new byte[65536+7],key=new byte[32];new java.security.SecureRandom().nextBytes(plain);Arrays.fill(key,(byte)31);File input=new File(root,"synthetic.bin"),output=new File(root,"result.aead");Files.write(input.toPath(),plain,StandardOpenOption.CREATE_NEW);
        MeshResultCipher.Result result=MeshResultCipher.encryptRental(input,output,key,p,"1","invoke_original",()->{});byte[] wire=Files.readAllBytes(output.toPath());require(result.ciphertextBytes==wire.length&&Arrays.equals(plain,decodeRental(wire,key,p,"1","invoke_original")));rejected(()->decodeRental(wire,key,p,"1","invoke_other"));rejected(()->decodeRental(wire,key,p,"2","invoke_original"));rejected(()->MeshResultCipher.encryptRental(input,output,key,p,"1","invoke_original",()->{}));require(Arrays.equals(wire,Files.readAllBytes(output.toPath())));
        File interrupted=new File(root,"interrupted.aead");rejected(()->MeshResultCipher.encryptRental(input,interrupted,key,p,"1","invoke_original",()->{throw new IOException("CONSTRUCTED_STOP");}));require(!interrupted.exists());Arrays.fill(key,(byte)0);Arrays.fill(plain,(byte)0);
    }
    private void invocationCapacity(File root)throws Exception{
        Fixture f=new Fixture();MeshRentalPreparation p=f.preparation();byte[] body="{\"synthetic\":true}".getBytes(StandardCharsets.US_ASCII),key=new byte[32];
        try(MeshRentalStore store=new MeshRentalStore(root,true)){
            store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);String local=store.reserve(p,4);
            try(MeshRentalAuthority a=MeshRentalAuthority.open(p,"grant_original",f.token(),f.expected,f.clock,v->store.window(p,local,v))){a.request();a.accept(f.wire(f.control(1,10)));store.controlled(p,local);
                for(int i=0;i<16;i++){String id="invoke_"+i;store.reserveInvocation(p,local,id,body,key);store.invocationCleaned(p,local,id,Fixture.hash('a'),false);}
                rejected(()->store.reserveInvocation(p,local,"invoke_excess",body,key));require(!store.reserveInvocation(p,local,"invoke_0",body,key).getBoolean("new_submission"));store.stopping(p,local);a.close();store.cleaned(p,local,Fixture.hash('c'));
            }
        }
    }
    private void invocationResultCommit(File root)throws Exception{
        Fixture f=new Fixture();MeshRentalPreparation p=f.preparation();byte[] body="{\"synthetic\":true}".getBytes(StandardCharsets.US_ASCII),key=new byte[32],plain=new byte[333];Arrays.fill(key,(byte)27);
        try(MeshRentalStore store=new MeshRentalStore(root,true)){
            store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);String local=store.reserve(p,4);
            try(MeshRentalAuthority a=MeshRentalAuthority.open(p,"grant_original",f.token(),f.expected,f.clock,v->store.window(p,local,v))){a.request();a.accept(f.wire(f.control(1,10)));store.controlled(p,local);
                JSONObject row=store.reserveInvocation(p,local,"invoke_original",body,key);store.invocationStarted(p,local,"invoke_original");File input=new File(root,"plain.bin"),cipher=new File(root,row.getString("result_name"));Files.write(input.toPath(),plain,StandardOpenOption.CREATE_NEW);
                MeshResultCipher.Result result=MeshResultCipher.encryptRental(input,cipher,key,p,local,"invoke_original",()->{});store.invocationResult(p,local,"invoke_original",result);require("RESULT_WRITTEN".equals(store.invocationRecord(p,local,"invoke_original").getString("phase")));
                store.invocationCleaned(p,local,"invoke_original",Fixture.hash('a'),true);JSONObject replay=store.reserveInvocation(p,local,"invoke_original",body,key);require(!replay.getBoolean("new_submission")&&"SUCCEEDED".equals(replay.getString("phase"))&&replay.getLong("ciphertext_bytes")==cipher.length());
                store.stopping(p,local);rejected(()->store.cleaned(p,local,Fixture.hash('b')));Files.delete(cipher.toPath());store.retireInvocation(p,local,"invoke_original");a.close();store.cleaned(p,local,Fixture.hash('c'));rejected(()->store.invocationRecord(p,local,"invoke_original"));
            }
        }
    }
    private void cleanupOwnerGate(File root)throws Exception{
        com.lma.app.core.ExecutionGate gate=new com.lma.app.core.ExecutionGate();com.lma.app.core.ExecutionGate.Ticket original=gate.enqueueIfIdle("mesh_rental","bundle_original");require(original!=null);original.await(()->{});original.checkOwner();original.checkCleanupOwner();require(gate.enqueueIfIdle("chat","")==null);original.close();rejected(original::checkCleanupOwner);
        com.lma.app.core.ExecutionGate.Ticket next=gate.enqueueIfIdle("chat","");require(next!=null);try{next.await(()->{});rejected(original::checkCleanupOwner);next.checkOwner();}finally{next.close();}
    }
    private void originalDataCredential(File root)throws Exception{
        Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){
            byte[] original=f.token(),changed=original.clone();changed[changed.length-1]^=1;
            a.requireCredential(original);rejected(()->a.authenticate(original,"INVOKE"));a.request();a.accept(f.wire(f.control(1,10)));a.authenticate(original,"INVOKE");a.authenticate(original,"EXPORT_SELF");rejected(()->a.authenticate(changed,"INVOKE"));rejected(()->a.authenticate(original,"QUEUE_SELF"));a.authenticate(original,"INVOKE");f.clock.step(11);rejected(()->a.authenticate(original,"INVOKE"));
        }
    }
    private void ingressApproval(File root)throws Exception{
        Fixture f=new Fixture();require(f.preparation().ingress()==null);
        JSONObject approved=new JSONObject().put("profile_id",MeshRentalIngressPolicy.PROFILE).put("enabled",true).put("host","127.0.0.1").put("port",42345).put("certificate_sha256",Fixture.hash('b'));f.config.put("local_ingress",approved);MeshRentalIngressPolicy p=f.preparation().ingress();require(p!=null&&p.port==42345&&p.origin().equals("https://127.0.0.1:42345"));p.requestAuthority("127.0.0.1:42345","","","");
        rejected(()->p.requestAuthority("localhost:42345","","",""));rejected(()->p.requestAuthority("attacker.example","","",""));rejected(()->p.requestAuthority("127.0.0.1:42345","null","",""));rejected(()->p.requestAuthority("127.0.0.1:42345","","","s=1"));
        for(String host:new String[]{"0.0.0.0","localhost","192.168.1.2","::1"}){approved.put("host",host);rejected(f::preparation);}approved.put("host","127.0.0.1").put("port",80);rejected(f::preparation);approved.put("port",42345).put("unexpected",true);rejected(f::preparation);
    }
    private void cancelIntent(File root)throws Exception{
        Fixture f=new Fixture();MeshRentalPreparation p=f.preparation();byte[] body="{\"synthetic\":1}".getBytes(StandardCharsets.US_ASCII),key=new byte[32];
        try(MeshRentalStore store=new MeshRentalStore(root,true)){
            store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);String local=store.reserve(p,4);
            try(MeshRentalAuthority a=MeshRentalAuthority.open(p,"grant_original",f.token(),f.expected,f.clock,v->store.window(p,local,v))){a.request();a.accept(f.wire(f.control(1,10)));store.controlled(p,local);store.reserveInvocation(p,local,"invoke_original",body,key);
                require(store.cancelInvocation(p,local,"invoke_original").getBoolean("cancel_requested"));require(store.cancelInvocation(p,local,"invoke_original").getBoolean("cancel_requested"));require(store.matchInvocation(p,local,"invoke_original",body,key).getBoolean("cancel_requested"));rejected(()->store.matchInvocation(p,local,"invoke_original","{}".getBytes(StandardCharsets.US_ASCII),key));
                store.invocationCleaned(p,local,"invoke_original",Fixture.hash('a'),false);require(store.held());JSONObject prior=store.cancelInvocation(p,local,"invoke_original");require("FAILED".equals(prior.getString("phase")));store.stopping(p,local);a.close();store.cleaned(p,local,Fixture.hash('b'));
            }
        }
        try(MeshRentalStore reopened=new MeshRentalStore(root,false)){require(!reopened.held());}
    }
    private static MeshRentalResultReceiver.Scope scope(MeshRentalPreparation p,String id)throws Exception{return new MeshRentalResultReceiver.Scope(p.order,p.session,p.resource,p.generation,"1",p.manifestHash,id);}
    /** Generated boundary-domain inverse: every plaintext must survive encode /
     * receive with exact bytes, independently of the InputStream read pattern. */
    private void receiverRoundtrip(File root)throws Exception{
        Fixture fixture=new Fixture();MeshRentalPreparation p=fixture.preparation();Random random=new Random(268241L);byte[] key=new byte[32];random.nextBytes(key);
        for(int length:new int[]{1,2,31,65535,65536,65537,131089}){
            byte[] plain=new byte[length];random.nextBytes(plain);String id="invoke_"+length;File input=new File(root,"original-"+length),wire=new File(root,"wire-"+length),target=new File(root,"received-"+length);Files.write(input.toPath(),plain,StandardOpenOption.CREATE_NEW);
            MeshResultCipher.Result written=MeshResultCipher.encryptRental(input,wire,key,p,"1",id,()->{});byte[] ciphertext=Files.readAllBytes(wire.toPath());
            try(InputStream segmented=new ByteArrayInputStream(ciphertext){@Override public synchronized int read(byte[] b,int start,int maximum){return super.read(b,start,Math.min(maximum,17));}}){
                MeshRentalResultReceiver.Result read=MeshRentalResultReceiver.decode(segmented,target,scope(p,id),key,written.ciphertextBytes,written.ciphertextSha256,131089,()->{});
                require(read.plaintextBytes==length&&read.ciphertextBytes==ciphertext.length&&read.plaintextSha256.equals(MeshJournal.sha(plain))&&Arrays.equals(plain,Files.readAllBytes(target.toPath())));
            }finally{Arrays.fill(plain,(byte)0);Arrays.fill(ciphertext,(byte)0);}
        }
        Arrays.fill(key,(byte)0);
    }
    private void receiverRejectsMutation(File root)throws Exception{
        Fixture fixture=new Fixture();MeshRentalPreparation p=fixture.preparation();byte[] key=new byte[32],plain=new byte[65543];Arrays.fill(key,(byte)23);File input=new File(root,"source"),wire=new File(root,"wire");Files.write(input.toPath(),plain,StandardOpenOption.CREATE_NEW);MeshResultCipher.Result result=MeshResultCipher.encryptRental(input,wire,key,p,"1","invoke_original",()->{});byte[] original=Files.readAllBytes(wire.toPath());int attempt=0;
        for(int index:new int[]{0,8,19,31,32,36,48,49,original.length-1}){
            byte[] corrupt=original.clone();corrupt[index]^=1;File target=new File(root,"bad-"+(attempt++));String hash=MeshJournal.sha(corrupt);rejected(()->MeshRentalResultReceiver.decode(new ByteArrayInputStream(corrupt),target,scope(p,"invoke_original"),key,corrupt.length,hash,plain.length,()->{}));require(!target.exists());
        }
        File wrongScope=new File(root,"wrong-scope");rejected(()->MeshRentalResultReceiver.decode(new ByteArrayInputStream(original),wrongScope,scope(p,"invoke_other"),key,result.ciphertextBytes,result.ciphertextSha256,plain.length,()->{}));require(!wrongScope.exists());
        File truncated=new File(root,"truncated");rejected(()->MeshRentalResultReceiver.decode(new ByteArrayInputStream(Arrays.copyOf(original,original.length-1)),truncated,scope(p,"invoke_original"),key,result.ciphertextBytes,result.ciphertextSha256,plain.length,()->{}));require(!truncated.exists());
        File appended=new File(root,"appended");rejected(()->MeshRentalResultReceiver.decode(new ByteArrayInputStream(Arrays.copyOf(original,original.length+1)),appended,scope(p,"invoke_original"),key,result.ciphertextBytes,result.ciphertextSha256,plain.length,()->{}));require(!appended.exists());
    }
    private void receiverExclusiveAndCancel(File root)throws Exception{
        Fixture fixture=new Fixture();MeshRentalPreparation p=fixture.preparation();byte[] key=new byte[32],plain=new byte[4097];File input=new File(root,"source"),wire=new File(root,"wire");Files.write(input.toPath(),plain,StandardOpenOption.CREATE_NEW);MeshResultCipher.Result result=MeshResultCipher.encryptRental(input,wire,key,p,"1","invoke_original",()->{});byte[] cipher=Files.readAllBytes(wire.toPath());
        File existing=new File(root,"existing");byte[] sentinel={1,2,3};Files.write(existing.toPath(),sentinel,StandardOpenOption.CREATE_NEW);rejected(()->MeshRentalResultReceiver.decode(new ByteArrayInputStream(cipher),existing,scope(p,"invoke_original"),key,result.ciphertextBytes,result.ciphertextSha256,plain.length,()->{}));require(Arrays.equals(sentinel,Files.readAllBytes(existing.toPath())));
        File stopped=new File(root,"stopped");int[] checks={0};rejected(()->MeshRentalResultReceiver.decode(new ByteArrayInputStream(cipher),stopped,scope(p,"invoke_original"),key,result.ciphertextBytes,result.ciphertextSha256,plain.length,()->{if(++checks[0]>=5)throw new IOException("CONSTRUCTED_STOP");}));require(!stopped.exists());
    }
    private static MeshRentalInputs descriptor(byte[] body)throws Exception{return new MeshRentalInputs(new JSONArray().put(new JSONObject().put("asset_ref","asset_original").put("role","image").put("payload_sha256",MeshJournal.sha(body)).put("bytes",body.length)));}
    private static final class InputCase implements AutoCloseable {
        final File root;final Fixture f=new Fixture();final MeshRentalPreparation p;final MeshRentalStore store;final MeshRentalAuthority authority;final String local;
        final byte[] request="{\"model\":\"model_original\",\"prompt\":\"synthetic reference\",\"image\":{\"file_id\":\"asset_original\"}}".getBytes(StandardCharsets.UTF_8),key=new byte[32];
        InputCase(File root)throws Exception{this.root=root;p=f.preparation();Arrays.fill(key,(byte)41);store=new MeshRentalStore(root,true);store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);local=store.reserve(p,7);authority=MeshRentalAuthority.open(p,"grant_original",f.token(),f.expected,f.clock,a->store.window(p,local,a));authority.request();authority.accept(f.wire(f.control(1,10)));store.controlled(p,local);}
        MeshRentalInputStorage begin(byte[] original)throws Exception{store.reserveInputInvocation(p,local,"invoke_original",request,key,descriptor(original));MeshRentalInputStorage input=new MeshRentalInputStorage(root,store,p,local,"invoke_original",()->authority.check("INVOKE"));input.request(request);return input;}
        void upload(MeshRentalInputStorage storage,byte[] original)throws Exception{for(int offset=0;offset<original.length;offset+=MeshRentalInputs.CHUNK){byte[] chunk=Arrays.copyOfRange(original,offset,Math.min(original.length,offset+MeshRentalInputs.CHUNK));try{storage.chunk("asset_original",offset,chunk);}finally{Arrays.fill(chunk,(byte)0);}}}
        @Override public void close()throws Exception{
            try{
                store.stopping(p,local);authority.close();JSONObject row=store.invocationRecord(p,local,"invoke_original");
                if(row.getBoolean("path_conflict"))return;JSONObject upload=row.optJSONObject("input_upload");
                if(upload!=null){File path=new File(new File(root,"share-mesh-rental-inputs"),upload.getString("directory"));if(path.exists()){try(java.util.stream.Stream<java.nio.file.Path> files=Files.walk(path.toPath())){Iterator<java.nio.file.Path> names=files.sorted(Comparator.reverseOrder()).iterator();while(names.hasNext())Files.delete(names.next());}}}
                if(!Arrays.asList("FAILED","RETIRED").contains(row.getString("phase")))store.invocationCleaned(p,local,"invoke_original",Fixture.hash('a'),false);store.retireInvocation(p,local,"invoke_original");store.cleaned(p,local,Fixture.hash('b'));store.close();
            }finally{
                Arrays.fill(key,(byte)0);authority.close();
                // Test-only fixture disposal after assertions. Never changes the
                // retained journal fact or grants production owner cleanup.
                if(store.held()){java.lang.reflect.Field guard=MeshRentalStore.class.getDeclaredField("guard");guard.setAccessible(true);((AutoCloseable)guard.get(store)).close();}
            }
        }
    }
    private void inputDescriptors(File root)throws Exception{
        byte[] original={1,2,3};MeshRentalInputs input=descriptor(original);require(input.total==3&&input.media().size()==1&&input.encryptedBytes(10)==69);
        JSONArray one=input.descriptors();one.getJSONObject(0).put("bytes",77);require(input.total==3&&input.asset("asset_original").getLong("bytes")==3);
        rejected(()->new MeshRentalInputs(new JSONArray()));rejected(()->new MeshRentalInputs(new JSONArray().put(input.descriptors().getJSONObject(0)).put(input.descriptors().getJSONObject(0))));
        for(String field:new String[]{"asset_ref","role","payload_sha256","bytes"}){JSONObject changed=input.descriptors().getJSONObject(0);changed.remove(field);rejected(()->new MeshRentalInputs(new JSONArray().put(changed)));}
        JSONObject tooLarge=input.descriptors().getJSONObject(0).put("bytes",MeshRentalInputs.MAXIMUM_BYTES+1);rejected(()->new MeshRentalInputs(new JSONArray().put(tooLarge)));
        byte[] a=input.identity("{}".getBytes(StandardCharsets.US_ASCII)),b=input.identity("{ }".getBytes(StandardCharsets.US_ASCII));require(!Arrays.equals(a,b));
    }
    private void inputChunks(File root)throws Exception{
        byte[] original=new byte[MeshRentalInputs.CHUNK+11];new Random(268021L).nextBytes(original);
        try(InputCase c=new InputCase(root)){
            MeshRentalInputStorage storage=c.begin(original);require("INPUT_PENDING".equals(c.store.invocationRecord(c.p,c.local,"invoke_original").getString("phase")));byte[] first=Arrays.copyOf(original,MeshRentalInputs.CHUNK);storage.chunk("asset_original",0,first);storage.chunk("asset_original",0,first);
            byte[] changed=first.clone();changed[0]^=1;rejected(()->storage.chunk("asset_original",0,changed));rejected(()->storage.chunk("asset_original",1,first));
            rejected(storage::verifyAll);storage.chunk("asset_original",MeshRentalInputs.CHUNK,Arrays.copyOfRange(original,MeshRentalInputs.CHUNK,original.length));storage.verifyAll();
            try(InputStream stream=storage.asset("asset_original");ByteArrayOutputStream output=new ByteArrayOutputStream()){byte[] buffer=new byte[13];int n;while((n=stream.read(buffer))!=-1)output.write(buffer,0,n);require(Arrays.equals(original,output.toByteArray()));}
            JSONObject record=c.store.invocationRecord(c.p,c.local,"invoke_original");File dir=new File(new File(root,"share-mesh-rental-inputs"),record.getJSONObject("input_upload").getString("directory"));byte[] cipher=Files.readAllBytes(new File(dir,"asset_original-0.aead").toPath());require(cipher.length==MeshRentalInputs.CHUNK+28&&!Arrays.equals(first,Arrays.copyOf(cipher,first.length))&&Arrays.equals(c.request,storage.request()));
        }
    }
    private void inputOneExecution(File root)throws Exception{
        byte[] original={5,6,7};try(InputCase c=new InputCase(root)){
            MeshRentalInputStorage storage=c.begin(original);rejected(()->c.store.claimInputExecution(c.p,c.local,"invoke_original",c.request,c.key));c.upload(storage,original);storage.verifyAll();byte[] wrong=c.key.clone();wrong[0]^=1;rejected(()->c.store.matchInputKey(c.p,c.local,"invoke_original",wrong));rejected(()->c.store.claimInputExecution(c.p,c.local,"invoke_original","{}".getBytes(StandardCharsets.US_ASCII),c.key));
            require("RESERVED".equals(c.store.claimInputExecution(c.p,c.local,"invoke_original",storage.request(),c.key).getString("phase")));rejected(()->c.store.claimInputExecution(c.p,c.local,"invoke_original",c.request,c.key));rejected(()->storage.chunk("asset_original",0,original));c.store.invocationStarted(c.p,c.local,"invoke_original");storage.verifyAll();require(c.store.held());
        }
    }
    private void inputMissingAndChanged(File root)throws Exception{
        byte[] original=new byte[]{9,8,7};try(InputCase c=new InputCase(root)){
            MeshRentalInputStorage storage=c.begin(original);c.upload(storage,original);JSONObject record=c.store.invocationRecord(c.p,c.local,"invoke_original");File f=new File(new File(new File(root,"share-mesh-rental-inputs"),record.getJSONObject("input_upload").getString("directory")),"asset_original-0.aead");byte[] cipher=Files.readAllBytes(f.toPath());cipher[15]^=1;Files.write(f.toPath(),cipher);rejected(storage::verifyAll);Files.delete(f.toPath());rejected(()->storage.chunk("asset_original",0,original));require(c.store.invocationRecord(c.p,c.local,"invoke_original").getJSONObject("input_upload").getJSONObject("received").getLong("asset_original")==3);
        }
    }
    private void inputCancelAndReopen(File root)throws Exception{
        byte[] original={1,5,9};try(InputCase c=new InputCase(root)){
            MeshRentalInputStorage storage=c.begin(original);c.store.cancelInvocation(c.p,c.local,"invoke_original");rejected(()->storage.chunk("asset_original",0,original));rejected(()->c.store.claimInputExecution(c.p,c.local,"invoke_original",c.request,c.key));require(c.store.held());
        }
        try(MeshRentalStore reopened=new MeshRentalStore(root,false)){require(!reopened.held());}
    }
    private void inputPathConflict(File root)throws Exception{
        try(InputCase c=new InputCase(root)){byte[] original={2};JSONObject row=c.store.reserveInputInvocation(c.p,c.local,"invoke_original",c.request,c.key,descriptor(original));File directory=new File(new File(root,"share-mesh-rental-inputs"),row.getJSONObject("input_upload").getString("directory"));Files.createDirectories(directory.toPath());File sentinel=new File(directory,"unowned");Files.write(sentinel.toPath(),original,StandardOpenOption.CREATE_NEW);
            rejected(()->new MeshRentalInputStorage(root,c.store,c.p,c.local,"invoke_original",()->c.authority.check("INVOKE")));require(sentinel.isFile()&&c.store.invocationRecord(c.p,c.local,"invoke_original").getBoolean("path_conflict"));c.store.stopping(c.p,c.local);c.authority.close();rejected(()->c.store.invocationCleaned(c.p,c.local,"invoke_original",Fixture.hash('c'),false));rejected(c.store::close);
        }
    }
    private void referenceBindings(File root)throws Exception{
        MeshRentalInputs input=descriptor(new byte[]{1,2});JSONObject image=new JSONObject().put("file_id","asset_original"),request=new JSONObject().put("image",image);
        require(com.lma.app.MeshMediaRequests.references("OPENAI_IMAGES_EDITS_V1",request,input.media()).length()==1);
        require(com.lma.app.MeshMediaRequests.references("OPENAI_VIDEOS_V1",new JSONObject().put("input_reference",image),input.media()).length()==1);
        rejected(()->com.lma.app.MeshMediaRequests.references("OPENAI_IMAGES_GENERATIONS_V1",request,input.media()));
        rejected(()->com.lma.app.MeshMediaRequests.references("OPENAI_IMAGES_EDITS_V1",request,Collections.emptyList()));
        rejected(()->com.lma.app.MeshMediaRequests.references("OPENAI_IMAGES_EDITS_V1",new JSONObject().put("image",new JSONArray().put(image).put(image)),input.media()));
        rejected(()->com.lma.app.MeshMediaRequests.references("OPENAI_IMAGES_EDITS_V1",new JSONObject().put("image",new JSONObject().put("file_id","asset_original").put("url","http://untrusted.invalid")),input.media()));
        rejected(()->com.lma.app.MeshMediaRequests.references("OPENAI_IMAGES_EDITS_V1",new JSONObject().put("image","/arbitrary/path"),input.media()));
    }
    private void privateMediaInput(File root)throws Exception{
        android.graphics.Bitmap bitmap=android.graphics.Bitmap.createBitmap(2,2,android.graphics.Bitmap.Config.ARGB_8888);byte[] png;
        try(ByteArrayOutputStream encoded=new ByteArrayOutputStream()){require(bitmap.compress(android.graphics.Bitmap.CompressFormat.PNG,100,encoded));png=encoded.toByteArray();}finally{bitmap.recycle();}
        File work=new File(root,"private-work");Files.createDirectory(work.toPath());int[] opened={0},closed={0};
        com.lma.app.MeshMediaAssets assets=new com.lma.app.MeshMediaAssets(descriptor(png).media(),work,id->{require(id.equals("asset_original"));return new ByteArrayInputStream(png);},()->{},new com.lma.app.MeshMediaAssets.Ownership(){public void opened(Closeable input){opened[0]++;}public void closed(Closeable input){closed[0]++;}});
        require(opened[0]==1&&closed[0]==1&&assets.file("image").getCanonicalFile().getParentFile().equals(work.getCanonicalFile())&&Arrays.equals(png,Files.readAllBytes(assets.file("image").toPath())));
        new com.lma.app.core.InputSpec(new JSONObject().put("image",new JSONObject().put("label","Original image").put("required",true).put("mimes",new JSONArray().put("image/png")).put("maxBytes",65536).put("maxPixels",4))).validate(assets.receipts(),new JSONObject());
        rejected(()->assets.file("unknown_role"));File invalid=new File(root,"invalid-work");Files.createDirectory(invalid.toPath());
        rejected(()->new com.lma.app.MeshMediaAssets(descriptor(png).media(),invalid,id->new ByteArrayInputStream(new byte[]{1,2,3}),()->{},new com.lma.app.MeshMediaAssets.Ownership(){public void opened(Closeable input){}public void closed(Closeable input){}}));
    }
    private void diskBeforeInputJournal(File root)throws Exception{
        byte[] original={3,1,4,1,5};try(InputCase c=new InputCase(root)){
            MeshRentalInputStorage storage=c.begin(original);JSONObject row=c.store.invocationRecord(c.p,c.local,"invoke_original"),u=row.getJSONObject("input_upload");
            File block=new File(new File(new File(root,"share-mesh-rental-inputs"),u.getString("directory")),"asset_original-0.aead");byte[] first=c.store.sealInput(c.p,c.local,"invoke_original","asset:asset_original",0,original);Files.write(block.toPath(),first,StandardOpenOption.CREATE_NEW);
            require(u.getJSONObject("received").getLong("asset_original")==0);storage.chunk("asset_original",0,original);storage.verifyAll();require(Arrays.equals(first,Files.readAllBytes(block.toPath()))&&c.store.invocationRecord(c.p,c.local,"invoke_original").getJSONObject("input_upload").getJSONObject("received").getLong("asset_original")==original.length);
        }
    }
    private void inputCipherScope(File root)throws Exception{
        byte[] original={2,7,1,8};try(InputCase c=new InputCase(root)){
            MeshRentalInputStorage storage=c.begin(original);byte[] encrypted=c.store.sealInput(c.p,c.local,"invoke_original","asset:asset_original",0,original);
            require(Arrays.equals(original,c.store.openInput(c.p,c.local,"invoke_original","asset:asset_original",0,original.length,encrypted)));
            rejected(()->c.store.openInput(c.p,c.local,"invoke_other","asset:asset_original",0,original.length,encrypted));
            rejected(()->c.store.openInput(c.p,"2","invoke_original","asset:asset_original",0,original.length,encrypted));
            rejected(()->c.store.openInput(c.p,c.local,"invoke_original","asset:asset_other",0,original.length,encrypted));
            rejected(()->c.store.openInput(c.p,c.local,"invoke_original","asset:asset_original",1,original.length,encrypted));
            rejected(()->c.store.sealInput(c.p,c.local,"invoke_original","request",0,new byte[]{1}));
            c.upload(storage,original);try(InputStream source=storage.asset("asset_original")){source.close();rejected(source::read);}
        }
    }
    private void strictJson(File root)throws Exception{for(String raw:new String[]{"{\"x\":1,\"x\":2}","{\"x\":\"\\ud800\"}","{\"\\udfff\":1}"})rejected(()->MeshJson.parse(raw.getBytes(StandardCharsets.UTF_8),1024));for(String text:new String[]{"2026-12-02T00:00:60Z","2026-12-02T00:00:00.100Z","2026-12-02T00:00:00+00:00"})rejected(()->MeshRentalCodec.time(new JSONObject().put("time",text),"time"));rejected(()->MeshRentalCodec.integer(MeshJson.parse("{\"iat\":1e3}".getBytes(StandardCharsets.UTF_8),1024),"iat",0,Long.MAX_VALUE));}
    private void preparation(File root)throws Exception{Fixture f=new Fixture();f.preparation().prepareAt(f.clock.wall);JSONObject m=MeshJson.parse(f.config.getString("original_manifest_utf8").getBytes(StandardCharsets.UTF_8),16384);m.put("engine_kind","COMFYUI");f.config.put("original_manifest_utf8",m.toString()).put("manifest_hash",MeshJournal.sha(m.toString().getBytes(StandardCharsets.UTF_8)));rejected(f::preparation);}
    private void grantBeforeControl(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){rejected(()->a.check("INVOKE"));a.request();a.accept(f.wire(f.control(1,10)));a.check("INVOKE");require(f.saved.size()==3);}}
    private void signatureAndDigest(File root)throws Exception{Fixture f=new Fixture();byte[] token=f.token();token[token.length-2]=token[token.length-2]=='A'?(byte)'B':(byte)'A';rejected(()->MeshRentalAuthority.open(f.preparation(),"grant_original",token,f.expected,f.clock,v->{}));f.updateExpected(token);rejected(()->MeshRentalAuthority.open(f.preparation(),"grant_original",token,f.expected,f.clock,v->{}));}
    private void protectedHeader(File root)throws Exception{for(String algorithm:new String[]{"none","HS256"}){Fixture f=new Fixture();byte[] token=f.token(new JSONObject().put("alg",algorithm).put("typ","p11-rental-access+jwt").put("kid","issuer_key"));f.updateExpected(token);rejected(()->MeshRentalAuthority.open(f.preparation(),"grant_original",token,f.expected,f.clock,v->{}));}}
    private void metadataBinding(File root)throws Exception{for(String name:new String[]{"device_id","seller_id","session_id"}){Fixture f=new Fixture();f.claims.put(name,"other_original");byte[] token=f.token();f.updateExpected(token);rejected(()->MeshRentalAuthority.open(f.preparation(),"grant_original",token,f.expected,f.clock,v->{}));}}
    private void requestBeforeNetwork(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){JSONObject one=a.request();require("1".equals(one.getString("sequence"))&&"1".equals(f.saved.get(f.saved.size()-1).getString("requested_sequence")));require(MeshRentalCodec.same(one,a.request()));JSONObject wrong=f.control(2,10);rejected(()->a.accept(f.wire(wrong)));require("0".equals(a.snapshot().getString("accepted_sequence")));}}
    private void duplicateWindow(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){a.request();byte[] original=f.wire(f.control(1,10));a.accept(original);f.clock.step(5);a.accept(original);f.clock.step(6);rejected(()->a.check("INVOKE"));require(a.snapshot().getBoolean("stopped"));}}
    private void changedControl(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){a.request();JSONObject valid=f.control(1,10),bad=MeshJson.copy(valid);bad.put("resource_id","other_resource");f.signed(bad);rejected(()->a.accept(f.wire(bad)));require("0".equals(a.snapshot().getString("accepted_sequence")));a.accept(f.wire(valid));}}
    private void scope(File root)throws Exception{Fixture f=new Fixture();f.claims.put("scope",new JSONArray().put("EXPORT_SELF"));f.updateExpected(f.token());try(MeshRentalAuthority a=f.open()){a.request();a.accept(f.wire(f.control(1,10)));rejected(()->a.check("INVOKE"));a.check("EXPORT_SELF");}}
    private void clockRollback(File root)throws Exception{for(boolean wall:new boolean[]{false,true}){Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){a.request();a.accept(f.wire(f.control(1,10)));if(wall)f.clock.wall=f.clock.wall.minusSeconds(1);else f.clock.nano--;rejected(()->a.check("INVOKE"));require(a.snapshot().getBoolean("stopped"));}}}
    private void unknownSave(File root)throws Exception{Fixture f=new Fixture();final int[] saves={0};try(MeshRentalAuthority a=MeshRentalAuthority.open(f.preparation(),"grant_original",f.token(),f.expected,f.clock,v->{if(++saves[0]>1)throw new IOException("CONSTRUCTED_UNKNOWN_SAVE");})){rejected(a::request);rejected(()->a.check("INVOKE"));require(a.snapshot().getBoolean("stopped"));}}
    private void rootLock(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalStore store=new MeshRentalStore(root,true)){store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);rejected(()->new MeshRentalStore(root,false));byte[] disk=Files.readAllBytes(new File(root,"share-mesh-rental/state.aead").toPath());require(!new String(disk,StandardCharsets.UTF_8).contains("session_original"));}try(MeshRentalStore restored=new MeshRentalStore(root,false)){require(restored.approval(f.deviceKey).session.equals("session_original"));}}
    private void missingAndUnknown(File root)throws Exception{for(boolean missing:new boolean[]{true,false}){File target=new File(root,missing?"missing":"staging");Files.createDirectory(target.toPath());try(MeshRentalStore store=new MeshRentalStore(target,true)){require(!store.held());}File state=new File(target,"share-mesh-rental/state.aead");if(missing)Files.delete(state.toPath());else Files.write(new File(target,"share-mesh-rental/state.aead.new").toPath(),new byte[]{1},StandardOpenOption.CREATE_NEW);rejected(()->new MeshRentalStore(target,false));rejected(()->new MeshRentalStore(target,true));}}
    private void heldOwner(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalStore store=new MeshRentalStore(root,true)){store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey);MeshRentalPreparation p=f.preparation();String local=store.reserve(p,4);try{require(store.held());rejected(store::close);rejected(()->store.reserve(p,4));rejected(()->store.approve(f.config.toString().getBytes(StandardCharsets.UTF_8),f.deviceKey));rejected(()->store.stopping(p,"2"));require(!store.snapshot().getBoolean("invocation_enabled"));}finally{store.stopping(p,local);store.cleaned(p,local,Fixture.hash('a'));}require(!store.held());}}
    private void requestBytes(File root)throws Exception{Fixture f=new Fixture();try(MeshRentalAuthority a=f.open()){JSONObject r=a.request();String actual=new String(MeshRentalControlChannel.requestBytes(r),StandardCharsets.US_ASCII),expected="{\"expected_version\":7,\"grant_id\":\"grant_original\",\"grant_digest\":\""+a.digest+"\",\"resource_lock_generation\":\"3\",\"terms_revision\":\"1\",\"terms_hash\":\""+Fixture.hash('a')+"\",\"sequence\":\"1\"}";require(actual.equals(expected));}}
}
