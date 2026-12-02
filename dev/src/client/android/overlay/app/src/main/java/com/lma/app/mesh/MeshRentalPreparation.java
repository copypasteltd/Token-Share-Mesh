package com.lma.app.mesh;

import org.json.JSONObject;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.util.Arrays;

/** Original hourly owner approval; never synthesized from a token or legacy T1 lease. */
public final class MeshRentalPreparation {
    public static final String PROFILE="P11_ANDROID_RENTAL_OWNER_APPROVAL_1";
    public final String session,order,buyer,seller,device,resource,generation,manifestHash,connection,issuer,keyID;
    public final String bundle,task,physicalHash;
    private final JSONObject original,manifest,kernel;
    private final byte[] manifestBytes,pin;
    private final Instant prepareUntil;
    public MeshRentalPreparation(byte[] approved,String deviceKey)throws Exception{
        JSONObject c=MeshJson.parse(approved,65536);MeshJson.fields(c,"profile_id","control_origin","allow_development_http","device_public_key","device_version","issuer_id","issuer_key_id","issuer_public_key","connection_ref","physical_digest","prepare_until","original_manifest_utf8","manifest_hash","kernel","conditions","local_ingress");
        for(String required:new String[]{"profile_id","control_origin","allow_development_http","device_public_key","device_version","issuer_id","issuer_key_id","issuer_public_key","connection_ref","physical_digest","prepare_until","original_manifest_utf8","manifest_hash","kernel","conditions"})if(!c.has(required)||c.isNull(required))throw MeshRentalCodec.reject();MeshRentalIngressPolicy.optional(c);
        if(!PROFILE.equals(c.getString("profile_id"))||!deviceKey.equals(c.getString("device_public_key"))||!(c.get("allow_development_http") instanceof Boolean))throw MeshRentalCodec.reject();
        MeshOwnerConfig.origin(c.getString("control_origin"),c.getBoolean("allow_development_http"));MeshRentalCodec.integer(c,"device_version",1,Integer.MAX_VALUE-1);
        pin=MeshDeviceIdentity.decoded(MeshJson.string(c,"issuer_public_key"),32);issuer=MeshRentalCodec.id(c,"issuer_id");keyID=MeshRentalCodec.id(c,"issuer_key_id");connection=MeshRentalCodec.id(c,"connection_ref");physicalHash=MeshRentalCodec.hash(c,"physical_digest");prepareUntil=MeshRentalCodec.time(c,"prepare_until");
        manifestBytes=MeshJson.string(c,"original_manifest_utf8").getBytes(StandardCharsets.UTF_8);if(manifestBytes.length>16384)throw MeshRentalCodec.reject();manifestHash=MeshRentalCodec.hash(c,"manifest_hash");if(!MeshJournal.sha(manifestBytes).equals(manifestHash))throw MeshRentalCodec.reject();
        manifest=MeshJson.parse(manifestBytes,16384);MeshRentalCodec.fields(manifest,"profile_id","manifest_ref","session_id","order_id","buyer_id","seller_id","device_id","resource_id","resource_lock_generation","capability_id","environment_revision","kernel_environment_digest","contract_hash","service_mode","privacy_profile","engine_kind","engine_release","model_digest","recipe_digest","protocol_profile_id","public_spec");
        if(!"P11_RENTAL_EXECUTION_MANIFEST_1".equals(manifest.getString("profile_id"))||!"GPU_RENTAL".equals(manifest.getString("service_mode"))||!"STANDARD".equals(manifest.getString("privacy_profile"))||!"LMA_LOCAL".equals(manifest.getString("engine_kind")))throw MeshRentalCodec.reject();
        for(String name:new String[]{"manifest_ref","session_id","order_id","buyer_id","seller_id","device_id","resource_id","capability_id","environment_revision","protocol_profile_id"})MeshRentalCodec.id(manifest,name);
        for(String name:new String[]{"kernel_environment_digest","contract_hash","model_digest","recipe_digest"})MeshRentalCodec.hash(manifest,name);
        MeshRentalCodec.sqlCounter(manifest,"resource_lock_generation",false);String release=MeshJson.string(manifest,"engine_release");if(!"LMA-1.0.0-code65".equals(release))throw MeshRentalCodec.reject();
        session=manifest.getString("session_id");order=manifest.getString("order_id");buyer=manifest.getString("buyer_id");seller=manifest.getString("seller_id");device=manifest.getString("device_id");resource=manifest.getString("resource_id");generation=manifest.getString("resource_lock_generation");if(buyer.equals(seller))throw MeshRentalCodec.reject();
        JSONObject spec=manifest.getJSONObject("public_spec");MeshJson.fields(spec,"model_id","workflow_id","workflow_revision","duration_ms","input_token_limit","output_token_limit");
        MeshRentalCodec.integer(spec,"duration_ms",1,86400000);for(String name:new String[]{"input_token_limit","output_token_limit"})if(spec.has(name)&&MeshRentalCodec.integer(spec,name,0,10000000)!=0)throw MeshRentalCodec.reject();
        if(spec.has("model_id")&&!spec.getString("model_id").isEmpty())throw MeshRentalCodec.reject();MeshRentalCodec.id(spec,"workflow_id");MeshRentalCodec.integer(spec,"workflow_revision",1,Long.MAX_VALUE);
        kernel=c.getJSONObject("kernel");MeshRentalCodec.fields(kernel,"bundle_id","bundle_sha256","recipe_sha256","engine_id","engine_build_sha256","backend","task_type","model_alias","operation","maximum_width","maximum_height","maximum_frames","maximum_seconds","maximum_result_bytes");
        bundle=MeshRentalCodec.id(kernel,"bundle_id");task=MeshJson.string(kernel,"task_type");
        for(String name:new String[]{"bundle_sha256","recipe_sha256","engine_build_sha256"})MeshRentalCodec.hash(kernel,name);MeshRentalCodec.id(kernel,"engine_id");MeshRentalCodec.id(kernel,"model_alias");
        if(!kernel.getString("bundle_sha256").equals(manifest.getString("model_digest"))||!kernel.getString("recipe_sha256").equals(manifest.getString("recipe_digest"))||!Arrays.asList("cpu","vulkan").contains(kernel.getString("backend")))throw MeshRentalCodec.reject();
        String op=kernel.getString("operation"),protocol=manifest.getString("protocol_profile_id");if(!Arrays.asList("image.generate","video.generate").contains(task)||!("image.generate".equals(task)&&Arrays.asList("OPENAI_IMAGES_GENERATIONS_V1","OPENAI_IMAGES_EDITS_V1").contains(op)&&"P11_LMA_IMAGES_NATIVE_1".equals(protocol)||"video.generate".equals(task)&&"OPENAI_VIDEOS_V1".equals(op)&&"P11_LMA_VIDEOS_NATIVE_1".equals(protocol)))throw MeshRentalCodec.reject();
        MeshRentalCodec.integer(kernel,"maximum_width",1,8192);MeshRentalCodec.integer(kernel,"maximum_height",1,8192);MeshRentalCodec.integer(kernel,"maximum_frames",1,4096);MeshRentalCodec.integer(kernel,"maximum_seconds",1,3600);MeshRentalCodec.integer(kernel,"maximum_result_bytes",1,64L*1024*1024-65536);
        if(!(c.get("conditions") instanceof JSONObject))throw MeshRentalCodec.reject();original=MeshJson.copy(c);
    }
    public void prepareAt(Instant now)throws Exception{if(!now.isBefore(prepareUntil)||Duration.between(now,prepareUntil).compareTo(Duration.ofMinutes(2))>0)throw MeshRentalCodec.reject();}
    public MeshRentalIngressPolicy ingress()throws Exception{return MeshRentalIngressPolicy.optional(original);}
    public JSONObject manifest()throws Exception{return MeshJson.copy(manifest);}
    public JSONObject kernel()throws Exception{return MeshJson.copy(kernel);}
    public JSONObject config()throws Exception{return MeshJson.copy(original);}
    public byte[] rawManifest(){return manifestBytes.clone();}
    public byte[] issuerPin(){return pin.clone();}
    public JSONObject transportConfig()throws Exception{return new JSONObject().put("control_origin",original.getString("control_origin")).put("allow_development_http",original.getBoolean("allow_development_http")).put("device_public_key",original.getString("device_public_key")).put("approval",new JSONObject().put("device_id",device));}
    public void bindClaims(JSONObject claims)throws Exception{
        String[][] pairs={{"iss",issuer},{"sub",buyer},{"aud",device},{"order_id",order},{"session_id",session},{"seller_id",seller},{"device_id",device},{"resource_id",resource},{"resource_lock_generation",generation},{"environment_revision",manifest.getString("environment_revision")},{"kernel_environment_digest",manifest.getString("kernel_environment_digest")},{"manifest_ref",manifest.getString("manifest_ref")},{"manifest_hash",manifestHash}};
        for(String[] pair:pairs)if(!pair[1].equals(MeshJson.string(claims,pair[0])))throw MeshRentalCodec.reject();
    }
}
