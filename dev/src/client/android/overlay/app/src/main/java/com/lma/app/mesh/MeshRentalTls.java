package com.lma.app.mesh;

import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.AtomicFile;
import org.json.JSONObject;
import javax.net.ssl.*;
import javax.security.auth.x500.X500Principal;
import java.io.File;
import java.io.IOException;
import java.math.BigInteger;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.security.*;
import java.security.cert.X509Certificate;
import java.security.spec.ECGenParameterSpec;
import java.util.*;

/** Independently initialized app-UID local server identity. Never receives
 * buyer tokens, discovers trust over the data socket or exports its private key.
 * Not hardware attestation or confidentiality from the device owner. */
public final class MeshRentalTls implements AutoCloseable {
    private static final String PROFILE="P11_ANDROID_RENTAL_LOCAL_TLS_1";
    private final MeshJournalGuard guard;
    private final String fingerprint;
    private final SSLContext context;
    private volatile boolean closed;
    public MeshRentalTls(File noBackup,boolean initialize)throws Exception{
        File root=new File(noBackup,"share-mesh-rental-tls");
        if(Files.isSymbolicLink(root.toPath())||!root.getCanonicalFile().equals(new File(noBackup.getCanonicalFile(),root.getName())))throw MeshRentalCodec.reject();
        boolean freshRoot=!Files.exists(root.toPath(),LinkOption.NOFOLLOW_LINKS);if(freshRoot&&!initialize)throw new IOException("MESH_RENTAL_TLS_NOT_INITIALIZED");Files.createDirectories(root.toPath());guard=MeshJournalGuard.acquire(root);
        try{
            for(String name:new String[]{"identity.json.new","identity.json.bak"})if(new File(root,name).exists())throw new IOException("MESH_RENTAL_TLS_UNKNOWN_COMMIT");
            File identityFile=new File(root,"identity.json");if(Files.isSymbolicLink(identityFile.toPath())||!identityFile.getCanonicalFile().getParentFile().equals(root.getCanonicalFile()))throw MeshRentalCodec.reject();
            AtomicFile record=new AtomicFile(identityFile);KeyStore store=KeyStore.getInstance("AndroidKeyStore");store.load(null);
            JSONObject value;
            if(!record.getBaseFile().exists()){
                String[] names=root.list();if(!freshRoot||!initialize||names==null||Arrays.stream(names).anyMatch(n->!n.equals("owner.lock")))throw new IOException("MESH_RENTAL_TLS_UNKNOWN_ROOT");
                String id=UUID.randomUUID().toString().replace("-",""),alias="p11_rental_tls_"+id;
                value=new JSONObject().put("profile_id",PROFILE).put("installation_id",id).put("state","CREATING").put("certificate_sha256","");
                MeshDeviceIdentity.write(record,value.toString().getBytes(StandardCharsets.UTF_8));
                if(store.containsAlias(alias))throw new IOException("MESH_RENTAL_TLS_KEY_EXISTS");
                long now=System.currentTimeMillis();KeyPairGenerator generator=KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC,"AndroidKeyStore");
                generator.initialize(new KeyGenParameterSpec.Builder(alias,KeyProperties.PURPOSE_SIGN|KeyProperties.PURPOSE_VERIFY).setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1")).setDigests(KeyProperties.DIGEST_SHA256).setCertificateSubject(new X500Principal("CN=Token Share Mesh local rental")).setCertificateSerialNumber(new BigInteger(128,new SecureRandom()).setBit(0)).setCertificateNotBefore(new Date(now-86400000L)).setCertificateNotAfter(new Date(now+366L*86400000L)).setUserAuthenticationRequired(false).build());generator.generateKeyPair();
                X509Certificate certificate=certificate(store,alias);value.put("state","READY").put("certificate_sha256",hash(certificate.getEncoded()));MeshDeviceIdentity.write(record,value.toString().getBytes(StandardCharsets.UTF_8));
            }
            value=MeshJson.parse(MeshDeviceIdentity.read(record,4096),4096);MeshRentalCodec.fields(value,"profile_id","installation_id","state","certificate_sha256");
            String id=MeshJson.string(value,"installation_id");if(!PROFILE.equals(value.getString("profile_id"))||!id.matches("[a-f0-9]{32}")||!"READY".equals(value.getString("state")))throw new IOException("MESH_RENTAL_TLS_UNKNOWN_IDENTITY");
            final String alias="p11_rental_tls_"+id;final X509Certificate certificate=certificate(store,alias);fingerprint=hash(certificate.getEncoded());
            if(!fingerprint.equals(MeshRentalCodec.hash(value,"certificate_sha256")))throw new IOException("MESH_RENTAL_TLS_IDENTITY_CHANGED");certificate.checkValidity();
            Key key=store.getKey(alias,null);if(!(key instanceof PrivateKey)||!"EC".equals(key.getAlgorithm()))throw new IOException("MESH_RENTAL_TLS_KEY_LOST");final PrivateKey privateKey=(PrivateKey)key;
            X509ExtendedKeyManager manager=new X509ExtendedKeyManager(){
                public String[] getClientAliases(String type,Principal[] issuers){return null;}
                public String chooseClientAlias(String[] types,Principal[] issuers,Socket socket){return null;}
                public String[] getServerAliases(String type,Principal[] issuers){return supports(type)?new String[]{alias}:null;}
                private boolean supports(String type){return type!=null&&type.startsWith("EC");}
                public String chooseServerAlias(String type,Principal[] issuers,Socket socket){return supports(type)?alias:null;}
                @Override public String chooseEngineServerAlias(String type,Principal[] issuers,SSLEngine engine){return supports(type)?alias:null;}
                public X509Certificate[] getCertificateChain(String selected){return alias.equals(selected)?new X509Certificate[]{certificate}:null;}
                public PrivateKey getPrivateKey(String selected){return alias.equals(selected)?privateKey:null;}
            };
            context=SSLContext.getInstance("TLS");context.init(new KeyManager[]{manager},null,new SecureRandom());
        }catch(Exception failure){guard.close();throw failure;}
    }
    private static X509Certificate certificate(KeyStore store,String alias)throws Exception{java.security.cert.Certificate value=store.getCertificate(alias);if(!(value instanceof X509Certificate))throw new IOException("MESH_RENTAL_TLS_CERTIFICATE_LOST");return (X509Certificate)value;}
    public static String hash(byte[] value)throws Exception{StringBuilder b=new StringBuilder();for(byte x:MessageDigest.getInstance("SHA-256").digest(value))b.append(String.format(Locale.ROOT,"%02x",x&255));return b.toString();}
    public String fingerprint()throws Exception{if(closed)throw MeshRentalCodec.reject();return fingerprint;}
    public SSLContext context()throws Exception{if(closed)throw MeshRentalCodec.reject();return context;}
    public void matches(MeshRentalIngressPolicy policy)throws Exception{if(policy==null||!fingerprint().equals(policy.certificateSha256))throw new IOException("MESH_RENTAL_TLS_APPROVAL_MISMATCH");}
    /** Independent provisioned certificate pin, checked during handshake before
     * an Authorization header or result key can be written on the socket. */
    public static SSLContext clientContext(String fingerprint)throws Exception{
        if(fingerprint==null||!fingerprint.matches("[a-f0-9]{64}"))throw MeshRentalCodec.reject();final byte[] expected=new byte[32];for(int i=0;i<32;i++)expected[i]=(byte)Integer.parseInt(fingerprint.substring(i*2,i*2+2),16);
        X509TrustManager trust=new X509TrustManager(){
            public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
            public void checkClientTrusted(X509Certificate[] chain,String auth)throws java.security.cert.CertificateException{throw new java.security.cert.CertificateException("Client certificate not used");}
            public void checkServerTrusted(X509Certificate[] chain,String auth)throws java.security.cert.CertificateException{
                try{if(chain==null||chain.length!=1)throw new IOException("Original local certificate required");chain[0].checkValidity();if(!MessageDigest.isEqual(expected,MessageDigest.getInstance("SHA-256").digest(chain[0].getEncoded())))throw new IOException("Original local certificate changed");}
                catch(Exception rejected){throw new java.security.cert.CertificateException("Original local certificate pin rejected");}
            }
        };SSLContext c=SSLContext.getInstance("TLS");c.init(new KeyManager[0],new TrustManager[]{trust},new SecureRandom());return c;
    }
    public static void modern(SSLSocket socket)throws Exception{
        java.util.List<String> protocols=new ArrayList<>();for(String p:socket.getSupportedProtocols())if(p.equals("TLSv1.3")||p.equals("TLSv1.2"))protocols.add(p);if(protocols.isEmpty())throw new IOException("MESH_RENTAL_TLS_UNAVAILABLE");socket.setEnabledProtocols(protocols.toArray(new String[0]));socket.setUseClientMode(true);
    }
    @Override public synchronized void close()throws Exception{if(closed)return;guard.close();closed=true;}
}
