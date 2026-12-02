package com.lma.app.mesh;

import org.json.JSONObject;
import org.json.JSONArray;
import java.io.*;
import java.nio.ByteBuffer;
import java.nio.channels.FileChannel;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.*;

/** Bounded original-invocation ciphertext inputs. The encrypted journal reserves
 * the exact random directory before creation. A committed block is immutable;
 * a disk-before-journal retry must authenticate and match its original bytes.
 * Reopening this object never confers execution, resubmission or cleanup rights. */
public final class MeshRentalInputStorage {
    public interface Check {void current()throws Exception;}
    private final MeshRentalStore store;
    private final MeshRentalPreparation prepared;
    private final String local,id;
    private final File directory;
    private final Check check;
    public MeshRentalInputStorage(File noBackup,MeshRentalStore store,MeshRentalPreparation p,String local,String id,Check check)throws Exception{
        this.store=Objects.requireNonNull(store);prepared=Objects.requireNonNull(p);this.local=Objects.requireNonNull(local);this.id=Objects.requireNonNull(id);this.check=Objects.requireNonNull(check);check.current();store.pendingInputs(p,local,id);
        JSONObject row=store.invocationRecord(p,local,id),u=row.getJSONObject("input_upload");String name=u.getString("directory");if(!name.matches("[a-f0-9-]{36}"))throw MeshRentalCodec.reject();
        File root=new File(noBackup,"share-mesh-rental-inputs");path(root,noBackup);Files.createDirectories(root.toPath());directory=new File(root,name);path(directory,root);
        if(u.getBoolean("directory_created")){if(!Files.isDirectory(directory.toPath(),LinkOption.NOFOLLOW_LINKS))throw new IOException("MESH_RENTAL_ORIGINAL_INPUT_LOST");}
        else{if(Files.exists(directory.toPath(),LinkOption.NOFOLLOW_LINKS)){store.invocationPathConflict(p,local,id);throw new IOException("MESH_RENTAL_INPUT_PATH_UNKNOWN");}Files.createDirectory(directory.toPath());store.inputDirectoryCreated(p,local,id);}
    }
    private static void path(File exact,File parent)throws Exception{if(Files.isSymbolicLink(parent.toPath())||Files.isSymbolicLink(exact.toPath())||!exact.getCanonicalFile().equals(new File(parent.getCanonicalFile(),exact.getName())))throw new IOException("MESH_RENTAL_INPUT_PATH_UNKNOWN");}
    private File exact(String name)throws Exception{File f=new File(directory,name);path(f,directory);return f;}
    private JSONObject upload()throws Exception{return store.invocationRecord(prepared,local,id).getJSONObject("input_upload");}
    private static byte[] file(File f,int bytes)throws Exception{
        if(bytes<1||bytes>MeshRentalInputs.CHUNK+28||!Files.isRegularFile(f.toPath(),LinkOption.NOFOLLOW_LINKS))throw new IOException("MESH_RENTAL_INPUT_SEGMENT_LOST");byte[] out=new byte[bytes];boolean complete=false;
        try(FileChannel c=FileChannel.open(f.toPath(),StandardOpenOption.READ,LinkOption.NOFOLLOW_LINKS)){if(c.size()!=bytes)throw new IOException("MESH_RENTAL_INPUT_SEGMENT_CHANGED");ByteBuffer b=ByteBuffer.wrap(out);while(b.hasRemaining())if(c.read(b)<=0)throw new IOException("MESH_RENTAL_INPUT_SEGMENT_CHANGED");if(c.size()!=bytes)throw new IOException("MESH_RENTAL_INPUT_SEGMENT_CHANGED");complete=true;return out;}finally{if(!complete)Arrays.fill(out,(byte)0);}
    }
    private void save(File f,String asset,long offset,byte[] body)throws Exception{
        check.current();if(Files.exists(f.toPath(),LinkOption.NOFOLLOW_LINKS)){
            byte[] encrypted=file(f,body.length+28),original=null;try{original=store.openInput(prepared,local,id,asset,offset,body.length,encrypted);if(!MessageDigest.isEqual(original,body))throw new IOException("MESH_RENTAL_ORIGINAL_INPUT_CHANGED");check.current();return;}finally{Arrays.fill(encrypted,(byte)0);if(original!=null)Arrays.fill(original,(byte)0);}
        }
        byte[] encrypted=store.sealInput(prepared,local,id,asset,offset,body);boolean created=false,complete=false;
        try{try(FileChannel c=FileChannel.open(f.toPath(),StandardOpenOption.CREATE_NEW,StandardOpenOption.WRITE,LinkOption.NOFOLLOW_LINKS)){created=true;ByteBuffer block=ByteBuffer.wrap(encrypted);while(block.hasRemaining()){check.current();c.write(block);}c.force(true);}check.current();complete=true;}
        finally{Arrays.fill(encrypted,(byte)0);if(created&&!complete){path(f,directory);Files.delete(f.toPath());}}
    }
    public void request(byte[] body)throws Exception{
        store.pendingInputs(prepared,local,id);JSONObject u=upload();if(body==null||body.length!=u.getInt("request_bytes"))throw MeshRentalCodec.reject();File f=exact("request.aead");if(u.getBoolean("request_ready")&&!Files.exists(f.toPath(),LinkOption.NOFOLLOW_LINKS))throw new IOException("MESH_RENTAL_ORIGINAL_INPUT_LOST");save(f,"request",0,body);store.inputRequestReady(prepared,local,id);
    }
    public byte[] request()throws Exception{
        check.current();JSONObject u=upload();if(!u.getBoolean("request_ready"))throw MeshRentalCodec.reject();int length=u.getInt("request_bytes");byte[] encrypted=file(exact("request.aead"),length+28);try{return store.openInput(prepared,local,id,"request",0,length,encrypted);}finally{Arrays.fill(encrypted,(byte)0);}
    }
    public JSONObject chunk(String asset,long offset,byte[] body)throws Exception{
        check.current();JSONObject row=store.pendingInputs(prepared,local,id),u=row.getJSONObject("input_upload"),a=new MeshRentalInputs(u.getJSONArray("assets")).asset(asset);long length=a.getLong("bytes"),received=u.getJSONObject("received").getLong(asset);
        if(!u.getBoolean("request_ready")||body==null||offset<0||offset%MeshRentalInputs.CHUNK!=0||offset>=length||body.length!=Math.min(MeshRentalInputs.CHUNK,length-offset)||offset>received)throw MeshRentalCodec.reject();
        File destination=exact(asset+"-"+(offset/MeshRentalInputs.CHUNK)+".aead");if(offset<received&&!Files.exists(destination.toPath(),LinkOption.NOFOLLOW_LINKS))throw new IOException("MESH_RENTAL_ORIGINAL_INPUT_LOST");
        save(destination,"asset:"+asset,offset,body);if(offset==received)store.inputChunkCommitted(prepared,local,id,asset,offset,body.length);return store.invocationRecord(prepared,local,id);
    }
    public InputStream asset(String asset)throws Exception{
        check.current();JSONObject u=upload(),a=new MeshRentalInputs(u.getJSONArray("assets")).asset(asset);long length=a.getLong("bytes");if(u.getJSONObject("received").getLong(asset)!=length)throw new IOException("MESH_RENTAL_INPUT_INCOMPLETE");
        return new InputStream(){long offset;byte[] block;int at;boolean closed;
            @Override public int read()throws IOException{byte[] one=new byte[1];int n=read(one,0,1);return n<0?-1:one[0]&255;}
            @Override public synchronized int read(byte[] output,int start,int maximum)throws IOException{
                if(output==null||start<0||maximum<0||start>output.length-maximum)throw new IndexOutOfBoundsException();if(maximum==0)return 0;
                try{if(closed)throw new IOException("MESH_RENTAL_INPUT_CLOSED");check.current();if(block==null||at==block.length){if(block!=null)Arrays.fill(block,(byte)0);block=null;if(offset==length)return -1;int bytes=(int)Math.min(MeshRentalInputs.CHUNK,length-offset);byte[] encrypted=file(exact(asset+"-"+(offset/MeshRentalInputs.CHUNK)+".aead"),bytes+28);try{block=store.openInput(prepared,local,id,"asset:"+asset,offset,bytes,encrypted);at=0;}finally{Arrays.fill(encrypted,(byte)0);}}
                    int bytes=Math.min(maximum,block.length-at);System.arraycopy(block,at,output,start,bytes);at+=bytes;offset+=bytes;return bytes;
                }catch(Exception rejected){throw new IOException("MESH_RENTAL_ORIGINAL_INPUT_UNAVAILABLE");}
            }
            @Override public synchronized void close(){closed=true;if(block!=null)Arrays.fill(block,(byte)0);}
        };
    }
    public void verifyAll()throws Exception{
        MeshRentalInputs inputs=new MeshRentalInputs(upload().getJSONArray("assets"));byte[] buffer=new byte[MeshRentalInputs.CHUNK];
        try{JSONArray descriptors=inputs.descriptors();for(int i=0;i<descriptors.length();i++){JSONObject a=descriptors.getJSONObject(i);MessageDigest hash=MessageDigest.getInstance("SHA-256");long count=0;
            try(InputStream in=asset(a.getString("asset_ref"))){int n;while((n=in.read(buffer))!=-1){check.current();count+=n;hash.update(buffer,0,n);Arrays.fill(buffer,(byte)0);}}
            StringBuilder digest=new StringBuilder();for(byte b:hash.digest())digest.append(String.format(Locale.ROOT,"%02x",b&255));if(count!=a.getLong("bytes")||!digest.toString().equals(a.getString("payload_sha256")))throw new IOException("MESH_RENTAL_ORIGINAL_INPUT_DIGEST");
        }}finally{Arrays.fill(buffer,(byte)0);}
    }
}
