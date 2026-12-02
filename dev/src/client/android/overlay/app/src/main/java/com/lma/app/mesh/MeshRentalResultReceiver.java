package com.lma.app.mesh;

import javax.crypto.Cipher;
import javax.crypto.Mac;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import java.io.*;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.channels.FileChannel;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.Objects;

/** STANDARD original-rental result decoder. The caller owns an unexposed
 * CREATE_NEW staging file and publishes it only after this method, exact close
 * and current authority succeed. No model retry, acceptance, billing or E2E
 * claim is produced by authenticating a local result. */
public final class MeshRentalResultReceiver {
    public interface Check { void current()throws Exception; }
    public static final class Scope {
        public final String order,session,resource,generation,local,manifest,invocation;
        public Scope(String order,String session,String resource,String generation,String local,String manifest,String invocation)throws Exception{
            for(String id:new String[]{order,session,resource,invocation})if(id==null||!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw MeshRentalCodec.reject();
            for(String value:new String[]{generation,local})if(value==null||!value.matches("[1-9][0-9]{0,18}")||Long.parseLong(value)<1)throw MeshRentalCodec.reject();
            if(manifest==null||!manifest.matches("[a-f0-9]{64}"))throw MeshRentalCodec.reject();
            this.order=order;this.session=session;this.resource=resource;this.generation=generation;this.local=local;this.manifest=manifest;this.invocation=invocation;
        }
        byte[] context(){return ("P11_ANDROID_RENTAL_RESULT_AESGCM_1\n"+order+"\n"+session+"\n"+resource+"\n"+generation+"\n"+local+"\n"+manifest+"\n"+invocation+"\n").getBytes(StandardCharsets.US_ASCII);}
    }
    public static final class Result {
        public final long plaintextBytes,ciphertextBytes;
        public final String plaintextSha256,ciphertextSha256;
        Result(long p,long c,String ph,String ch){plaintextBytes=p;ciphertextBytes=c;plaintextSha256=ph;ciphertextSha256=ch;}
    }
    private MeshRentalResultReceiver(){}
    private static String hex(byte[] value){StringBuilder b=new StringBuilder();for(byte x:value)b.append(String.format(java.util.Locale.ROOT,"%02x",x&255));return b.toString();}
    private static void exact(InputStream input,byte[] bytes,int length,Check check)throws Exception{
        int at=0;while(at<length){check.current();int n=input.read(bytes,at,length-at);if(n<1)throw new IOException("MESH_RENTAL_CIPHER_TRUNCATED");at+=n;}
    }
    /** The source is already bounded to expectedBytes by the original HTTP
     * reader. Each frame and total are checked before allocation/write. */
    public static Result decode(InputStream source,File staging,Scope scope,byte[] originalKey,long expectedBytes,String expectedHash,long maximumPlain,Check check)throws Exception{
        Objects.requireNonNull(source);Objects.requireNonNull(staging);Objects.requireNonNull(scope);Objects.requireNonNull(check);
        if(originalKey==null||originalKey.length!=32||expectedBytes<66||expectedBytes>64L*1024*1024||expectedHash==null||!expectedHash.matches("[a-f0-9]{64}")||maximumPlain<1||maximumPlain>64L*1024*1024-65536||Files.exists(staging.toPath(),LinkOption.NOFOLLOW_LINKS))throw new IOException("MESH_RENTAL_RECEIVER_CONTRACT");
        File parent=staging.getAbsoluteFile().getParentFile();if(parent==null||!parent.isDirectory()||Files.isSymbolicLink(parent.toPath())||!parent.getCanonicalFile().equals(parent.getAbsoluteFile())||!staging.getCanonicalFile().equals(new File(parent.getCanonicalFile(),staging.getName())))throw new IOException("MESH_RENTAL_RECEIVER_PRIVATE_PATH");
        byte[] context=scope.context(),key=null,header=new byte[32],index=new byte[17],encrypted=new byte[65536+16],plain=null;
        MessageDigest cipherHash=MessageDigest.getInstance("SHA-256"),plainHash=MessageDigest.getInstance("SHA-256");long consumed=0,written=0;boolean created=false,complete=false;
        try{
            check.current();exact(source,header,header.length,check);cipherHash.update(header);consumed=32;
            ByteBuffer head=ByteBuffer.wrap(header);byte[] magic=new byte[8];head.get(magic);int chunk=head.getInt();long length=head.getLong();byte[] prefix=new byte[8];head.get(prefix);int chunks=head.getInt();
            if(!Arrays.equals(magic,"MESHRES1".getBytes(StandardCharsets.US_ASCII))||chunk!=65536||length<1||length>maximumPlain||chunks!=(length+65535)/65536||expectedBytes!=32+length+33L*chunks)throw new IOException("MESH_RENTAL_CIPHER_HEADER");
            Mac derive=Mac.getInstance("HmacSHA256");derive.init(new SecretKeySpec(originalKey,"HmacSHA256"));key=derive.doFinal(context);
            try(FileChannel output=FileChannel.open(staging.toPath(),StandardOpenOption.CREATE_NEW,StandardOpenOption.WRITE)){
                created=true;
                for(int seq=0;seq<chunks;seq++){
                    exact(source,index,index.length,check);ByteBuffer metadata=ByteBuffer.wrap(index);int number=metadata.getInt(),bytes=metadata.getInt();byte flag=metadata.get();long total=metadata.getLong();
                    int wanted=(int)Math.min(65536,length-written);if(number!=seq||bytes!=wanted||total!=length||flag!=(byte)(seq==chunks-1?1:0)||consumed+17L+bytes+16>expectedBytes)throw new IOException("MESH_RENTAL_CIPHER_SEQUENCE");
                    exact(source,encrypted,bytes+16,check);cipherHash.update(index);cipherHash.update(encrypted,0,bytes+16);consumed+=17L+bytes+16;
                    Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");cipher.init(Cipher.DECRYPT_MODE,new SecretKeySpec(key,"AES"),new GCMParameterSpec(128,ByteBuffer.allocate(12).put(prefix).putInt(seq).array()));cipher.updateAAD(context);cipher.updateAAD(index);plain=cipher.doFinal(encrypted,0,bytes+16);
                    if(plain.length!=bytes)throw new IOException("MESH_RENTAL_CIPHER_LENGTH");check.current();plainHash.update(plain);ByteBuffer block=ByteBuffer.wrap(plain);while(block.hasRemaining()){check.current();output.write(block);}written+=bytes;Arrays.fill(plain,(byte)0);plain=null;Arrays.fill(encrypted,(byte)0);
                }
                check.current();if(source.read()!=-1||written!=length||consumed!=expectedBytes||output.size()!=length||!MessageDigest.isEqual(cipherHash.digest(),unhex(expectedHash)))throw new IOException("MESH_RENTAL_CIPHER_END");output.force(true);
            }
            check.current();complete=true;return new Result(written,consumed,hex(plainHash.digest()),expectedHash);
        }catch(Exception invalid){throw new IOException("MESH_RENTAL_RESULT_AUTHENTICATION_FAILED");}
        finally{
            if(key!=null)Arrays.fill(key,(byte)0);if(plain!=null)Arrays.fill(plain,(byte)0);Arrays.fill(encrypted,(byte)0);Arrays.fill(context,(byte)0);Arrays.fill(header,(byte)0);Arrays.fill(index,(byte)0);
            if(created&&!complete)try{if(Files.isSymbolicLink(staging.toPath()))throw new IOException("MESH_RENTAL_RECEIVER_UNKNOWN_STAGING");Files.delete(staging.toPath());}catch(IOException deletion){throw new IOException("MESH_RENTAL_RECEIVER_CLEANUP_REQUIRED");}
        }
    }
    private static byte[] unhex(String text){byte[] bytes=new byte[32];for(int i=0;i<32;i++)bytes[i]=(byte)Integer.parseInt(text.substring(i*2,i*2+2),16);return bytes;}
}
