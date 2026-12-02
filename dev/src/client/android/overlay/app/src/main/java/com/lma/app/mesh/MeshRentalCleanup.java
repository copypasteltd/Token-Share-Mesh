package com.lma.app.mesh;

import org.json.JSONObject;
import java.io.IOException;
import java.util.Arrays;

/** Original device assertion. Neither this signature nor receipt supplies an
 * independent stopped-work/residual observation, execution or fund authority. */
public final class MeshRentalCleanup {
    public static final String SIGNATURE="P11_RENTAL_DEVICE_CLEANUP_ED25519_1";
    public static final String CONTEXT="P11_RENTAL_CLEANUP_CONTEXT_1";
    public static final String RECEIPT="P11_RENTAL_CLEANUP_REPORT_1";
    public static final String BINDING="P11_ANDROID_RENTAL_CLEANUP_BINDING_1";
    public static final long MAX_VERSION=2147483647L;
    private static final String[] SCOPE={"session_id","order_id","buyer_id","seller_id","device_id","resource_id","resource_lock_generation","environment_revision","kernel_environment_digest","execution_manifest_hash"};
    private MeshRentalCleanup(){}
    public static JSONObject scope(MeshRentalPreparation p)throws Exception {
        JSONObject m=p.manifest(),s=new JSONObject();
        for(String name:SCOPE)s.put(name,"execution_manifest_hash".equals(name)?p.manifestHash:m.get(name));
        validateScope(s);return s;
    }
    public static JSONObject binding(MeshRentalPreparation p)throws Exception {
        JSONObject b=new JSONObject().put("profile_id",BINDING).put("scope",scope(p)).put("transport",p.transportConfig());validateBinding(b);return b;
    }
    public static void validateScope(JSONObject scope)throws Exception {
        MeshRentalCodec.fields(scope,SCOPE);
        for(String name:new String[]{"session_id","order_id","buyer_id","seller_id","device_id","resource_id","environment_revision"})MeshRentalCodec.id(scope,name);
        if(scope.getString("buyer_id").equals(scope.getString("seller_id")))throw MeshRentalCodec.reject();
        MeshRentalCodec.sqlCounter(scope,"resource_lock_generation",false);MeshRentalCodec.hash(scope,"kernel_environment_digest");MeshRentalCodec.hash(scope,"execution_manifest_hash");
    }
    public static void validateBinding(JSONObject binding)throws Exception {
        MeshRentalCodec.fields(binding,"profile_id","scope","transport");if(!BINDING.equals(binding.getString("profile_id")))throw MeshRentalCodec.reject();
        JSONObject scope=binding.getJSONObject("scope"),transport=binding.getJSONObject("transport");validateScope(scope);
        MeshRentalCodec.fields(transport,"control_origin","allow_development_http","device_public_key","approval");
        if(!(transport.get("allow_development_http") instanceof Boolean))throw MeshRentalCodec.reject();
        MeshOwnerConfig.origin(MeshJson.string(transport,"control_origin"),transport.getBoolean("allow_development_http"));
        byte[] key=MeshDeviceIdentity.decoded(MeshJson.string(transport,"device_public_key"),32);Arrays.fill(key,(byte)0);
        JSONObject approval=transport.getJSONObject("approval");MeshRentalCodec.fields(approval,"device_id");if(!scope.getString("device_id").equals(MeshRentalCodec.id(approval,"device_id")))throw MeshRentalCodec.reject();
    }
    public static long context(byte[] raw,JSONObject scope)throws Exception {
        validateScope(scope);JSONObject c=MeshJson.parse(raw,8192);MeshRentalCodec.fields(c,"profile_id","scope","session_version","state","cleanup_state","stopped_at");
        if(!CONTEXT.equals(c.getString("profile_id"))||!MeshRentalCodec.same(scope,c.getJSONObject("scope"))||!Arrays.asList("STOPPING","QUARANTINED").contains(MeshJson.string(c,"state"))||!Arrays.asList("PENDING","FAILED").contains(MeshJson.string(c,"cleanup_state")))throw MeshRentalCodec.reject();
        MeshRentalCodec.time(c,"stopped_at");return MeshRentalCodec.integer(c,"session_version",1,MAX_VERSION-2);
    }
    public static JSONObject sign(MeshDeviceIdentity identity,JSONObject scope,long version,String cleanup)throws Exception {
        JSONObject in=new JSONObject().put("expected_version",version).put("resource_lock_generation",scope.getString("resource_lock_generation")).put("work_stopped",true).put("tokens_revoked",true).put("workspace_cleared",true).put("cleanup_manifest_hash",cleanup).put("signature_profile_id",SIGNATURE);
        in.put("signature",identity.sign(message(scope,in)));return in;
    }
    public static byte[] message(JSONObject scope,JSONObject in)throws Exception {
        validateScope(scope);validateWrite(in,false);
        if(!scope.getString("resource_lock_generation").equals(in.getString("resource_lock_generation")))throw MeshRentalCodec.reject();
        StringBuilder text=new StringBuilder(SIGNATURE).append('\n');for(String field:SCOPE)text.append(MeshJson.string(scope,field)).append('\n');
        text.append(MeshRentalCodec.integer(in,"expected_version",1,MAX_VERSION-2)).append("\nWORK_STOPPED\nTOKENS_REVOKED\nWORKSPACE_CLEARED\n").append(in.getString("cleanup_manifest_hash")).append('\n');
        return MeshRentalCodec.ascii(text.toString());
    }
    private static void validateWrite(JSONObject in,boolean signed)throws Exception {
        MeshJson.fields(in,"expected_version","resource_lock_generation","work_stopped","tokens_revoked","workspace_cleared","cleanup_manifest_hash","signature_profile_id","signature");
        MeshRentalCodec.integer(in,"expected_version",1,MAX_VERSION-2);MeshRentalCodec.sqlCounter(in,"resource_lock_generation",false);MeshRentalCodec.hash(in,"cleanup_manifest_hash");
        if(!SIGNATURE.equals(MeshJson.string(in,"signature_profile_id")))throw MeshRentalCodec.reject();
        for(String name:new String[]{"work_stopped","tokens_revoked","workspace_cleared"})if(!(in.get(name) instanceof Boolean)||!in.getBoolean(name))throw MeshRentalCodec.reject();
        if(signed){byte[] signature=MeshDeviceIdentity.decoded(MeshJson.string(in,"signature"),64);Arrays.fill(signature,(byte)0);}
    }
    /** Exact Go CleanupWrite field order, ASCII values, no incidental JSON order. */
    public static byte[] requestBytes(JSONObject in)throws Exception {
        validateWrite(in,true);
        String body="{\"expected_version\":"+in.getLong("expected_version")+",\"resource_lock_generation\":\""+in.getString("resource_lock_generation")+"\",\"work_stopped\":true,\"tokens_revoked\":true,\"workspace_cleared\":true,\"cleanup_manifest_hash\":\""+in.getString("cleanup_manifest_hash")+"\",\"signature_profile_id\":\""+SIGNATURE+"\",\"signature\":\""+in.getString("signature")+"\"}";
        return MeshRentalCodec.ascii(body);
    }
    public static JSONObject verifyBody(byte[] body,JSONObject binding)throws Exception {
        validateBinding(binding);JSONObject in=MeshJson.parse(body,4096);byte[] canonical=requestBytes(in);
        try{if(!Arrays.equals(body,canonical))throw MeshRentalCodec.reject();}finally{Arrays.fill(canonical,(byte)0);}
        byte[] publicKey=MeshDeviceIdentity.decoded(binding.getJSONObject("transport").getString("device_public_key"),32);
        try{MeshRentalCodec.verify(publicKey,message(binding.getJSONObject("scope"),in),in.getString("signature"));}finally{Arrays.fill(publicKey,(byte)0);}return in;
    }
    public static JSONObject receipt(byte[] raw,JSONObject binding,byte[] body)throws Exception {
        JSONObject in=verifyBody(body,binding),scope=binding.getJSONObject("scope"),r=MeshJson.parse(raw,16384);
        MeshJson.fields(r,"profile_id","report_id","scope","session","verification_state","cleanup_manifest_hash","report_digest","reported_at","decision_id","physical_released","budget_released");
        if(!RECEIPT.equals(MeshJson.string(r,"profile_id"))||!MeshRentalCodec.same(scope,r.getJSONObject("scope"))||!in.getString("cleanup_manifest_hash").equals(MeshRentalCodec.hash(r,"cleanup_manifest_hash"))||!MeshJournal.sha(body).equals(MeshRentalCodec.hash(r,"report_digest")))throw MeshRentalCodec.reject();
        MeshRentalCodec.id(r,"report_id");MeshRentalCodec.time(r,"reported_at");
        if(!(r.get("physical_released") instanceof Boolean)||!(r.get("budget_released") instanceof Boolean)||r.getBoolean("budget_released"))throw MeshRentalCodec.reject();
        JSONObject session=r.getJSONObject("session");MeshJson.fields(session,"session_id","order_id","seller_id","device_id","version","state","environment_revision","hard_deadline_at","started_at","confirmed_budget_fen","cleanup_state");
        for(String field:new String[]{"session_id","order_id","seller_id","device_id","environment_revision"})if(!scope.getString(field).equals(MeshRentalCodec.id(session,field)))throw MeshRentalCodec.reject();
        MeshRentalCodec.integer(session,"confirmed_budget_fen",1,9007199254740991L);long version=MeshRentalCodec.integer(session,"version",1,MAX_VERSION),expected=in.getLong("expected_version");
        for(String field:new String[]{"started_at","hard_deadline_at"})if(session.has(field))MeshRentalCodec.time(session,field);
        String state=MeshJson.string(r,"verification_state"),phase=MeshJson.string(session,"state"),cleanup=MeshJson.string(session,"cleanup_state");
        if("PENDING".equals(state)){if(version!=expected+1||!"CLEANING".equals(phase)||!"PENDING".equals(cleanup)||r.getBoolean("physical_released")||r.has("decision_id"))throw MeshRentalCodec.reject();}
        else if("CONFIRMED".equals(state)){MeshRentalCodec.id(r,"decision_id");if(version!=expected+2||!"CLOSED".equals(phase)||!"ACKED".equals(cleanup)||!r.getBoolean("physical_released"))throw MeshRentalCodec.reject();}
        else if("REJECTED".equals(state)){MeshRentalCodec.id(r,"decision_id");if(version!=expected+2||!"QUARANTINED".equals(phase)||!"FAILED".equals(cleanup)||r.getBoolean("physical_released"))throw MeshRentalCodec.reject();}
        else throw MeshRentalCodec.reject();return r;
    }
    public static void progression(JSONObject prior,JSONObject next)throws Exception {
        for(String field:new String[]{"profile_id","report_id","scope","cleanup_manifest_hash","report_digest","reported_at","budget_released"})if(!MeshJson.canonical(prior.get(field)).equals(MeshJson.canonical(next.get(field))))throw MeshRentalCodec.reject();
        if(!"PENDING".equals(prior.getString("verification_state"))){if(!MeshRentalCodec.same(prior,next))throw MeshRentalCodec.reject();return;}
        JSONObject old=prior.getJSONObject("session"),projected=MeshJson.copy(next.getJSONObject("session"));for(String field:new String[]{"version","state","cleanup_state"})projected.put(field,old.get(field));if(!MeshRentalCodec.same(old,projected))throw MeshRentalCodec.reject();
    }
    public static IOException pending(){return new IOException("MESH_RENTAL_CLEANUP_REPORT_PENDING");}
}
