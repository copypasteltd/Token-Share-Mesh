package com.lma.app;

import com.lma.app.core.*;
import com.lma.app.mesh.*;
import org.json.JSONObject;
import java.io.IOException;

/** Public OpenAI-shaped values become the installed LMA recipe, without opaque vendor fallbacks. */
public final class MeshMediaRequests {
    private MeshMediaRequests(){}
    public static JSONObject normalize(LmaApp app,MeshLease lease,byte[] body)throws Exception{
        if(!MeshJournal.sha(body).equals(lease.requestPayloadHash))throw new IOException("MESH_ORIGINAL_REQUEST_BYTES");
        return normalizeBound(app,lease.bundle,lease.task,lease.modelAlias,lease.operation,lease.maxWidth,lease.maxHeight,lease.maxFrames,lease.maxSeconds,lease.inputs,body,false,lease.backend);
    }
    public static JSONObject normalizeRental(LmaApp app,MeshRentalPreparation p,byte[] body)throws Exception{
        return normalizeRental(app,p,body,java.util.Collections.emptyList());
    }
    public static JSONObject normalizeRental(LmaApp app,MeshRentalPreparation p,byte[] body,java.util.List<MeshLease.InputAsset> inputs)throws Exception{
        JSONObject k=p.kernel();
        return normalizeBound(app,p.bundle,p.task,k.getString("model_alias"),k.getString("operation"),k.getLong("maximum_width"),k.getLong("maximum_height"),k.getLong("maximum_frames"),k.getLong("maximum_seconds"),inputs,body,true,k.getString("backend"));
    }
    private static JSONObject normalizeBound(LmaApp app,String bundle,String task,String modelAlias,String operation,long maxWidth,long maxHeight,long maxFrames,long maxSeconds,java.util.List<MeshLease.InputAsset> inputs,byte[] body,boolean recipeDefaultsOnly,String approvedBackend)throws Exception{
        JSONObject raw=MeshJson.parse(body,65536),input,parameters;
        if(!MeshJson.string(raw,"model").equals(modelAlias))throw new IOException("MESH_ORIGINAL_MODEL_ALIAS");
        if(task.equals("image.generate")){
            JSONObject generation=MeshJson.copy(raw);
            if(operation.equals("OPENAI_IMAGES_EDITS_V1")){generation.remove("image");if(raw.has("mask"))throw new IOException("MESH_MASK_CAPABILITY_UNDECLARED");}
            JSONObject mapped=OpenAiRequests.image(generation);
            if(mapped.optBoolean("allowUnmeasured")||mapped.has("adapters"))throw new IOException("MESH_UNAPPROVED_MEDIA_EXTENSION");
            input=mapped.getJSONObject("input");parameters=mapped.getJSONObject("parameters");
        }else if(task.equals("video.generate")){
            // JSON represents the normalized control portion of the OpenAI
            // video job. Uploaded reference assets use private role bindings.
            MeshJson.fields(raw,"model","prompt","size","seconds","input_reference","lma");
            JSONObject options=raw.has("lma")?raw.getJSONObject("lma"):new JSONObject();MeshJson.fields(options,"parameters");
            parameters=options.has("parameters")?MeshJson.copy(options.getJSONObject("parameters")):new JSONObject();
            input=new JSONObject().put("prompt",MeshJson.string(raw,"prompt"));
            if(raw.has("size")){
                String size=MeshJson.string(raw,"size");if(!size.matches("[1-9][0-9]{0,3}x[1-9][0-9]{0,3}"))throw new IOException("MESH_VIDEO_SIZE");
                String[] shape=size.split("x");int width=Integer.parseInt(shape[0]),height=Integer.parseInt(shape[1]);
                if(parameters.has("width")&&parameters.getInt("width")!=width||parameters.has("height")&&parameters.getInt("height")!=height)throw new IOException("MESH_VIDEO_SIZE_CONFLICT");
                parameters.put("width",width).put("height",height);
            }
        }else throw new IOException("MESH_MEDIA_TASK_UNSUPPORTED");
        if(input.has("artifacts")||input.has("transcripts"))throw new IOException("MESH_PUBLIC_LMA_HISTORY_REFERENCE_FORBIDDEN");
        org.json.JSONArray selected=references(operation,raw,inputs);
        if(selected.length()>0)input.put("artifacts",selected);
        String prompt=input.getString("prompt");if(prompt.trim().isEmpty()||prompt.length()>16000||prompt.indexOf(0)>=0)throw new IOException("MESH_PROMPT_LIMIT");
        JSONObject defaults=recipeDefaultsOnly?new JSONObject():app.bundles.settings(bundle).getJSONObject("values");
        ParameterSchema schema=app.bundles.parameters(bundle);JSONObject fields=schema.json().optJSONObject("fields");
        if(fields!=null&&fields.has("executionBackend")){if(parameters.has("executionBackend")&&!approvedBackend.equals(parameters.getString("executionBackend")))throw new IOException("MESH_APPROVED_BACKEND_REQUIRED");defaults.put("executionBackend",approvedBackend);}
        JSONObject normalized=schema.normalize(defaults,parameters);
        if(normalized.getJSONArray("adjustments").length()!=0)throw new IOException("MESH_RECIPE_PARAMETERS_WOULD_CHANGE");
        JSONObject values=normalized.getJSONObject("values");
        long width=MeshJson.integer(values,"width",1,maxWidth),height=MeshJson.integer(values,"height",1,maxHeight);
        if(Math.multiplyExact(width,height)>Math.multiplyExact(maxWidth,maxHeight))throw new IOException("MESH_MEDIA_PIXEL_LIMIT");
        if(task.equals("video.generate")){
            long frames=MeshJson.integer(values,"frames",1,maxFrames),fps=MeshJson.integer(values,"fps",1,120);
            if(frames>Math.multiplyExact(maxSeconds,fps)+1)throw new IOException("MESH_VIDEO_DURATION_LIMIT");
            if(raw.has("seconds")){
                Object seconds=raw.get("seconds");long requested;
                if(seconds instanceof String&&((String)seconds).matches("[1-9][0-9]{0,3}"))requested=Long.parseLong((String)seconds);
                else requested=MeshJson.integer(raw,"seconds",1,maxSeconds);
                if(requested>maxSeconds||Math.multiplyExact(requested,fps)!=frames-1)throw new IOException("MESH_EXPLICIT_VIDEO_FRAME_MAPPING_REQUIRED");
            }
        }
        JSONObject request=new JSONObject().put("bundleId",bundle).put("type",task).put("input",input).put("parameters",values).put("allowUnmeasured",false);
        return TaskInput.validate(request);
    }
    /** Exact internal normalized file_id binding, with no URL/path/history
     * fallback. The public compatibility layer must first validate its dialect. */
    public static org.json.JSONArray references(String operation,JSONObject raw,java.util.List<MeshLease.InputAsset> inputs)throws Exception{
        if(!java.util.Arrays.asList("OPENAI_IMAGES_GENERATIONS_V1","OPENAI_IMAGES_EDITS_V1","OPENAI_VIDEOS_V1").contains(operation))throw new IOException("MESH_REFERENCE_OPERATION");
        java.util.Set<String> referenced=new java.util.HashSet<>();
        if(operation.equals("OPENAI_IMAGES_EDITS_V1"))reference(raw.get("image"),referenced);
        if(operation.equals("OPENAI_VIDEOS_V1")&&raw.has("input_reference"))reference(raw.get("input_reference"),referenced);
        if(operation.equals("OPENAI_IMAGES_GENERATIONS_V1")&&(raw.has("image")||raw.has("input_reference")))throw new IOException("MESH_UNDECLARED_REFERENCE_OPERATION");
        org.json.JSONArray selected=new org.json.JSONArray();java.util.Set<String> roles=new java.util.HashSet<>();
        for(MeshLease.InputAsset asset:inputs){if(!referenced.remove(asset.id)||!roles.add(asset.role))throw new IOException("MESH_UNREFERENCED_SIGNED_ASSET");selected.put(asset.id);}
        if(!referenced.isEmpty())throw new IOException("MESH_ORIGINAL_REFERENCE_ASSET_REQUIRED");return selected;
    }
    private static void reference(Object raw,java.util.Set<String> referenced)throws Exception{
        org.json.JSONArray values=raw instanceof org.json.JSONArray?(org.json.JSONArray)raw:new org.json.JSONArray().put(raw);if(values.length()<1||values.length()>4)throw new IOException("MESH_REFERENCE_LIMIT");
        for(int i=0;i<values.length();i++)if(!referenced.add(fileReference(values.get(i))))throw new IOException("MESH_DUPLICATE_REFERENCE");
    }
    private static String fileReference(Object value)throws Exception{
        if(!(value instanceof JSONObject))throw new IOException("MESH_NORMALIZED_OPENAI_FILE_ID_REQUIRED");
        JSONObject file=(JSONObject)value;MeshJson.fields(file,"file_id");String id=MeshJson.string(file,"file_id");
        if(!id.matches("[A-Za-z][A-Za-z0-9_-]{2,127}"))throw new IOException("MESH_REFERENCE_ID");return id;
    }
}
