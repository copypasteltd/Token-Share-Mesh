package com.lma.app.mesh;

import android.os.SystemClock;
import org.json.JSONArray;
import org.json.JSONObject;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.*;

/** Existing rental JWS + signed control, independent original server metadata
 * and owner approval. A valid object does not own a phone or prove billing. */
public final class MeshRentalAuthority implements AutoCloseable {
    public interface Clock { Instant wall();long monotonic(); }
    public interface Save { void commit(JSONObject anchor)throws Exception; }
    public static final Clock SYSTEM=new Clock(){public Instant wall(){return Instant.now();}public long monotonic(){return SystemClock.elapsedRealtimeNanos();}};
    public static final String PROFILE="P11_RENTAL_ACCESS_EDDSA_1",CONTROL="P11_RENTAL_CONTROL_ED25519_1";
    private static final String[] CLAIMS={"profile_id","iss","sub","aud","jti","iat","nbf","exp","order_id","session_id","seller_id","device_id","resource_id","resource_lock_generation","terms_revision","terms_hash","environment_revision","kernel_environment_digest","manifest_ref","manifest_hash","scope","hard_deadline","mode","privacy"};
    private static final String[] CONTROL_FIELDS={"profile_id","grant_id","grant_digest","order_id","session_id","seller_id","device_id","resource_id","resource_lock_generation","terms_revision","terms_hash","kernel_environment_digest","manifest_hash","hard_deadline","sequence","decision","issued_at","expires_at","issuer_key_id"};
    private final MeshRentalPreparation preparation;
    private final JSONObject claims,metadata;
    private final Clock clock;
    private final Save save;
    private final byte[] pin;
    public final String grant,digest,keyID;
    public final long sessionVersion;
    private final Set<String> scopes;
    private final Instant grantEnd;
    private final long grantMonoEnd;
    private long requested,accepted,controlMonoEnd,lastMono;
    private String replyIdentity="";
    private Instant controlEnd,lastWall;
    private boolean allowed,stopped,closed;

    private MeshRentalAuthority(MeshRentalPreparation preparation,JSONObject claims,JSONObject metadata,long version,String digest,Clock clock,Save save)throws Exception{
        this.preparation=preparation;this.claims=MeshJson.copy(claims);this.metadata=MeshJson.copy(metadata);this.sessionVersion=version;this.digest=digest;this.keyID=preparation.keyID;this.grant=claims.getString("jti");this.clock=Objects.requireNonNull(clock);this.save=Objects.requireNonNull(save);pin=preparation.issuerPin();
        scopes=new HashSet<>();JSONArray a=claims.getJSONArray("scope");for(int i=0;i<a.length();i++)scopes.add(a.getString(i));
        lastWall=clock.wall();lastMono=clock.monotonic();grantEnd=Instant.ofEpochSecond(claims.getLong("exp"));grantMonoEnd=Math.addExact(lastMono,Duration.between(lastWall,grantEnd).toNanos());
        commit();
    }
    /** grantID was an original lookup key. expectation MUST be obtained by the
     * signed original device from its separately configured control origin. */
    public static MeshRentalAuthority open(MeshRentalPreparation prepared,String originalGrant,byte[] bearer,JSONObject expectation,Clock clock,Save save)throws Exception{
        if(prepared==null||bearer==null||bearer.length<3||bearer.length>4096||clock==null||save==null)throw MeshRentalCodec.reject();
        JSONObject m=expectation(prepared,originalGrant,expectation,clock.wall());JSONObject safe=m.getJSONObject("safe_claims");String digest=MeshRentalCodec.hash(m,"digest");
        if(!MeshJournal.sha(bearer).equals(digest))throw MeshRentalCodec.reject();for(byte b:bearer)if(b<0x21||b>0x7e)throw MeshRentalCodec.reject();
        String token=new String(bearer,StandardCharsets.US_ASCII);String[] parts=token.split("\\.",-1);if(parts.length!=3)throw MeshRentalCodec.reject();
        byte[] h=MeshRentalCodec.segment(parts[0],512),p=null,pin=prepared.issuerPin();
        try{
            p=MeshRentalCodec.segment(parts[1],3072);JSONObject header=MeshJson.parse(h,512),c=MeshJson.parse(p,3072);MeshRentalCodec.fields(header,"alg","typ","kid");
            if(!"EdDSA".equals(header.getString("alg"))||!"p11-rental-access+jwt".equals(header.getString("typ"))||!prepared.keyID.equals(header.getString("kid")))throw MeshRentalCodec.reject();
            validateClaims(c,clock.wall());prepared.bindClaims(c);if(!MeshRentalCodec.same(c,safe))throw MeshRentalCodec.reject();
            MeshRentalCodec.verify(pin,MeshRentalCodec.ascii(parts[0]+"."+parts[1]),parts[2]);
            return new MeshRentalAuthority(prepared,c,m,MeshRentalCodec.integer(expectation,"session_version",1,Long.MAX_VALUE),digest,clock,save);
        }finally{Arrays.fill(h,(byte)0);if(p!=null)Arrays.fill(p,(byte)0);Arrays.fill(pin,(byte)0);}
    }
    private static JSONObject expectation(MeshRentalPreparation p,String grant,JSONObject outer,Instant now)throws Exception{
        MeshRentalCodec.fields(outer,"profile_id","grant_metadata","session_version","connection_ref");
        if(!"P11_RENTAL_GRANT_EXPECTATION_1".equals(outer.getString("profile_id"))||!p.connection.equals(outer.getString("connection_ref")))throw MeshRentalCodec.reject();MeshRentalCodec.integer(outer,"session_version",1,Long.MAX_VALUE);
        JSONObject m=outer.getJSONObject("grant_metadata");MeshRentalCodec.fields(m,"profile_id","issuer_key_id","digest","safe_claims");
        if(!PROFILE.equals(m.getString("profile_id"))||!p.keyID.equals(m.getString("issuer_key_id")))throw MeshRentalCodec.reject();MeshRentalCodec.hash(m,"digest");JSONObject c=m.getJSONObject("safe_claims");validateClaims(c,now);p.bindClaims(c);if(!grant.equals(c.getString("jti")))throw MeshRentalCodec.reject();return m;
    }
    private static void validateClaims(JSONObject c,Instant now)throws Exception{
        MeshRentalCodec.fields(c,CLAIMS);if(!PROFILE.equals(c.getString("profile_id"))||!"GPU_RENTAL".equals(c.getString("mode"))||!"STANDARD".equals(c.getString("privacy")))throw MeshRentalCodec.reject();
        for(String name:new String[]{"iss","sub","aud","jti","order_id","session_id","seller_id","device_id","resource_id","environment_revision","manifest_ref"})MeshRentalCodec.id(c,name);
        for(String name:new String[]{"terms_hash","kernel_environment_digest","manifest_hash"})MeshRentalCodec.hash(c,name);for(String name:new String[]{"resource_lock_generation","terms_revision"})MeshRentalCodec.counter(c,name,false);
        long i=MeshRentalCodec.integer(c,"iat",946684800,Long.MAX_VALUE),n=MeshRentalCodec.integer(c,"nbf",946684800,Long.MAX_VALUE),x=MeshRentalCodec.integer(c,"exp",946684801,Long.MAX_VALUE);Instant hard=MeshRentalCodec.time(c,"hard_deadline");
        if(n>i||x<=i||x>hard.getEpochSecond()||now.getEpochSecond()<i||now.getEpochSecond()<n||now.getEpochSecond()>=x)throw MeshRentalCodec.reject();
        JSONArray scopes=c.getJSONArray("scope");if(scopes.length()<1||scopes.length()>4)throw MeshRentalCodec.reject();Set<String> seen=new HashSet<>();for(int at=0;at<scopes.length();at++){Object scope=scopes.get(at);if(!(scope instanceof String)||!Arrays.asList("INVOKE","QUEUE_SELF","CANCEL_SELF","EXPORT_SELF").contains(scope)||!seen.add((String)scope))throw MeshRentalCodec.reject();}
    }
    public synchronized void current(JSONObject expectation)throws Exception{
        checkLifetime();JSONObject m=expectation(preparation,grant,expectation,clock.wall());if(MeshRentalCodec.integer(expectation,"session_version",1,Long.MAX_VALUE)!=sessionVersion||!MeshRentalCodec.same(m,metadata)){stop();throw MeshRentalCodec.reject();}
    }
    public synchronized JSONObject request()throws Exception{
        checkLifetime();if(requested==accepted){if(requested==Long.MAX_VALUE){stop();throw MeshRentalCodec.reject();}requested++;commit();}
        return new JSONObject().put("expected_version",sessionVersion).put("grant_id",grant).put("grant_digest",digest).put("resource_lock_generation",claims.getString("resource_lock_generation")).put("terms_revision",claims.getString("terms_revision")).put("terms_hash",claims.getString("terms_hash")).put("sequence",Long.toString(requested));
    }
    /** Response is a signature over the existing Go fixed ASCII field order.
     * Cached duplicate receipts never reset a monotonic expiry. */
    public synchronized void accept(byte[] raw)throws Exception{
        checkLifetime();JSONObject c=MeshJson.parse(raw,8192);String[] fields=Arrays.copyOf(CONTROL_FIELDS,CONTROL_FIELDS.length+1);fields[fields.length-1]="signature";MeshRentalCodec.fields(c,fields);
        if(!CONTROL.equals(c.getString("profile_id"))||!keyID.equals(c.getString("issuer_key_id"))||!grant.equals(c.getString("grant_id"))||!digest.equals(c.getString("grant_digest")))throw MeshRentalCodec.reject();
        for(String name:new String[]{"order_id","session_id","seller_id","device_id","resource_id","resource_lock_generation","terms_revision","terms_hash","kernel_environment_digest","manifest_hash","hard_deadline"})if(!MeshJson.string(claims,name).equals(MeshJson.string(c,name)))throw MeshRentalCodec.reject();
        long seq=MeshRentalCodec.sqlCounter(c,"sequence",false);String decision=MeshJson.string(c,"decision");if(!"ALLOW".equals(decision)&&!"STOP".equals(decision))throw MeshRentalCodec.reject();
        Instant issued=MeshRentalCodec.time(c,"issued_at"),expires=MeshRentalCodec.time(c,"expires_at"),now=clock.wall();if(now.isBefore(issued)||!now.isBefore(expires)||!expires.isAfter(issued)||Duration.between(issued,expires).compareTo(Duration.ofSeconds(45))>0||expires.isAfter(grantEnd)||expires.isAfter(MeshRentalCodec.time(claims,"hard_deadline")))throw MeshRentalCodec.reject();
        StringBuilder message=new StringBuilder();for(String name:CONTROL_FIELDS){String value=MeshJson.string(c,name);if(value.indexOf('\n')>=0||value.indexOf('\r')>=0)throw MeshRentalCodec.reject();message.append(value).append('\n');}byte[] bytes=MeshRentalCodec.ascii(message.toString());String signature=MeshJson.string(c,"signature");MeshRentalCodec.verify(pin,bytes,signature);
        String identity=MeshJournal.sha(MeshRentalCodec.ascii(message.toString()+signature+"\n"));
        if(seq==accepted){if(!replyIdentity.equals(identity))throw MeshRentalCodec.reject();return;}
        if(seq!=requested)throw MeshRentalCodec.reject();accepted=seq;replyIdentity=identity;stopped="STOP".equals(decision);commit();if(stopped){allowed=false;throw MeshRentalCodec.reject();}
        controlEnd=expires;controlMonoEnd=Math.addExact(clock.monotonic(),Duration.between(now,expires).toNanos());allowed=true;
    }
    /** Every data request must possess the exact originally verified token.
     * A valid token from another order or earlier grant is not interchangeable. */
    public synchronized void authenticate(byte[] bearer,String scope)throws Exception{requireCredential(bearer);check(scope);}
    public synchronized void requireCredential(byte[] bearer)throws Exception{
        checkLifetime();if(bearer==null||bearer.length<3||bearer.length>4096)throw MeshRentalCodec.reject();for(byte b:bearer)if(b<0x21||b>0x7e)throw MeshRentalCodec.reject();
        byte[] expected=digest.getBytes(StandardCharsets.US_ASCII),actual=MeshJournal.sha(bearer).getBytes(StandardCharsets.US_ASCII);
        try{if(!java.security.MessageDigest.isEqual(expected,actual))throw MeshRentalCodec.reject();}finally{Arrays.fill(actual,(byte)0);Arrays.fill(expected,(byte)0);}
    }
    public synchronized void check(String scope)throws Exception{checkLifetime();if(!allowed||controlEnd==null||!clock.wall().isBefore(controlEnd)||clock.monotonic()>=controlMonoEnd||!scopes.contains(scope)){if(controlEnd!=null&&(!clock.wall().isBefore(controlEnd)||clock.monotonic()>=controlMonoEnd))stop();throw MeshRentalCodec.reject();}}
    private void checkLifetime()throws Exception{
        Instant now=clock.wall();long nano=clock.monotonic();if(closed||stopped||now.isBefore(lastWall)||!now.isBefore(grantEnd)||nano<lastMono||nano<0||nano>=grantMonoEnd||allowed&&(!now.isBefore(controlEnd)||nano>=controlMonoEnd)){if(!closed&&!stopped)stop();throw MeshRentalCodec.reject();}lastWall=now;lastMono=nano;
    }
    private void commit()throws Exception{try{save.commit(snapshot());}catch(Exception failure){stopped=true;allowed=false;throw MeshRentalCodec.reject();}}
    public synchronized JSONObject snapshot()throws Exception{return new JSONObject().put("profile_id","P11_ANDROID_RENTAL_WINDOW_1").put("grant_id",grant).put("grant_digest",digest).put("session_version",sessionVersion).put("requested_sequence",Long.toString(requested)).put("accepted_sequence",Long.toString(accepted)).put("reply_identity",replyIdentity).put("stopped",stopped);}
    public synchronized void stop()throws Exception{if(stopped)return;stopped=true;allowed=false;commit();}
    @Override public synchronized void close()throws Exception{if(closed)return;try{stop();}finally{closed=true;Arrays.fill(pin,(byte)0);}}
    @Override public String toString(){return "[original rental authority redacted]";}
}
