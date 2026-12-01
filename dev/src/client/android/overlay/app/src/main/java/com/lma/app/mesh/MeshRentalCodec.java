package com.lma.app.mesh;

import org.bouncycastle.crypto.params.Ed25519PublicKeyParameters;
import org.bouncycastle.crypto.signers.Ed25519Signer;
import org.json.JSONObject;
import java.io.IOException;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Arrays;

/** Exact existing Go rental wire rules. No discovery keys or permissive JWT defaults. */
public final class MeshRentalCodec {
    private MeshRentalCodec(){}
    public static IOException reject(){return new IOException("MESH_RENTAL_ORIGINAL_AUTHORITY_REQUIRED");}
    public static String id(JSONObject value,String name)throws Exception{String s=MeshJson.string(value,name);if(!s.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw reject();return s;}
    public static String hash(JSONObject value,String name)throws Exception{String s=MeshJson.string(value,name);if(!s.matches("[a-f0-9]{64}"))throw reject();return s;}
    public static BigInteger counter(JSONObject value,String name,boolean zero)throws Exception{
        String s=MeshJson.string(value,name);if(!s.matches(zero?"0|[1-9][0-9]{0,19}":"[1-9][0-9]{0,19}"))throw reject();BigInteger n=new BigInteger(s);if(n.bitLength()>64)throw reject();return n;
    }
    public static long sqlCounter(JSONObject value,String name,boolean zero)throws Exception{BigInteger n=counter(value,name,zero);if(n.bitLength()>63)throw reject();return n.longValueExact();}
    public static long integer(JSONObject value,String name,long minimum,long maximum)throws Exception{
        Object raw=value.get(name);if(!(raw instanceof Number)||!raw.toString().matches("0|[1-9][0-9]*"))throw reject();return MeshJson.integer(value,name,minimum,maximum);
    }
    public static Instant time(JSONObject value,String name)throws Exception{
        String text=MeshJson.string(value,name);if(!text.matches("[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\\.[0-9]{0,8}[1-9])?Z"))throw reject();
        Instant result=Instant.parse(text);int year=result.atOffset(java.time.ZoneOffset.UTC).getYear();if(year<2000||year>2100)throw reject();String canonical=java.time.format.DateTimeFormatter.ofPattern("uuuu-MM-dd'T'HH:mm:ss",java.util.Locale.ROOT).withZone(java.time.ZoneOffset.UTC).format(result);if(result.getNano()!=0)canonical+="."+String.format(java.util.Locale.ROOT,"%09d",result.getNano()).replaceFirst("0+$","");if(!(canonical+"Z").equals(text))throw reject();return result;
    }
    public static byte[] segment(String text,int maximum)throws Exception{
        if(text==null||text.length()<1||text.length()>(maximum*4+2)/3||!text.matches("[A-Za-z0-9_-]+"))throw reject();
        byte[] raw=android.util.Base64.decode(text,android.util.Base64.URL_SAFE|android.util.Base64.NO_WRAP|android.util.Base64.NO_PADDING);
        if(raw.length>maximum||!MeshDeviceIdentity.encoded(raw).equals(text)){Arrays.fill(raw,(byte)0);throw reject();}return raw;
    }
    public static void verify(byte[] pin,byte[] message,String encoded)throws Exception{
        byte[] signature=segment(encoded,64);try{if(pin==null||pin.length!=32||signature.length!=64)throw reject();Ed25519Signer verifier=new Ed25519Signer();verifier.init(false,new Ed25519PublicKeyParameters(pin,0));verifier.update(message,0,message.length);if(!verifier.verifySignature(signature))throw reject();}finally{Arrays.fill(signature,(byte)0);}
    }
    public static void fields(JSONObject value,String...required)throws Exception{MeshJson.fields(value,required);for(String field:required)if(!value.has(field)||value.isNull(field))throw reject();}
    public static void fieldsPresent(JSONObject value,String...required)throws Exception{MeshJson.fields(value,required);for(String field:required)if(!value.has(field))throw reject();}
    public static byte[] ascii(String value)throws Exception{if(!StandardCharsets.US_ASCII.newEncoder().canEncode(value))throw reject();return value.getBytes(StandardCharsets.US_ASCII);}
    public static boolean same(JSONObject a,JSONObject b)throws Exception{return MeshJson.canonical(a).equals(MeshJson.canonical(b));}
}
