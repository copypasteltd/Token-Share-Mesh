package com.lma.app;

import android.Manifest;
import android.app.*;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.*;
import android.view.*;
import android.widget.*;
import com.lma.app.mesh.MeshJson;
import com.lma.app.mesh.MeshJournal;
import com.lma.app.mesh.MeshDeviceIdentity;
import org.json.JSONObject;
import java.io.*;
import java.util.Arrays;
import java.util.concurrent.*;

/** NB04 local owner controls. No media previews, prompt views, broad storage permission or remote bridge. */
public final class MeshProviderActivity extends Activity {
    private static final int IMPORT_APPROVAL=701,NOTIFICATIONS=702,IMPORT_RENTAL=703;
    private final Handler main=new Handler(Looper.getMainLooper());
    private final ExecutorService files=Executors.newSingleThreadExecutor(r->new Thread(r,"Mesh-owner-import"));
    private MeshProviderController controller;
    private TextView status,identity;
    private LinearLayout body;
    private boolean bound,destroyed;
    private final ServiceConnection connection=new ServiceConnection(){
        @Override public void onServiceConnected(ComponentName name,IBinder binder){
            if(!(binder instanceof MeshServiceBinder)){show("本机控制服务暂不可用");return;}
            controller=((MeshServiceBinder)binder).controller();refresh();
        }
        @Override public void onServiceDisconnected(ComponentName name){controller=null;show("服务已断开；原任务占用不会自动解除");}
    };
    private final Runnable poll=new Runnable(){@Override public void run(){if(destroyed)return;refresh();main.postDelayed(this,1000);}};
    @Override public void onCreate(Bundle state){
        super.onCreate(state);getWindow().setStatusBarColor(Color.BLACK);getWindow().setNavigationBarColor(Color.BLACK);
        ScrollView scroll=new ScrollView(this);scroll.setBackgroundColor(Color.rgb(246,244,234));body=new LinearLayout(this);body.setOrientation(LinearLayout.VERTICAL);body.setPadding(dp(22),dp(28),dp(22),dp(30));scroll.addView(body);setContentView(scroll);
        text("TOKEN SHARE MESH",15,true);text("让闲置\n开始创造收益。",34,true);
        text(Build.MANUFACTURER+" "+Build.MODEL,18,true);
        text("你决定何时共享、使用哪些已安装模型。客户的提示词和生成内容不在这里展示。",15,false);
        status=text("正在连接本机服务…",17,true);style(status,Color.rgb(217,255,102));
        button("01  创建设备公钥",Color.rgb(255,218,75),()->withControl(c->observe(c.initializeIdentity(),key->{identity.setText("设备公钥\n"+key);((ClipboardManager)getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("设备公钥",key));show("设备公钥已复制，可用于绑定本人设备");})));
        identity=text("公钥用于设备绑定，私钥保留在本机。",13,false);
        button("02  导入本人批准的配置",Color.WHITE,()->{Intent intent=new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("application/json").addCategory(Intent.CATEGORY_OPENABLE);startActivityForResult(intent,IMPORT_APPROVAL);});
        button("03  开启本机共享准备",Color.rgb(217,255,102),()->{
            if(Build.VERSION.SDK_INT>=33&&checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED){requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS},NOTIFICATIONS);return;}
            if(!getSystemService(NotificationManager.class).areNotificationsEnabled()){show("请先允许通知，以便随时查看和停止共享");return;}
            withControl(c->observe(c.enable(),value->show("本机已准备；市场接单仍需通过设备资格核验")));
        });
        button("暂停共享",Color.rgb(255,151,183),()->withControl(c->observe(c.disable(),value->show("正在停止接单并处理原任务"))));
        button("初始化本机数据通道证书",Color.WHITE,()->withControl(c->observe(c.initializeRentalTls(),pin->{
            ((ClipboardManager)getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("本机TLS证书指纹",pin));
            new AlertDialog.Builder(this).setTitle("核对本机数据通道身份").setMessage("证书SHA-256已复制；请通过独立可信方式写入本人配置及原客户端。不会打开端口或启用接单。\n\n"+pin).setPositiveButton("我知道了",null).show();
        })));
        button("导入小时租赁配置",Color.WHITE,()->{Intent intent=new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("application/json").addCategory(Intent.CATEGORY_OPENABLE);startActivityForResult(intent,IMPORT_RENTAL);});
        button("准备原小时租赁",Color.rgb(217,255,102),()->withControl(c->observe(c.prepareRental(),value->show("已保留原租赁准备，等待就绪确认"))));
        button("同步原租赁状态",Color.WHITE,()->withControl(c->observe(c.refreshRentalControl(),value->show("已同步原租赁状态"))));
        button("重启后恢复原租赁",Color.WHITE,()->withControl(c->observe(c.recoverRentalAfterReboot(),value->show("原租赁准备已清理"))));
        button("同步原租赁清理回执",Color.WHITE,()->withControl(c->observe(c.retryRentalCleanupReports(),this::showCleanupRecovery)));
        button("选择原清理报告恢复",Color.WHITE,()->withControl(c->observe(c.rentalCleanupStatus(),this::chooseOriginalCleanup)));
        button("拒绝后重新报告清理",Color.WHITE,()->withControl(c->observe(c.rentalCleanupStatus(),this::chooseRejectedCleanup)));
        button("重新提交原执行回执",Color.WHITE,()->withControl(c->observe(c.retryReports(),value->show("已处理可恢复的原执行回执"))));
        button("重试原任务清理",Color.WHITE,()->withControl(c->observe(c.retryOwnedCleanup(),value->show("原任务已清理，请重新检查共享条件"))));
        button("设备重启后恢复",Color.WHITE,()->withControl(c->observe(c.recoverAfterReboot(),value->show("已恢复原设备占用记录，请重新开启共享"))));
        button("打开本机模型工作台",Color.rgb(162,201,255),()->startActivity(new Intent(this,MainActivity.class)));
        text("计费单位：小时 / M token\n图片和视频只展示任务状态，不公开生成内容。",13,false);
        Intent service=new Intent(this,LmaService.class).setAction("MESH_CONTROL_START");
        startForegroundService(service);bound=bindService(new Intent(this,LmaService.class).setAction("MESH_LOCAL_CONTROL"),connection,Context.BIND_AUTO_CREATE);main.post(poll);
    }
    private interface ControlAction{void run(MeshProviderController controller);}
    private void withControl(ControlAction action){if(controller==null){show("本机服务尚未连接");return;}action.run(controller);}
    private interface Success<T>{void accept(T value);}
    private <T> void observe(CompletableFuture<T> future,Success<T> success){future.whenComplete((value,error)->main.post(()->{if(destroyed)return;if(error!=null){show(friendly(error));return;}success.accept(value);refresh();}));}
    private void refresh(){if(controller==null||status==null)return;JSONObject state=controller.status();String phase=state.optString("state");
        String label="DISABLED".equals(phase)?"共享已关闭":"APPROVED".equals(phase)?"配置已批准":"READY".equals(phase)?"本机已准备":"EXECUTING".equals(phase)?"正在执行原任务":"QUARANTINED".equals(phase)?"原任务需要恢复":"正在处理";
        if("RENTAL_APPROVED".equals(phase))label="小时租赁配置已批准";if("RENTAL_PREPARED".equals(phase))label="原租赁已保留准备";if("RENTAL_CONTROLLED".equals(phase))label="原租赁状态已确认";if("RENTAL_EXECUTING".equals(phase))label="正在执行原会话调用";
        JSONObject cleanup=state.optJSONObject("rental_cleanup");org.json.JSONArray reports=cleanup==null?null:cleanup.optJSONArray("items");String cleanupText="";
        if(reports!=null&&reports.length()>0){JSONObject last=reports.optJSONObject(reports.length()-1);if(last!=null)cleanupText="\n租赁清理："+cleanupLabel(last.optString("verification_state"))+"\n清理回执不代表费用或到账确认";}
        if(state.optBoolean("cleanup_report_busy"))cleanupText="\n正在同步原清理回执；不会重新执行";
        status.setText(label+"\n"+state.optString("model_name")+"\n"+(state.optBoolean("market_qualified")?"设备资格已确认":"市场接单尚未开放")+cleanupText);
    }
    @Override protected void onActivityResult(int request,int result,Intent data){
        super.onActivityResult(request,result,data);if(request!=IMPORT_APPROVAL&&request!=IMPORT_RENTAL||result!=RESULT_OK||data==null)return;Uri uri=data.getData();final boolean rental=request==IMPORT_RENTAL;
        if(uri==null||!"content".equals(uri.getScheme())){show("请使用系统文件选择器选择配置文件");return;}
        files.execute(()->{byte[] raw=null;try(InputStream input=getContentResolver().openInputStream(uri);ByteArrayOutputStream output=new ByteArrayOutputStream()){
            if(input==null)throw new IOException("MESH_CONFIG_IMPORT");byte[] buffer=new byte[4096];int count;while((count=input.read(buffer))!=-1){if(output.size()+count>65536)throw new IOException("MESH_CONFIG_IMPORT_LIMIT");output.write(buffer,0,count);}raw=output.toByteArray();JSONObject config=MeshJson.parse(raw,65536),approval=config.getJSONObject(rental?"kernel":"approval");
            String issuer=MeshJournal.sha(MeshDeviceIdentity.decoded(config.getString("issuer_public_key"),32));
            com.lma.app.mesh.MeshRentalIngressPolicy ingress=rental?com.lma.app.mesh.MeshRentalIngressPolicy.optional(config):null;
            String local=ingress==null?"不打开租赁数据监听":"明确允许本机STANDARD数据入口："+ingress.origin()+"\n固定证书SHA-256："+ingress.certificateSha256+"\n（仅本机、无LAN；每次仍核原Bearer；不要把凭据粘贴到页面）";
            String message="请确认这是你本人选择的配置，并从可信渠道核对签发公钥指纹。\n\n服务："+config.getString("control_origin")+"\n模型："+approval.getString("bundle_id")+"\n后端："+approval.getString("backend")+"\n"+local+"\n签发公钥指纹：\n"+issuer;
            final byte[] chosen=raw;raw=null;main.post(()->{
                if(destroyed){Arrays.fill(chosen,(byte)0);return;}
                new AlertDialog.Builder(this).setTitle("确认本人批准的配置").setMessage(message).setPositiveButton("已核对，批准",(dialog,which)->{
                    if(controller==null){Arrays.fill(chosen,(byte)0);show("本机服务尚未连接");return;}
                    CompletableFuture<JSONObject> approved=rental?controller.importRentalApproval(chosen):controller.importApproval(chosen);Arrays.fill(chosen,(byte)0);observe(approved,value->show("已保存本人批准的内核与共享条件"));
                }).setNegativeButton("取消",(dialog,which)->Arrays.fill(chosen,(byte)0)).setOnCancelListener(dialog->Arrays.fill(chosen,(byte)0)).show();
            });
        }catch(Exception error){main.post(()->{if(!destroyed)show("配置未导入，请检查文件是否完整");});}finally{if(raw!=null)Arrays.fill(raw,(byte)0);}});
    }
    private static String cleanupLabel(String state){
        if("PENDING".equals(state))return "等待独立核验";
        if("CONFIRMED".equals(state))return "原物理槽已独立确认";
        if("REJECTED".equals(state))return "核验未通过，原报告保留";
        if("UNKNOWN".equals(state))return "回执未知，可恢复原请求";
        if("LEGACY_SCOPE_UNAVAILABLE".equals(state))return "旧范围需受控恢复";
        return "本机已清理，报告尚未确认";
    }
    private void showCleanupRecovery(JSONObject result){
        JSONObject receipt=result.optJSONObject("receipt");
        if(receipt!=null)show(cleanupLabel(receipt.optString("verification_state"))+"；不代表计费或到账");
        else show(result.optInt("legacy_scope_unavailable",0)>0?"旧清理记录缺原范围，不能自动补报":"暂无可自动恢复的原清理报告");
    }
    private void chooseOriginalCleanup(JSONObject result){
        org.json.JSONArray rows=result.optJSONArray("items");java.util.List<JSONObject> originals=new java.util.ArrayList<>();java.util.List<String> labels=new java.util.ArrayList<>();
        if(rows!=null)for(int i=0;i<rows.length();i++){JSONObject row=rows.optJSONObject(i);if(row!=null&&java.util.Arrays.asList("PENDING","UNKNOWN","NOT_REPORTED").contains(row.optString("verification_state"))){originals.add(row);labels.add(row.optString("session_id")+" / "+cleanupLabel(row.optString("verification_state")));}}
        if(originals.isEmpty()){show("没有待恢复的原清理报告");return;}
        new AlertDialog.Builder(this).setTitle("恢复原报告，不重新执行").setItems(labels.toArray(new String[0]),(dialog,index)->{JSONObject row=originals.get(index);withControl(c->observe(c.retryOriginalRentalCleanup(row.optString("session_id"),row.optString("local_generation")),value->show(cleanupLabel(value.optString("verification_state"))+"；资金仍单独核实")));}).setNegativeButton("取消",null).show();
    }
    private void chooseRejectedCleanup(JSONObject result){
        org.json.JSONArray rows=result.optJSONArray("items");
        java.util.List<JSONObject> rejected=new java.util.ArrayList<>();java.util.List<String> labels=new java.util.ArrayList<>();
        if(rows!=null)for(int i=0;i<rows.length();i++){
            JSONObject row=rows.optJSONObject(i);
            if(row!=null&&"REJECTED".equals(row.optString("verification_state"))){rejected.add(row);labels.add(row.optString("session_id")+" / 本机代次 "+row.optString("local_generation"));}
        }
        if(rejected.isEmpty()){show("没有已保存的独立拒绝回执；未知结果请先同步原报告");return;}
        new AlertDialog.Builder(this).setTitle("选择原清理报告").setItems(labels.toArray(new String[0]),(dialog,index)->{
            JSONObject row=rejected.get(index);
            new AlertDialog.Builder(this).setTitle("确认重新报告原清理")
                .setMessage("仅为同一已清理会话追加新版本签名报告，旧拒绝记录仍保留。不会启动模型、自动批准核验、收费或释放预算。")
                .setPositiveButton("确认重新报告",(d,w)->withControl(c->observe(c.retryRejectedRentalCleanup(row.optString("session_id"),row.optString("local_generation")),value->show(cleanupLabel(value.optString("verification_state"))+"；预算仍待单独核实"))))
                .setNegativeButton("取消",null).show();
        }).setNegativeButton("取消",null).show();
    }
    private String friendly(Throwable error){
        Throwable cause=error;while(cause.getCause()!=null)cause=cause.getCause();String code=cause.getMessage();
        if(code!=null&&code.contains("CLEANUP_REPORT_PENDING"))return "原清理回执尚未确认；请稍后恢复原请求，不会重新执行";
        if(code!=null&&code.contains("CLEANUP_SCOPE_UNAVAILABLE"))return "旧清理记录缺少原批准范围，请保留记录并进行受控恢复";
        if(code!=null&&code.contains("REBOOT_REQUIRED"))return "请先重启手机，再恢复原任务；不会强行清空占用";
        if(code!=null&&(code.contains("DISABLE_BEFORE")||code.contains("DISABLE_AND_CLEAN")))return "请先暂停共享，并完成原任务清理";
        if(code!=null&&code.contains("RENTAL_TLS_NOT_INITIALIZED"))return "请先显式初始化本机数据通道证书，再独立核对指纹并导入配置";
        if(code!=null&&code.contains("RENTAL_TLS_APPROVAL_MISMATCH"))return "本机数据通道证书与批准指纹不符；不要发送凭据，请独立核对身份";
        if(code!=null&&code.contains("NOT_INITIALIZED"))return "请先创建设备公钥，再导入本人批准的配置";
        if(code!=null&&code.contains("NOTIFICATIONS_REQUIRED"))return "请先允许共享通知，以便随时查看并停止共享";
        if(code!=null&&code.contains("APPROVAL_MISMATCH"))return "已安装的模型或内核与批准配置不符，请重新核对";
        if(code!=null&&code.contains("HISTORY_LIMIT"))return "本机回执空间已满，请先完成原回执处理";
        return "操作未完成，请检查配置、共享条件和原任务状态";
    }
    private TextView text(String value,int size,boolean bold){TextView view=new TextView(this);view.setText(value);view.setTextSize(size);view.setTextColor(Color.BLACK);if(bold)view.setTypeface(Typeface.DEFAULT,Typeface.BOLD);LinearLayout.LayoutParams params=new LinearLayout.LayoutParams(-1,-2);params.bottomMargin=dp(18);view.setLayoutParams(params);body.addView(view);return view;}
    private void button(String title,int color,Runnable action){Button button=new Button(this);button.setText(title);button.setTextColor(Color.BLACK);button.setTextSize(16);button.setTypeface(Typeface.DEFAULT,Typeface.BOLD);button.setAllCaps(false);style(button,color);LinearLayout.LayoutParams params=new LinearLayout.LayoutParams(-1,dp(60));params.bottomMargin=dp(14);button.setLayoutParams(params);button.setOnClickListener(view->action.run());body.addView(button);}
    private void style(TextView view,int color){GradientDrawable background=new GradientDrawable();background.setColor(color);background.setStroke(dp(3),Color.BLACK);view.setBackground(background);view.setPadding(dp(14),dp(12),dp(14),dp(12));}
    private int dp(int value){return Math.round(value*getResources().getDisplayMetrics().density);}
    private void show(String text){if(!destroyed)Toast.makeText(this,text,Toast.LENGTH_LONG).show();}
    @Override protected void onDestroy(){destroyed=true;main.removeCallbacksAndMessages(null);if(bound)unbindService(connection);files.shutdownNow();super.onDestroy();}
}
