package com.lma.app.mesh;

import org.json.JSONObject;

/** Explicit owner approval for STANDARD loopback-only rental data. No LAN,
 * wildcard binding, default port, HTTP redirect, browser credential or key. */
public final class MeshRentalIngressPolicy {
    public static final String PROFILE="P11_ANDROID_RENTAL_LOOPBACK_TLS_1";
    public final int port;
    public final String certificateSha256;
    private MeshRentalIngressPolicy(int port,String certificate){this.port=port;certificateSha256=certificate;}
    public static MeshRentalIngressPolicy optional(JSONObject owner)throws Exception{
        if(!owner.has("local_ingress"))return null;
        JSONObject value=owner.getJSONObject("local_ingress");
        MeshRentalCodec.fields(value,"profile_id","enabled","host","port","certificate_sha256");
        if(!PROFILE.equals(MeshJson.string(value,"profile_id"))||!(value.get("enabled") instanceof Boolean)||!value.getBoolean("enabled")||!"127.0.0.1".equals(MeshJson.string(value,"host")))throw MeshRentalCodec.reject();
        return new MeshRentalIngressPolicy((int)MeshRentalCodec.integer(value,"port",1024,65535),MeshRentalCodec.hash(value,"certificate_sha256"));
    }
    public String authority(){return "127.0.0.1:"+port;}
    public String origin(){return "https://"+authority();}
    public void requestAuthority(String host,String origin,String referer,String cookie)throws Exception{
        if(!authority().equals(host)||!origin.isEmpty()||!referer.isEmpty()||!cookie.isEmpty())throw MeshRentalCodec.reject();
    }
}
