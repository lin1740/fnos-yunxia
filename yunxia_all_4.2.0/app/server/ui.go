package main

// 控制台页面（单页）：投屏 / 设备 / 终端 / 文件 / 日志
const consolePage = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<!-- PWA：安装到桌面/主屏幕，独立窗口打开，不显示浏览器地址栏 -->
<link rel="manifest" href="manifest.webmanifest">
<meta name="theme-color" content="#0f1620">
<meta name="mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">
<meta name="apple-mobile-web-app-title" content="云匣">
<link rel="apple-touch-icon" href="__ICON__">
<script>
/* 【三重兜底鉴权】飞牛网关对 Set-Cookie 的处理不稳定时，cookie 可能存不下：
   登录返回 200 但刷新后又回到登录页。这里把登录 token 放到 localStorage，
   所有请求用 Authorization 头带上；URL 上的 ?t= 收下后立刻清理掉。 */
(function(){
  var T='';
  try{T=localStorage.getItem('fncast_token')||'';}catch(e){}
  var m=location.search.match(/[?&]t=([^&]+)/);
  if(m&&m[1]){
    T=decodeURIComponent(m[1]);
    try{localStorage.setItem('fncast_token',T);}catch(e){}
    try{history.replaceState(null,'','./');}catch(e){}
  }
  var _f=window.fetch;
  window.fetch=function(u,o){
    o=o||{};
    try{o.credentials='include';}catch(e){}
    if(T){
      var h=o.headers;
      if(h&&typeof h.set==='function'&&typeof h.append==='function'){h.set('Authorization','Bearer '+T);}
      else{h=h||{};h['Authorization']='Bearer '+T;o.headers=h;}
    }
    return _f.call(window,u,o).catch(function(err){
      try{if(window.__fncastNetFail)window.__fncastNetFail(err);}catch(e){}
      throw err;
    });
  };
  window.xhrAuthed=function(method,url){
    var x=new XMLHttpRequest();
    x.open(method,url);
    try{x.withCredentials=true;}catch(e){}
    var tk=T;
    if(!tk){try{tk=localStorage.getItem('fncast_token')||'';}catch(e){}}
    if(tk){try{x.setRequestHeader('Authorization','Bearer '+tk);}catch(e){}}
    return x;
  };
})();
</script>
<meta name="viewport" content="width=device-width,initial-scale=1"><title>云匣</title>
<script>
var themeChoice="system";
try{themeChoice=localStorage.getItem("fncast_theme")||"system"}catch(e){}
if(themeChoice!=="dark"&&themeChoice!=="light")themeChoice="system";
function applyTheme(choice){
  themeChoice=choice;
  document.documentElement.dataset.theme=choice;
}
applyTheme(themeChoice);
window.__fncastNetFail=function(err){
  var m=String((err&&err.message)||err||'');
  if(!/NetworkError|Failed to fetch|Network request failed|Load failed/i.test(m))return;
  if(window.__fncastNetBannerShown)return;window.__fncastNetBannerShown=true;
  var show=function(){
    if(!document.body||document.getElementById('fncastNetBanner'))return;
    var b=document.createElement('div');b.id='fncastNetBanner';
    b.style.cssText='position:fixed;left:0;right:0;bottom:0;z-index:99999;padding:12px 16px;background:#7a1f2b;color:#fff;font:14px/1.55 system-ui,sans-serif;display:flex;gap:12px;align-items:center;justify-content:center;flex-wrap:wrap;box-shadow:0 -2px 12px rgba(0,0,0,.25)';
    var t=document.createElement('span');
    t.textContent=location.protocol==='https:'?'页面请求失败：HTTPS 自签证书未被浏览器信任或证书已更新。请点「刷新页面」，在浏览器提示里选择“高级 → 继续访问/接受风险”。':'页面请求失败：可能是网络中断或服务刚启动，请点「刷新页面」重试。';
    var btn=document.createElement('button');btn.textContent='刷新页面';btn.style.cssText='padding:6px 14px;border:0;border-radius:8px;background:#fff;color:#7a1f2b;font-weight:600;cursor:pointer';btn.onclick=function(){location.reload()};
    b.appendChild(t);b.appendChild(btn);document.body.appendChild(b);
  };
  if(document.body)show();else document.addEventListener('DOMContentLoaded',show);
};
function fncastNetErrText(prefix,e){
  var m=String((e&&e.message)||e||'');
  if(/NetworkError|Failed to fetch|Network request failed|Load failed/i.test(m)){
    if(location.protocol==='https:')return prefix+'：HTTPS 自签证书未被浏览器信任或已更换。请刷新页面并在证书提示里选择“高级 → 继续访问/接受风险”；也可改用 http://'+location.hostname+':18445 访问。';
    return prefix+'：网络中断或服务未启动，请点「重试」或刷新页面。';
  }
  return prefix+'：'+m;
}
</script>
<style>
:root{
--bg:#f3f7fb;--bg2:#eaf1fa;--card:#fff;--card2:#edf4fc;--line:#d6e2ef;--line2:#b5c9df;
--txt:#192b40;--sub:#36516e;--dim:#4e6782;--accent:#275ec2;--accent2:#2458b2;
--ok:#2fd39a;--warn:#f5a524;--bad:#f87171;--r:14px;
--rail:#e9f2fc;--field:#f7faff;--hover:#ddeafb;--connected:#127453;
--error-text:#9c2438;--warning-text:#865000;--overlay:rgba(244,248,253,.94);
color-scheme:light;
}
:root[data-theme="dark"]{
--bg:#101622;--bg2:#151e2e;--card:#1a2434;--card2:#243247;--line:#35465f;--line2:#4b6280;
--txt:#edf4fc;--sub:#c1cee0;--dim:#a0b3cc;--accent:#85adff;--accent2:#a5c3ff;
--rail:#131c29;--field:#111a29;--hover:#2d3e58;--connected:#88e4bd;
--error-text:#ffb1bd;--warning-text:#ffd58c;--overlay:rgba(17,26,41,.94);
color-scheme:dark;
}
@media(prefers-color-scheme:dark){
:root[data-theme="system"]{
--bg:#101622;--bg2:#151e2e;--card:#1a2434;--card2:#243247;--line:#35465f;--line2:#4b6280;
--txt:#edf4fc;--sub:#c1cee0;--dim:#a0b3cc;--accent:#85adff;--accent2:#a5c3ff;
--rail:#131c29;--field:#111a29;--hover:#2d3e58;--connected:#88e4bd;
--error-text:#ffb1bd;--warning-text:#ffd58c;--overlay:rgba(17,26,41,.94);
color-scheme:dark;
}
}
*{box-sizing:border-box;-webkit-tap-highlight-color:transparent}
html,body{margin:0;height:100%;overflow:hidden;background:var(--bg);color:var(--txt);
font:14px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;
-webkit-font-smoothing:antialiased}
#app{display:flex;height:100%}
/* ============ 侧栏 ============ */
#side{width:78px;flex:none;background:linear-gradient(180deg,var(--card),var(--rail));
border-right:1px solid var(--line);display:flex;flex-direction:column;align-items:center;
padding:18px 0;gap:6px;z-index:5}
.logo{width:36px;height:36px;object-fit:contain;border-radius:11px;display:grid;place-items:center;margin-bottom:14px;
background:linear-gradient(135deg,#4d7cfe,#7aa2ff);box-shadow:0 6px 18px rgba(77,124,254,.4);
font-size:15px;font-weight:700;color:#fff}
.nav{width:58px;padding:10px 0 8px;border-radius:12px;display:flex;flex-direction:column;
align-items:center;gap:4px;cursor:pointer;color:var(--dim);transition:.18s;position:relative}
.nav span{font-size:11px;letter-spacing:.2px}
.nav em{font-style:normal;font-size:17px;line-height:1}
.nav:hover{background:var(--card2);color:var(--accent2)}
.nav.on{background:rgba(77,124,254,.14);color:var(--accent2)}
.nav.on::before{content:"";position:absolute;left:-11px;top:50%;transform:translateY(-50%);
width:3px;height:22px;border-radius:0 3px 3px 0;background:var(--accent)}
/* ============ 主区 ============ */
#main{flex:1;display:flex;flex-direction:column;min-width:0;background:
radial-gradient(1000px 500px at 50% -10%,rgba(77,124,254,.09),transparent 70%),var(--bg)}
#top{height:60px;flex:none;display:flex;align-items:center;gap:12px;padding:0 22px;
border-bottom:1px solid var(--line);backdrop-filter:blur(8px)}
#top h1{margin:0;font-size:15px;font-weight:600;letter-spacing:.2px}
.chip{display:inline-flex;align-items:center;gap:7px;height:28px;padding:0 12px;border-radius:9px;
background:var(--card);border:1px solid var(--line);color:var(--sub);font-size:12px}
.chip b{font-weight:600;color:var(--txt)}
.chip.ok{border-color:rgba(47,211,154,.3);background:rgba(47,211,154,.08);color:var(--connected)}
.dot{width:7px;height:7px;border-radius:50%;background:#4b5a70;flex:none}
.chip.ok .dot{background:var(--ok);box-shadow:0 0 8px var(--ok)}
.spacer{margin-left:auto}
/* ============ 投屏 ============ */
#stageWrap{flex:1;display:flex;min-height:0;padding:18px 22px 0;gap:16px}
#stage{flex:1;min-width:0;min-height:0;position:relative;display:flex;align-items:center;justify-content:center;
border-radius:var(--r);border:1px solid var(--line);overflow:hidden;
background:radial-gradient(circle at 50% 30%,#0e1420,#070a10 72%)}
#v,#wsCanvas{position:absolute;inset:0;margin:auto;width:100%;height:100%;object-fit:contain;object-position:center;background:#000;display:none;
border-radius:8px;box-shadow:0 24px 70px rgba(0,0,0,.75);touch-action:none}
/* 透明触控层：部分手机浏览器/WebView 会把 <video> 上的触摸吃掉，导致能看不能点。
   触控统一由这一层接收，视频/画布只负责显示；z-index 低于弹窗、旋转/全屏按钮。 */
#touchPad{position:absolute;inset:0;z-index:2;display:block;background:transparent;
touch-action:none;user-select:none;-webkit-user-select:none;cursor:pointer}
#hint{position:absolute;text-align:center;color:var(--dim);font-size:13px;line-height:2}
#hint b{display:block;color:var(--sub);font-size:14px;margin-bottom:4px;font-weight:500}
#stage:fullscreen,#stage.stage-full{width:100%;height:100%;background:#000;border:0;border-radius:0}
#stage.stage-full{position:fixed;inset:0;height:100vh;height:100dvh;z-index:100}
#fsExit{display:none;position:absolute;z-index:6;top:max(8px,env(safe-area-inset-top));right:max(8px,env(safe-area-inset-right))}
#stage:fullscreen #fsExit,#stage.stage-full #fsExit{display:block}
/* 右侧信息栏 */
#aside{width:212px;flex:none;display:flex;flex-direction:column;gap:12px}
.pane{background:var(--card);border:1px solid var(--line);border-radius:var(--r);padding:14px}
.pane h4{margin:0 0 10px;font-size:11.5px;font-weight:600;color:var(--dim);letter-spacing:.6px}
.kv{display:flex;justify-content:space-between;align-items:center;padding:5px 0;font-size:12.5px}
.kv span{color:var(--dim)}
.kv b{font-weight:600;font-variant-numeric:tabular-nums}
/* ============ 工具栏 ============ */
#tools{height:74px;flex:none;display:flex;align-items:center;justify-content:center;gap:10px;padding:0 22px}
.tb{width:52px;height:52px;border-radius:13px;background:var(--card);border:1px solid var(--line);
display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;
cursor:pointer;color:var(--sub);font-size:10.5px;transition:.16s}
.tb em{font-style:normal;font-size:16px;line-height:1}
.tb:hover{background:var(--card2);color:#fff;transform:translateY(-1px);border-color:var(--line2)}
.tb:active{transform:translateY(0)}
.tb.primary{width:96px;background:linear-gradient(160deg,#5a83ff,#3b64ee);border-color:#3b64ee;
color:#fff;box-shadow:0 10px 26px rgba(59,100,238,.35)}
.tb.primary:hover{background:linear-gradient(160deg,#6b90ff,#4a72f5)}
.tb[disabled]{opacity:.4;cursor:not-allowed;transform:none}
.sep{width:1px;height:30px;background:var(--line);margin:0 6px}
#p-log.on{display:flex;flex-direction:column;overflow:hidden}
#p-log .card{display:flex;flex-direction:column;flex:1;min-height:0;margin:0}
#lout{flex:1;min-height:0;max-height:none;overflow:auto;overscroll-behavior:contain;overflow-wrap:anywhere;
 background:var(--field);color:var(--txt);font-size:14px;line-height:1.65}
#logStatus{margin:0 0 10px;color:var(--sub);overflow-wrap:anywhere}
.log-error{color:var(--error-text)}.log-warn{color:var(--warning-text)}.log-ok{color:#36d399}.log-section{color:#75a7ff;font-weight:700}
#playVideo{position:absolute;z-index:5;bottom:12px;left:50%;transform:translateX(-50%)}
/* ============ 面板 ============ */
.panel{display:none;flex:1;overflow:auto;padding:20px 22px;min-height:0}
.panel.on{display:block}
.card{background:var(--card);border:1px solid var(--line);border-radius:var(--r);
padding:18px;margin-bottom:14px}
.card h3{margin:0 0 14px;font-size:13px;font-weight:600;color:var(--sub)}
.row{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:14px}
input,select{background:var(--field);color:var(--txt);border:1px solid var(--line);border-radius:10px;
padding:9px 12px;font:12.5px/1.4 inherit;outline:none;transition:.15s}
input:focus,select:focus{border-color:var(--accent);box-shadow:0 0 0 3px rgba(77,124,254,.12)}
button{background:var(--card2);color:var(--sub);border:1px solid var(--line);border-radius:10px;
padding:9px 15px;font:12.5px/1 inherit;cursor:pointer;transition:.15s}
button:hover{background:var(--hover);color:var(--txt);border-color:var(--line2)}
button.primary{background:linear-gradient(160deg,#5a83ff,#3b64ee);border-color:#3b64ee;color:#fff}
pre{background:var(--field);border:1px solid var(--line);border-radius:12px;padding:14px;overflow:auto;
max-height:calc(100vh - 250px);margin:0;color:var(--txt);
font:12px/1.65 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;white-space:pre-wrap}
table{width:100%;border-collapse:collapse;font-size:12.5px}
th{text-align:left;padding:9px 10px;color:var(--dim);font-weight:500;font-size:11px;
letter-spacing:.5px;border-bottom:1px solid var(--line)}
td{padding:11px 10px;border-bottom:1px solid var(--line);color:var(--txt)}
tr:last-child td{border-bottom:0}
tbody tr:hover td{background:var(--card2)}
.tag{padding:2px 10px;border-radius:20px;font-size:11px;border:1px solid transparent;white-space:nowrap}
.tag.ok{background:rgba(47,211,154,.1);color:var(--connected);border-color:rgba(47,211,154,.28)}
.tag.bad{background:rgba(248,113,113,.1);color:var(--error-text);border-color:rgba(248,113,113,.28)}
a{color:var(--accent2);text-decoration:none}
a:hover{text-decoration:underline}
.muted{color:var(--dim)}
.home-card{position:absolute;left:50%;top:50%;transform:translate(-50%,-50%);z-index:3;width:min(360px,calc(100% - 20px));max-height:calc(100% - 20px);overflow:auto;background:var(--card);border:1px solid var(--line);
 border-radius:16px;padding:22px;box-shadow:0 12px 35px rgba(29,61,104,.15)}
.home-hd{display:flex;align-items:center;gap:12px;margin-bottom:16px}
.home-hd img{width:42px;height:42px;border-radius:11px}
.home-hd h2{margin:0;font-size:15px;font-weight:600}
.home-hd p{margin:2px 0 0;color:var(--dim);font-size:11.5px}
.about-hero{text-align:center;padding:12px 0 22px}.about-hero img{width:82px;height:82px;border-radius:20px}
.about-hero h2{margin:12px 0 2px;font-size:20px}.about-hero p{margin:2px 0;color:var(--dim)}
.about-list{max-width:760px;margin:auto}.about-link{display:grid;grid-template-columns:110px 1fr 18px;align-items:center;min-height:54px;border-top:1px solid var(--line);color:var(--txt);width:100%;text-align:left;background:none;border-left:0;border-right:0;border-bottom:0;border-radius:0;padding:0}
.about-link>span:first-child{color:var(--dim)}.about-link b{font-weight:600}.about-arrow{text-align:right;color:var(--accent)}
.rank-foot{display:flex;align-items:center;justify-content:center;gap:6px;margin:4px auto 0;padding:0 12px;color:var(--dim);font-size:12px;line-height:1.6;text-align:center}
.rank-foot[hidden]{display:none}.rank-foot #userRank{font-variant-numeric:tabular-nums;font-weight:400;color:var(--dim)}
.rank-help{position:relative;display:inline-flex;align-items:center;justify-content:center;flex:none}
.dev-help{vertical-align:middle;margin-left:5px}
.rank-info{display:inline-flex;align-items:center;justify-content:center;width:16px;height:16px;min-width:16px;min-height:0;padding:0;border:0;border-radius:50%;background:transparent;color:var(--dim);cursor:pointer;opacity:.78}
.rank-info svg{display:block;width:13px;height:13px}
.rank-info:hover,.rank-help.open .rank-info{color:var(--accent);opacity:1}
.rank-tip{display:none;position:absolute;left:50%;transform:translateX(-50%);top:20px;z-index:30;width:min(280px,calc(100vw - 48px));padding:11px 12px;border:1px solid var(--line);border-radius:10px;background:var(--card2);color:var(--txt);font-size:12px;line-height:1.65;text-align:left;white-space:normal;box-shadow:0 10px 30px rgba(0,0,0,.32);font-weight:400}
.rank-help.open .rank-tip{display:block}@media(hover:hover){.rank-help:hover .rank-tip{display:block}}
.license-modal{display:none;position:fixed;inset:0;z-index:50;background:rgba(0,0,0,.58);padding:28px;align-items:center;justify-content:center}.license-modal.on{display:flex}
.license-box{width:min(860px,100%);max-height:min(760px,92vh);overflow:auto;background:var(--card);border:1px solid var(--line);border-radius:16px;padding:22px;box-shadow:0 18px 60px rgba(0,0,0,.35)}
.license-head{display:flex;align-items:center;justify-content:space-between;gap:12px;position:sticky;top:-22px;background:var(--card);padding:16px 0 12px;z-index:2}.license-head h2{margin:0;font-size:18px}.license-close{padding:7px 12px}
.license-group{margin:16px 0}.license-group h3{margin:0 0 8px;font-size:14px}.license-item{padding:10px 12px;border:1px solid var(--line);border-radius:9px;background:var(--field);margin:7px 0;line-height:1.55}.license-item b{display:block}.license-item span{color:var(--dim);font-size:12px}
.op-progress{display:none;margin:12px 0;padding:12px;border:1px solid var(--line);border-radius:10px;background:var(--field)}.op-progress.on{display:block}.op-track{height:8px;overflow:hidden;border-radius:999px;background:rgba(127,142,165,.22)}.op-bar{height:100%;width:0;background:linear-gradient(90deg,#3b82f6,#60a5fa);transition:width .15s ease}.op-bar.busy{width:35%;animation:opbusy 1.15s ease-in-out infinite}.op-progress p{margin:7px 0 0;font-size:12px;color:var(--dim)}@keyframes opbusy{0%{transform:translateX(-120%)}50%{transform:translateX(105%)}100%{transform:translateX(280%)}}
.multi-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:12px;margin-top:14px}.multi-view{position:relative;min-height:220px;background:#020712;border:1px solid var(--line);border-radius:11px;overflow:hidden}.multi-view canvas{width:100%;height:100%;min-height:220px;object-fit:contain;background:#000}.multi-view b{position:absolute;left:8px;top:8px;z-index:2;padding:4px 7px;border-radius:6px;background:rgba(0,0,0,.68);font-size:11px}.multi-view button{position:absolute;right:8px;top:8px;z-index:2}
.tabbar{display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin:12px 0 8px}
.tabbar .tab{display:flex;align-items:center;gap:6px;padding:6px 10px;border:1px solid var(--line);border-radius:9px;background:var(--card);cursor:pointer;font-size:13px;color:var(--sub);max-width:260px}
.tabbar .tab span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.tabbar .tab.on{border-color:var(--accent);color:var(--accent);font-weight:600;background:var(--card2)}
.tabbar .tab .x{opacity:.55;font-size:12px}
.tabbar .tab .x:hover{opacity:1;color:var(--bad)}
.app-stage{background:#020712;border:1px solid var(--line);border-radius:11px;padding:10px;display:flex;justify-content:center;min-height:300px}
.app-tabview{display:none;flex-direction:column;gap:8px;align-items:center;width:100%}
.app-tabview.on{display:flex}
.app-tabview canvas,.app-tabview video{max-width:100%;max-height:70vh;background:#000;border-radius:8px;touch-action:none;user-select:none;-webkit-user-drag:none}
#p-apps.detached{display:block;position:fixed;inset:0;z-index:50;padding:12px;background:var(--bg);overflow:auto}
#p-apps.detached .app-tabview :is(canvas,video){max-height:calc(100dvh - 154px)}
#appLaunchers{display:flex;flex-wrap:wrap;gap:6px;max-height:180px;overflow:auto;margin:10px 0}
#appLaunchers button{max-width:100%;white-space:nowrap;text-overflow:ellipsis;overflow:hidden}
.app-tabview .row{justify-content:center}
.home-dev{padding:10px 12px;background:var(--card2);border:1px solid var(--line);border-radius:10px;
 font-size:12.5px;margin-bottom:14px;color:var(--sub)}
.home-err{padding:10px 12px;background:rgba(248,113,113,.08);border:1px solid rgba(248,113,113,.3);
 border-radius:10px;color:var(--error-text);font-size:13px;margin-bottom:14px;line-height:1.6;word-break:break-all}
.spin{position:absolute;inset:0;display:flex;flex-direction:column;align-items:center;justify-content:center;
 background:var(--overlay);backdrop-filter:blur(3px);z-index:4}
.spin .ring{width:42px;height:42px;border:3px solid rgba(77,124,254,.2);border-top-color:var(--accent);
 border-radius:50%;animation:sp 0.9s linear infinite;margin-bottom:14px}
@keyframes sp{to{transform:rotate(360deg)}}
.spin p{margin:0;color:var(--sub);font-size:12.5px}
/* 平板/窄桌面 */
@media(max-width:900px){
  #aside{display:none}
  #side{width:62px;padding:12px 0}
  .logo{width:31px;height:31px;margin-bottom:10px}
  .nav{width:54px;padding:8px 0 6px}
  .nav span{font-size:10px;white-space:nowrap;overflow:hidden}
  .nav em{font-size:16px}
  #top{padding:0 12px;gap:8px}
  #stageWrap{padding:12px 12px 0}
  #tools{gap:6px;padding:0 10px;overflow-x:auto;justify-content:flex-start}
  .tb{width:46px;height:46px;min-width:46px;font-size:9.5px}
  .tb em{font-size:14px}
  .tb.primary{width:82px;min-width:82px}
  .sep{margin:0 2px}
  .home-card{width:min(360px,94%)}
}
/* 手机竖屏：侧栏改底部导航，工具条横滑，顶部精简 */
@media(max-width:600px){
  #app{flex-direction:column}
  #side{order:2;width:100%;height:58px;flex:none;flex-direction:row;justify-content:space-around;
    padding:4px 2px;border-right:0;border-top:1px solid var(--line)}
  .logo{display:none}
  .nav{width:auto;flex:1;padding:4px 0;gap:1px}
  .nav.on::before{left:50%;top:auto;bottom:0;transform:translateX(-50%);
    width:22px;height:3px;border-radius:3px 3px 0 0}
  #main{order:1;min-height:0}
  #top{height:46px}
  #top h1{font-size:13px}
  .chip:not(#pill){display:none}
  #pill{height:24px;font-size:11px}
  #stageWrap{padding:8px}
  #stage{border-radius:10px}
  #tools{height:62px;flex:none}
  .panel{padding:12px}
  .card{padding:13px}
  input,select{font-size:16px} /* 防 iOS 聚焦缩放 */
  .home-card{padding:16px}
  .home-hd{margin-bottom:12px}
  .spin p{font-size:12px}
}
/* 矮屏 */
@media(max-height:520px){
  #top{height:42px}
  #tools{height:52px}
  .tb{width:40px;height:40px;min-width:40px}
  .tb.primary{width:70px;min-width:70px}
}


:root{--bg:#f5f5f2;--bg2:#eeefeb;--card:#fff;--card2:#f0f2ee;--line:#e1e4de;--line2:#c5cbc3;--txt:#222923;--sub:#48554c;--dim:#66736a;--accent:#34654d;--accent2:#28533e;--rail:#fafbf8;--field:#f7f8f5;--hover:#e8ede7;--connected:#286348;--r:14px;--overlay:rgba(245,247,243,.95)}
:root[data-theme=dark]{--bg:#171b19;--card:#222824;--card2:#2b332d;--line:#37423a;--line2:#536258;--txt:#edf2ed;--sub:#c5d0c7;--dim:#a1afa4;--accent:#a0d2af;--accent2:#b2dfbe;--rail:#1c211e;--field:#1b211d;--hover:#303d33;--connected:#a0d2af;--overlay:rgba(25,31,27,.95)}
html,body{font-size:14px;line-height:1.65}#main{background:var(--bg)}#side{width:220px;background:var(--rail);align-items:stretch;padding:24px 14px;gap:5px}.brand{display:flex;align-items:center;gap:11px;padding:0 8px 28px}.brand strong{display:block;font-size:15px}.brand small{display:block;color:var(--dim);font-size:11px}.brand .logo{width:38px;height:38px;margin:0;background:none;box-shadow:none}.nav{width:100%;flex-direction:row;gap:12px;padding:11px 14px;border-radius:8px}.nav span{font-size:14px}.nav em{width:20px;height:20px}.nav svg{width:100%;height:100%}.nav.on{background:var(--hover);color:var(--accent2);font-weight:650}.nav.on:before{display:none}.nav[data-p=settings]{margin-top:auto}#top{height:76px;padding:0 32px;background:var(--bg);backdrop-filter:none;border:0}#top h1{font-size:23px;font-weight:650;letter-spacing:-.5px}.chip{background:transparent;border:0;padding:0 8px}.chip.ok .dot{box-shadow:none}#stageWrap{padding:0 32px;gap:20px}#stage{background:#202522;border:0;border-radius:16px}#hint{display:none}.home-card{width:min(390px,90%);padding:28px;box-shadow:none;border:0}.home-hd h2{font-size:20px}.home-dev{background:var(--field);border:0;padding:14px;line-height:1.8}.home-hd{margin-bottom:24px}#aside{display:none;width:280px;overflow:auto}#aside.expanded{display:flex}.pane{padding:20px}.pane h4{font-size:14px;color:var(--txt)}.kv{gap:8px;flex-wrap:wrap;padding:8px 0}#tools{height:88px;gap:8px;overflow:visible;padding:12px 32px;justify-content:center}.tb{border:0;background:transparent;width:64px;height:52px;flex:none;color:var(--sub)}.tb:hover{color:var(--txt);background:var(--hover);transform:none}.tb.primary,button.primary{background:#34654d;border-color:#34654d;color:white;box-shadow:none}.tb.primary:hover,button.primary:hover{background:#28533e}.tb.primary{width:100px}.panel{padding:8px 32px 32px}.card{padding:26px;margin:0 auto 20px;max-width:1100px;border-radius:14px}.card h3{font-size:17px;color:var(--txt);margin-bottom:20px}.card p{max-width:78ch;color:var(--sub);line-height:1.8}.row{gap:12px;margin-bottom:16px}.row>*{max-width:100%}button,input,select,textarea{font:inherit;border-radius:8px;min-height:38px}button{padding:8px 14px;background:var(--card);color:var(--txt)}input,select,textarea{background:var(--field);color:var(--txt);border:1px solid var(--line);padding:8px 12px}input[type=checkbox]{min-height:0;accent-color:var(--accent)}button:focus-visible,.nav:focus-visible,summary:focus-visible{outline:2px solid var(--accent);outline-offset:3px}table{font-size:13px}th,td{padding:14px 10px}.table-scroll{overflow:auto}.action-section{border-top:1px solid var(--line);padding-top:24px;margin-top:24px}.settings-tabs{display:flex;gap:6px;flex-wrap:wrap;max-width:1100px;margin:0 auto 20px}.settings-tabs button{border:0;background:transparent;color:var(--dim)}.settings-tabs button.active{background:var(--hover);color:var(--accent2);font-weight:650}.card[data-setting][hidden]{display:none}.about-list{max-width:760px}.about-hero{padding:20px 0 36px}.about-link{gap:12px;min-height:64px;overflow-wrap:anywhere}.app-stage{color:#b8c4bb}.app-stage p{color:#b8c4bb}#moreTools{position:relative;flex:none}#moreTools summary{cursor:pointer;padding:12px;list-style:none;border:1px solid var(--line);border-radius:9px;background:var(--card)}.more-grid{position:absolute;bottom:calc(100% + 12px);right:0;z-index:10;display:grid;grid-template-columns:repeat(3,72px);gap:6px;background:var(--card);border:1px solid var(--line);padding:12px;border-radius:14px;box-shadow:0 12px 35px #0002}.more-grid .tb{width:72px}#p-term pre{min-height:260px}#p-log .card{width:100%;margin:0 auto}.license-box{box-shadow:none}
@media(max-width:1050px){#side{width:174px}#top{padding:0 20px}#stageWrap{padding:0 20px}#aside.expanded{position:absolute;right:20px;top:76px;bottom:90px;z-index:8;background:var(--bg);border:1px solid var(--line);border-radius:14px;padding:8px;box-shadow:0 10px 35px #0002}.panel{padding:8px 20px 24px}}
@media(max-width:700px){#app{flex-direction:column}#main{order:1;min-height:0}#side{order:2;width:100%;height:auto;min-height:66px;flex-direction:row;overflow-x:auto;justify-content:flex-start;align-items:center;padding:5px 8px max(5px,env(safe-area-inset-bottom));gap:3px;border:0;border-top:1px solid var(--line)}.brand{display:none}.nav,.nav[data-p=settings]{margin:0;flex:1 0 62px;min-width:62px;flex-direction:column;gap:4px;padding:8px 4px}.nav span{font-size:10px}.nav em{width:21px;height:21px}#top{height:64px;padding:0 14px;gap:6px}#top h1{font-size:20px}#top .chip:not(#pill){display:none}#inspectorToggle{font-size:12px;padding:6px 9px}#stageWrap{padding:0 12px}#stage{border-radius:12px}#aside.expanded{top:64px;right:12px;bottom:145px;width:min(320px,calc(100% - 24px))}#tools{height:70px;padding:8px 10px;gap:4px;justify-content:space-between}.tb{width:43px;min-width:0;height:48px;font-size:10px}.tb.primary{width:62px;min-width:0}#moreTools summary{font-size:11px;padding:10px 6px}.more-grid{grid-template-columns:repeat(3,65px)}.more-grid .tb{width:65px}.panel{padding:4px 12px 20px}.card{padding:18px;margin-bottom:14px}.card h3{font-size:16px}.row{gap:8px}.row input:not([type=checkbox]),.row select{min-width:0;max-width:100%}.settings-tabs{flex-wrap:nowrap;overflow:auto;padding-bottom:5px}.settings-tabs button{white-space:nowrap;flex:none}.home-card{padding:22px}.about-link{grid-template-columns:85px 1fr 12px;font-size:12px}.license-modal{padding:12px}#p-log .card{min-height:0}.app-stage{min-height:220px}}
/* —— 8 项底部导航在手机宽度下等分，避免最后一项被裁切 —— */
@media(max-width:700px){.nav,.nav[data-p=settings]{flex:1 1 0;min-width:0;padding:8px 0}.nav span{font-size:9.5px;letter-spacing:-.2px}.nav em{width:19px;height:19px}}
/* —— 局域网手动 IP 输入框留足宽度，占位文案不被截断 —— */
#lanAddr{min-width:150px!important;width:150px!important;flex:0 0 auto!important}
#p-dev .device-group .row{flex-wrap:nowrap;overflow-x:auto}
#p-dev .device-group .row>*{flex:0 0 auto}
#p-dev .device-group .row button{white-space:nowrap;padding:8px 12px}
#appPick{max-width:230px}
#p-dev table td:last-child{white-space:nowrap}
/* 2026-12-09：设备表右侧操作列统一右对齐、按钮等宽，三行右边缘落在同一条竖线上 */
#p-dev table td:last-child .file-actions{justify-content:flex-end}
#p-dev table td:last-child .file-actions button,
#p-dev table td:last-child .file-actions .tag{min-width:68px;display:inline-flex;align-items:center;justify-content:center}
@media(max-width:700px){#p-dev .device-group .row{flex-wrap:wrap;overflow:visible}}
/* —— 密钥/令牌长串按字符折行，不撑破布局 —— */
#apiSecret code,#shareResult code{display:inline-block;word-break:break-all;max-width:100%}/* —— 设备表窄屏保持五列完整显示，表格在卡片内横向滚动 —— */
@media(max-width:700px){#p-dev table td:last-child button{white-space:nowrap}#p-dev table td:last-child{white-space:nowrap}#p-dev .table-scroll{overflow-x:auto}}

[hidden]{display:none!important}.tb em svg{width:20px;height:20px;display:block}.tb em{height:20px}.device-group{border:1px solid var(--line);margin-top:0;padding:26px}.device-group .row{gap:12px}.settings-tabs{display:block;max-width:760px;margin:0 auto 24px;overflow:visible}.settings-group{margin-bottom:20px}.settings-group h3{font-size:12px;font-weight:500;color:var(--dim);margin:0 0 8px 12px}.list-group{background:var(--card);border:1px solid var(--line);border-radius:14px;overflow:hidden}.settings-tabs .list-group button{display:flex;align-items:center;justify-content:space-between;width:100%;min-height:58px;padding:14px 20px;border:0;border-radius:0;text-align:left;color:var(--txt);background:transparent;font-weight:500;white-space:normal}.settings-tabs .list-group button+button{border-top:1px solid var(--line)}.settings-tabs .list-group button:hover,.about-link:hover{background:var(--hover)}.chevron,.about-arrow{font-size:23px;color:var(--dim);font-weight:400;line-height:1}#settingsBack{max-width:1100px;margin:0 auto 14px}#settingsBack button{background:var(--card);border:1px solid var(--line)}.about-list{background:transparent;border:0;padding:0;max-width:760px}.about-hero{display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;width:100%;padding:26px 0 32px}.about-hero img{display:block;margin:0 auto;object-fit:contain}.about-hero h2,.about-hero p{width:100%;text-align:center;margin-left:0;margin-right:0}.about-group{margin-bottom:16px}.about-link,.about-link:hover,.about-link:focus,.about-link *{text-decoration:none!important}.about-link{display:grid;grid-template-columns:minmax(100px,auto) minmax(0,1fr) 16px;gap:16px;padding:14px 20px;min-height:60px;border:0;border-radius:0;background:transparent;text-align:left;width:100%}.about-link>span:first-child{color:var(--txt);font-weight:500}.about-link b{font-weight:400;color:var(--dim);text-align:right;overflow-wrap:anywhere}.about-link+.about-link{border-top:1px solid var(--line)}.about-group p.muted{margin:0;padding:0 20px 14px;font-size:12px}.about-group p+.about-link{border-top:1px solid var(--line)}.file-actions{display:flex;gap:10px;align-items:center;white-space:nowrap}.file-actions button{min-height:34px;padding:5px 12px;border:1px solid var(--line);color:var(--accent2)}.file-actions .danger{color:var(--error-text)}.terminal-warning{font-size:13px;margin:8px 0 14px;color:var(--warning-text)!important}#out{background:#202623;color:#e3eae5;min-height:260px}#tools{gap:5px;padding-inline:12px}.tb{width:55px}#moreTools summary{white-space:nowrap} @media(max-width:1000px){#tools{height:auto;min-height:76px;flex-wrap:wrap;justify-content:center;gap:4px}.tb{width:48px}.tb.primary{width:76px}} @media(max-width:700px){#tools{padding:6px 8px;min-height:68px;gap:3px}.tb{width:40px;height:43px}.tb.primary{width:56px}.about-link{padding:13px 14px;grid-template-columns:minmax(80px,auto) minmax(0,1fr) 12px;gap:8px}.about-link b{font-size:12px}.device-group{padding:18px}.settings-tabs{padding:0}.settings-tabs .list-group button{min-height:56px}.more-grid{position:fixed;bottom:145px;right:12px}.about-hero h2{font-size:19px}}

:root,:root[data-theme=light],:root[data-theme=system]{--bg:#f8f8f8;--bg2:#f2f2f2;--card:#fff;--card2:#f1f1f1;--line:#e5e5e5;--line2:#c9c9c9;--txt:#181818;--sub:#444;--dim:#686868;--accent:#333;--accent2:#202020;--rail:#fff;--field:#f7f7f7;--hover:#ededed;--connected:#18734d;--overlay:rgba(250,250,250,.96);color-scheme:light;--primary:#242424;--primaryText:#fff;--primaryHover:#414141;}:root[data-theme=dark]{--bg:#101010;--bg2:#151515;--card:#191919;--card2:#242424;--line:#303030;--line2:#505050;--txt:#f2f2f2;--sub:#c9c9c9;--dim:#a0a0a0;--accent:#dedede;--accent2:#f1f1f1;--rail:#141414;--field:#202020;--hover:#2b2b2b;--connected:#86d9af;--overlay:rgba(18,18,18,.96);color-scheme:dark;--primary:#e9e9e9;--primaryText:#151515;--primaryHover:#ccc;}@media(prefers-color-scheme:dark){:root[data-theme=system]{--bg:#101010;--bg2:#151515;--card:#191919;--card2:#242424;--line:#303030;--line2:#505050;--txt:#f2f2f2;--sub:#c9c9c9;--dim:#a0a0a0;--accent:#dedede;--accent2:#f1f1f1;--rail:#141414;--field:#202020;--hover:#2b2b2b;--connected:#86d9af;--overlay:rgba(18,18,18,.96);color-scheme:dark;--primary:#e9e9e9;--primaryText:#151515;--primaryHover:#ccc;}}
#side{width:220px;transition:width .2s ease;overflow:hidden}.brand{padding:0 8px 20px;min-height:58px;white-space:nowrap}.brand strong{font-size:16px;letter-spacing:.1px;line-height:1.4}.brand .logo{flex:none}.nav{white-space:nowrap}.nav em{flex:none}#sidebarToggle{display:flex;align-items:center;gap:12px;padding:10px 14px;background:transparent;border:0;color:var(--dim);text-align:left;white-space:nowrap;margin-bottom:12px}#sidebarToggle:hover{background:var(--hover);color:var(--txt)}#sidebarToggle svg{flex:none}#app.sidebar-collapsed #side{width:72px;padding-inline:10px}#app.sidebar-collapsed .brand{justify-content:center;padding-inline:0}#app.sidebar-collapsed .brand>div,#app.sidebar-collapsed .nav span,#app.sidebar-collapsed #sidebarToggle span{display:none}#app.sidebar-collapsed .nav,#app.sidebar-collapsed #sidebarToggle{justify-content:center;padding-inline:0}#app.sidebar-collapsed #sidebarToggle svg{transform:scaleX(-1)}
.tb.primary,button.primary{background:var(--primary);border-color:var(--primary);color:var(--primaryText)}.tb.primary:hover,button.primary:hover{background:var(--primaryHover);color:var(--primaryText)}#stage{background:#151515}#out{background:#181818;color:#ededed}.app-stage,.multi-view{background:#101010}.app-stage p,.app-stage{color:#bcbcbc}.nav.on{background:var(--hover);color:var(--txt)}input:focus,select:focus{box-shadow:0 0 0 3px var(--hover)}
@media(max-width:1050px) and (min-width:701px){#side{width:190px}}
@media(max-width:700px){#side,#app.sidebar-collapsed #side{width:100%;padding-inline:8px;overflow-x:auto;overflow-y:hidden;transition:none}#sidebarToggle{display:none}.brand{display:none}#app.sidebar-collapsed .nav span{display:block}#app.sidebar-collapsed .nav{padding:8px 4px}.nav{white-space:normal}}
@media(prefers-reduced-motion:reduce){#side{transition:none}}
/* 4.0.0：首装说明层与赞赏层（一屏看完，手机/电脑分别适配） */
.onboard-modal{display:none;position:fixed;inset:0;z-index:60;background:rgba(0,0,0,.62);padding:14px;align-items:center;justify-content:center}
.onboard-modal.on{display:flex}
.onboard-box{width:min(660px,100%);max-height:calc(100dvh - 28px);overflow:auto;-webkit-overflow-scrolling:touch;background:var(--card);border:1px solid var(--line);border-radius:16px;padding:18px 20px;font-size:13px;line-height:1.6}
.onboard-head{display:flex;align-items:center;justify-content:space-between;gap:10px;margin:0 0 10px}
.onboard-head h2{margin:0;font-size:17px}
.onboard-lead{margin:0 0 10px;color:var(--txt)}
.onboard-lead b{color:var(--accent2)}
.onboard-sec{margin:9px 0 0}
.onboard-sec>b{display:block;font-size:12.5px;color:var(--accent2);margin-bottom:3px}
.onboard-sec ul{margin:0;padding-left:17px;color:var(--sub)}
.onboard-sec li{margin:1px 0}
.onboard-foot{margin:12px 0 0;padding-top:9px;border-top:1px solid var(--line);color:var(--dim);font-size:12px}
.onboard-foot a{color:var(--accent2)}
.onboard-actions{display:flex;gap:10px;margin-top:12px}
.onboard-actions button{flex:1}

.tip-box{width:min(96vw,1080px);padding:14px 16px}
.tip-box img{display:block;width:100%;height:auto;max-height:calc(100dvh - 168px);object-fit:contain;border-radius:12px;background:#fff;image-rendering:auto}
.tip-box img{display:block;width:100%;height:auto;max-height:calc(100dvh - 190px);object-fit:contain;border-radius:12px;background:#fff}
.tip-note{margin:9px 0 0;text-align:center;color:var(--dim);font-size:12px}
@media(max-width:700px){.onboard-modal{padding:8px}.onboard-box{max-height:calc(100dvh - 16px);padding:16px;border-radius:14px}.tip-box img{max-height:calc(100dvh - 176px)}}

.onboard-sec ol{padding-left:19px;color:var(--sub);margin:0}
.onboard-foot{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.onboard-foot span{margin-right:auto}.onboard-foot strong{color:var(--txt);font-weight:500}
.onboard-foot a{display:inline-flex;align-items:center;padding:5px 10px;border:1px solid var(--line);border-radius:9px;text-decoration:none;white-space:nowrap}
.onboard-foot a:hover,.onboard-foot a:focus-visible{border-color:currentColor}
#tipShield,#tipImg{user-select:none;-webkit-user-select:none;-webkit-touch-callout:none;-webkit-user-drag:none}
#tipShield{position:relative}#tipShield:after{content:"";position:absolute;inset:0}
#tipImg{pointer-events:none}
@media(max-width:540px),(max-height:580px){
 #onboardModal .onboard-box{padding:12px;font-size:13px;line-height:1.45;max-height:calc(100dvh - 16px)}
 .onboard-sec,.onboard-actions,.onboard-foot{margin-top:6px}.onboard-head,.onboard-lead{margin-bottom:5px}
 .onboard-foot{padding-top:6px;gap:4px}.onboard-foot a{padding:5px 6px}
}
@media(max-height:540px) and (min-width:560px){
 #onboardModal .onboard-box{display:grid;grid-template-columns:1fr 1fr;column-gap:18px}
 #onboardModal .onboard-box>:not(.onboard-sec){grid-column:1/-1}
}
/* 自绘弹窗：手机 WebView 里原生 prompt 常被拦截，旋转/粘贴/备注等改用页面内输入 */
.yx-modal-mask{position:fixed;inset:0;z-index:100000;background:rgba(0,0,0,.62);display:flex;align-items:center;justify-content:center;padding:max(16px,env(safe-area-inset-top)) 14px max(16px,env(safe-area-inset-bottom))}
.yx-modal{width:min(94vw,420px);max-height:calc(100dvh - 32px);overflow:auto;background:var(--card);border:1px solid var(--line2);border-radius:14px;padding:16px;box-shadow:0 18px 60px rgba(0,0,0,.55);color:var(--txt)}
.yx-modal h4{margin:0 0 12px;font-size:14px;font-weight:600;color:var(--txt)}
.yx-field{display:flex;flex-direction:column;gap:6px;margin:0 0 12px;font-size:12px;color:var(--sub)}
.yx-field input,.yx-field select,.yx-field textarea{width:100%;box-sizing:border-box;font-size:16px;padding:10px 12px;border-radius:10px;background:var(--field);color:var(--txt);border:1px solid var(--line);font-family:inherit}
.yx-field textarea{resize:vertical;min-height:84px;line-height:1.55}
.yx-field.yx-check{flex-direction:row;align-items:center;gap:8px;font-size:13px;color:var(--txt)}
.yx-field.yx-check input{width:auto;min-width:18px;min-height:18px;padding:0}
.yx-modal-actions{display:flex;justify-content:flex-end;gap:10px;flex-wrap:wrap;margin-top:4px}
.yx-modal-actions button,.yx-modal-actions a{min-height:40px;padding:10px 16px;border-radius:10px;font-size:13.5px;display:inline-flex;align-items:center;justify-content:center;text-decoration:none}
.yx-shot-img{display:block;width:100%;height:auto;max-height:62dvh;object-fit:contain;border-radius:10px;background:#000;margin:0 0 10px}
.yx-modal .muted{margin:0 0 12px;font-size:12px;line-height:1.6}
@media(max-width:600px){.yx-modal-actions button,.yx-modal-actions a{flex:1 1 auto}}
</style></head><body>
<div id="app" class="sidebar-collapsed">
 <div id="side">
  <div class="brand"><img class="logo" src="__ICON__" alt=""><div><strong>云匣</strong></div></div>
  <button id="sidebarToggle" type="button" aria-label="展开侧边栏" aria-expanded="false" title="展开侧边栏"><svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16m7-11-3 3 3 3"/></svg><span>展开侧边栏</span></button>
  <div class="nav on" data-p="cast"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="13" rx="2"></rect><path d="M8 21h8m-4-4v4"></path></svg></em><span>投屏</span></div>
  <div class="nav" data-p="dev"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><rect x="6" y="2" width="12" height="20" rx="3"></rect><path d="M10 18h4"></path></svg></em><span>设备与功能</span></div>
  <div class="nav" data-p="term"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><path d="m5 6 6 6-6 6m8 0h6"></path></svg></em><span>终端</span></div>
  <div class="nav" data-p="file"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><path d="M3 7V5a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v11H3Z"></path></svg></em><span>文件</span></div>
  <div class="nav" data-p="log"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><path d="M5 5h14M5 12h14M5 19h10"></path></svg></em><span>日志</span></div>
  <div class="nav" data-p="settings"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><path d="m10 2-.7 3-2 .9-2.7-1.5-2.2 3.8 2.1 2.2v2.2l-2.1 2.2 2.2 3.8 2.7-1.5 2 .9.7 3h4l.7-3 2-.9 2.7 1.5 2.2-3.8-2.1-2.2v-2.2l2.1-2.2-2.2-3.8-2.7 1.5-2-.9-.7-3z"></path><circle cx="12" cy="12" r="3"></circle></svg></em><span>设置</span></div>
  <div class="nav" data-p="about"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"></circle><path d="M12 11v6m0-10v1"></path></svg></em><span>关于与反馈</span></div>
 </div>
 <div id="main">
  <div id="top">
   <h1 id="ttl">投屏</h1>
   <span class="chip" id="pill"><i class="dot"></i><span id="pillt">未连接</span></span>
   <div class="spacer"></div>
   <span class="chip" id="fpsChip" title="实际画面帧率，不含采集目标"><span>实际帧率</span><b id="sFps">–</b></span>
   <span class="chip"><span>码率</span><b id="sKbps">–</b></span>
   <button id="inspectorToggle" type="button" aria-expanded="false">设备详情</button>
  </div>
  <div id="stageWrap">
   <div id="stage">
    <video id="v" autoplay playsinline muted draggable="false"></video>
    
    <canvas id="wsCanvas" aria-label="低延迟 投屏画面"></canvas>
    <canvas id="switchFrame" aria-hidden="true" style="display:none;position:absolute;inset:0;width:100%;height:100%;object-fit:contain;pointer-events:none;opacity:.65"></canvas>
    <div id="touchPad" aria-hidden="true"></div>
    <button id="playVideo" class="primary" hidden>播放画面和声音</button>
    <button id="fsExit" type="button">退出全屏</button>
    <div id="hint"><b>尚未连接</b>点下方「连接」开始投屏<br>连接后可直接点按画面、用键盘输入</div>
   <div id="homeCard" class="home-card">
    <div class="home-hd"><img src="__ICON__" alt=""><div><h2>云匣</h2><p id="accessMode">正在识别网络环境…</p></div></div>
    <div id="homeDev" class="home-dev">读取设备中…</div>
    <div id="homeErr" class="home-err" style="display:none"></div>
    <div id="modeNote" class="home-err" style="display:none;color:#b26a00;border-color:#f0c36d"></div>
    <button id="homeConn" class="primary" style="width:100%;padding:12px;font-size:14px">连接设备</button>
   </div>
   <div id="spin" class="spin" style="display:none"><div class="ring"></div><p id="spinTxt">正在建立 WebRTC 连接…</p></div>
   </div>
   <div id="aside">
    <div class="pane">
     <h4>连接</h4>
     <div class="kv"><span>状态</span><b id="iState">未连接</b></div>
     <div class="kv"><span>控制</span><b id="iCtrl">–</b></div>
     <div class="kv" title="WebSocket 通道的声音来源与电平：静音说明容器内没有音频在播放"><span>声音</span><b id="iAud">–</b></div>
     <div class="kv" title="不依赖容器里的应用，直接注入 2 秒测试音；WebRTC 与 WebSocket 都会响"><span>试听</span><b><button class="btn ghost" id="toneBtn" style="padding:2px 10px;font-size:12px">响 2 秒</button></b></div>
     <div class="kv" title="容器内编码：有硬件编码器就用硬件，否则交给 CPU 软编"><span>编码</span><b id="iEnc">–</b></div>
     <div class="kv" title="解码在打开投屏页面的这台设备（浏览器）上完成，用的是这台设备的 GPU/CPU，不是被投屏的虚拟机或容器。浏览器报告支持高效硬件解码时显示「硬件解码（浏览器 GPU）」，否则显示软件解码。"><span>解码</span><b id="iDec">–</b></div>
     <div class="kv"><span>分辨率</span><b id="iRes">–</b></div>
     <div class="kv"><span>实际帧率</span><b id="iFps">–</b></div>
     <div class="kv"><span>渲染</span><b id="castEngine">–</b></div>
     <div class="kv"><span>接收 / 解码 / 显示</span><b id="castRates">–</b></div>
     <div class="kv"><span>WS 原始消息</span><b id="wsMsgs">–</b></div>
     <div class="kv"><span>往返 / 缓冲 / 解码 (ms)</span><b id="castTimes">–</b></div>
     <div class="kv"><span>连接至首帧</span><b id="castFirst">–</b></div>
     <div class="kv" title="从按下到下一帧显示，包含非操作触发的画面变化"><span>按下至下一帧</span><b id="castResponse">–</b></div>
     <div class="kv"><span>码率</span><b id="iKbps">–</b></div>
	 <div class="kv"><span>投屏设备</span><select id="targetSel" style="max-width:150px;padding:3px 6px;border-radius:6px;background:var(--card);color:var(--txt);border:1px solid var(--line)"><option>读取中…</option></select></div>
     <div class="kv"><span>目标帧率</span><select id="fpsSel" style="max-width:110px;padding:3px 6px;border-radius:6px;background:var(--card);color:var(--txt);border:1px solid var(--line)">
      <option value="60">60 fps（默认）</option>
      <option value="30">30 fps（省电）</option>
      <option value="45">45 fps</option>
      <option value="90">90 fps</option>
      <option value="120">120 fps</option>
     </select></div>
     <p id="fpsStatus" class="muted" role="status"></p>
     <div class="row" id="fpsApplyRow" style="display:none"><button class="btn ghost" id="fpsApply">应用并重建 redroid 容器</button><span class="muted" id="fpsApplyNote" style="font-size:12px">约 40~90 秒，已装应用与账号保留</span></div>
    </div>
    <div class="pane">
     <h4>提示</h4>
     <div style="font-size:12px;color:var(--dim);line-height:1.8">
      · 画面来自系统截屏编码<br>
      · 点击=点按，拖动=滑动<br>
      · 键盘直接输入文字<br>
      · 返回/主页用下方按钮
     </div>
    </div>
   </div>
  </div>
    <div id="tools">
<div class="tb primary" id="conn"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><path d="m8 5 12 7-12 7z"></path></svg></em>连接</div>
<div class="tb" id="back"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><path d="m12 5-7 7 7 7M5 12h14"></path></svg></em>返回</div>
<div class="tb" id="home"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><path d="m3 10 9-7 9 7v10h-6v-6H9v6H3z"></path></svg></em>主页</div>
<div class="tb" id="menu"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><rect height="14" rx="2" width="14" x="5" y="5"></rect></svg></em>菜单</div>
<div class="tb" id="fs"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><path d="M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5"></path></svg></em>全屏</div>
<div class="tb" id="rot"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><path d="M20 11a8 8 0 1 0-2 7M20 4v7h-7"></path></svg></em>旋转</div><div class="tb" id="shot"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><rect height="14" rx="2" width="18" x="3" y="6"></rect><circle cx="12" cy="13" r="3"></circle></svg></em>截图</div><div class="tb" id="paste"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><rect height="16" rx="2" width="14" x="5" y="5"></rect><rect height="4" rx="1" width="6" x="9" y="3"></rect></svg></em>粘贴</div><details id="moreTools"><summary>更多操作</summary><div class="more-grid"><div class="tb" id="castMode"><em>⇄</em><span>WebSocket</span></div><div class="tb" id="volup"><em>+</em>音量</div><div class="tb" id="voldn"><em>−</em>音量</div><div class="tb" id="record"><em>●</em>录屏</div><div class="tb" id="copydev"><em>⧉</em>复制</div><div class="tb" id="gamepad"><em><svg fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" viewbox="0 0 24 24"><path d="M7 7h10c3 0 5 8 3 10-2 2-4-3-6-3h-4c-2 0-4 5-6 3-2-2 0-10 3-10zM7 10v4m-2-2h4m7-1h.01m2 2h.01"></path></svg></em>手柄</div></div></details></div>
  <div class="panel" id="p-dev"></div>
  <div class="panel" id="p-term">
   <div class="card"><h3>终端 · 命令执行</h3>
    <div class="row"><input id="cmd" style="flex:1" placeholder="输入 ADB Shell 命令">
     <button id="run" class="primary">执行</button></div>
    <p class="terminal-warning">⚠ 注意：命令可修改 AOSP 系统内容，请确认自己清楚后果；误操作导致的问题需自行承担。</p>
    <pre id="out"></pre>
   </div>
  </div>
  <div class="panel" id="p-file">
   <div class="card"><h3>文件中心</h3>
    <div class="row"><input id="fp" style="flex:1" value="/sdcard">
     <button id="fgo">打开</button><button id="fup">上传</button><button id="fmk">新建目录</button></div>
    <input type="file" id="ffile" style="display:none">
    <button id="apkDrop" type="button" style="width:100%;padding:18px;margin:14px 0;border:1px dashed var(--dim);flex-direction:column;white-space:normal">拖放 APK 到这里，或点击选择<br><small>上传到本机 Download · 确认后安装 · 单个文件上限 1 GB</small></button>
    <input hidden type="file" id="apkPick" accept=".apk">
    <div id="fprog" class="op-progress" role="status"><div class="op-track"><div id="fbar" class="op-bar"></div></div><p id="fprogText">准备上传…</p></div>
    <div id="flist"></div>
   </div>
  </div>
  <div class="panel" id="p-log">
   <div class="card"><h3>日志</h3>
    <div class="row"><select id="src">
      <option value="" selected>全部日志</option><option value="container">redroid 容器</option><option value="check">数据自检</option></select>
     <button id="lgo" class="primary">刷新</button><button id="lexport">导出诊断日志</button></div>
    <p id="logStatus" role="status"></p>
    <p id="logSummary" class="muted"></p>
    <pre id="lout" tabindex="0" aria-label="日志内容"></pre>
   </div>
  </div>
  <div class="panel" id="p-settings">
   <div class="settings-tabs"><div class="settings-group"><h3>投屏与连接</h3><div class="list-group"><button data-section="0" type="button">画质与编码<span aria-hidden="true" class="chevron">›</span></button><button data-section="1" type="button">连接与中继<span aria-hidden="true" class="chevron">›</span></button><button data-section="2" type="button">连接诊断<span aria-hidden="true" class="chevron">›</span></button></div></div><div class="settings-group"><h3>个性化与控制</h3><div class="list-group"><button data-section="3" type="button">外观<span aria-hidden="true" class="chevron">›</span></button><button data-section="4" type="button">游戏手柄映射<span aria-hidden="true" class="chevron">›</span></button></div></div><div class="settings-group"><h3>安全与分享</h3><div class="list-group"><button data-section="5" type="button">账号与安全<span aria-hidden="true" class="chevron">›</span></button><button data-section="6" type="button">限时分享<span aria-hidden="true" class="chevron">›</span></button></div></div><div class="settings-group"><h3>开发者工具</h3><div class="list-group"><button data-section="7" type="button">开放 API<span aria-hidden="true" class="chevron">›</span></button><button data-section="8" type="button">命令行工具（给 AI 用）<span aria-hidden="true" class="chevron">›</span></button></div></div></div><div hidden="" id="settingsBack"><button type="button">← 返回设置</button></div>
   
   <div class="card" data-setting="0" hidden><h3>画质与编码</h3>
    <div class="row" style="justify-content:space-between;align-items:center"><span class="muted">改动后必须点右侧「保存设置」，否则刷新会恢复默认值</span><button id="castSaveTop" class="primary">保存设置</button></div>
    <div class="row"><label for="castModeProfile">性能模式</label><select id="castModeProfile"><option value="smooth">流畅优先（默认）</option><option value="balanced">均衡模式</option><option value="quality">画质优先</option></select></div>
    <div class="row"><label for="castRenderer">WebRTC 渲染</label><select id="castRenderer"><option value="auto">自动 · 优先浏览器原生</option><option value="native">浏览器原生</option><option value="fast">WebCodecs 低延迟（实验）</option></select></div>
    <div class="row"><label for="castSize">采集长边</label><select id="castSize"><option value="960">960（流畅，默认）</option><option value="1088">1088（均衡）</option><option value="1280">1280（清晰）</option><option value="1600">1600</option><option value="1920">1920</option></select></div>
    <div class="row"><label for="castBitrate">目标码率（Mbps）</label><input id="castBitrate" type="number" min="1" max="20" step="0.1" value="4"></div>
    <div class="row"><label for="castMin">自适应范围（Mbps）</label><input id="castMin" aria-label="最低码率" type="number" min="1" max="20" step="0.1" value="2" style="width:82px"> 至 <input id="castMax" aria-label="最高码率" type="number" min="1" max="20" step="0.1" value="8" style="width:82px"></div>
    <div class="row"><label for="castEncoder">编码器</label><select id="castEncoder"><option value="auto">自动选择</option><option value="software">软件编码</option><option value="c2.hardware.encoder.h264">硬件编码（需支持）</option></select></div>
    <div class="row"><label for="castCodec">主投屏编码</label><select id="castCodec"><option value="h264">H.264（优先）</option><option value="h265">H.265（次级，需浏览器支持）</option></select></div>
    <div class="row"><label for="castAudio">音频编码</label><select id="castAudio"><option value="auto">自动（Opus→AAC）</option><option value="opus">Opus</option><option value="aac">AAC</option></select><label><input id="castAdaptive" type="checkbox" checked> 网络自适应</label></div>
    <p>流畅优先先降分辨率，画质优先先降帧率。自适应只调整本次采集，硬编失败会回退软件编码。</p>
    <p id="castSettingsStatus" role="status"></p>
   </div>
   <div class="card" data-setting="1" hidden><h3>连接与中继</h3>
    <p>先尝试局域网／P2P 直连，直连失败后使用已填写的 TURN 中继。留空时只尝试直连。</p>
    <div class="row"><label for="castSTUN">STUN 地址</label><input id="castSTUN" placeholder="stun:a.example.com:3478,stun:b.example.com:3478"></div>
    <div class="row"><label for="castTURN">TURN 地址</label><input id="castTURN" placeholder="turn:服务器:3478?transport=udp"></div>
    <div class="row"><label for="castUser">中继用户名</label><input id="castUser" autocomplete="off"></div>
    <div class="row"><label for="castPassword">中继密码</label><input id="castPassword" type="password" autocomplete="new-password" placeholder="留空保留已保存密码"></div>
    <div class="row"><label><input id="castClearPassword" type="checkbox">清除已保存的中继密码</label></div>
    <p>地址可用逗号分隔。公网服务器需安装并配置 TURN 服务（如 coturn），设置鉴权并放行监听端口及中继 UDP 端口段。仅填写公网 IP 无法提供中继。</p>
    <button id="castSave" class="primary">保存投屏设置</button><p id="castSettingsStatus2" role="status"></p>
   </div>
   <div class="card" data-setting="2" hidden><h3>连接诊断</h3><button id="diagRun">开始诊断</button><div id="diagOut"></div></div>
   <div class="card" data-setting="3" hidden><h3>外观</h3><div class="row">
    <label for="themeChoice">主题</label>
    <select id="themeChoice"><option value="system">跟随系统</option><option value="dark">深色</option><option value="light">浅色</option></select>
   </div></div>
   <div class="card" data-setting="4" hidden><h3>游戏手柄映射</h3><p>使用标准浏览器 Gamepad API，支持常见 Xbox、PlayStation及通用USB/蓝牙手柄。按键编号映射为 AOSP KeyEvent。</p><textarea id="gamepadMap" rows="4" style="width:100%">{"0":66,"1":4,"2":82,"3":3,"12":19,"13":20,"14":21,"15":22}</textarea><div class="row"><button id="gamepadMapSave">保存映射</button><button id="gamepadMapReset">恢复默认</button></div><p id="gamepadMapMsg" class="muted"></p></div>
   <div class="card" data-setting="5" hidden><h3>账号与安全</h3>
    <div class="row"><input id="accountNew" placeholder="新账号（不修改可留空）" autocomplete="username"></div>
    <div class="row"><input type="password" id="pwOld" placeholder="当前密码" autocomplete="current-password"></div>
    <div class="row"><input type="password" id="pwNew" placeholder="新密码（不修改可留空，8-64 位，须含字母和数字）" autocomplete="new-password"></div>
    <div class="row"><input type="password" id="pwNew2" placeholder="确认新密码（不修改可留空）" autocomplete="new-password"></div>
    <div class="row"><button id="pwGo" class="primary">保存账号或密码</button></div>
    <p id="pwMsg" style="margin:10px 0 0;font-size:12.5px;color:#8190a4"></p>
    <p style="margin:14px 0 0;font-size:12px;color:#6a7a90;line-height:1.7">
     初始账号和密码就是安装向导「控制台账号」里填的那一组，没有默认密码。需要更换时在上方修改，保存后所有已登录设备都要用新账号重新登录。请务必记牢：忘记密码只能卸载后重装（不勾选保留数据），重装时在向导里重新设定。</p>
   </div>
   <div class="card" data-setting="6" hidden><h3>限时分享</h3><p>生成临时链接，可选择只看或允许控制；到期后令牌自动失效。</p><div class="row"><input id="shareMinutes" type="number" min="1" max="10080" value="60"><span>分钟</span><label><input id="shareControl" type="checkbox">允许控制</label><button id="shareCreate" class="primary">生成链接</button><button id="shareRefresh">刷新列表</button></div><div id="shareResult" class="home-err" style="display:none"></div><div id="shareList"></div></div>
   <div class="card" data-setting="7" hidden><h3>API 密钥</h3>
	<p>为局域网自动化或扩展应用创建独立密钥。完整密钥只显示一次；写权限必须按用途单独授权。</p>
	<div class="row"><input id="apiNote" maxlength="80" placeholder="备注，例如：家庭自动化"><label><input id="apiDevices" type="checkbox">读取设备</label><label><input id="apiDeviceWrite" type="checkbox">切换设备</label><label><input id="apiControl" type="checkbox">控制画面</label><label><input id="apiAppsRead" type="checkbox">读取应用</label><label><input id="apiApps" type="checkbox">启动/停止应用</label><label><input id="apiContainer" type="checkbox">启停容器</label><label><input id="apiExec" type="checkbox">执行命令</label><label><input id="apiScreen" type="checkbox">截图</label><button id="apiCreate" class="primary">创建密钥</button></div>
    <div id="apiSecret" class="home-err" style="display:none"></div>
    <div id="apiKeys"></div><p id="apiMsg" role="status"></p>
	<p class="muted">请求时使用 <code>Authorization: Bearer &lt;密钥&gt;</code>。接口：<code>GET ./ext/v1/status</code>、<code>GET ./ext/v1/devices</code>、<code>POST ./ext/v1/devices/select</code>、<code>POST ./ext/v1/control</code>、<code>POST ./ext/v1/agent/adb</code>、<code>POST ./ext/v1/apps/action</code>（start / stop / uninstall）、<code>POST ./ext/v1/container/action</code>、<code>POST ./ext/v1/android/exec</code>、<code>GET ./ext/v1/android/screenshot</code>、<code>POST ./ext/v1/android/install</code>。</p>
   </div>
   <div class="card" data-setting="7" hidden><h3>Agent 密钥</h3>
	<p>给 AI／自动化用的最小权限密钥：只能读取设备列表，并向指定在线设备发送点击、滑动和导航键。与上方 API 密钥相互独立，各管各的。</p>
	<div class="row"><input id="agentNote" maxlength="80" placeholder="Agent 密钥备注"><button id="agentCreate" class="primary">创建 Agent 密钥</button></div>
    <div id="agentSecret" class="home-err" style="display:none"></div>
	<p class="muted">用 Bearer 密钥访问 <code>GET ./ext/v1/devices</code> 取得 kind 和 id，按 <code>kind:id</code> 指定设备（只写 id 也认，会自动补前缀），向 <code>POST ./ext/v1/agent/adb</code> 发送 JSON。坐标范围 0 到 1，滑动时长 30 到 2000 毫秒；起点终点写 <code>x/y/x2/y2</code> 或 <code>x1/y1/x2/y2</code> 都可以。</p>
	<pre style="white-space:pre-wrap;overflow-wrap:anywhere">{"targets":["container:yunxia-redroid"],"action":"key","key":3}
{"targets":["container:yunxia-redroid"],"action":"tap","x":0.5,"y":0.6}
{"targets":["container:yunxia-redroid"],"action":"swipe","x":0.5,"y":0.8,"x2":0.5,"y2":0.2,"ms":240}</pre>
   </div>
   <div class="card" data-setting="8" hidden><h3>命令行工具（给 AI 用）</h3>
	<p>随应用带一个 <code>yunxia</code> 命令，让 AI 或脚本直接操控容器里的 AOSP：执行 shell、点按、滑动、输入文字、截图、装 APK。它和其他客户端一样用 API 密钥鉴权，密钥要勾选「执行命令」和「截图」。</p>
	<ol class="muted" style="margin:6px 0 10px 18px;padding:0">
	  <li>把 <code>/vol1/@appcenter/yunxia/server/yunxia-cli</code> 复制到 <code>/usr/local/bin/yunxia</code> 并 <code>chmod +x</code></li>
	  <li>用刚创建的密钥初始化：<code>yunxia init http://127.0.0.1:18445 &lt;密钥&gt;</code></li>
	  <li>试一下：<code>yunxia status</code>、<code>yunxia ui</code>、<code>yunxia tap 200 600</code></li>
	</ol>
	<div class="row"><button id="cliCopy">复制安装命令</button><span id="cliMsg" class="muted"></span></div>
	<p class="muted">常用：<code>exec</code> 执行命令 · <code>ui</code> 导出界面层级找坐标 · <code>tap/swipe</code> 点按滑动 · <code>text</code> 输入 · <code>key back|home</code> · <code>screenshot</code> 截图 · <code>install &lt;apk 地址&gt;</code>。</p>
   </div>
  </div>
  <div class="panel" id="p-about"><div class="card about-list">
   <div class="about-hero"><img src="__ICON__" alt=""><h2>云匣</h2><p>版本 __VERSION__</p><p>开发者：键盘敲粥香<span class="rank-help dev-help"><button id="devInfo" class="rank-info" type="button" aria-label="开发者说明" aria-expanded="false"><svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.2" fill="none" stroke="currentColor" stroke-width="1.35"/><path d="M8 7.1v3.7" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/><circle cx="8" cy="4.8" r="0.85" fill="currentColor"/></svg></button><span id="devTip" class="rank-tip">这里的“开发者”是指云匣应用本身的开发者，不是其他开源项目的开发者、作者或维护者。</span></span></p></div>
   <div class="list-group about-group"><a class="about-link" href="https://www.lin1740.com/" target="_blank" rel="noopener"><span>官方网站</span><b>www.lin1740.com</b><span class="about-arrow">›</span></a><a class="about-link" href="https://github.com/lin1740/fnos-yunxia" target="_blank" rel="noopener"><span>项目链接</span><b>GitHub · fnos-yunxia</b><span class="about-arrow">›</span></a></div>
   <div class="list-group about-group"><a class="about-link" href="https://afdian.com/a/jianpan1740" target="_blank" rel="noopener"><span>赞赏</span><b>爱发电</b><span class="about-arrow">›</span></a><button id="tipOpen" class="about-link" type="button"><span>赞赏（扫码）</span><b>支付宝 / 微信</b><span class="about-arrow">›</span></button><p class="muted">也可前往官方网站，点击“赞赏（已入驻爱发电）”扫描二维码。</p></div>
   <div class="list-group about-group"><a class="about-link" href="https://wj.qq.com/s2/28029808/2aab/" target="_blank" rel="noopener"><span>问题反馈</span><b>点击反馈</b><span class="about-arrow">›</span></a><p class="muted">也可通过官方网站查看说明和联系我们；提交反馈时建议附上设备架构、问题时间与脱敏日志。</p></div>
   <div class="list-group about-group"><button id="licenseOpen" class="about-link" type="button"><span>开放源代码许可</span><b>查看项目、作者、许可证和项目链接</b><span class="about-arrow">›</span></button></div>
   <div id="rankFoot" class="rank-foot"><span id="userRank">统计中…</span><span class="rank-help"><button id="rankInfo" class="rank-info" type="button" aria-label="统计说明" aria-expanded="false"><svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.2" fill="none" stroke="currentColor" stroke-width="1.35"/><path d="M8 7.1v3.7" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/><circle cx="8" cy="4.8" r="0.85" fill="currentColor"/></svg></button><span id="rankTip" class="rank-tip">按使用云匣的飞牛 NAS 统计：同一台设备无论卸载、重装或升级多少次，只计 1 位用户，升级用户也会补报一次。仅使用匿名设备标识，不收集账号、手机号或投屏内容。</span></span></div>
  </div></div>
  </div></div>
 </div>
</div>
<div id="onboardModal" class="onboard-modal" role="dialog" aria-modal="true" aria-labelledby="onboardTitle">
 <div class="onboard-box">
  <div class="onboard-head"><h2 id="onboardTitle">关于云匣</h2><button id="onboardClose" class="license-close" type="button">关闭</button></div>
  <p class="onboard-lead">本应用原安卓模拟器（国内版），因某些原因，整改之后重新上架。现在的<b>云匣</b>基于 redroid，在飞牛 NAS 上运行安卓，用浏览器就能操作。</p>
  <div class="onboard-sec"><b>三步用起来</b><ol>
    <li>用安装时设置的账号登录，首次启动请等镜像下载完成。</li>
    <li>在「设备与功能」选设备，回到「投屏」连接，点按或拖动即可操作。</li>
    <li>把 APK 拖到「文件」的安装区，上传后确认安装。</li>
  </ol></div>
  <div class="onboard-sec"><b>几句提醒</b><ul>
    <li>默认不含 GMS，可在设置中选装，需能连接 Google。</li>
    <li>容器与系统底层来自开源项目 redroid，著作权归原作者。云匣应用由我们开发发行。</li>
    <li>应用数据保存在本地容器卷中。卸载时选「保留数据」，重装后可继续使用。</li>
    <li>投屏卡顿时，可降低采集分辨率，或在「更多操作」切换 WebSocket / WebRTC / WebTransport。</li>
  </ul></div>
  <div class="onboard-foot"><span>开发者 <strong>键盘敲粥香</strong></span><a href="https://www.lin1740.com/" target="_blank" rel="noopener noreferrer">官网 ↗</a><a href="https://wj.qq.com/s2/28029808/2aab/" target="_blank" rel="noopener noreferrer">问题反馈 ↗</a></div>
  <div class="onboard-actions"><button id="onboardOk" class="primary" type="button">知道了</button></div>
 </div>
</div>
<div id="tipModal" class="onboard-modal" role="dialog" aria-modal="true" aria-labelledby="tipTitle">
 <div class="onboard-box tip-box">
  <div class="onboard-head"><h2 id="tipTitle">赞赏</h2></div>
  <div id="tipShield" role="img" aria-label="支付宝和微信赞赏码"><img id="tipImg" draggable="false" src="./payqr.jpg" alt="" loading="lazy"></div>
  <p class="tip-note">请使用支付宝或微信扫码。赞赏完全自愿，不影响任何功能；扫码后请核对收款方，谨防假冒。</p>
  <div class="onboard-actions"><button id="tipDone" class="primary" type="button">我已赞赏</button><button id="tipLater" type="button">以后再说</button></div>
 </div>
</div>
<div id="licenseModal" class="license-modal" role="dialog" aria-modal="true" aria-labelledby="licenseTitle">
 <div class="license-box">
  <div class="license-head"><h2 id="licenseTitle">开放源代码许可</h2><button id="licenseClose" class="license-close" type="button">关闭</button></div>
  <p class="muted">下列第三方项目适用各自的上游许可证和版权声明，不适用本应用自有代码的许可证。完整许可证原文随安装包提供。</p>
  <div class="license-group"><h3>redroid 容器与画面</h3>
   <div class="license-item"><b>redroid / redroid-doc</b><span>主要作者与维护者：zhouziyang；用户空间：Apache-2.0；redroid 内核模块：GPL-2.0 · <a href="https://github.com/remote-android/redroid-doc" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Android Open Source Project（AOSP）</b><span>作者：The Android Open Source Project；主要为 Apache-2.0，Linux 内核及随附组件按各自许可证 · <a href="https://source.android.com/" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>scrcpy 5.1</b><span>作者：Genymobile、Romain Vimont（rom1v）；Apache-2.0 · <a href="https://github.com/Genymobile/scrcpy/tree/v5.1" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>redroid-hwenc 0.4.0</b><span>作者：fogelmanjg；Apache-2.0 · <a href="https://github.com/fogelmanjg/redroid-hwenc" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Linux kernel / Android Binder</b><span>作者：Linux 与 Android 内核贡献者；GPL-2.0-only（各随附文件按其声明） · <a href="https://android.googlesource.com/kernel/common/" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Bionic、Toybox 与 Android Framework</b><span>作者：Android Open Source Project 及上游贡献者；主要为 BSD-2-Clause / 0BSD / Apache-2.0，具体以镜像内 NOTICE 为准 · <a href="https://android.googlesource.com/" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Mesa 3D Graphics Library</b><span>作者：Mesa contributors；MIT 及各组件随附许可证。由 redroid 镜像按设备图形栈使用 · <a href="https://gitlab.freedesktop.org/mesa/mesa" target="_blank" rel="noopener">项目链接</a></span></div>
  </div>
  <div class="license-group"><h3>投屏与网络</h3>
   <div class="license-item"><b>Pion WebRTC 4.2.29 及 Pion 模块</b><span>作者：The Pion community；MIT。包含 datachannel 1.6.4、dtls 3.1.16、ice 4.4.9、interceptor 0.1.51、logging 0.2.4、mdns 2.2.2、randutil 0.1.0、rtcp 1.2.20、rtp 1.10.6、sctp 1.12.1、sdp 3.0.20、srtp 3.1.3、stun 4.0.1、transport 5.1.5、turn 5.1.3 · <a href="https://github.com/pion/webrtc" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>wlynxg/anet 0.0.5</b><span>作者：wlynxg；MIT · <a href="https://github.com/wlynxg/anet" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Pion ICE / DTLS / SCTP / SRTP</b><span>作者：The Pion community；MIT。分别负责候选连接、密钥协商、数据通道与媒体加密 · <a href="https://github.com/pion" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Pion RTP / RTCP / SDP / Interceptor</b><span>作者：The Pion community；MIT。负责媒体封装、统计反馈、会话描述与媒体处理链 · <a href="https://github.com/pion" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Pion STUN / TURN / mDNS / Transport</b><span>作者：The Pion community；MIT。负责 NAT 探测、中继、局域网候选与网络传输 · <a href="https://github.com/pion" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>quic-go 0.59.0 / webtransport-go 0.10.0 / qpack 0.6.0 / httpsfv 1.1.0</b><span>作者：quic-go 与 webtransport-go 贡献者（Marten Seemann 等）；MIT。提供 HTTP/3 QUIC 与 WebTransport 传输通道 · <a href="https://github.com/quic-go/quic-go" target="_blank" rel="noopener">项目链接</a></span></div>
  </div>
  <div class="license-group"><h3>Go 运行时与模块</h3>
   <div class="license-item"><b>Go</b><span>作者：The Go Authors；BSD-3-Clause · <a href="https://go.dev/" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>google/uuid 1.6.0</b><span>作者：Google；BSD-3-Clause · <a href="https://github.com/google/uuid" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>golang.org/x/crypto 0.48.0、x/net 0.50.0、x/sys 0.41.0、x/time 0.14.0</b><span>作者：The Go Authors；BSD-3-Clause，另附上游专利声明 · <a href="https://pkg.go.dev/golang.org/x" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>Go 标准库及专利声明</b><span>作者：The Go Authors；BSD-3-Clause。完整 LICENSE 与 PATENTS 已随安装包提供 · <a href="https://go.dev/LICENSE" target="_blank" rel="noopener">项目链接</a></span></div>
  </div>
  <div class="license-group"><h3>随附 AOSP 工具运行库</h3>
   <div class="license-item"><b>Android Debug Bridge、libbase、libcutils、liblog、BoringSSL</b><span>作者：The Android Open Source Project 及各上游作者；AOSP 组件主要为 Apache-2.0，BoringSSL 及包含代码适用 ISC/BSD/OpenSSL 等随附声明。Debian 原始 copyright 文件随包保留。</span></div>
   <div class="license-item"><b>Android Debug Bridge 1:29.0.6-28</b><span>作者：Android Open Source Project；Apache-2.0。安装包同时提供 amd64 与 arm64 运行文件 · <a href="https://android.googlesource.com/platform/packages/modules/adb/" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>BoringSSL / android-libboringssl</b><span>作者：Google 与 OpenSSL、ISC、BSD 上游贡献者；适用各源文件随附的 ISC/BSD/OpenSSL 许可证，Debian copyright 已随包保留 · <a href="https://boringssl.googlesource.com/boringssl/" target="_blank" rel="noopener">项目链接</a></span></div>
   <div class="license-item"><b>FFmpeg（宿主可选硬件解码依赖）</b><span>作者：FFmpeg developers；LGPL-2.1-or-later，启用 GPL 组件的宿主构建适用 GPL-2.0-or-later。本包不捆绑其共享库 · <a href="https://ffmpeg.org/legal.html" target="_blank" rel="noopener">许可说明</a></span></div>
  </div>
 </div>
</div>
<script>
var $=function(i){return document.getElementById(i)};
var displayLaunch=null;
if(location.hash==='#display'){
  try{displayLaunch=JSON.parse(sessionStorage.getItem('yunxia.display:'+location.pathname)||'null')}catch(e){}
}
function openAppWindow(pkg,target,mode){
  if(!pkg||!target)return alert('请选择在线设备和应用');
  var tab=window.open('about:blank','_blank');
  if(!tab)return alert('浏览器阻止了新标签页，请允许弹出窗口，或选择页内打开');
  try{
    tab.opener=null;
    tab.sessionStorage.setItem('yunxia.display:'+location.pathname,JSON.stringify({pkg:pkg,target:target,mode:mode||appConnPref()}));
    tab.location.replace(location.origin+location.pathname+'#display');
  }catch(e){tab.close();alert('无法创建独立窗口，请允许本站使用会话存储')}
}
$('themeChoice').value=themeChoice;
$('themeChoice').onchange=function(){
  applyTheme(this.value);
  try{localStorage.setItem('fncast_theme',themeChoice)}catch(e){}
};
var pc=null,dc=null,ws=null,v=$('v'),wc=$('wsCanvas'),timer=null,attempt=0,offerRequest=null,wsMode=false;
// 手机/平板识别：WebRTC 走浏览器原生 <video> 硬解，WS/WebTransport 走 WebCodecs 软解。
// 手机端默认并强制使用原生 RTC 渲染，避免低性能手机 CPU 软解导致卡顿。
var isMobileClient=/Android|iPhone|iPad|iPod|Mobile|HarmonyOS/i.test(navigator.userAgent||'')
  ||!!(navigator.userAgentData&&navigator.userAgentData.mobile)
  ||!!(window.matchMedia&&matchMedia('(pointer:coarse)').matches&&Math.min(screen.width||9999,screen.height||9999)<900);
function wtAvailable(){return typeof WebTransport==='function'&&!!(window.isSecureContext||location.hostname==='localhost'||location.hostname==='127.0.0.1')}
// 每次打开页面固定默认通道：电脑端从 WebSocket 起步，手机端默认 WebRTC（原生硬解更流畅）。
// 「更多操作 → 投屏通道」的切换只在本次页面内生效，不写入 localStorage。
var transportPref=(isMobileClient||typeof VideoDecoder==='undefined')?'webrtc':'websocket';
var accessLabel='检测中',accessLanIPs=[],wtFailUntil=0,wtFailReason='';
function webCodecsWhy(){
  if(window.isSecureContext)return '当前浏览器/WebView 未提供 WebCodecs（VideoDecoder）';
  return '当前是 http 页面（非安全上下文），浏览器隐藏了 WebCodecs；外网访问请改用 https://'+location.host+'（飞牛 HTTPS 网关，保持当前路径），或使用 https://'+location.hostname+':18446 直连';
}
function updateModeButton(){
  var protocol=(videoCodecPref==='h265'||transportPref==='websocket')?'WebSocket':(transportPref==='webtransport'?'WebTransport':'WebRTC');
  $('castMode').querySelector('span').textContent=protocol;
  $('accessMode').textContent=accessLabel+' · '+protocol+' 投屏'+(typeof VideoDecoder==='undefined'?'（'+webCodecsWhy()+'；WebRTC 仍可切换）':'')
}updateModeButton();
var reconnectTimer=null,reconnectCount=0,useRelay=false,videoCodecPref='h264',autoWS=false;
var iceServers=__FNCAST_STUN_SERVERS__;
function hasRelay(){return iceServers.some(function(s){return [].concat(s.urls).some(function(u){return /^turns?:/.test(u)})})}
function reconnectSoon(){
  if(reconnectTimer||reconnectCount>=4)return;
  var id=attempt,delay=Math.pow(2,reconnectCount++)*1000;
  reconnectTimer=setTimeout(function(){reconnectTimer=null;if(id===attempt)retry()},delay);
}

var fpsRequest=0,fpsRefresh,fpsRefreshUntil=0;
async function loadFPS(){
  if(pendingFPS)return;
  var seq=++fpsRequest;
  try{
    var r=await fetch('./api/fps',{cache:'no-store'});if(!r.ok)return;
    var j=await r.json();if(seq!==fpsRequest)return;
    $('fpsSel').value=String(j.target||60);
    fpsTargetShown=Number(j.effective||j.target||0)||0;
    fpsActiveShown=Number(j.fps_active)||0;
    // 2026-12-16：这里不是性能检测结果，只是虚拟屏启动参数（ro.boot.redroid_fps）设定的刷新率，
    // 用户质疑「凭什么说性能上限 60」——改成如实写明「配置值/理论值，非实测」。
    if(j.device_max){
      var st=$('fpsStatus');
      var fpsNeed=j.target>j.device_max;
      st.textContent='虚拟屏刷新率配置为 '+j.device_max+' fps（启动参数设定值，理论最高值，非实测性能；实际输出取决于编码器、CPU/GPU 与画面变化）'+(fpsNeed?'，所选档位需重建 redroid 容器后生效':'');
      $('fpsApplyRow').style.display='';
      if($('fpsApply'))$('fpsApply').disabled=!fpsNeed;
      var active=fpsActiveShown, note=active?('当前'+(j.software_encoder?'软件编码':'采集')+'目标 '+active+' fps。'):'采集启动后显示实际目标。';
      if(j.capture_limit&&j.capture_limit<j.target)note+='采集器按编码器估算的防崩档位为 '+j.capture_limit+' fps（保守估算值，不代表设备性能上限，也不是实测结果）。';
      if(active!==Math.min(fpsTargetShown,Number(j.capture_limit)||120)&&Date.now()<fpsRefreshUntil){
        note+='正在切换采集档位…';
      }else if(active&&active<fpsTargetShown&&(!j.capture_limit||active<j.capture_limit))note+='正在切档或编码器已降档。';
      if($('fpsApplyNote'))$('fpsApplyNote').textContent=note+(fpsNeed?'重建约需 40~90 秒，保留应用与账号。':'静止画面可能为 0 fps。');
    }
    if(fpsActiveShown===Math.min(fpsTargetShown,Number(j.capture_limit)||120))fpsRefreshUntil=0;
  }catch(e){}finally{
    if(seq===fpsRequest){
      clearTimeout(fpsRefresh);
      if(!pendingFPS&&Date.now()<fpsRefreshUntil)fpsRefresh=setTimeout(loadFPS,1100)
    }
  }
}
if(!displayLaunch)loadFPS();
// 一键落地：改档位 → 写 compose → 重建 redroid 容器 → 等启动 → 补授权 → 重开采集
if($('fpsApply'))$('fpsApply').onclick=async function(){
  var b=this,st=$('fpsStatus');
  if(b.disabled)return;
  if(!confirm('会重建 redroid 容器（约 40~90 秒，期间投屏中断）。已装应用、账号和数据都保留，确定继续？'))return;
  b.disabled=true;var old=b.textContent;b.textContent='重建中…';st.textContent='正在重建 redroid 容器，请勿关闭页面';
  try{
    var r=await fetch('./api/fps/apply?fps='+encodeURIComponent($('fpsSel').value),{method:'POST'});
    var j=await r.json();
    if(j.ok){st.textContent='已生效：虚拟屏刷新率配置 '+j.device_max+' fps（设定值），采集目标 '+j.effective+' fps，用时 '+j.seconds+' 秒'}
    else{st.textContent='未完成（'+j.stage+'）：'+(j.reason||'未知原因')}
  }catch(e){st.textContent='请求失败：'+e.message}
  b.disabled=false;b.textContent=old;loadFPS();
};
async function loadStreamSettings(){
  try{
    var r=await fetch('./api/stream-settings',{cache:'no-store'});if(!r.ok)return;
    var c=await r.json();$('castSize').value=String(c.max_size);$('castBitrate').value=c.bitrate/1000000;
    savedRelay=[c.stun,c.turn,c.username].join('\n');$('castModeProfile').value=c.performance||'smooth';$('castMin').value=c.min_bitrate/1e6||1;$('castMax').value=c.max_bitrate/1e6||20;
    if(!Array.from($('castEncoder').options).some(function(o){return o.value===c.encoder})){
      var o=document.createElement('option');o.value=c.encoder;o.textContent=c.encoder;$('castEncoder').appendChild(o);
    }
    $('castEncoder').value=c.encoder;$('castCodec').value=c.video_codec||'h264';videoCodecPref=c.video_codec||'h264';$('castAudio').value=c.audio_codec||'auto';$('castAdaptive').checked=c.adaptive!==false;$('castSTUN').value=c.stun;$('castTURN').value=c.turn;$('castUser').value=c.username;
    // 2026-12-13：视频编码按容器真实能力显示（h264/h265/av1），不可用的直接灰掉并写原因；
    // 音频编码放开为 opus/aac/flac/raw 自选。
    if(Array.isArray(c.video_codecs)&&c.video_codecs.length){
      var vsel=$('castCodec');vsel.innerHTML='';
      c.video_codecs.forEach(function(k){var o=document.createElement('option');o.value=k.id;o.textContent=k.label+(k.available?'':'（不可用：'+(k.reason||'当前环境不支持')+'）');o.disabled=!k.available;vsel.appendChild(o)});
      var cur=c.video_codec||'h264';
      if(!c.video_codecs.some(function(k){return k.id===cur&&k.available}))cur='h264';
      vsel.value=cur;videoCodecPref=cur;probeHwDecode(true);
    }
    updateModeButton();
    if(Array.isArray(c.audio_codecs)&&c.audio_codecs.length){
      var asel=$('castAudio'),alabel={auto:'自动（Opus→AAC）',opus:'Opus',aac:'AAC',flac:'FLAC（无损）',raw:'RAW（未压缩）'};
      asel.innerHTML='';c.audio_codecs.forEach(function(id){var o=document.createElement('option');o.value=id;o.textContent=alabel[id]||id;asel.appendChild(o)});
      asel.value=c.audio_codec||'auto';
    }
    $('castPassword').placeholder=c.has_password?'已保存，留空保持原密码':'未设置密码';
    // 2026-12-13：帧率「目标」必须用采集端真实生效值。纯软件编码会被自动降到 30，
    // 而配置里还写着 60 —— 用户看到「目标 60 / 实际 11」只会认为帧率在虚标。
    if(!fpsActiveShown&&Number(c.fps_active)>0)fpsActiveShown=Number(c.fps_active);
    // 2026-12-08：先探清楚这块 GPU 能不能编码，不能就把「硬件编码」灰掉并说明原因，
    // 不让用户点进去先黑屏（A8-7500/Kaveri 这类只解不编的卡，历史上就是这么黑的）。
    var hwOpt=Array.from($('castEncoder').options).filter(function(o){return o.value==='c2.hardware.encoder.h264'})[0];
    if(hwOpt&&c.hwenc_supported===false){
      hwOpt.disabled=true;
      hwOpt.textContent='硬件编码（本机 GPU 不支持）';
      if($('castEncoder').value==='c2.hardware.encoder.h264')$('castEncoder').value='auto';
      $('castSettingsStatus').textContent='本机硬件编码不可用：'+(c.hwenc_reason||'GPU 只解不编')+'。已自动回到「自动选择」。';
    }
  }catch(e){$('castSettingsStatus').textContent='读取设置失败：'+e.message}
}
if(!displayLaunch)loadStreamSettings();
function esc(s){return String(s||'').replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
async function loadAPIKeys(){
  try{var r=await fetch('./api/keys',{cache:'no-store'}),j=await r.json();if(!r.ok)throw new Error(j.reason||'读取失败');
    $('apiKeys').innerHTML=(j.keys||[]).map(function(k){return '<div class="row" style="justify-content:space-between;border-top:1px solid var(--line);padding:10px 0"><span><b>'+esc(k.note||'未填写备注')+'</b><br><small>'+esc(k.prefix)+'…'+esc(k.suffix)+' · '+esc((k.scopes||[]).join(', '))+'<br>创建 '+esc(k.created_at)+(k.last_used_at?' · 最近使用 '+esc(k.last_used_at):'')+'</small></span><span><button data-key="'+esc(k.id)+'" data-act="'+(k.disabled?'enable':'disable')+'">'+(k.disabled?'启用':'停用')+'</button> <button data-key="'+esc(k.id)+'" data-act="revoke">吊销</button></span></div>'}).join('')||'<p class="muted">尚未创建 API 密钥。</p>';
    $('apiKeys').querySelectorAll('button').forEach(function(b){b.onclick=async function(){if(this.dataset.act==='revoke'&&!confirm('吊销后无法恢复，确定继续？'))return;await fetch('./api/keys/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ID:this.dataset.key,Action:this.dataset.act})});loadAPIKeys()}})
  }catch(e){$('apiMsg').textContent='读取失败：'+e.message}
}
$('cliCopy').onclick=function(){
  var h=location.protocol+'//'+location.hostname+':18445';
  var t='cp /vol1/@appcenter/yunxia/server/yunxia-cli /usr/local/bin/yunxia && chmod +x /usr/local/bin/yunxia\nyunxia init '+h+' <在这里粘贴刚创建的密钥>';
  try{navigator.clipboard.writeText(t)}catch(e){}
  $('cliMsg').textContent='已复制安装命令';
};
$('apiCreate').onclick=async function(){this.disabled=true;try{var scopes=['status:read'];if($('apiDevices').checked)scopes.push('devices:read');if($('apiDeviceWrite').checked)scopes.push('devices:write');if($('apiControl').checked)scopes.push('control:write');if($('apiAppsRead').checked)scopes.push('apps:read');if($('apiApps').checked)scopes.push('apps:write');if($('apiContainer').checked)scopes.push('container:write');if($('apiExec').checked)scopes.push('exec:write');if($('apiScreen').checked)scopes.push('screen:read');var r=await fetch('./api/keys',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({note:$('apiNote').value.trim(),scopes:scopes})}),j=await r.json();if(!r.ok)throw new Error(j.reason||'创建失败');$('apiSecret').style.display='block';$('apiSecret').innerHTML='<b>请立即复制，关闭或刷新后将无法再次查看：</b><br><code>'+esc(j.secret)+'</code> <button id="apiCopy">复制</button>';$('apiCopy').onclick=function(){navigator.clipboard.writeText(j.secret)};$('apiNote').value='';loadAPIKeys()}catch(e){$('apiMsg').textContent='创建失败：'+e.message}finally{this.disabled=false}};
$('agentCreate').onclick=async function(){this.disabled=true;try{var r=await fetch('./api/keys',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({note:$('agentNote').value.trim()||'Agent ADB',scopes:['devices:read','agent:control']})}),j=await r.json();if(!r.ok)throw new Error(j.reason||'创建失败');var box=$('agentSecret');box.style.display='block';box.innerHTML='<b>请立即复制，关闭或刷新后将无法再次查看：</b><br><code>'+esc(j.secret)+'</code> <button id="agentCopy">复制</button> <button id="agentHide">隐藏</button>';$('agentCopy').onclick=function(){navigator.clipboard.writeText(j.secret)};$('agentHide').onclick=function(){box.innerHTML='';box.style.display='none'};$('agentNote').value='';loadAPIKeys()}catch(e){alert('创建 Agent 密钥失败：'+e.message)}finally{this.disabled=false}};
async function loadShares(){var r=await fetch('./api/share'),d=await r.json();$('shareList').innerHTML=(d.items||[]).map(function(x){return '<div class="row"><code>'+esc(x.Token.slice(0,12))+'…</code><span>'+(x.Role==='controller'?'可控制':'只看')+'</span><span>'+new Date(x.Expires).toLocaleString()+'</span><button class="shareRevoke" data-token="'+esc(x.Token)+'">撤销</button></div>'}).join('')||'<p class="muted">没有生效中的分享链接</p>';document.querySelectorAll('.shareRevoke').forEach(function(b){b.onclick=async function(){await fetch('./api/share',{method:'DELETE',headers:{'Content-Type':'application/json'},body:JSON.stringify({token:this.dataset.token})});loadShares()}})}
$('shareCreate').onclick=async function(){this.disabled=true;try{var r=await fetch('./api/share',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({minutes:Number($('shareMinutes').value),control:$('shareControl').checked})}),j=await r.json();if(!r.ok)throw new Error(j.reason||j.message||r.status);var url=new URL('./?t='+encodeURIComponent(j.token),location.href).href;$('shareResult').style.display='block';$('shareResult').innerHTML='<b>'+(j.role==='controller'?'允许控制':'只看')+'，到期自动失效：</b><br><code>'+esc(url)+'</code> <button id="shareCopy">复制链接</button>';$('shareCopy').onclick=function(){navigator.clipboard.writeText(url)};loadShares()}catch(e){alert('创建分享失败：'+e.message)}finally{this.disabled=false}};$('shareRefresh').onclick=loadShares;
$('diagRun').onclick=async function(){this.disabled=true;$('diagOut').innerHTML='<p class="muted">正在检查容器、ADB、采集和控制链路…</p>';try{var r=await fetch('./api/diagnostics',{cache:'no-store'}),d=await r.json();if(!r.ok)throw Error(d.reason||r.status);$('diagOut').innerHTML='<table><tbody>'+d.stages.map(function(s){return '<tr><td>'+(s.ok?'✅':'❌')+' '+esc(s.name)+'</td><td>'+esc(s.detail||'')+'</td></tr>'}).join('')+'<tr><td>实时状态</td><td>帧率 '+d.fps+'，观看者 '+d.viewers+'</td></tr></tbody></table>'}catch(e){$('diagOut').textContent='诊断失败：'+e.message}finally{this.disabled=false}};
if(!displayLaunch)loadAPIKeys();
// 2026-12-06：保存按钮原来只在「连接与中继」卡片底部，「画质与编码」卡片里没有，
// 用户改完画质找不到保存入口，刷新就回到默认值。现在顶部卡片也放一个，两个按钮共用同一套保存逻辑。
var savedRelay='';
function castStatus(msg){['castSettingsStatus','castSettingsStatus2'].forEach(function(id){var el=$(id);if(el)el.textContent=msg})}
async function saveCastSettings(btn){
  if(btn)btn.disabled=true;
  try{
    var c={performance:$('castModeProfile').value,min_bitrate:Math.round(Number($('castMin').value)*1e6),max_bitrate:Math.round(Number($('castMax').value)*1e6),max_size:Number($('castSize').value),bitrate:Math.round(Number($('castBitrate').value)*1000000),encoder:$('castEncoder').value,video_codec:$('castCodec').value,audio_codec:$('castAudio').value,adaptive:$('castAdaptive').checked,
      stun:$('castSTUN').value.trim(),turn:$('castTURN').value.trim(),username:$('castUser').value.trim()};
    if(!(c.min_bitrate>=1e6&&c.max_bitrate<=20e6&&c.min_bitrate<=c.bitrate&&c.bitrate<=c.max_bitrate))throw Error('请将目标码率设在上下限之间（1～20 Mbps）');
    if($('castPassword').value||$('castClearPassword').checked)c.password=$('castClearPassword').checked?'':$('castPassword').value;
    var r=await fetch('./api/stream-settings',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(c)});
    if(!r.ok)throw new Error(await r.text());
    $('castPassword').value='';$('castClearPassword').checked=false;
    if(c.password!==undefined||[c.stun,c.turn,c.username].join('\n')!==savedRelay){
      castStatus('中继设置已保存，正在刷新连接…');
      if(pc||ws)sessionStorage.setItem('fncast_reconnect','1');
      setTimeout(function(){location.reload()},1000);return
    }
    var changedCodec=videoCodecPref!==c.video_codec||renderer!==$('castRenderer').value;
    renderer=$('castRenderer').value;nativeFallback=false;
    try{localStorage.setItem('yunxia_renderer',renderer)}catch(_){}
    videoCodecPref=c.video_codec;updateModeButton();probeHwDecode(true);
    castStatus('已保存，采集参数生效后自动刷新。');
    if(changedCodec&&(pc||ws))retry(true);
    setTimeout(loadFPS,4000);
  }catch(e){castStatus('保存失败：'+e.message)}
  finally{if(btn)btn.disabled=false}
}
$('castSave').onclick=function(){saveCastSettings(this)};
if($('castSaveTop'))$('castSaveTop').onclick=function(){saveCastSettings(this)};
var fpsChangeTimer,pendingFPS='',fpsSaving=false;
$('fpsSel').onchange=function(){
  clearTimeout(fpsRefresh);fpsRefreshUntil=0;clearTimeout(fpsChangeTimer);fpsRequest++;
  pendingFPS=this.value;
  fpsChangeTimer=setTimeout(saveFPS,280)
};
async function saveFPS(){
  if(fpsSaving||!pendingFPS)return;
  var status=$('fpsStatus'),value=pendingFPS;
  fpsSaving=true;
  try{
    var r=await fetch('./api/fps?fps='+encodeURIComponent(value),{method:'POST'});
    if(!r.ok)throw Error('HTTP '+r.status);
    var j=await r.json();
    if(pendingFPS!==value)return;
    status.textContent=j.ok?(j.reloading?'正在切换采集档位…':'帧率已保存'):(j.reason||'保存失败');
    if(j.ok&&j.reloading)fpsRefreshUntil=Date.now()+6500;
  }catch(e){status.textContent='保存失败：'+e.message}
  finally{
    fpsSaving=false;
    if(pendingFPS===value){pendingFPS='';loadFPS()}
    else{clearTimeout(fpsChangeTimer);fpsChangeTimer=setTimeout(saveFPS,280)}
  }
}
function hostLooksLAN(){var h=(location.hostname||'').toLowerCase().replace(/^\[|\]$/g,'');return /^(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|169\.254\.|fe80:|f[cd])/.test(h)||/\.(local|lan|home\.arpa)$/.test(h)}
async function detectAccessMode(){
  var mode='',ips=[];
  try{var r=await fetch('./api/access-mode',{cache:'no-store'}),j=await r.json();mode=j.mode||'';ips=Array.isArray(j.lan_ips)?j.lan_ips:[]}
  catch(e){mode=hostLooksLAN()?'lan':''}
  if(hostLooksLAN())mode='lan';
  accessLanIPs=ips;
  accessLabel=mode==='lan'?'局域网':(mode==='external'?'外网／反向代理':'网络环境未知');
  updateModeButton();
}
detectAccessMode();
// PWA：https 或本机访问时注册 Service Worker（局域网 http 下浏览器会拒绝注册，静默跳过）
if('serviceWorker' in navigator&&(location.protocol==='https:'||/^(127\.0\.0\.1|localhost)$/.test(location.hostname))){try{navigator.serviceWorker.register('sw.js').then(function(r){try{r.update()}catch(e){};try{if(r.waiting)r.waiting.postMessage({type:'skipwaiting'})}catch(e){}}).catch(function(){})}catch(e){}}
var titles={cast:'投屏',dev:'设备与功能',term:'终端',file:'文件',log:'日志',settings:'设置',about:'关于与反馈'};
function navTo(p){var n=document.querySelector('.nav[data-p="'+p+'"]');if(n)n.click()}
document.querySelectorAll('.nav').forEach(function(n){n.onclick=function(){
  document.querySelectorAll('.nav').forEach(function(x){x.classList.remove('on')});n.classList.add('on');
  document.querySelectorAll('.panel').forEach(function(p){p.classList.remove('on')});
  var p=n.dataset.p;$('ttl').textContent=titles[p];
  if(p!=='cast')releaseTouches();
  if(p==='cast'){$('stageWrap').style.display='flex';$('tools').style.display='flex'}
  else{$('stageWrap').style.display='none';$('tools').style.display='none';$('p-'+p).classList.add('on')}
  if(p!=='dev')stopMultiViews();
  if(p!=='dev'&&typeof appTabs!=='undefined'&&appTabs.length)closeAllAppTabs();
  if(p==='dev')loadDev();if(p==='file')loadFiles($('fp').value);if(p==='log')loadLog();if(p==='about'){rankPollN=0;loadUserRank()}
}});
// 4.0.6：关于页「你是第几位用户」与统计说明浮层（悬停/点按信息图标均可查看）
var rankPollTimer=null,rankPollN=0;
function closeRankTip(){var h=document.querySelector('.rank-help');if(h)h.classList.remove('open');var b=$('rankInfo');if(b)b.setAttribute('aria-expanded','false')}
async function loadUserRank(){
 var el=$('userRank');if(!el)return;clearTimeout(rankPollTimer);
 try{
  var r=await fetch('./api/user-rank',{cache:'no-store',credentials:'same-origin'});
  if(!r.ok)throw Error('HTTP '+r.status);
  var j=await r.json();
  if(j.skipped){var f=$('rankFoot');if(f)f.hidden=true;rankPollN=0;return}
  if(j.rank>0){var f=$('rankFoot');if(f)f.hidden=false;el.textContent='你是第 '+j.rank+' 位用户';rankPollN=0;return}
  el.textContent=rankPollN<5?'统计中…':'暂未统计（联网后自动补报）';
  if(rankPollN<5){rankPollN++;rankPollTimer=setTimeout(loadUserRank,3000)}
 }catch(e){el.textContent='暂不可用（稍后自动重试）';if(rankPollN<5){rankPollN++;rankPollTimer=setTimeout(loadUserRank,3000)}}
}
$('rankInfo').onclick=function(e){e.preventDefault();e.stopPropagation();var h=this.parentElement;var open=h.classList.toggle('open');this.setAttribute('aria-expanded',open?'true':'false')};
document.addEventListener('click',function(e){if(!e.target.closest||!e.target.closest('.rank-help'))closeRankTip()});
$('devInfo').onclick=function(e){e.preventDefault();e.stopPropagation();var h=this.parentElement;var open=h.classList.toggle('open');this.setAttribute('aria-expanded',open?'true':'false')};
document.addEventListener('click',function(e){if(!e.target.closest||!e.target.closest('.dev-help')){var h=document.querySelector('.dev-help');if(h)h.classList.remove('open');var b=$('devInfo');if(b)b.setAttribute('aria-expanded','false')}});
$('licenseOpen').onclick=function(){$('licenseModal').classList.add('on')};
$('licenseClose').onclick=function(){$('licenseModal').classList.remove('on')};
$('licenseModal').onclick=function(e){if(e.target===this)this.classList.remove('on')};
document.addEventListener('keydown',function(e){if(e.key==='Escape')$('licenseModal').classList.remove('on')});
// 4.0.0：首装说明层 / 赞赏层
// 状态由服务端 /api/onboard 决定：安装或卸载重装后弹一次说明，升级不弹；
// 关掉说明后再过 3 天才提示赞赏，弹过就记在服务端，不再打扰。
var installID='',tipOpened=false;
async function onboardPost(action){
  try{
    var r=await fetch('./api/onboard',{method:'POST',credentials:'same-origin',keepalive:true,headers:{'Content-Type':'application/json'},body:JSON.stringify({action:action,stamp:installID})});
    if(!r.ok)throw Error('HTTP '+r.status);
    var s=await r.json();
    if(s.show_tip&&!tipOpened)showTip()
  }catch(e){console.warn('云匣提醒状态保存失败',e.message)}
}
function showOnboard(){$('onboardModal').classList.add('on')}
function showTip(){tipOpened=true;$('tipModal').classList.add('on')}
function hideOnboard(){$('onboardModal').classList.remove('on');onboardPost('about_closed')}
function hideTip(){$('tipModal').classList.remove('on');onboardPost('tip_closed')}
$('onboardClose').onclick=hideOnboard;$('onboardOk').onclick=hideOnboard;
$('onboardModal').onclick=function(e){if(e.target===this)hideOnboard()};
$('tipOpen').onclick=showTip;$('tipDone').onclick=hideTip;$('tipLater').onclick=hideTip;
$('tipModal').onclick=function(e){if(e.target===this)hideTip()};
document.addEventListener('keydown',function(e){if(e.key!=='Escape')return;if($('tipModal').classList.contains('on')){hideTip();return}if($('onboardModal').classList.contains('on'))hideOnboard()});
['dragstart','contextmenu','selectstart','copy','cut'].forEach(function(type){
  $('tipShield').addEventListener(type,function(e){e.preventDefault();e.stopPropagation()})
});
if(!displayLaunch)fetch('./api/onboard',{credentials:'same-origin'}).then(function(r){return r.json()}).then(function(s){
  if(!s)return;
  installID=s.install_id||'';
  if(s.need_about)showOnboard();
  else if(s.need_tip&&!tipOpened)onboardPost('claim_tip');
}).catch(function(){});
function pill(on,txt){var e=$('pill');e.className='chip'+(on?' ok':'');$('pillt').textContent=txt;
  $('iState').textContent=txt}
// 2026-12-13：帧率/码率只认「真的画到屏幕上的帧」。
// 之前的问题：离开投屏页、或者画面还没出来时，顶部仍按采集/解码统计显示几十帧，
// 用户看到「帧率 66 码率 280」却没有画面 —— 数字不可信。
// 顶栏跟随主投屏连接，切页不清空统计。
var fpsTargetShown=0,fpsActiveShown=0;
// 2026-12-16：WebSocket 通道的「实际帧率」改按 WS 实际送达的帧数统计。
// 服务端每发一帧就是一条二进制消息（TCP 无损），以前用画布绘制次数
// （requestAnimationFrame 节流或软解时会被压低），页面上看到的帧率跟实际发出的帧数对不上。
var wsLastMsgs=0,wsFrameRate=-1;
function setCastStats(actual,kbps){
  var pic=(typeof v!=='undefined'&&v&&v.style.display==='block')||(typeof wc!=='undefined'&&wc&&wc.style.display==='block');
  var show=pic&&!!(wsMode?ws&&ws.readyState===1:pc&&pc.connectionState==='connected');
  var a=Math.max(0,Math.round(actual||0)),k=Math.max(0,Math.round(kbps||0));
  // 顶栏与设备详情统一显示同一个「实际画面帧率」；采集目标只放在提示与目标帧率设置里，
  // 不再把「实际 / 目标」混在同一行，避免被误读成两个互相矛盾的帧率。
  var tg=fpsActiveShown||fpsTargetShown;
  $('sFps').textContent=show?(a+' fps'):'–';
  $('iFps').textContent=show?(a+' fps'):'–';
  var ft=$('fpsChip');
  if(ft)ft.title=show?(tg?('实际画面 '+a+' fps；采集目标 '+tg+' fps（仅上限，见设备详情「目标帧率」）'):('实际画面 '+a+' fps')):'实际画面帧率，不含采集目标';
  $('sKbps').textContent=show?k:'–';
  $('iKbps').textContent=show?(k+' kbps'):'–';
}
// 2026-12-07：接口响应可能被门户/网关在正文后面追加额外内容。
// 实测「读取单应用能力失败：JSON.parse: unexpected non-whitespace character after
// JSON data at line 2 column 1」就是「完整 JSON + 换行 + 第二段」——数据本身是好的，
// 只是 res.json() 一次性解析整段失败。这里按行优先解析，最后兜底把状态码和正文开头
// 直接告诉用户，不再只甩一句英文解析错误。
async function jget(url){
  var r=await fetch(url,{cache:'no-store'});
  var t=await r.text();
  var first=(t.trim().split(/\r?\n/)[0]||'');
  try{return JSON.parse(first)}catch(e){}
  try{return JSON.parse(t)}catch(e2){}
  // 2026-12-07：门户转发分块响应时会把 chunk 长度行混进正文（实测 d8d {"apps":…）。
  // 服务端已改成定长响应，这里再兜一层：从脏数据里按括号配平揪出第一段完整 JSON。
  var j=extractJSON(t);
  if(j!==null)return j;
  throw new Error('HTTP '+r.status+'，返回不是 JSON：'+(t.slice(0,100)||'（空响应）'));
}
async function appReply(r){
  var txt=(await r.text()).trim(),data=txt[0]==='<'?null:extractJSON(txt);
  if(!r.ok||!data)throw Error(data&&(data.reason||data.output)||({401:'请重新登录',403:'没有操作权限',413:'文件过大',504:'网关超时，请先检查设备上的结果'}[r.status])||'服务返回异常（HTTP '+r.status+'），请检查设备和网关');
  return data
}
function extractJSON(t){
  for(var i=0;i<t.length;i++){
    var c=t.charAt(i);
    if(c!=='{'&&c!=='[')continue;
    var depth=0,inStr=false,esc=false;
    for(var k=i;k<t.length;k++){
      var d=t.charAt(k);
      if(inStr){
        if(esc){esc=false}
        else if(d==='\\'){esc=true}
        else if(d==='"'){inStr=false}
        continue;
      }
      if(d==='"'){inStr=true;continue}
      if(d==='{'||d==='['){depth++}
      else if(d==='}'||d===']'){
        depth--;
        if(depth===0){try{return JSON.parse(t.slice(i,k+1))}catch(e){break}}
      }
    }
  }
  return null;
}
// 2026-12-06：DataChannel / WebSocket 的 send 只是写进发送缓冲，不会等对端处理。
// 以前每个 pointermove 都直接发出去，一秒 60~120 条，缓冲堆到几秒后
// 真正重要的 down/up/tap 排在后面 —— 群友实测「点界面要等 1~2 秒」「WebRTC 完全控制不了」。
// 现在：move 只保留每个手指最新一条，并且缓冲区超过 64KB 时先不发（move 直接丢，事件保留）。
var ctrlQ=[],ctrlPumping=false;
// 2026-12-08：补一条「同源 HTTP 回退」。以前控制只走 DataChannel / WebSocket，
// 通道没建起来（WebRTC 通了但 datachannel 失败、经飞牛网关接入、通道被浏览器回收）时
// send() 什么都不做，画面却照常显示 —— 群友反馈的「能看不能点」正是这个。
// 现在链路不可用时点击直接 POST /api/control，move 合并到 ~16Hz 再发。
var httpQueue=[],posting=false,ctrlHttpMode=false;
function ctrlLinkUp(){return (wsMode&&ws&&ws.readyState===1)||(dc&&dc.readyState==='open')}
async function postCtrl(o){
  // HTTP 回退同样按手势顺序发送，已松开的手指不再发送延迟的 move。
  if(isMoveEvt(o)){
    for(var i=httpQueue.length-1;i>=0&&isMoveEvt(httpQueue[i]);i--){
      if(httpQueue[i].pointer_id===o.pointer_id){httpQueue[i]=o;return}
    }
  }else if(o.type==='up'||o.action==='up'){
    while(httpQueue.length&&isMoveEvt(httpQueue[httpQueue.length-1])&&httpQueue[httpQueue.length-1].pointer_id===o.pointer_id)httpQueue.pop();
  }
  httpQueue.push(o);
  if(posting)return;
  posting=true;
  try{
    while(httpQueue.length){
      var obj=httpQueue.shift(),abort=new AbortController(),tm=setTimeout(function(){abort.abort()},2500);
      try{
        var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(e){}
        var hdr={'Content-Type':'application/json'};if(tok)hdr.Authorization='Bearer '+tok;
        var r=await fetch('./api/control',{method:'POST',headers:hdr,credentials:'same-origin',signal:abort.signal,body:JSON.stringify(obj)});
        if(!r.ok)throw Error('HTTP '+r.status)
      }catch(e){httpQueue.length=0;$('iCtrl').textContent='控制请求失败，请重连'}
      finally{clearTimeout(tm)}
    }
  }finally{posting=false}
}
function isMoveEvt(o){return o.type==='move'||(o.type==='pointer'&&o.action==='move')}
function ctrlBuffered(){
  if(wsMode&&ws&&ws.readyState===1)return ws.bufferedAmount||0;
  if(dc&&dc.readyState==='open')return dc.bufferedAmount||0;
  return 0;
}
function pumpCtrl(){
  if(ctrlPumping)return;ctrlPumping=true;
  (function step(){
    var o=ctrlQ.shift();
    if(!o){ctrlPumping=false;return}
    if(ctrlBuffered()>8192){
      // 缓冲太高就先等 10ms 再发，move 也一样（不能直接丢：丢掉的如果是最后一条，
      // 拖拽就会停在旧坐标）。队列本身对同手指的 move 只留最新一条，不会越堆越多。
      ctrlQ.unshift(o);setTimeout(step,10);return
    }
    try{
      if(wsMode&&ws&&ws.readyState===1)ws.send(JSON.stringify(o));
      else if(dc&&dc.readyState==='open')dc.send(JSON.stringify(o));
    }catch(e){}
    if(ctrlQ.length)queueMicrotask(step);else ctrlPumping=false;
  })();
}
function send(o){
  if(!ctrlLinkUp()||posting){
    if(!ctrlHttpMode){ctrlHttpMode=true;$('iCtrl').textContent='同源回退'}
    postCtrl(o);return
  }
  if(isMoveEvt(o)){
    for(var i=ctrlQ.length-1;i>=0;i--){
      var q=ctrlQ[i];if(!isMoveEvt(q))break;
      if(isMoveEvt(q)&&q.type===o.type&&(o.type!=='pointer'||q.pointer_id===o.pointer_id)){ctrlQ[i]=o;pumpCtrl();return}
    }
  }
  if(ctrlQ.length>64){ // 极端情况下只丢最旧的 move，事件一律保留
    for(var k=0;k<ctrlQ.length;k++){if(isMoveEvt(ctrlQ[k])){ctrlQ.splice(k,1);break}}
  }
  ctrlQ.push(o);pumpCtrl();
}
async function pasteClipboard(){
  try{var t=await navigator.clipboard.readText();if(!t)return toast('剪贴板为空');send({type:'clipboard',text:t});pill(true,'已粘贴到 AOSP');return}
  catch(e){
    var r=await yxForm('粘贴文字',[{name:'text',label:'浏览器未授权读取剪贴板，请在这里输入或粘贴要发送的文字',type:'textarea',rows:3,placeholder:'粘贴到这里'}],'粘贴');
    if(r&&r.text){send({type:'clipboard',text:r.text});pill(true,'已粘贴到 AOSP')}
  }
}
var renderer='auto',nativeFallback=false,fastRTC=false,frameReader=null,canvasReady=null;
var framePending=null,paintID=0,paintTimer=0,decoderWait=true,decoderStamp=new Map(),decoded=0,presented=0,rxFrames=0,decodeCost=0,skipFrames=0,wcCtx=null,cropRect=null,cropAt=0,cropCv=null,cropCtx=null,cropView=null,lastCropW=0,lastCropH=0;
var lastWorkingTransport='websocket';
var lastReport=0,startMark=0,motionMark=0,firstMark=0,wsConfig='',recoveryWatch=0;
try{renderer=localStorage.getItem('yunxia_renderer')||'auto'}catch(_){}
$('castRenderer').value=renderer;
function canvasActive(){return wsMode||fastRTC}
function holdPicture(){
  var src=canvasActive()?wc:v,layer=$('switchFrame');
  if(src.style.display!=='block')return;
  var w=src.videoWidth||src.width,h=src.videoHeight||src.height;
  if(!w||!h)return;
  try{layer.width=w;layer.height=h;layer.getContext('2d').drawImage(src,0,0,w,h);layer.style.display='block'}catch(_){}
}
function frameDelivered(){
  var now=performance.now();
  if(!firstMark){
    firstMark=now;$('switchFrame').style.display='none';
    $('castFirst').textContent=Math.round(now-startMark)+' ms';
    loadFPS()
  }
  if(motionMark){
    $('castResponse').textContent=Math.round(now-motionMark)+' ms';
    motionMark=0
  }
}
function releasePaint(){
  cancelAnimationFrame(paintID);paintID=0;
  if(paintTimer){clearTimeout(paintTimer);paintTimer=0}
  if(framePending)framePending.close();
  framePending=null;decoderStamp.clear();decoderWait=true;wsConfig='';cropRect=null;cropAt=0;cropView=null;lastCropW=lastCropH=0;
  clearTimeout(recoveryWatch)
}
function resetPaint(){
  if(frameReader){frameReader.cancel().catch(function(){});frameReader=null}
  canvasReady=null;fastRTC=false;closeWSDecoder();
  firstMark=motionMark=decoded=presented=rxFrames=decodeCost=skipFrames=0;
  if(!startMark)startMark=performance.now();
  ['castFirst','castResponse','castTimes','castRates','castEngine'].forEach(function(id){$(id).textContent='–'})
}
function nativeRetry(){
  if(!fastRTC)return;
  nativeFallback=true;retry(false)
}
function outputLatest(f){
  var t=decoderStamp.get(f.timestamp);
  if(t!=null)decodeCost+=performance.now()-t;
  decoderStamp.delete(f.timestamp);decoded++;
  if(framePending){framePending.close();skipFrames++}
  framePending=f;
  if(paintID||paintTimer)return;
  paintID=requestAnimationFrame(paintLatest);
  // 【2026-12-15 修】实测部分内嵌浏览器 document.visibilityState='visible' 却不触发
  // requestAnimationFrame，帧全堆在 framePending 里被下一帧覆盖——解码计数在涨、
  // 画面永远是黑的，还误判「首帧超时」。这里用 16ms 定时器兜底（有 rAF 时会被立刻取消，等于零开销），谁先到谁画。
  paintTimer=setTimeout(paintLatest,16);
}
function computeContentCrop(frame){
  // 自动识别并裁掉画面四周的大块黑边（例如竖屏容器里跑的横屏游戏）。
  // 只在黑边占比很大时才裁剪，普通全屏界面保持原样。
  var N=64;
  if(!cropCv){cropCv=document.createElement('canvas');cropCv.width=N;cropCv.height=N}
  if(!cropCtx)cropCtx=cropCv.getContext('2d',{willReadFrequently:true});
  var cx=cropCtx;
  try{cx.drawImage(frame,0,0,N,N)}catch(e){return null}
  var d;try{d=cx.getImageData(0,0,N,N).data}catch(e){return null}
  var rows=new Uint16Array(N),cols=new Uint16Array(N);
  for(var y=0;y<N;y++){
    for(var x=0;x<N;x++){
      var i=(y*N+x)*4,r=d[i],g=d[i+1],b=d[i+2];
      if(r>20||g>20||b>20){rows[y]++;cols[x]++}
    }
  }
  var x0=N,x1=-1,y0=N,y1=-1;
  for(var x=0;x<N;x++)if(cols[x]>=2){if(x<x0)x0=x;if(x>x1)x1=x}
  for(var y=0;y<N;y++)if(rows[y]>=2){if(y<y0)y0=y;if(y>y1)y1=y}
  if(x1<0||y1<0)return null;
  var bw=x1-x0+1,bh=y1-y0+1;
  // 没有明显黑边（宽高都接近满屏）就不裁，避免误裁正常界面
  if(bw>=N*0.95&&bh>=N*0.80)return null;
  if(bw<N*0.2||bh<N*0.15)return null;
  if(x0>0)x0--;if(y0>0)y0--;if(x1<N-1)x1++;if(y1<N-1)y1++;
  return [x0/N,y0/N,(x1-x0+1)/N,(y1-y0+1)/N];
}
function paintLatest(){
  if(paintID){cancelAnimationFrame(paintID);paintID=0}
  if(paintTimer){clearTimeout(paintTimer);paintTimer=0}
  var frame=framePending;framePending=null;
    if(!frame)return;
    try{
      // 横屏应用被装在竖屏虚拟屏里时，自动裁掉上下大黑边并放大到整个舞台，
      // 旋转/全屏后画面会铺满而不是缩成中间一小块。
      var now=performance.now();
      // 黑边探测需要把 VideoFrame 画到小画布并读回像素，在手机 WebView 上可能触发
      // 管线同步；画面尺寸不变时降到每 2 秒一次，避免每 0.5 秒制造一次小卡顿。
      if(!cropRect||now-cropAt>2000||lastCropW!==frame.displayWidth||lastCropH!==frame.displayHeight){cropRect=computeContentCrop(frame);cropAt=now;lastCropW=frame.displayWidth;lastCropH=frame.displayHeight}
      var fw=frame.displayWidth,fh=frame.displayHeight,sx=0,sy=0,sw=fw,sh=fh;
      if(cropRect){
        sx=Math.round(cropRect[0]*fw);sy=Math.round(cropRect[1]*fh);
        sw=Math.max(2,Math.round(cropRect[2]*fw));sh=Math.max(2,Math.round(cropRect[3]*fh));
      }
      cropView={sx:sx,sy:sy,sw:sw,sh:sh,fw:fw,fh:fh};
      if(wc.style.display!=='block'||wc.width!==sw||wc.height!==sh){
        wc.width=sw;wc.height=sh;fitCastSurface(wc);$('iRes').textContent=sw+'×'+sh;wcCtx=null
      }
      if(!wcCtx)wcCtx=wc.getContext('2d',{alpha:false,desynchronized:true});
      wcCtx.drawImage(frame,sx,sy,sw,sh,0,0,sw,sh);
      presented++;frameDelivered();
      if(wc.style.display!=='block'){
        wc.style.display='block';wsRTCFallback=0;
        if(transportPref!=='webrtc')lastWorkingTransport=transportPref;if(transportPref==='webtransport'){wtFailUntil=0;wtFailReason=''}
        if(fastRTC){if(canvasReady)canvasReady()}
        else{
          $('spin').style.display='none';$('homeCard').style.display='none';$('fs').disabled=false;
          pill(true,'已连接 · '+(transportPref==='webtransport'?'WebTransport':'WebSocket'));$('iCtrl').textContent='就绪';reconnectCount=0;autoWS=false
        }
      }
    }finally{frame.close()}
}
function queueVideo(key,pts,bytes){
  rxFrames++;wsFed++;wsCfgFed++;
  // 【4.1.0 回退 4.0.8 的重建逻辑】解码队列积压时只跳过新帧让解码器追上，
  // 不再关闭并重建解码器。4.0.8/4.0.9 在积压时反复重建解码器、等待关键帧，
  // 实测导致画面频繁停住、投屏越来越卡甚至滑不动；恢复较早版本验证过的连续出帧策略。
  if(!key&&wsDecoder&&wsDecoder.decodeQueueSize>(isMobileClient?1:3)){skipFrames++;return}
  var timestamp=Number(pts);
  if(decoderStamp.size>=40)decoderStamp.delete(decoderStamp.keys().next().value);
  decoderStamp.set(timestamp,performance.now());
  try{wsDecoder.decode(new EncodedVideoChunk({type:key?'key':'delta',timestamp:timestamp,data:bytes}))}
  catch(e){decoderWait=true;if(fastRTC)nativeRetry();else if(!fallbackH265())reconnectSoon()}
}
async function readRTCVideo(receiver,peer){
  var reader=frameReader=receiver.createEncodedStreams().readable.getReader();
  while(peer===pc){
    var packet=await reader.read();
    if(packet.done||peer!==pc)return;
    var chunk=packet.value;
    if(chunk.data.byteLength)feedWSFrame(new Uint8Array(chunk.data),chunk.type==='key',Math.round(performance.now()*1000))
  }
}
function nativeCounter(id){
  if(typeof v.requestVideoFrameCallback!=='function')return;
  v.requestVideoFrameCallback(function tick(){
    if(id!==attempt||canvasActive())return;
    presented++;frameDelivered();v.requestVideoFrameCallback(tick)
  })
}
function reportVideo(sec,kbps,rx,dec,buffer,rtt,loss,jitter,decodeMS,dropped){
  if(!(sec>0))return;
  var canvas=canvasActive(),rtcNative=!canvas;
  // 2026-12-16：RTC 原生通道的「实际帧率」改口径。
  // 实测内嵌/后台浏览器会把 requestVideoFrameCallback 节流到 4~5 秒才回调一次，
  // 旧口径拿它当帧率 → 页面显示「1 fps」，而同时 WebRTC 统计 framesDecoded 是 20+/s，
  // 用户看到的数字完全不可信。原生 RTC 改用 framesDecoded 增量做实际帧率；
  // 「接收 / 解码 / 显示」里的「显示」只对 canvas 链路（WS / RTC-WebCodecs）有真实含义。
  var fps=(wsMode?(wsFrameRate>=0?wsFrameRate:rx/sec):((rtcNative?dec:presented)/sec)),rate=function(n){return Number.isFinite(n)?Math.round(n/sec):'–'};
  var ms=function(n){return Number.isFinite(n)?Math.round(n):'–'};
  $('castEngine').textContent=(wsMode?'WS · WebCodecs':fastRTC?'RTC · WebCodecs':'RTC · 原生');
  // 2026-12-16：解码发生在「打开页面的这台设备的浏览器」里，不是被投屏的虚拟机/容器。
    // 以前只看 WebCodecs configure 接受了 prefer-hardware 就写「硬件解码（GPU）」，
    // 在无 GPU 的虚拟机浏览器/软件渲染环境里 Chrome 会静默用 CPU 软解，显示就错了。
    // 现在先用 navigator.mediaCapabilities.decodingInfo 实测 powerEfficient，
    // 浏览器明确报告不支持高效硬件解码时直接按软件解码配置并如实显示。
    if($('iDec'))updateDecodeLabel();
  $('castRates').textContent=[rate(rx),rate(dec),rtcNative?'–':rate(presented)].join(' / ');
  if($('wsMsgs'))$('wsMsgs').textContent=wsMsgs+(wsBadType?' · '+wsBadType:'');
  $('castTimes').textContent=[ms(rtt),ms(buffer),ms(decodeMS)].join(' / ');
  setCastStats(fps,kbps);
  // ?diag=1 时把每秒喂给自适应的原始指标写到标签标题，现场排查「为什么又降分辨率」。
  if(rtcNative&&location.search.indexOf('diag')>=0){try{document.title='RTC rx'+Math.round(rx/sec)+' dec'+Math.round(dec/sec)+' L'+(loss||0).toFixed(3)+' J'+(jitter||0).toFixed(3)+' B'+(Number.isFinite(buffer)?Math.round(buffer):'-')+' D'+(Number.isFinite(decodeMS)?Math.round(decodeMS):'-')+' X'+(dropped||0);}catch(e){}}
  // 这一秒一帧都没来：不是「0 fps 的卡死」，而是画面没有变化（scrcpy/编码器只在变化时发帧）。
  // 以前直接显示 0 fps，用户以为链路挂了；现在明确写「静止」并给出上次有帧的时间。
  if(rx===0&&dec===0&&paintID===0&&canvasActive()){
    $('sFps').textContent='静止';
    $('iFps').textContent='静止（无新帧，连接正常）';
  }
  if(!document.hidden&&$('castAdaptive').checked&&rx/sec>=3&&performance.now()-lastReport>=5000&&videoCodecPref!=='h265'){
    lastReport=performance.now();
    var data={loss:loss||0,jitter:jitter||0,kbps:kbps,bufferMS:buffer||0,decodeMS:decodeMS||0,
      drops:Math.min(1,(dropped||0)/Math.max(rx,1)),fps:Number.isFinite(fps)?fps:rx/sec};
    fetch('./api/adaptive',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)})
      .then(function(r){return r.ok?r.json():null}).then(function(j){if(j&&j.changed)setTimeout(loadFPS,4000)}).catch(function(){})
  }
  decoded=presented=rxFrames=skipFrames=decodeCost=0
}

function modeNote(msg){var e=$('modeNote');if(!e)return;if(!msg){e.style.display='none';e.textContent='';return}e.textContent=msg;e.style.display='block'}
function toast(msg){var d=document.createElement('div');d.textContent=msg;d.style.cssText='position:fixed;left:50%;bottom:26px;transform:translateX(-50%);max-width:88%;padding:10px 14px;background:rgba(18,18,20,.94);color:#fff;font-size:13px;line-height:1.55;border-radius:10px;z-index:99999;box-shadow:0 8px 24px rgba(0,0,0,.35)';document.body.appendChild(d);setTimeout(function(){d.style.opacity='0';d.style.transition='opacity .45s'},4200);setTimeout(function(){if(d.parentNode)d.parentNode.removeChild(d)},4800)}
// 页面内表单弹窗，替代 prompt（Android WebView / 飞牛 APP 内置浏览器常不弹原生 prompt）。
// field: {name,label,type:'text'|'number'|'textarea'|'select'|'checkbox',value,placeholder,options,min,max,step}
function yxForm(title,fields,okLabel){
  fields=fields||[];
  return new Promise(function(resolve){
    var done=false,mask=document.createElement('div');mask.className='yx-modal-mask';
    var box=document.createElement('div');box.className='yx-modal';box.setAttribute('role','dialog');box.setAttribute('aria-modal','true');
    var h=document.createElement('h4');h.textContent=title;box.appendChild(h);
    var items=[];
    fields.forEach(function(f){
      var label=document.createElement('label');label.className='yx-field'+(f.type==='checkbox'?' yx-check':'');
      var el;
      if(f.type==='select'){
        el=document.createElement('select');
        (f.options||[]).forEach(function(o){var op=document.createElement('option');if(typeof o==='object'){op.value=o.value;op.textContent=o.label}else{op.value=o;op.textContent=o}el.appendChild(op)});
      }else if(f.type==='textarea'){
        el=document.createElement('textarea');el.rows=f.rows||3;
      }else{
        el=document.createElement('input');el.type=f.type||'text';
        if(f.min!=null)el.min=f.min;if(f.max!=null)el.max=f.max;if(f.step!=null)el.step=f.step;
      }
      if(f.placeholder)el.placeholder=f.placeholder;
      if(f.type==='checkbox')el.checked=!!f.value;else el.value=f.value!=null?f.value:'';
      if(f.type==='checkbox'){label.appendChild(el);var sp=document.createElement('span');sp.textContent=f.label;label.appendChild(sp)}
      else{var cap=document.createElement('span');cap.textContent=f.label;label.appendChild(cap);label.appendChild(el)}
      box.appendChild(label);
      items.push({f:f,el:el});
      if(el.tagName==='INPUT'&&(el.type==='text'||el.type==='number')){
        el.addEventListener('keydown',function(e){if(e.key==='Enter'){e.preventDefault();submit()}});
      }
    });
    var actions=document.createElement('div');actions.className='yx-modal-actions';
    var cancel=document.createElement('button');cancel.type='button';cancel.textContent='取消';
    var ok=document.createElement('button');ok.type='button';ok.className='primary';ok.textContent=okLabel||'确定';
    actions.appendChild(cancel);actions.appendChild(ok);box.appendChild(actions);
    function close(v){if(done)return;done=true;if(mask.parentNode)mask.parentNode.removeChild(mask);resolve(v)}
    function submit(){
      var out={};
      for(var i=0;i<items.length;i++){
        var it=items[i],v;
        if(it.f.type==='checkbox')v=it.el.checked;
        else if(it.f.type==='number')v=it.el.value===''?NaN:Number(it.el.value);
        else v=it.el.value;
        out[it.f.name]=v;
      }
      close(out);
    }
    cancel.onclick=function(){close(null)};
    ok.onclick=submit;
    mask.onclick=function(e){if(e.target===mask)close(null)};
    mask.appendChild(box);document.body.appendChild(mask);
    setTimeout(function(){try{(box.querySelector('select,input,textarea')||ok).focus()}catch(e){}},30);
  });
}
function legacyCopyText(t){
  var ta=document.createElement('textarea');ta.value=t||'';ta.setAttribute('readonly','');
  ta.style.cssText='position:fixed;left:-9999px;top:0;opacity:0;font-size:16px';
  document.body.appendChild(ta);ta.focus();ta.select();ta.setSelectionRange(0,ta.value.length);
  var ok=false;try{ok=document.execCommand('copy')}catch(e){}
  if(ta.parentNode)ta.parentNode.removeChild(ta);
  if(!ok)throw new Error('当前浏览器不支持自动复制');
}
function copyTextCompat(t){
  t=t==null?'':String(t);
  if(navigator.clipboard&&navigator.clipboard.writeText){
    return navigator.clipboard.writeText(t).catch(function(){legacyCopyText(t);return true});
  }
  try{legacyCopyText(t);return Promise.resolve(true)}catch(e){return Promise.reject(e)}
}
function showErr(msg){
  $('switchFrame').style.display='none';
  pill(false,'连接失败');
  $('spin').style.display='none';$('homeCard').style.display='block';
  $('homeErr').style.display='block';$('homeErr').textContent='连接失败：'+msg;
  $('homeConn').textContent='重试连接';
}
function retry(manual){
  if(manual){reconnectCount=0;useRelay=false}
  clearTimeout(reconnectTimer);reconnectTimer=null;
  if(manual||firstMark||!startMark)startMark=performance.now();
  releaseTouches();ctrlQ.length=0;httpQueue.length=0;
  holdPicture();resetPaint();
  var id=++attempt;
  if(offerRequest)offerRequest.abort();
  connect(id).catch(function(e){if(id===attempt)showErr(e.message)});
}
async function connect(id){
  if(transportPref==='webtransport'&&!wtAvailable()){
    transportPref='websocket';updateModeButton();
    modeNote('当前页面无法使用 WebTransport（需要 HTTPS 直连，例如 https://'+location.hostname+':18446，且浏览器支持 WebTransport），已改用 WebSocket。');
  }
  if(typeof VideoDecoder==='undefined'&&(transportPref==='websocket'||transportPref==='webtransport'||videoCodecPref==='h265')){
    transportPref='webrtc';videoCodecPref='h264';updateModeButton();
    $('castCodec').value='h264';
    // 浏览器只在安全上下文（https / 127.0.0.1 / localhost）才给 WebCodecs。
    // 以前这里只写「http 访问受限」，外网走 http 网关时用户不知道换哪个地址；
    // 现在按真实原因给出当前域名对应的 HTTPS 网关地址，外网换成 https 即可启用低延迟。
    if(window.isSecureContext)modeNote(webCodecsWhy()+'，低延迟通道不可用，已自动改走 WebRTC。请改用系统自带浏览器/Chrome 打开 https://'+location.host+'，或使用支持 WebCodecs 的浏览器。');
    else modeNote(webCodecsWhy()+'，低延迟通道不可用，已自动改走 WebRTC。外网访问请改走 https://'+location.host+'（飞牛 HTTPS 网关），或 https://'+location.hostname+':18446。');
  }else{modeNote('')}
  if(videoCodecPref==='h265')return connectWebSocket(id);
  if(transportPref==='websocket')return connectWebSocket(id);
  if(transportPref==='webtransport')return connectWebTransport(id);
  if(timer)clearInterval(timer);
  if(pc){pc.onconnectionstatechange=null;pc.close()}
  wsMode=false;if(ws){try{ws.close()}catch(e){}ws=null}closeWSAudio();wc.style.display='none';v.srcObject=null;v.muted=true;$('playVideo').hidden=true;v.style.display='none';$('hint').style.display='none';
  $('homeErr').style.display='none';$('homeCard').style.display='none';$('spin').style.display='flex';
  $('spinTxt').textContent='正在建立 WebRTC 连接…';pill(false,'协商中…');
  $('iCtrl').textContent='–';$('iRes').textContent='–';try{$('iAud').textContent='–'}catch(e){}
  $('sFps').textContent=$('iFps').textContent='–';
  $('sKbps').textContent=$('iKbps').textContent='–';
  $('fs').disabled=true;
  var fastLAN=!useRelay&&!reconnectCount&&/^(?:10\.|192\.168\.|172\.(?:1[6-9]|2\d|3[01])\.|127\.|localhost$)/i.test(location.hostname);
  var servers=fastLAN?[]:useRelay?iceServers:iceServers.filter(function(s){return ![].concat(s.urls).some(function(u){return /^turns?:/.test(u)})});
  var useFast=!isMobileClient&&!nativeFallback&&renderer==='fast'&&typeof VideoDecoder!=='undefined'&&typeof RTCRtpReceiver!=='undefined'&&typeof RTCRtpReceiver.prototype.createEncodedStreams==='function';
  var peer;
  try{peer=pc=new RTCPeerConnection({iceServers:servers,iceTransportPolicy:useRelay?'relay':'all',encodedInsertableStreams:useFast})}
  catch(e){if(!useFast)throw e;useFast=false;peer=pc=new RTCPeerConnection({iceServers:servers,iceTransportPolicy:useRelay?'relay':'all'})}
  fastRTC=useFast;
  if(!useFast)nativeCounter(id);
  function isCurrent(){return id===attempt&&pc===peer}
  var stream=new MediaStream(), videoStats=null;
  var hasPicture=false,disconnectGrace=0;
  function showPicture(){
    if(pc!==peer||hasPicture||(useFast?wc.style.display!=='block':!v.videoWidth))return;
    if(!canvasActive())lastWorkingTransport='webrtc';
    frameDelivered();
    hasPicture=true;$('fs').disabled=false;v.style.display=useFast?'none':'block';$('spin').style.display='none';$('homeCard').style.display='none';
    reconnectCount=0;clearTimeout(reconnectTimer);reconnectTimer=null;
    pill(true,'已连接');if(!useFast)$('iRes').textContent=v.videoWidth+'×'+v.videoHeight;
    // 2026-12-06：画面真正出来之后才取消静音。
    // 以前 play() 一成功就取消静音，采集/音频链路还在拉起时的头几个残缺包会被直接播出来，
    // 表现就是「连接时哔哔哔」。浏览器若因自动播放策略拒绝出声，退回静音并显示点击播放按钮。
    rtcAudioMeter();
    if(v.muted){v.muted=false;v.play().catch(function(){v.muted=true;$('playVideo').hidden=false})}
  }
  v.onresize=function(){if(pc===peer&&v.videoWidth)$('iRes').textContent=v.videoWidth+'×'+v.videoHeight};
  v.onloadeddata=showPicture;
  peer.ontrack=function(e){
    if(pc!==peer)return;
    // 2026-12-17：低配设备成批到帧时 0 缓冲容易丢帧；保留 30ms 抖动缓冲
    // 减少迟到帧丢弃，同时避免缓冲过大导致流畅感下降和连接变慢。
    try{if(e.receiver){e.receiver.jitterBufferTarget=30;e.receiver.playoutDelayHint=0.03}}catch(_){}
    if(useFast){
      if(e.track.kind==='audio'){
        try{var pair=e.receiver.createEncodedStreams();pair.readable.pipeTo(pair.writable).catch(function(){})}catch(_){nativeRetry();return}
        stream.addTrack(e.track);v.srcObject=stream;v.play().catch(function(){if(isCurrent())$('playVideo').hidden=false});return
      }
      canvasReady=showPicture;
      readRTCVideo(e.receiver,peer).catch(function(){if(isCurrent())nativeRetry()});
      return
    }
    stream.addTrack(e.track);
    if(e.track.kind!=='video')return;
    v.srcObject=stream;v.style.display='block';
    v.play().then(function(){
      if(pc!==peer)return;
      if(v.paused){v.play().catch(function(){});$('playVideo').hidden=false}
    }).catch(function(){if(pc===peer)$('playVideo').hidden=false});
  };
  dc=peer.createDataChannel('control');
  dc.onopen=function(){if(pc===peer)$('iCtrl').textContent='就绪'};
  peer.addTransceiver('video',{direction:'recvonly'});
  peer.addTransceiver('audio',{direction:'recvonly'});
  var incremental=!useFullICE,localICE=[];
  if(incremental)peer.onicecandidate=function(e){if(e.candidate&&isCurrent())localICE.push(e.candidate.toJSON())};
  var o=await peer.createOffer();await peer.setLocalDescription(o);
  if(!incremental)await new Promise(function(r){
    if(peer.iceGatheringState==='complete')return r();
    var done=false;
    var finish=function(){if(done)return;done=true;r()};
    peer.onicegatheringstatechange=function(){if(peer.iceGatheringState==='complete')finish()};
    setTimeout(finish,800);
  });
  if(!isCurrent())return;
  var request=offerRequest=new AbortController();
  var signalTimeout=setTimeout(function(){request.abort()},12000);
  var res, raw;
  try{
    res=await fetch('./offer?'+(incremental?'trickle=1&':'')+(useRelay?'relay=1':fastLAN?'lan=1':'default=1'),{method:'POST',headers:{'Content-Type':'application/json'},
      signal:request.signal,body:JSON.stringify(incremental?o:peer.localDescription)});
    raw=await res.text();
  }catch(e){
    if(isCurrent()){showErr(request.signal.aborted?'信令请求超时':fncastNetErrText('无法连接服务',e));reconnectSoon()}
    return;
  }finally{
    clearTimeout(signalTimeout);
    if(offerRequest===request)offerRequest=null;
  }
  if(!isCurrent())return;
  if(res.status===401){location.reload();return}
  if(!res.ok){showErr('信令返回 HTTP '+res.status);return}
  var ansObj;
  try{ansObj=JSON.parse(raw)}catch(e){showErr('信令响应格式异常，请从应用入口重新打开');return}
  try{await peer.setRemoteDescription(ansObj.answer||ansObj);}
  catch(e){if(isCurrent())showErr('SDP 应答无效：'+e.message);return}
  if(pc!==peer)return;
  if(incremental&&ansObj.ticket){
    pumpICE(peer,ansObj.ticket,localICE,isCurrent).catch(function(){
      if(isCurrent()&&peer.connectionState!=='connected'){useFullICE=true;retry()}
    })
  }else if(incremental&&peer.connectionState!=='connected'){
    useFullICE=true;retry();return
  }
  var deadline=setTimeout(function(){
    if(pc!==peer||hasPicture)return;
    // 2026-12-07：不再降级到「网关兼容画面」（MJPEG 截屏）。那条兜底在容器编码异常时
    // 只会给出一块黑屏并谎称「就绪」，用户完全不知道到底连没连上。
    // 现在的口径：WebRTC 不通 → 自动试一次 WebSocket；两条都失败就明确报错。
    if(!useRelay&&!hasRelay()){
      if(reconnectCount<2){pill(false,'WebRTC 首帧较慢，正在重试…');reconnectSoon();return}
      if(!autoWS&&typeof VideoDecoder!=='undefined'){
        autoWS=true;transportPref='websocket';updateModeButton();
        pill(false,'WebRTC 不可用，正在切换 WebSocket 通道…');retry(true);return
      }
      // 浏览器拿不到 WebCodecs 时 WebSocket 也走不了：仍允许用户用同一按钮切回（并尝试）其他协议，
      // 不再停在一次性 toast 上导致所有协议都切不了。
      if(typeof VideoDecoder==='undefined'){
        showErr('WebRTC 未出画面，且'+webCodecsWhy()+'（WebSocket / WebTransport 不可用）。请改用 https://'+location.host+'（飞牛 HTTPS 网关）或支持 WebCodecs 的浏览器；也可再点「投屏通道」重试切换。');
        return
      }
    }
    pill(false,'画面未就绪');
    if(peer.connectionState!=='connected'){if(hasRelay())useRelay=true;showErr('直连尚未建立，正在尝试恢复连接');reconnectSoon();return}
    var packets=videoStats?videoStats.packetsReceived||0:0, frames=videoStats?videoStats.framesDecoded||0:0;
    showErr(frames?'已解码 '+frames+' 帧，浏览器尚未播放':'已连接，收到 '+packets+' 个视频包，解码 '+frames+' 帧'+(packets?'，等待可解码的关键帧':'，采集端尚未送达视频'));
    if(frames)$('playVideo').hidden=false;
    else reconnectSoon();
  },!useRelay&&hasRelay()?12000:15000);
  if(fastLAN)setTimeout(function(){
    if(isCurrent()&&!hasPicture&&peer.connectionState!=='connected'&&!reconnectTimer){
      reconnectCount++;retry();
    }
  },1800);
  function state(){
    if(pc!==peer)return;
    var st=peer.connectionState;
    clearTimeout(disconnectGrace);
    if(st==='disconnected'){
      pill(false,'网络波动，等待恢复');
      disconnectGrace=setTimeout(function(){
        if(isCurrent()&&peer.connectionState==='disconnected'){if(hasRelay())useRelay=true;reconnectSoon()}
      },5000);
      return
    }
    if(st==='connected'){
      if(useFast)setTimeout(function(){if(isCurrent()&&!hasPicture&&peer.connectionState==='connected')nativeRetry()},3500);
      clearTimeout(reconnectTimer);reconnectTimer=null;
      if(hasPicture){pill(true,'已连接');$('homeCard').style.display='none'}
      else{pill(false,'等待画面…');$('spinTxt').textContent='媒体已连接，正在等待首帧…'}
    }else if(st==='failed'){
      if(hasRelay())useRelay=true;
      pill(false,'连接失败');showErr(st==='failed'?'ICE 未找到可用的媒体路径':'媒体连接中断');
      if(st==='failed')clearTimeout(deadline);
      reconnectSoon();
    }
  }
  peer.onconnectionstatechange=state;state();
  var previous=null,stalledPLI=0;
  timer=setInterval(async function(){
    try{
      var all=await peer.getStats();if(pc!==peer)return;
      all.forEach(function(x){
        if(x.type!=='inbound-rtp'||(x.kind||x.mediaType)!=='video')return;
        videoStats=x;
        if(x.framesDecoded>0&&v.readyState>=2)showPicture();
        if(!previous){decoded=presented=rxFrames=skipFrames=decodeCost=0}
        if(previous&&previous.id===x.id&&x.timestamp>previous.timestamp){
          var elapsed=(x.timestamp-previous.timestamp)/1000;
          var delta=function(k){return x[k]-previous[k]};
          var frames=useFast?decoded:delta('framesDecoded'),received=useFast?rxFrames:delta('framesReceived');
          if(useFast&&isCurrent()&&hasPicture&&!document.hidden){
            if(frames>2)stalledPLI=0;
            else stalledPLI+=Math.max(0,delta('pliCount')||0);
            if(stalledPLI>=2){nativeRetry();return}
          }
          var kbps=Math.max(0,delta('bytesReceived')*8/1000/elapsed);
          var lost=Math.max(0,delta('packetsLost')||0),recv=Math.max(0,delta('packetsReceived')||0);
          var pair,rtt=NaN;
          all.forEach(function(s){
            if(s.type==='transport'&&s.selectedCandidatePairId)pair=all.get(s.selectedCandidatePairId);
            if(!pair&&s.type==='candidate-pair'&&s.nominated&&s.state==='succeeded')pair=s
          });
          if(pair)rtt=pair.currentRoundTripTime*1000;
          var emitted=delta('jitterBufferEmittedCount');
          var buf=emitted?delta('jitterBufferDelay')*1000/emitted:NaN;
          var cost=frames?(useFast?decodeCost:delta('totalDecodeTime')*1000)/frames:NaN;
          reportVideo(elapsed,kbps,received,frames,buf,rtt,lost/Math.max(1,recv+lost),x.jitter,cost,useFast?skipFrames:delta('framesDropped'));
        }
        previous=x;
      });
      if(!wsMode)rtcLevelPaint();
    }catch(e){}
  },1000);
}
// 2026-12-19：保持一个按钮循环切三种协议；某个协议在当前浏览器不可用时自动跳过并提示，
// 不会因为一个协议不可用就卡住切不了其他协议。
var transportLabel=function(m){return m==='webtransport'?'WebTransport':m==='webrtc'?'WebRTC':'WebSocket'};
$('castMode').onclick=function(){
  var order=['websocket','webtransport','webrtc'];
  var cur=order.indexOf(transportPref);if(cur<0)cur=0;
  var next=null;
  for(var i=1;i<=3;i++){
    var m=order[(cur+i)%3],why='';
    if((m==='websocket'||m==='webtransport')&&typeof VideoDecoder==='undefined')why=webCodecsWhy();
    else if(m==='webtransport'&&!wtAvailable())why='WebTransport 需要 HTTPS 直连（如 https://'+location.hostname+':18446）且支持 WebTransport 的浏览器';
    else if(m==='webtransport'&&Date.now()<wtFailUntil)why='WebTransport 刚刚连接失败（'+(wtFailReason||'当前网络不可达')+'）';
    else if(m==='webrtc'&&typeof RTCPeerConnection!=='function')why='当前浏览器不支持 WebRTC';
    if(!why){next=m;break}
    toast(why+'，已跳过 '+transportLabel(m));
  }
  if(!next){toast('当前浏览器没有可用的投屏通道，请点「重连」重试或检查网络');return}
  if(next!=='webrtc'&&videoCodecPref==='h265'){videoCodecPref='h264';try{$('castCodec').value='h264'}catch(e){}}
  transportPref=next;wsRTCFallback=0;wsRetryCount=0;wtRetryCount=0;wtFallbackTried=false;updateModeButton();retry(true);
};

var useFullICE=false;
async function pumpICE(peer,ticket,queue,current){
  var offset=0,serverDone=false,limit=performance.now()+13000;
  while(current()&&peer.connectionState!=='connected'&&performance.now()<limit){
    var done=peer.iceGatheringState==='complete';
    if(serverDone&&!queue.length){
      if(done)return;
      await new Promise(function(resolve){setTimeout(resolve,60)});continue
    }
    var abort=new AbortController(),timeout=setTimeout(function(){abort.abort()},3000);
    try{
      var r=await fetch('./offer?ice=1',{method:'POST',headers:{'Content-Type':'application/json'},signal:abort.signal,
        body:JSON.stringify({ticket:ticket,offset:offset,candidates:queue.splice(0,96),done:done})});
      if(!r.ok)throw Error('ICE '+r.status);
      var result=await r.json();
      if(!current())return;
      for(var c of result.candidates){await peer.addIceCandidate(c);offset++}
      serverDone=result.complete;
      if(done&&serverDone)return
    }finally{clearTimeout(timeout)}
  }
}

// 2026-12-07：WebSocket 通道的声音（Opus 裸包，20ms 一帧）。
// 以前 WS 只有画面，想听声音必须开 WebRTC；局域网直连场景下这就是「有画面没声音」。
// 现在音频单独走 /stream.audio，浏览器用 WebCodecs AudioDecoder 解 Opus，
// 再用 AudioContext 提前排期播放（60ms 缓冲，断流后重新对齐，延迟不累积）。
// 2026-12-15：WebSocket 音频从「只会推包」改成「能自证 + 能兜底」。
// 用户反馈「WebSocket 流畅但没声音」，而链路上其实一直在推包，问题出在浏览器这一侧：
//   · 没有 WebCodecs 音频解码器（http 页面、Firefox）→ 自动改走 PCM；
//   · 有解码器但一帧都没解出来（内核 Opus 支持不全）→ 2.5 秒后自动切 PCM；
//   · AudioContext 被自动播放策略挂起 → 点一下画面即恢复，并明确提示；
//   · 设备详情「声音」一行直接显示 编码方式 · 电平，静音与断流不再靠猜。
var ac=null,wsAd=null,wsAudioNext=0,wsAudioSock=null,wsAudioFrames=0,wsAudioMode='';
var aud={mode:'',open:false,msgs:0,bytes:0,dec:0,rms:0,ctx:'',fallback:0,at:0},audTimer=null,audioGesture=false;
function audText(){
  if(!wsAudioSock)return '未开始';
  if(!aud.open)return '连接中…';
  var tag=aud.mode==='pcm'?'PCM':'Opus';
  if(!aud.msgs)return tag+' · 未收到音频';
  if(!aud.dec)return tag+' · 解码中…';
  if(ac&&ac.state==='suspended')return '点一下画面开启声音';
  if(aud.rms<0.0015)return tag+' · 静音（容器内无播放）';
  return tag+' · 有声 '+Math.min(99,Math.round(Math.sqrt(aud.rms)*160))+'%';
}
function audPaint(){var el=document.getElementById('iAud');if(el)el.textContent=audText()}
function audLevel(f){var p=0;for(var i=0;i<f.length;i+=4){var a=f[i];if(a<0)a=-a;if(a>p)p=a}aud.rms=p;aud.dec++}
function resumeAudio(){if(ac&&ac.state==='suspended')ac.resume().catch(function(){})}
function armAudioGesture(){
  if(audioGesture)return;audioGesture=true;
  var h=function(){resumeAudio()};
  ['pointerdown','touchstart','keydown'].forEach(function(t){document.addEventListener(t,h,{passive:true,capture:true})});
}
function closeWSAudio(){
  if(audTimer){clearInterval(audTimer);audTimer=null}
  if(wsAudioSock){try{wsAudioSock.close()}catch(e){}wsAudioSock=null}
  if(wsAd){try{wsAd.close()}catch(e){}wsAd=null}
  wtAudioReader=null;
  wsAudioNext=0;aud={mode:'',open:false,msgs:0,bytes:0,dec:0,rms:0,ctx:'',fallback:0,at:0};audPaint();
}
function handleWSAudioPacket(ab){
  if(!(ab instanceof ArrayBuffer))return;
  var a=new Uint8Array(ab);if(a.length<2)return;
  aud.msgs++;aud.bytes+=a.length;
  var kind=a[0],body=a.subarray(1);
  if(kind===2){playPCM(body);return}
  if(kind===1&&wsAd){try{wsAd.decode(new EncodedAudioChunk({type:'key',timestamp:Math.round(performance.now()*1000),data:body}))}catch(e){}}
}
function ensureAudioCtx(){
  if(ac&&ac.state!=='closed')return true;
  if(typeof AudioContext==='undefined')return false;
  try{ac=new AudioContext({sampleRate:48000,latencyHint:'interactive'})}
  catch(e){try{ac=new AudioContext()}catch(e2){return false}}
  return true;
}
function ensureAudioDecoder(){
  if(wsAd&&wsAd.state!=='closed')return true;
  if(typeof AudioDecoder==='undefined')return false;
  wsAd=new AudioDecoder({
    output:function(d){try{
      if(!ac||ac.state==='closed'){d.close();return}
      var nch=d.numberOfChannels||2,nf=d.numberOfFrames,sr=d.sampleRate;
      if(!nf||!sr){d.close();return}
      var buf=ac.createBuffer(nch,nf,sr),mono=null;
      for(var c=0;c<nch;c++){var arr=new Float32Array(nf);try{d.copyTo(arr,{planeIndex:c,format:'f32-planar'})}catch(e){break}buf.copyToChannel(arr,c);if(c===0)mono=arr}
      if(mono)audLevel(mono);
      var src=ac.createBufferSource();src.buffer=buf;src.connect(ac.destination);
      var now=ac.currentTime;
      if(wsAudioNext<now+0.02)wsAudioNext=now+0.06;   // 断流/刚开始：重新对齐
      if(wsAudioNext>now+0.6)wsAudioNext=now+0.06;    // 追不上就丢，不让延迟累积
      src.start(wsAudioNext);wsAudioNext+=buf.duration;wsAudioFrames++;
    }catch(e){}d.close()},
    error:function(){}
  });
  try{wsAd.configure({codec:'opus',sampleRate:48000,numberOfChannels:2})}
  catch(e){wsAd=null;return false}
  return true;
}
function openAudioSocket(id){
  if(wsAudioSock){try{wsAudioSock.close()}catch(e){}wsAudioSock=null}
  var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(e){}
  var proto=location.protocol==='https:'?'wss:':'ws:',base=location.pathname.replace(/\/?$/,'/');
  var qs=tok?'t='+encodeURIComponent(tok):'';
  if(wsAudioMode==='pcm')qs+=(qs?'&':'')+'fmt=pcm';
  var sock=wsAudioSock=new WebSocket(proto+'//'+location.host+base+'stream.audio'+(qs?'?'+qs:''));
  sock.binaryType='arraybuffer';
  sock.onopen=function(){if(sock!==wsAudioSock)return;aud.open=true;aud.at=Date.now();audPaint()};
  sock.onclose=function(){if(sock===wsAudioSock){aud.open=false;audPaint()}};
  sock.onmessage=function(ev){
    if(id!==attempt||sock!==wsAudioSock)return;
    handleWSAudioPacket(ev.data);
  };
  sock.onerror=function(){};
}
function connectWSAudio(id){
  closeWSAudio();
  if(!ensureAudioCtx()){try{$('iCtrl').textContent='就绪 · 浏览器不支持音频'}catch(e){}audPaint();return}
  armAudioGesture();resumeAudio();
  // 2026-12-07：优先 Opus（8KB/s，体积小）；浏览器没有 WebCodecs AudioDecoder 时
  // （Firefox、http 页面等）自动改走 PCM —— 服务端用 ffmpeg 解成 48kHz 单声道 s16le，
  // 这里用 AudioContext 直接播，一样有声音，只是带宽 96KB/s（局域网无压力）。
  wsAudioMode=ensureAudioDecoder()?'opus':'pcm';
  aud.mode=wsAudioMode;aud.at=Date.now();
  openAudioSocket(id);
  if(audTimer)clearInterval(audTimer);
  audTimer=setInterval(function(){
    if(id!==attempt){clearInterval(audTimer);audTimer=null;return}
    aud.ctx=ac?ac.state:'';
    if(ac&&ac.state==='suspended')resumeAudio();
    // 有包但一帧都没解出来：直接换 PCM，别让用户对着画面猜为什么没声音。
    if(aud.open&&aud.msgs>10&&aud.dec===0&&!aud.fallback&&Date.now()-aud.at>2500){
      aud.fallback=1;wsAudioMode='pcm';aud.mode='pcm';aud.msgs=0;aud.bytes=0;aud.at=Date.now();
      if(wsAd){try{wsAd.close()}catch(e){}wsAd=null}
      wsAudioNext=0;openAudioSocket(id);
    }
    audPaint();
  },800);
}
// playPCM：s16le 单声道 48kHz 裸包，每包 20ms。
function playPCM(a){
  if(!ac||ac.state==='closed')return;
  var n=a.length>>1;if(!n)return;
  var dv=new DataView(a.buffer,a.byteOffset,a.byteLength);
  var f=new Float32Array(n);
  for(var i=0;i<n;i++)f[i]=dv.getInt16(i<<1,true)/32768;
  audLevel(f);
  var buf=ac.createBuffer(1,n,48000);buf.copyToChannel(f,0);
  var src=ac.createBufferSource();src.buffer=buf;src.connect(ac.destination);
  var now=ac.currentTime;
  if(wsAudioNext<now+0.02)wsAudioNext=now+0.06;
  if(wsAudioNext>now+0.6)wsAudioNext=now+0.06;
  src.start(wsAudioNext);wsAudioNext+=buf.duration;wsAudioFrames++;
}
// WebRTC 通道的声音在 <video> 里，这里用 captureStream + 分析器读真实电平，
// 和 WebSocket 通道共用「声音」一行展示，避免用户分不清「没连上」和「没声音」。
var rtcAn=null;
function rtcAudioMeter(){
  try{
    if(rtcAn||!v||!v.captureStream)return;
    var st=v.captureStream();if(!st||!st.getAudioTracks().length)return;
    if(!ensureAudioCtx())return;resumeAudio();
    var src=ac.createMediaStreamSource(st),an=ac.createAnalyser();an.fftSize=1024;src.connect(an);rtcAn=an;
  }catch(e){}
}
function rtcLevelPaint(){
  var el=document.getElementById('iAud');if(!el)return;
  if(!rtcAn){el.textContent='WebRTC';return}
  var b=new Float32Array(rtcAn.fftSize);rtcAn.getFloatTimeDomainData(b);
  var p=0;for(var i=0;i<b.length;i++){var a=b[i]<0?-b[i]:b[i];if(a>p)p=a}
  if(ac&&ac.state==='suspended'){el.textContent='点一下画面开启声音';return}
  el.textContent=p<0.0015?'WebRTC · 静音（容器内无播放）':'WebRTC · 有声 '+Math.min(99,Math.round(Math.sqrt(p)*160))+'%';
}

var wsDecoder=null,wsConfigured=false,wsSPS=null,wsPPS=null,wsGotKey=false,wsBytes=0,wsStatsAt=0,wsRTCFallback=0,wsRetryCount=0,wsMsgs=0,wsBadType='',wsErr='',wsKeyFrames=0,wsSlices=0,wsTrace='',wsGate='',wsAccelIdx=0,wsFed=0,wsOut=0,wsOutThis=0,wsCfgAt=0,wsCfgFed=0,wsAvBuf=null;
// wsDiag：只在 URL 带 ?diag=1 时把 WebSocket 内部状态写到标签标题，
// 便于现场排查「消息在涨、画面不动」，正常用户看不到任何变化。
// 注意 r/d/p 是「上一秒的增量」，reportVideo 每秒会把它们归零；累计值看 f（喂帧）/o（解出帧）。
function wsDiag(){if(location.search.indexOf('diag')<0)return;try{document.title='WS m'+wsMsgs+' k'+wsKeyFrames+' c'+(wsConfigured?1:0)+' r'+rxFrames+' d'+decoded+' p'+presented+' f'+wsFed+' o'+wsOut+' a'+wsAccelIdx+' s'+wsSlices+' g'+wsGate+' t'+wsTrace+(wsErr?' e:'+wsErr:'')}catch(e){}}
// wsDecodeWatch：解码器「配置成功但一直不吐帧」的自愈。
// 实测这台机器的 H.264 硬解（prefer-hardware）configure 不报错、decode 也不报错，
// 但就是没有 output——旧逻辑只看 configure 是否抛错，于是永远停在 0 帧。
// 这里按 硬解 → 自动 → 软解 依次降级，每档给 1.4 秒、且至少喂进 4 帧才判定。
function wsDecodeWatch(){
  if(!wsConfigured||!wsDecoder||wsOutThis>0)return;
  if(performance.now()-wsCfgAt<1400||wsCfgFed<4)return;
  if(wsAccelIdx>=2){wsErr='解码无输出（已试过硬解/自动/软解）';return}
  wsAccelIdx++;wsErr='解码无输出，降级到 '+['prefer-hardware','no-preference','prefer-software'][wsAccelIdx];
  try{wsDecoder.close()}catch(e){}
  wsDecoder=null;wsConfigured=false;wsGotKey=false;wsOutThis=0;wsCfgAt=performance.now();wsCfgFed=0;
}
// wsHandleBuf 处理一条完整的二进制视频消息。
// 2026-12-15：实测这个浏览器内核即使设了 binaryType='arraybuffer'，onmessage 拿到的
// 仍是 Blob，旧代码只认 ArrayBuffer 直接 return——页面显示「已连接」，
// 但接收/解码/显示永远 0/0/0。这里把 Blob/ArrayBuffer 都接住。
function wsHandleBuf(buf){if(!(buf instanceof ArrayBuffer))return;try{var a=new Uint8Array(buf);if(a.length<10)return;wsBytes+=a.length;
  // 直接按位拼 64 位 PTS（微秒时间戳 < 2^53，用 Number 足够且精确），
  // 省掉每帧 new DataView + BigInt 在手机上的分配与 GC 抖动。
  var hi=((a[1]<<24)|(a[2]<<16)|(a[3]<<8)|a[4])>>>0;
  var lo=((a[5]<<24)|(a[6]<<16)|(a[7]<<8)|a[8])>>>0;
  var pts=hi*4294967296+lo,key=(a[0]&1)!==0;if(key)wsKeyFrames++;if(videoCodecPref==='h265')feedWSH265(a.subarray(9),key,pts);else feedWSFrame(a.subarray(9),key,pts)}catch(e){wsErr=(e&&e.message?e.message:String(e)).slice(0,120)}wsDiag()}
function wsOnData(d){if(d instanceof ArrayBuffer){wsHandleBuf(d);return}if(d&&typeof d.arrayBuffer==='function'){d.arrayBuffer().then(wsHandleBuf,function(){});return}wsBadType=Object.prototype.toString.call(d)}
function splitAnnexB(a){var out=[],i=0,start=-1;while(i<a.length){var n=(i+3<a.length&&a[i]===0&&a[i+1]===0&&a[i+2]===0&&a[i+3]===1)?4:((i+2<a.length&&a[i]===0&&a[i+1]===0&&a[i+2]===1)?3:0);if(n){if(start>=0&&i>start)out.push(a.subarray(start,i));start=i+n;i+=n}else i++}if(start>=0&&start<a.length)out.push(a.subarray(start));return out}
function closeWSDecoder(){releasePaint();if(wsDecoder){try{wsDecoder.close()}catch(e){}}wsDecoder=null;wsConfigured=false;wsSPS=null;wsPPS=null;wsGotKey=false;wsOutThis=0;decodeAccel=''}
function ensureWSDecoder(){if(wsDecoder&&wsDecoder.state!=='closed')return true;if(typeof VideoDecoder==='undefined'){showErr('当前浏览器不支持 WebCodecs，请切换 WebRTC 模式');return false}var generation=attempt;wsDecoder=new VideoDecoder({output:function(f){wsOut++;wsOutThis++;if(generation===attempt)outputLatest(f);else f.close()},error:function(e){if(generation!==attempt)return;if(fastRTC){nativeRetry();return}if(fallbackH265())return;showErr('WebSocket 解码失败：'+e.message);closeWSDecoder()}});return true}
function feedWSFrame(data,key,pts){if(!ensureWSDecoder())return;var ns=splitAnnexB(data),slices=[];for(var i=0;i<ns.length;i++){if(!ns[i].length)continue;var t=ns[i][0]&31;if(t===7)wsSPS=ns[i];else if(t===8)wsPPS=ns[i];else if(t===5||t===1)slices.push(ns[i])}
  wsSlices=slices.length;
  if(location.search.indexOf('diag')>=0){var tt=[];for(var j2=0;j2<ns.length&&j2<6;j2++)tt.push(ns[j2][0]&31);wsTrace=ns.length+'['+tt.join(',')+']'}else if(wsTrace)wsTrace='';
  var configId=wsSPS&&wsPPS&&key?wsSPS.join('.')+'/'+wsPPS.join('.'):'';
  if(configId&&configId!==wsConfig){wsConfig=configId;wsConfigured=false;decoderWait=true
    // 【2026-12-15 修】SPS/PPS 变了（分辨率/级别变化）时，解码器已经 configure 过，
    // 直接再 configure 会抛 InvalidStateError；旧代码把异常吞掉后 wsConfigured 永远为 false，
    // 于是「消息在涨、接收/解码/显示恒 0」。这里先 reset 再重配，失败就整只解码器重建。
    if(wsDecoder&&wsDecoder.state==='configured'){try{wsDecoder.reset()}catch(e){try{wsDecoder.close()}catch(e2){}wsDecoder=null}}
    if(wsDecoder&&wsDecoder.state==='closed')wsDecoder=null
    wsGotKey=false
  }
  if(wsSPS&&wsPPS&&!wsConfigured){if(!wsDecoder&&!ensureWSDecoder())return;var s=wsSPS,p=wsPPS,d=new Uint8Array(11+s.length+p.length);d[0]=1;d[1]=s[1];d[2]=s[2];d[3]=s[3];d[4]=255;d[5]=225;d[6]=s.length>>8;d[7]=s.length&255;d.set(s,8);var q=8+s.length;d[q]=1;d[q+1]=p.length>>8;d[q+2]=p.length&255;d.set(p,q+3);if(!configureWithAccel(wsDecoder,{codec:'avc1.'+[s[1],s[2],s[3]].map(function(x){return x.toString(16).padStart(2,'0')}).join(''),description:d,optimizeForLatency:true})){wsErr='configure rejected';if(fastRTC){nativeRetry();return}showErr('浏览器不支持当前 H.264 配置');return}wsConfigured=true;wsErr='';wsCfgAt=performance.now();wsCfgFed=0}
  // 2026-12-15：配置不再等关键帧。实测「WS 已连接、原始消息在涨、接收/解码/显示恒 0/0/0」，
  // 原因是首个关键帧在 SPS/PPS 之前到达（或首帧被服务端丢掉），页面就一直卡在「未配置」，
  // 后面每个非关键帧都被 return 掉。现在拿到 SPS/PPS 就配置，只喂关键帧之后的数据，
  // 既不会把缺参考帧的残帧送进解码器，也不会再出现永久等首帧。
  wsGate='C'+(wsConfigured?1:0);
  if(!wsConfigured||!slices.length)return;if(!key&&!wsGotKey)return;if(key){if(!wsGotKey){wsRetryCount=0;wsRTCFallback=0}wsGotKey=true}wsGate='G';var total=0;for(var si=0;si<slices.length;si++)total+=4+slices[si].length;
  // 复用 AVCC 拼包缓冲：每帧新建几十 KB Uint8Array 会在手机端制造明显 GC 抖动。
  // EncodedVideoChunk 构造时会复制 data，因此 decode 之后立刻复用该缓冲是安全的。
  if(!wsAvBuf||wsAvBuf.length<total)wsAvBuf=new Uint8Array(Math.max(total,256*1024));
  var o=0;for(var sj=0;sj<slices.length;sj++){var x=slices[sj],n=x.length;wsAvBuf[o]=n>>>24;wsAvBuf[o+1]=n>>>16;wsAvBuf[o+2]=n>>>8;wsAvBuf[o+3]=n;wsAvBuf.set(x,o+4);o+=4+n}
  queueVideo(key,pts,wsAvBuf.subarray(0,total));wsGate='Q'+rxFrames
}
function feedWSH265(data,key,pts){if(!ensureWSDecoder())return;if(!wsConfigured){if(!configureWithAccel(wsDecoder,{codec:'hev1.1.6.L93.B0',optimizeForLatency:true})){if(fallbackH265())return;showErr('浏览器或显卡不支持 H.265，请在设置中切回 H.264');return}wsConfigured=true}queueVideo(key,pts,data)}
async function connectWebSocket(id){
  if(timer)clearInterval(timer);if(pc){pc.onconnectionstatechange=null;pc.close()}pc=null;dc=null;wsMode=true;if(ws){try{ws.close()}catch(e){}}closeWSDecoder();closeWSAudio();v.style.display='none';v.srcObject=null;wc.style.display='none';$('hint').style.display='none';$('homeErr').style.display='none';$('homeCard').style.display='none';$('spin').style.display='flex';$('spinTxt').textContent='正在建立 WebSocket 低延迟画面…';pill(false,'WebSocket 协商中…');$('fs').disabled=true;$('iCtrl').textContent='–';$('iRes').textContent='–';try{$('iAud').textContent='–'}catch(e){}
  var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(e){}var proto=location.protocol==='https:'?'wss:':'ws:';var base=location.pathname.replace(/\/?$/,'/'),ep=videoCodecPref==='h265'?'stream.h265?source=screen&codec=h265&target=container%3Ayunxia-redroid':'stream.h264';var url=proto+'//'+location.host+base+ep+(ep.indexOf('?')>=0?'&':'?')+(tok?'t='+encodeURIComponent(tok):'');
  var sock=ws=new WebSocket(url);sock.binaryType='arraybuffer';wsStatsAt=performance.now();wsBytes=0;wsMsgs=0;wsBadType='';wsLastMsgs=0;wsFrameRate=-1;var wsTimedOut=false;
  sock.onopen=function(){if(id!==attempt){try{sock.close()}catch(e){};return}pill(false,'WebSocket · 已连接，等待首帧…');connectWSAudio(id);sock.onmessage=function(ev){if(id!==attempt){try{sock.close()}catch(e){};return}wsMsgs++;wsOnData(ev.data)};timer=setInterval(function(){var now=performance.now(),sec=(now-wsStatsAt)/1000;if(sec>0){wsFrameRate=(wsMsgs-wsLastMsgs)/sec;wsLastMsgs=wsMsgs;reportVideo(sec,wsBytes*8/1000/sec,rxFrames,decoded,NaN,NaN,0,0,decoded?decodeCost/decoded:NaN,skipFrames);wsBytes=0;wsStatsAt=now}wsDecodeWatch();wsDiag()},1000)};
  sock.onerror=function(){if(id!==attempt)return;if(fallbackH265())return;showErr('WebSocket 通道建立失败，请切换 WebRTC 或查看日志')};
  sock.onclose=function(){
    if(id!==attempt)return;
    clearInterval(timer);closeWSAudio();
    if(fallbackH265())return;
    // 4.0.9：首帧超时与网络断开共用有限重试；连接成功但始终无帧时不会再把计数清零导致无限重试。
    if(wsTimedOut){
      if(wsRetryCount<3){wsRetryCount++;pill(false,'等待首帧超时，正在重试（'+wsRetryCount+'/3）…');setTimeout(function(){if(id===attempt)retry(true)},1200);return}
      if(typeof RTCPeerConnection==='function'&&wsRTCFallback<2){wsRTCFallback++;transportPref='webrtc';wsRetryCount=0;try{$('modeNote')&&toast('WebSocket 一直收不到画面，已自动切到 WebRTC')}catch(e){};setTimeout(function(){retry(true)},250);return}
      wsRetryCount=0;showErr('WebSocket 已连接但一直没有画面：容器内编码器可能卡住了，请点「重连」；仍无画面请重启云匣应用容器后重试');return;
    }
    if(wc.style.display==='block'){
      wc.style.display='none';pill(false,'连接中断，正在重连…');reconnectSoon();
      return;
    }
    // 【2026-12-15 修】服务重启/网关重启时，这条 WebSocket 会立刻被关掉，
    // 但几秒后服务回来就能重新连上。以前这里直接切 WebRTC，等于把用户从
    // 30fps 的低延迟通道扔到只有几帧、还带 400ms 抖动的通道上 —— 用户看到的
    // 「WebRTC 画面出得慢、帧率低」有一半是这么来的。现在先在原地重试同一条通道
    // （最多 8 次 × 2.5 秒 ≈ 20 秒），确实连不上才退回 WebRTC。
    if(wc.style.display!=='block'&&wsRetryCount<3){
      wsRetryCount++;
      pill(false,'通道中断，正在重连（'+wsRetryCount+'/3）…');
      setTimeout(function(){if(id===attempt)retry(true)},2500);
      return;
    }
    // 低延迟通道连不上（网关挡 WebSocket、TLS 代理没转发升级、容器刚重启）时，
    // 不再把用户扔在「连接失败」页：直接退到 WebRTC，先保证有画面有声音。
    if(typeof RTCPeerConnection==='function'&&wsRTCFallback<2){
      wsRTCFallback++;
      transportPref='webrtc';
      try{$('modeNote')&&toast('低延迟通道没建立起来，已自动切到 WebRTC')}catch(e){}
      setTimeout(function(){retry(true)},250);
      return;
    }
    showErr('WebSocket 通道已关闭');
  };
  // 2026-12-06：首帧超时 10s → 15s（软件编码下首个 IDR 可能偏慢）；
  // 2026-12-07：WebSocket 首帧超时不再回落 MJPEG 兼容画面，直接明确报错。
  // 2026-12-15：标签页在后台时浏览器会暂停 requestAnimationFrame，画面其实已经到了、
  // 只是画不上去；以前到点就判「首帧超时」并关掉连接，用户切回来只剩报错。
  // 现在隐藏时只重新计时，不判决。
  (function watchFirstFrame(){
    setTimeout(function(){
      if(id!==attempt)return;
      if(document.hidden){watchFirstFrame();return}
      if(wc.style.display==='block')return;
      if(fallbackH265())return;
      if(autoWS){autoWS=false}
      // 4.0.9：不先弹窗再把连接关掉（旧写法弹窗后立刻被 onclose 隐藏并无限重连）。
      wsTimedOut=true;
      try{sock.close()}catch(e){}
    },15000)
  })()
}
// 4.0.3：WebTransport（HTTP/3 QUIC）第三条投屏通道。
// 复用 WebSocket 的 H.264 解码管线（wsOnData）与 PCM 播放（playPCM），
// 仅把外壳换成 WebTransport 适配对象（ws），控制指令走双向流长度前缀 JSON。
var wtConn=null,wtAudioReader=null,wtCtrlWriter=null,wtSendChain=Promise.resolve(),wtRetryCount=0,wtFallbackTried=false;
function wtB64(s){if(!s||s.indexOf('__')===0)return null;try{var bin=atob(s),a=new Uint8Array(bin.length);for(var i=0;i<bin.length;i++)a[i]=bin.charCodeAt(i);return a.length===32?a:null}catch(e){return null}}
function wtHostList(){
  var hosts=[],cur=(location.hostname||'').replace(/^\[|\]$/g,'');
  function push(h){h=String(h||'').replace(/^\[|\]$/g,'');if(h&&hosts.indexOf(h)<0)hosts.push(h)}
  if(accessLabel==='局域网'){accessLanIPs.forEach(push);push(cur)}else{push(cur);accessLanIPs.forEach(push)}
  return hosts;
}
function wtHostFmt(h){return h.indexOf(':')>=0?'['+h+']':h}
function wtTransportOpt(){var opt={},hb=wtB64('__WT_CERT_HASH__');if(hb)opt.serverCertificateHashes=[{algorithm:'sha-256',value:hb.buffer}];return opt}
// 依次尝试候选主机（局域网 IP 优先/兜底），谁先握手成功用谁。
// 修复：手机在局域网却通过域名访问时，旧代码只连域名:18446，UDP 不回流 → Opening handshake failed。
async function openWTTransport(tail,timeoutMs){
  var hosts=wtHostList(),base=location.pathname.replace(/\/?$/,'/'),lastErr=null;
  for(var i=0;i<hosts.length;i++){
    var host=hosts[i],tr=null,timer=null;
    try{
      var url='https://'+wtHostFmt(host)+':18446'+base+tail;
      tr=new WebTransport(url,wtTransportOpt());
      await Promise.race([tr.ready,new Promise(function(_,rej){timer=setTimeout(function(){rej(new Error('握手超时'))},timeoutMs||3500)})]);
      clearTimeout(timer);
      if(accessLanIPs.indexOf(host)>=0&&accessLabel!=='局域网'){accessLabel='局域网';updateModeButton()}
      return tr;
    }catch(e){
      clearTimeout(timer);lastErr=e||new Error('连接失败');
      try{if(tr)tr.close()}catch(_){}
    }
  }
  throw lastErr||new Error('没有可用的 WebTransport 地址');
}
// 4.0.3：给多设备同屏 / 单应用投屏 / 摄像头复用的 WebTransport 会话封装，
// 对外暴露与 WebSocket 相同的 readyState / send / close / onopen / onmessage / onerror / onclose。
// 视频帧走服务端单向流 'V'（4 字节长度 + flags/PTS/Annex-B），控制指令走双向流（4 字节长度 + JSON）。
function wtOpenChannel(relPath,query){
  var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(e){}
  var qs=[];if(tok)qs.push('t='+encodeURIComponent(tok));if(query)qs.push(query);
  var tail=relPath+(qs.length?'?'+qs.join('&'):'');
  var sock={readyState:0,bufferedAmount:0,onopen:null,onmessage:null,onerror:null,onclose:null,_isWT:true,_closed:false,_transport:null,_ctrlWriter:null,_chain:Promise.resolve()};
  function fail(err){
    if(sock._closed&&sock.readyState===3)return;
    var wasOpen=sock.readyState===1;sock._closed=true;sock.readyState=3;
    try{if(sock._transport)sock._transport.close()}catch(e){}
    if(!wasOpen&&sock.onerror){try{sock.onerror(err||new Error('WebTransport 连接失败'))}catch(e){}}
    if(sock.onclose){try{sock.onclose(err||new Error('WebTransport 已关闭'))}catch(e){}}
  }
  sock._fail=fail;
  sock.send=function(s){
    if(!s||sock.readyState!==1||!sock._ctrlWriter)return;
    try{
      var body=new TextEncoder().encode(String(s)),b=new Uint8Array(4+body.length);
      new DataView(b.buffer).setUint32(0,body.length);b.set(body,4);
      sock._chain=sock._chain.then(function(){return sock._ctrlWriter.write(b)}).catch(function(){});
    }catch(e){}
  };
  sock.close=function(){if(sock._closed)return;sock._closed=true;sock.readyState=3;try{if(sock._transport)sock._transport.close()}catch(e){}};
  (async function(){
    try{
      var tr=await openWTTransport(tail,3500);sock._transport=tr;
      if(sock._closed){try{tr.close()}catch(e){};return}
      sock.readyState=1;if(sock.onopen){try{sock.onopen()}catch(e){}}
      var bidi=await tr.createBidirectionalStream();sock._ctrlWriter=bidi.writable.getWriter();
      (function(){var rd=bidi.readable.getReader();(async function(){try{while(true){var x=await rd.read();if(x.done)break}}catch(e){}})()})();
      var pumpOne=function(stream){
        var reader=stream.getReader(),pending=new Uint8Array(0),first=true;
        (async function(){
          while(true){
            var r=await reader.read();if(r.done)break;
            if(sock._closed||sock._transport!==tr){try{reader.cancel()}catch(e){};break}
            var chunk=r.value;if(!chunk||!chunk.length)continue;
            if(first){first=false;if(chunk[0]!==86){try{reader.cancel()}catch(e){};return}chunk=chunk.subarray(1);if(!chunk.length)continue}
            var merged=new Uint8Array(pending.length+chunk.length);merged.set(pending,0);merged.set(chunk,pending.length);pending=merged;
            while(pending.length>=4){
              var n=new DataView(pending.buffer,pending.byteOffset,4).getUint32(0);
              if(!n||n>8*1024*1024){try{reader.cancel()}catch(e){};return}
              if(pending.length<4+n)break;
              var payload=pending.subarray(4,4+n);pending=pending.subarray(4+n);
              if(sock.onmessage){try{sock.onmessage({data:payload.buffer.slice(payload.byteOffset,payload.byteOffset+payload.byteLength)})}catch(e){}}
            }
          }
        })().catch(function(){});
      };
      var rs=tr.incomingUnidirectionalStreams||tr.incomingUniStreams;
      if(!rs)throw new Error('浏览器不支持 WebTransport 单向流');
      var uni=rs.getReader();
      while(true){var r=await uni.read();if(r.done)break;if(sock._closed||sock._transport!==tr)break;pumpOne(r.value)}
    }catch(e){fail(e)}
  })();
  (function(){setTimeout(function(){if(sock._transport&&sock._transport.closed){sock._transport.closed.catch(function(){}).then(function(){if(sock.readyState!==3)fail(new Error('WebTransport 已关闭'))})}},0)})();
  return sock;
}
function wtFailToWS(id,transport,msg){
  if(id!==attempt)return;
  try{transport&&transport.close()}catch(e){}
  if(wtConn===transport)wtConn=null;
  wtFailUntil=Date.now()+120000;wtFailReason=String(msg||'').slice(0,80);
  if(wtFallbackTried){showErr(msg);return}
  wtFallbackTried=true;
  // 自动切回「切换前正常工作的协议」，而不是一律切 WebSocket；
  // 如果那个协议当前也不可用（如页面无 WebCodecs），再退回最稳的 WebSocket/WebRTC。
  var target=lastWorkingTransport||'websocket';
  if(target==='webtransport'||target===transportPref)target='websocket';
  if(target==='websocket'&&typeof VideoDecoder==='undefined')target='webrtc';
  if(target==='webrtc'&&typeof RTCPeerConnection!=='function')target='websocket';
  transportPref=target;updateModeButton();
  try{toast(msg+'，已自动切回 '+transportLabel(target))}catch(e){}
  setTimeout(function(){if(id===attempt)retry(true)},200);
}
function wtClosed(id,sock,transport){
  if(id!==attempt||ws!==sock)return;
  if(timer){clearInterval(timer);timer=null}
  closeWSAudio();ws.readyState=2;
  if(wc.style.display==='block'){wc.style.display='none';pill(false,'连接中断，正在重连…');reconnectSoon();return}
  if(wtRetryCount<1){wtRetryCount++;pill(false,'WebTransport 通道中断，正在重连…');setTimeout(function(){if(id===attempt)retry(true)},1500);return}
  wtFailToWS(id,transport,'WebTransport 通道已关闭');
}
function pumpWTStream(id,transport,stream){
  var reader=stream.getReader(),pending=new Uint8Array(0),kind='';
  (async function(){
    while(true){
      var r=await reader.read();
      if(r.done)break;
      if(id!==attempt||wtConn!==transport){try{reader.cancel()}catch(e){}break}
      var chunk=r.value;if(!chunk||!chunk.length)continue;
      if(!kind){
        kind=String.fromCharCode(chunk[0]);
        if(kind==='A'){wtAudioReader=reader;aud.open=true;if(!aud.at)aud.at=Date.now();audPaint()}
        chunk=chunk.subarray(1);
        if(!chunk.length)continue;
      }
      var merged=new Uint8Array(pending.length+chunk.length);merged.set(pending,0);merged.set(chunk,pending.length);pending=merged;
      while(pending.length>=4){
        var n=new DataView(pending.buffer,pending.byteOffset,4).getUint32(0);
        if(!n||n>8*1024*1024){try{reader.cancel()}catch(e){};return}
        if(pending.length<4+n)break;
        var payload=pending.subarray(4,4+n);pending=pending.subarray(4+n);
        if(kind==='V'){
          wsMsgs++;
          wsOnData(payload.buffer.slice(payload.byteOffset,payload.byteOffset+payload.byteLength));
        }else if(kind==='A'&&payload.length>=2){
          aud.msgs++;aud.bytes+=payload.length;
          var kk=payload[0],body=payload.subarray(1);
          if(kk===2)playPCM(body);
          else if(kk===1&&wsAd){try{wsAd.decode(new EncodedAudioChunk({type:'key',timestamp:Math.round(performance.now()*1000),data:body}))}catch(e){}}
        }
      }
    }
  })().catch(function(e){if(id===attempt&&wtConn===transport)wtFailToWS(id,transport,'WebTransport 接收流失败（'+(e&&e.message?e.message:'未知错误')+'）')});
}
async function connectWebTransport(id){
  if(timer){clearInterval(timer);timer=null}
  if(pc){pc.onconnectionstatechange=null;pc.close()}pc=null;dc=null;
  wsMode=true;
  if(ws){try{ws.close()}catch(e){}ws=null}
  if(wtConn){try{wtConn.close()}catch(e){}wtConn=null}
  wtAudioReader=null;wtCtrlWriter=null;wtSendChain=Promise.resolve();
  closeWSDecoder();closeWSAudio();
  v.style.display='none';v.srcObject=null;wc.style.display='none';$('hint').style.display='none';$('homeErr').style.display='none';$('homeCard').style.display='none';$('spin').style.display='flex';$('spinTxt').textContent='正在建立 WebTransport（HTTP/3 QUIC）画面…';pill(false,'WebTransport 协商中…');$('fs').disabled=true;$('iCtrl').textContent='–';$('iRes').textContent='–';try{$('iAud').textContent='–'}catch(e){}
  var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(e){}
  var tail='wt?'+(tok?'t='+encodeURIComponent(tok)+'&':'')+'fmt=pcm';
  var transport=null;
  try{
    transport=await openWTTransport(tail,4000);
    if(id!==attempt){try{transport.close()}catch(e){};return}
    wtConn=transport;
    var bidi=await transport.createBidirectionalStream();
    wtCtrlWriter=bidi.writable.getWriter();
    (function(){var rd=bidi.readable.getReader();(async function(){try{while(true){var x=await rd.read();if(x.done)break}}catch(e){}})()})();
    var sock=ws={readyState:1,bufferedAmount:0,
      send:function(s){
        if(!wtCtrlWriter||!s)return;
        try{
          var body=new TextEncoder().encode(s),b=new Uint8Array(4+body.length);
          new DataView(b.buffer).setUint32(0,body.length);b.set(body,4);
          wtSendChain=wtSendChain.then(function(){return wtCtrlWriter.write(b)}).catch(function(){});
        }catch(e){}
      },
      close:function(){try{transport.close()}catch(e){};if(wtConn===transport)wtConn=null;}
    };
    // 音频固定 PCM（48kHz 单声道 s16le，96KB/s）：不依赖 WebCodecs AudioDecoder，
    // AudioContext 直接播放；服务端通过 ?fmt=pcm 走 subscribePCM。
    closeWSAudio();
    if(ensureAudioCtx()){
      armAudioGesture();resumeAudio();wsAudioMode='pcm';aud.mode='pcm';aud.at=Date.now();
      wsAudioSock={close:function(){if(wtAudioReader){try{wtAudioReader.cancel()}catch(e){}}}};
      if(audTimer)clearInterval(audTimer);
      audTimer=setInterval(function(){if(id!==attempt){clearInterval(audTimer);audTimer=null;return}aud.ctx=ac?ac.state:'';if(ac&&ac.state==='suspended')resumeAudio();audPaint()},800);
    }else{wsAudioSock={close:function(){}};audPaint()}
    wsStatsAt=performance.now();wsBytes=0;wsMsgs=0;wsBadType='';wsLastMsgs=0;wsFrameRate=-1;
    timer=setInterval(function(){var now=performance.now(),sec=(now-wsStatsAt)/1000;if(sec>0){wsFrameRate=(wsMsgs-wsLastMsgs)/sec;wsLastMsgs=wsMsgs;reportVideo(sec,wsBytes*8/1000/sec,rxFrames,decoded,NaN,NaN,0,0,decoded?decodeCost/decoded:NaN,skipFrames);wsBytes=0;wsStatsAt=now}wsDecodeWatch();wsDiag()},1000);
    pill(false,'WebTransport · 已连接，等待首帧…');
    // 【2026-12-18 修】标准属性名是 incomingUnidirectionalStreams（Firefox 只有这个名字；
    // 旧代码写的是草稿名 incomingUniStreams，在 Firefox 上取到 undefined 后 getReader()
    // 抛错又被空 catch 吞掉 —— 表现就是「WebTransport · 已连接，等待首帧…」永远卡住，
    // 其实服务端早就把关键帧写出来了。两个名字都兼容，失败时不再静默。
    (async function(){
      var rs=transport.incomingUnidirectionalStreams||transport.incomingUniStreams;
      if(!rs)throw new Error('浏览器不支持 WebTransport 单向流');
      var uni=rs.getReader();
      while(true){var r=await uni.read();if(r.done)break;if(id!==attempt||wtConn!==transport)break;pumpWTStream(id,transport,r.value)}
    })().catch(function(e){if(id===attempt)wtFailToWS(id,transport,'WebTransport 接收流失败（'+(e&&e.message?e.message:'未知错误')+'）')});
    transport.closed.catch(function(){}).then(function(){wtClosed(id,sock,transport)});
    (function watchWTFirstFrame(){setTimeout(function(){if(id!==attempt||ws!==sock)return;if(document.hidden){watchWTFirstFrame();return}if(wc.style.display==='block')return;wtFailToWS(id,transport,wsMsgs?'WebTransport 已收到数据但未解出画面':'WebTransport 首帧超时')},6500)})();
  }catch(e){
    if(id!==attempt)return;
    wtFailToWS(id,transport,'WebTransport 不可用（'+(e&&e.message?e.message:'连接失败')+'）');
  }
}
// 2026-12-06：H.265 连不上时自动切回 H.264（只试一次）。
// 群友实测「H.265 硬解码连不上」：H.265 走的是另一条 scrcpy 实例，容器没有 H.265 编码器
// 或浏览器不能解 hev1 时就是永远没首帧，以前只能手动去设置里改回来。
var h265FallbackTried=false;
function fallbackH265(){
  if(videoCodecPref!=='h265'||h265FallbackTried)return false;
  h265FallbackTried=true;videoCodecPref='h264';updateModeButton();
  try{$('castCodec').value='h264'}catch(e){}
  pill(false,'H.265 不可用，已自动切回 H.264…');
  setTimeout(function(){retry(true)},300);
  return true;
}
$('playVideo').onclick=function(){if(ac&&ac.state==='suspended'){ac.resume().catch(function(){})}v.muted=false;v.play().then(function(){$('playVideo').hidden=true}).catch(function(){v.muted=true})};
$('conn').onclick=function(){this.innerHTML='<em>&#8635;</em>重连';retry(true)};
// 解码能力实测：MediaCapabilities.decodingInfo 的 powerEfficient=true 才认为浏览器
// 真能走高效硬件解码；false/null 都按「软件解码 / 未确认」显示，不再凭 configure 不报错就吹硬件解码。
var hwDecodeLikely=null,decodeProbed=false,hwProbeCodec='';
function decodeCodecStr(){return videoCodecPref==='h265'?'hev1.1.6.L93.B0':'avc1.42E01E';}
function probeHwDecode(force){
  if(typeof navigator==='undefined'||!navigator.mediaCapabilities||!navigator.mediaCapabilities.decodingInfo){hwDecodeLikely=null;updateDecodeLabel();return;}
  var cs=decodeCodecStr();
  if(!force&&decodeProbed&&hwProbeCodec===cs)return;
  hwProbeCodec=cs;decodeProbed=true;
  try{
    navigator.mediaCapabilities.decodingInfo({type:'file',video:{contentType:'video/mp4; codecs="'+cs+'"',width:432,height:960,bitrate:2500000,framerate:30,hardwareAcceleration:'prefer-hardware'}}).then(function(info){
      if(hwProbeCodec!==cs)return;
      hwDecodeLikely=!!(info&&info.supported&&info.powerEfficient);
      updateDecodeLabel();
    }).catch(function(){hwDecodeLikely=null;updateDecodeLabel()});
  }catch(e){hwDecodeLikely=null;updateDecodeLabel()}
}
function decodeLabelText(){
  if(!wsMode){
    if(hwDecodeLikely===true)return '硬件解码（浏览器 GPU）';
    if(hwDecodeLikely===false)return '软件解码（浏览器 CPU）';
    return '由浏览器决定（结果未确认）';
  }
  if(decodeAccel==='prefer-software')return '软件解码（浏览器 CPU）';
  if(decodeAccel==='prefer-hardware'){
    if(hwDecodeLikely===true)return '硬件解码（浏览器 GPU）';
    if(hwDecodeLikely===false)return '软件解码（浏览器 CPU，未启用 GPU）';
    return '自动（未确认是否硬件解码）';
  }
  if(decodeAccel==='no-preference')return hwDecodeLikely===false?'软件解码（浏览器 CPU）':'自动（优先硬件，未确认）';
  return '–';
}
function updateDecodeLabel(){if($('iDec'))$('iDec').textContent=decodeLabelText();}
var decodeAccel='';
function configureWithAccel(dec,cfg){
  var modes=['prefer-hardware','no-preference','prefer-software'];
  if(wsAccelIdx<2&&hwDecodeLikely===false)wsAccelIdx=2;
  for(var i=wsAccelIdx;i<modes.length;i++){
    var c={};for(var k in cfg)c[k]=cfg[k];c.hardwareAcceleration=modes[i];
    try{dec.configure(c);decodeAccel=modes[i];wsAccelIdx=i;updateDecodeLabel();return true}catch(e){}
  }
  return false;
}
function accelText(){return decodeLabelText()}
async function loadMediaInfo(){
  try{
    var r=await fetch('./api/media-info',{cache:'no-store'});if(!r.ok)return;var d=await r.json();
    $('iEnc').textContent=(d.encode_hw?'硬件编码（GPU）':'软件编码（CPU）')+(d.encoder&&d.encoder!=='software'?' · '+d.encoder:'');
  }catch(e){}
}
loadMediaInfo();
probeHwDecode();
$('toneBtn').onclick=async function(){
  var b=this,old=b.textContent;b.disabled=true;b.textContent='播放中…';
  try{
    resumeAudio();
    var r=await fetch('./api/audio-test',{method:'POST'}),d=await r.json();
    if(!r.ok)throw Error(d.error||('HTTP '+r.status));
    b.textContent='已播放';
  }catch(e){b.textContent='失败';alert('试听失败：'+e.message)}
  setTimeout(function(){b.disabled=false;b.textContent=old},2300);
};
var st0=null,mode=0,tmr=0,lastM=0;
// 禁止浏览器把视频/兼容画面当图片拖走；所有拖动只用于 AOSP 触摸控制。
[v,wc].forEach(function(el){el.addEventListener('dragstart',function(e){e.preventDefault()});el.style.userSelect='none';el.style.webkitUserDrag='none'});
// 坐标必须按「画面实际显示区域」换算，不能用元素框。
// #v 是 object-fit:contain，元素比画面宽/高时会留黑边，
// 用元素框归一化会让点击整体偏移（表现为点底部返回键却点到中间）。
// 让事件接收面和实际画面重合，宽屏窗口两侧的黑边不接收触摸。
function fitCastSurface(el){
  var stage=$('stage'),w=el===v?el.videoWidth:el.width,h=el===v?el.videoHeight:el.height;
  if(!w||!h||!stage.clientWidth||!stage.clientHeight)return;
  var scale=Math.min(stage.clientWidth/w,stage.clientHeight/h);
  el.style.width=w*scale+'px';el.style.height=h*scale+'px';
}
function fitCastStage(){fitCastSurface(v);fitCastSurface(wc)}
if(window.ResizeObserver)new ResizeObserver(fitCastStage).observe($('stage'));
window.addEventListener('resize',fitCastStage);
v.addEventListener('resize',function(){fitCastSurface(v)});
v.addEventListener('loadedmetadata',function(){fitCastSurface(v)});
function castPoint(el,e){
  var b=el.getBoundingClientRect();
  var vw=el===v?el.videoWidth:el.width, vh=el===v?el.videoHeight:el.height;
  if(!vw||!vh||!b.width||!b.height||!Number.isFinite(e.clientX)||!Number.isFinite(e.clientY))return null;
  var sc=Math.min(b.width/vw,b.height/vh);
  var dw=vw*sc, dh=vh*sc;
  var ox=b.left+(b.width-dw)/2, oy=b.top+(b.height-dh)/2;
  var x=(e.clientX-ox)/dw, y=(e.clientY-oy)/dh;
  var out=(x<0||x>1||y<0||y>1);
  x=x<0?0:(x>1?1:x); y=y<0?0:(y>1?1:y);
  if(el===wc&&cropView&&cropView.fw){x=(cropView.sx+x*cropView.sw)/cropView.fw;y=(cropView.sy+y*cropView.sh)/cropView.fh}
  return{x:x,y:y, out:out};
}
// 每个浏览器 pointer 分配稳定的 AOSP pointerId，支持双指缩放、旋转和多指游戏操作。
var activePointers={},pointerSlots={},freePointerSlots=[];for(var psi=31;psi>=0;psi--)freePointerSlots.push(psi);
function pointerSlot(id){if(pointerSlots[id]!==undefined)return pointerSlots[id];return pointerSlots[id]=freePointerSlots.length?freePointerSlots.pop():-1}
function releaseTouches(){
  if(!activePointers)return;
  Object.keys(activePointers).forEach(function(key){
    var a=activePointers[key];delete activePointers[key];delete pointerSlots[key];freePointerSlots.push(a.id);
    send({type:'pointer',action:'up',pointer_id:a.id,x:a.p.x,y:a.p.y})
  })
}
window.addEventListener('blur',releaseTouches);
document.addEventListener('visibilitychange',function(){if(document.hidden)releaseTouches()});
function bindPointers(el,position){
  el.addEventListener('pointerdown',function(e){
    if(e.button!==0||activePointers[e.pointerId])return;
    if(ac&&ac.state==='suspended')ac.resume().catch(function(){});
    var p=position(el,e);if(!p||p.out)return;
    var id=pointerSlot(e.pointerId);if(id<0)return;
    motionMark=performance.now();activePointers[e.pointerId]={id:id,p:p,last:0,el:el};
    try{el.setPointerCapture(e.pointerId)}catch(_){}
    send({type:'pointer',action:'down',pointer_id:id,x:p.x,y:p.y});e.preventDefault()
  });
  el.addEventListener('pointermove',function(e){
    var a=activePointers[e.pointerId];if(!a||a.el!==el)return;
    var now=performance.now();if(now-a.last<8)return;
    var es=e.getCoalescedEvents?e.getCoalescedEvents():[],p=position(el,es[es.length-1]||e);
    if(!p)return;
    a.last=now;a.p=p;send({type:'pointer',action:'move',pointer_id:a.id,x:p.x,y:p.y});e.preventDefault()
  });
  function end(e){
    var a=activePointers[e.pointerId];if(!a||a.el!==el)return;
    var p=(e.type==='pointerup'&&position(el,e))||a.p;
    send({type:'pointer',action:'up',pointer_id:a.id,x:p.x,y:p.y});
    delete activePointers[e.pointerId];delete pointerSlots[e.pointerId];freePointerSlots.push(a.id);e.preventDefault()
  }
  el.addEventListener('pointerup',end);el.addEventListener('pointercancel',end);el.addEventListener('lostpointercapture',end);
}
bindPointers(v,castPoint);bindPointers(wc,castPoint);
// 老 WebView 可能没有 PointerEvent：补一套 touch 事件通道，保证触控层在旧内核上也能用。
function bindTouchFallback(el,position){
  function key(t){return 't'+t.identifier}
  function each(list,fn){for(var i=0;i<list.length;i++)fn(list[i])}
  el.addEventListener('touchstart',function(e){
    each(e.changedTouches,function(t){
      var k=key(t);if(activePointers[k])return;
      var p=position(el,t);if(!p||p.out)return;
      var id=pointerSlot(k);if(id<0)return;
      motionMark=performance.now();activePointers[k]={id:id,p:p,last:0,el:el};
      send({type:'pointer',action:'down',pointer_id:id,x:p.x,y:p.y});
    });
    if(e.cancelable)e.preventDefault();
  },{passive:false});
  el.addEventListener('touchmove',function(e){
    each(e.changedTouches,function(t){
      var k=key(t),a=activePointers[k];if(!a||a.el!==el)return;
      var now=performance.now();if(now-a.last<8)return;
      var p=position(el,t);if(!p)return;
      a.last=now;a.p=p;send({type:'pointer',action:'move',pointer_id:a.id,x:p.x,y:p.y});
    });
    if(e.cancelable)e.preventDefault();
  },{passive:false});
  function end(e){
    each(e.changedTouches,function(t){
      var k=key(t),a=activePointers[k];if(!a||a.el!==el)return;
      var p=position(el,t)||a.p;
      send({type:'pointer',action:'up',pointer_id:a.id,x:p.x,y:p.y});
      delete activePointers[k];delete pointerSlots[k];freePointerSlots.push(a.id);
    });
    if(e.cancelable)e.preventDefault();
  }
  el.addEventListener('touchend',end,{passive:false});
  el.addEventListener('touchcancel',end,{passive:false});
}
var touchPad=$('touchPad');
if(touchPad){
  var touchPos=function(_el,e){return castPoint(canvasActive()?wc:v,e)};
  if(window.PointerEvent)bindPointers(touchPad,touchPos);else bindTouchFallback(touchPad,touchPos);
  touchPad.addEventListener('contextmenu',function(e){e.preventDefault()});
}
v.addEventListener('loadedmetadata',function(){
  if(v.videoWidth&&v.videoHeight)$('iRes').textContent=v.videoWidth+'×'+v.videoHeight;
});
document.addEventListener('keydown',function(e){
  if($('tipModal').classList.contains('on')||$('onboardModal').classList.contains('on'))return;
  if(['BUTTON','INPUT','SELECT','TEXTAREA'].indexOf(e.target.tagName)>=0)return;
  var m={Backspace:67,Enter:66,' ':62,ArrowUp:19,ArrowDown:20,ArrowLeft:21,ArrowRight:22};
  if($('p-dev').classList.contains('on')&&appTabActive){
    var t=appTabs.find(function(x){return x.id===appTabActive});
    if(!t||e.ctrlKey||e.metaKey||e.altKey)return;
    if(!$('appStage')||!$('appStage').offsetWidth)return;
    if(m[e.key]){t.send({type:'key',keycode:m[e.key]});e.preventDefault()}
    else if(e.key.length===1)t.send({type:'text',text:e.key});
    return;
  }
  if(!$('stageWrap').offsetWidth)return;
  if(m[e.key]){send({type:'key',key:m[e.key]});e.preventDefault()}
  else if(e.key.length===1&&!e.ctrlKey&&!e.metaKey)send({type:'text',text:e.key});
});
$('pwGo').onclick=async function(){
  var m=$('pwMsg'),o=$('pwOld').value,u=$('accountNew').value.trim(),n=$('pwNew').value,n2=$('pwNew2').value;
  if(!o){m.textContent='请输入当前密码以确认身份';m.style.color='#f87171';return}
  if(!u&&!n&&!n2){m.textContent='请填写要修改的新账号或新密码';m.style.color='#f87171';return}
  if(u&&!/^[A-Za-z0-9_.-]{3,32}$/.test(u)){m.textContent='账号需为 3-32 位字母、数字、点、横线或下划线';m.style.color='#f87171';return}
  if(n!==n2){m.textContent='两次输入的新密码不一致';m.style.color='#f87171';return}
  // 4.0.8：新密码不能和当前密码一样，前后端同时校验。
  if(n&&n===o){m.textContent='新密码不能与当前密码相同，请换一个新密码';m.style.color='#f87171';return}
  if(n&&(n.length<8||n.length>64)){m.textContent='新密码需要 8-64 位';m.style.color='#f87171';return}
  // 2026-12-07：与安装向导、服务端同一套强度规则，别出现「向导过不去、这里能设成 admin」
  if(n&&(!/[A-Za-z]/.test(n)||!/[0-9]/.test(n))){m.textContent='新密码必须同时包含字母和数字';m.style.color='#f87171';return}
  if(n&&['admin','admin123','admin888','admin@123','administrator','password','passw0rd','qwerty123','qwertyuiop','12345678','123456789','1234567890','11111111','88888888','00000000','abc12345','a1234567','1qaz2wsx','iloveyou','letmein1'].indexOf(n.toLowerCase())>=0){m.textContent='这个密码太常见了，换一个';m.style.color='#f87171';return}
  if(n&&/0123|1234|2345|3456|4567|5678|6789|9876|8765|7654|6543|5432|4321|3210|abcd|bcde|cdef|defg|efgh|qwer|asdf|zxcv/.test(n.toLowerCase())){m.textContent='密码里不能有 1234、abcd 这类连续顺序片段';m.style.color='#f87171';return}
  if(n&&/(.)\1\1\1/.test(n)){m.textContent='密码里不能有 4 个及以上连续相同的字符';m.style.color='#f87171';return}
  if(!confirm('保存后，当前登录和此前所有免密登录都会立即失效，并返回登录页。确定继续吗？'))return;
  m.textContent='提交中…';m.style.color='#8190a4';
  try{
    var r=await fetch('./changepw',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({old:o,new_user:u,new_password:n})});
    var j={};try{j=await r.json()}catch(_){}
    if(r.ok&&j.ok){
      try{localStorage.removeItem('fncast_token');sessionStorage.removeItem('fncast_reconnect')}catch(_){}
      alert('账号安全信息已修改，免密登录已失效。请使用修改后的账号和密码重新登录；登录成功后将重新获得 7 天免密。');
      location.replace('./login');return;
    }
    else if(r.status===403){m.textContent='当前密码不正确';m.style.color='#f87171'}
    else if(r.status===409){m.textContent='新账号已存在';m.style.color='#f87171'}
    else {m.textContent='修改失败：'+(j.msg||r.status);m.style.color='#f87171'}
  }catch(e){m.textContent='网络错误：'+e.message;m.style.color='#f87171'}
};
$('back').onclick=function(){send({type:'key',key:4})};
$('home').onclick=function(){send({type:'key',key:3})};
$('menu').onclick=function(){send({type:'key',key:82})};
$('volup').onclick=function(){send({type:'key',key:24})};
$('voldn').onclick=function(){send({type:'key',key:25})};
$('rot').onclick=async function(){
  var r=await yxForm('旋转角度',[{name:'deg',label:'选择角度',type:'select',value:'90',options:[{value:'0',label:'0°（不旋转）'},{value:'90',label:'90°'},{value:'180',label:'180°'},{value:'270',label:'270°'}]}],'旋转');
  if(!r)return;var d=r.deg;
  try{
    var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(e){}
    var hdr={};if(tok)hdr.Authorization='Bearer '+tok;
    var resp=await fetch('./api/rotate?deg='+encodeURIComponent(d),{method:'POST',headers:hdr,credentials:'same-origin'});
    var j={};try{j=await resp.json()}catch(e){}
    if(!resp.ok||j.ok===false)throw new Error(j.reason||('HTTP '+resp.status));
    pill(true,'已旋转 '+d+'°')
  }catch(e){pill(false,'旋转失败');toast('旋转失败：'+(e.message||e))}};
async function toggleFullscreen(){
  var stage=$('stage');
  if(stage.classList.contains('stage-full')){stage.classList.remove('stage-full');return}
  if(document.fullscreenElement===stage){await document.exitFullscreen();return}
  if(matchMedia('(pointer:fine)').matches&&stage.requestFullscreen){
    try{await stage.requestFullscreen();return}catch(e){}
  }
  stage.classList.add('stage-full');
}
$('fs').onclick=$('fsExit').onclick=toggleFullscreen;
function showShotModal(url){
  var mask=document.createElement('div');mask.className='yx-modal-mask';
  var box=document.createElement('div');box.className='yx-modal';box.setAttribute('role','dialog');box.setAttribute('aria-modal','true');
  var h=document.createElement('h4');h.textContent='截图';box.appendChild(h);
  var img=document.createElement('img');img.className='yx-shot-img';img.alt='投屏截图';img.src=url;box.appendChild(img);
  var tip=document.createElement('p');tip.className='muted';tip.textContent='长按图片保存到相册，或点「下载」；关闭后图片不会上传到任何地方。';box.appendChild(tip);
  var actions=document.createElement('div');actions.className='yx-modal-actions';
  var a=document.createElement('a');a.textContent='下载';a.href=url;a.download='screenshot-'+new Date().toISOString().replace(/[:.]/g,'-')+'.png';
  var close=document.createElement('button');close.type='button';close.textContent='关闭';
  actions.appendChild(a);actions.appendChild(close);box.appendChild(actions);
  function hide(){if(mask.parentNode)mask.parentNode.removeChild(mask)}
  close.onclick=hide;mask.onclick=function(e){if(e.target===mask)hide()};
  mask.appendChild(box);document.body.appendChild(mask);
}
$('shot').onclick=function(){
  var c=document.createElement('canvas');c.width=canvasActive()?wc.width:(v.videoWidth||0);c.height=canvasActive()?wc.height:(v.videoHeight||0);
  if(!c.width)return toast('还没有画面');
  c.getContext('2d').drawImage(canvasActive()?wc:v,0,0);
  var url=c.toDataURL('image/png');
  // 手机 WebView 里 <a download> 经常被忽略；给出可长按保存的图片预览，保证截图功能在手机端可用。
  if(isMobileClient){showShotModal(url);return}
  var a=document.createElement('a');a.href=url;
  a.download='screenshot.png';a.click();};
$('paste').onclick=pasteClipboard;
$('copydev').onclick=async function(){try{var r=await fetch('./api/clipboard',{cache:'no-store'}),j=await r.json();if(!r.ok)throw new Error(j.reason||r.status);try{await copyTextCompat(j.text||'')}catch(copyErr){await yxForm('系统剪贴板内容',[{name:'text',label:'当前浏览器不支持自动复制，请长按下方文字手动复制',type:'textarea',value:j.text||'',rows:5}],'关闭');return}pill(true,'系统剪贴板已复制')}catch(e){alert('读取 系统剪贴板失败：'+e.message)}};
var recorder=null,recordParts=[];
$('record').onclick=function(){
  if(recorder&&recorder.state==='recording'){recorder.stop();return}
  try{
    var stream;if(!canvasActive()&&v.srcObject)stream=v.srcObject;
    else {var src=wc;var c=document.createElement('canvas'),w=src.width||src.naturalWidth||576,h=src.height||src.naturalHeight||1280;c.width=w;c.height=h;var cx=c.getContext('2d'),draw=function(){if(!recorder||recorder.state!=='recording')return;try{cx.drawImage(src,0,0,w,h)}catch(e){}requestAnimationFrame(draw)};stream=c.captureStream(30);if(fastRTC&&v.srcObject)v.srcObject.getAudioTracks().forEach(function(track){stream.addTrack(track)});requestAnimationFrame(draw)}
    var mime=['video/webm;codecs=vp9,opus','video/webm;codecs=vp8,opus','video/webm'].find(function(x){return MediaRecorder.isTypeSupported(x)})||'';
    recorder=new MediaRecorder(stream,mime?{mimeType:mime}:undefined);recordParts=[];
    recorder.ondataavailable=function(e){if(e.data.size)recordParts.push(e.data)};
    recorder.onstop=function(){var a=document.createElement('a');a.href=URL.createObjectURL(new Blob(recordParts,{type:recorder.mimeType||'video/webm'}));a.download='android-'+new Date().toISOString().replace(/[:.]/g,'-')+'.webm';a.click();setTimeout(function(){URL.revokeObjectURL(a.href)},30000);$('record').classList.remove('primary');$('record').lastChild.textContent='录屏';recorder=null};
    recorder.start(1000);this.classList.add('primary');this.lastChild.textContent='停止';
  }catch(e){alert('当前浏览器无法录屏：'+e.message)}
};

function uploadDroppedFile(f){
  var dst='/sdcard/Download/'+f.name,notice=document.createElement('div');notice.className='chip ok';notice.style.cssText='position:absolute;left:16px;top:16px;z-index:9';notice.textContent='上传 0%';$('stage').appendChild(notice);
  var x=xhrAuthed('POST','./api/file?path='+encodeURIComponent(dst));x.upload.onprogress=function(e){if(e.lengthComputable)notice.textContent='上传 '+Math.round(e.loaded*100/e.total)+'%'};x.onerror=function(){notice.textContent='上传失败'};x.onload=async function(){if(x.status<200||x.status>=300){notice.textContent='上传失败 HTTP '+x.status;return}notice.textContent='已上传到 Download';if(/\.apk$/i.test(f.name)&&confirm('APK 已上传，是否立即安装？')){notice.textContent='正在安装 APK…';var r=await fetch('./api/apk/install?path='+encodeURIComponent(dst),{method:'POST'}),j={};try{j=await r.json()}catch(e){}notice.textContent=r.ok&&j.ok?'APK 安装完成':'安装失败';if(!r.ok||!j.ok)alert(j.output||'APK 安装失败');else if(j.warning)alert('安装完成。\n\n温馨提示：\n'+j.warning)}setTimeout(function(){notice.remove()},3500)};x.send(f)
}
['dragenter','dragover'].forEach(function(n){$('stage').addEventListener(n,function(e){e.preventDefault();e.dataTransfer.dropEffect='copy'})});
$('stage').addEventListener('drop',function(e){e.preventDefault();Array.from(e.dataTransfer.files||[]).forEach(uploadDroppedFile)});

function addMouseExtras(el,posFn){
  el.addEventListener('contextmenu',function(e){e.preventDefault();send({type:'key',key:4})});
  el.addEventListener('auxclick',function(e){if(e.button===1){e.preventDefault();send({type:'key',key:3})}});
  var wheelAt=-Infinity;
  el.addEventListener('wheel',function(e){
    e.preventDefault();
    var p=posFn(el,e),now=performance.now();
    if(!p||p.out||e.ctrlKey||!e.deltaY||now-wheelAt<120||Object.keys(activePointers).length)return;
    wheelAt=now;
    var delta=e.deltaY*(e.deltaMode===1?32:e.deltaMode===2?160:1);
    var dy=Math.sign(delta)*Math.min(.28,Math.max(.06,Math.abs(delta)/500));
    send({type:'swipe',x1:p.x,y1:p.y,x2:p.x,y2:Math.max(.02,Math.min(.98,p.y-dy)),ms:90});
  },{passive:false});
}
addMouseExtras(v,castPoint);addMouseExtras(wc,castPoint);

var gamepadOn=false,gpPrev={},gpTimer=0,gpDefault={0:66,1:4,2:82,3:3,12:19,13:20,14:21,15:22},gpKeys=gpDefault;
try{gpKeys=JSON.parse(localStorage.getItem('fncast_gamepad_map')||JSON.stringify(gpDefault))}catch(e){gpKeys=gpDefault}
function pollGamepad(){if(!gamepadOn)return;var g=(navigator.getGamepads&&navigator.getGamepads()[0]);if(g){Object.keys(gpKeys).forEach(function(i){var on=g.buttons[i]&&g.buttons[i].pressed;if(on&&!gpPrev[i])send({type:'key',key:gpKeys[i]});gpPrev[i]=on});var x=g.axes[0]||0,y=g.axes[1]||0,now=performance.now();if(now-gpTimer>120&&(Math.abs(x)>.55||Math.abs(y)>.55)){gpTimer=now;send({type:'swipe',x1:.5,y1:.5,x2:.5+x*.25,y2:.5+y*.25,ms:90})}}requestAnimationFrame(pollGamepad)}
$('gamepad').onclick=function(){gamepadOn=!gamepadOn;this.classList.toggle('primary',gamepadOn);this.lastChild.textContent=gamepadOn?'手柄开':'手柄';if(gamepadOn){gpPrev={};pollGamepad()}};
$('gamepadMap').value=JSON.stringify(gpKeys);$('gamepadMapSave').onclick=function(){try{var m=JSON.parse($('gamepadMap').value);Object.keys(m).forEach(function(k){if(!/^\d+$/.test(k)||!Number.isInteger(m[k])||m[k]<0||m[k]>300)throw Error('映射值无效')});gpKeys=m;localStorage.setItem('fncast_gamepad_map',JSON.stringify(m));$('gamepadMapMsg').textContent='映射已保存'}catch(e){$('gamepadMapMsg').textContent='保存失败：'+e.message}};$('gamepadMapReset').onclick=function(){gpKeys=gpDefault;$('gamepadMap').value=JSON.stringify(gpDefault);localStorage.removeItem('fncast_gamepad_map');$('gamepadMapMsg').textContent='已恢复默认映射'};
var multiViews=[];
function stopMultiViews(){multiViews.forEach(function(x){x.stopped=true;if(x.timer)clearInterval(x.timer);try{x.ws.close()}catch(e){}try{x.dec.close()}catch(e){}});multiViews=[];var g=$('multiGrid');if(g)g.innerHTML=''}
function startMultiViews(items){
  stopMultiViews();var g=$('multiGrid');if(!g)return;
  items.slice(0,8).forEach(function(it){
    var box=document.createElement('div');box.className='multi-view';var lab=document.createElement('b');lab.textContent=it.name;box.appendChild(lab);
    var ctl=document.createElement('button');ctl.textContent='控制此设备';ctl.onclick=async function(){var id=it.target.indexOf('adb:')===0?it.target.slice(4):it.target.slice(10);var r=await fetch('./api/devices/select',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:id})});if(!r.ok)return alert('切换失败：'+await r.text());navTo('cast');retry(true)};box.appendChild(ctl);
    var c=document.createElement('canvas');c.width=576;c.height=1280;box.appendChild(c);g.appendChild(box);
    var dec=null,sps=null,pps=null,configured=false,mframes=0,mbytes=0,mat=performance.now();
    // 2026-12-13：多画面同样只统计真实解码出来的帧，没画面就写「等待画面…」。
    var mtimer=setInterval(function(){var now=performance.now(),sec=(now-mat)/1000;if(sec<=0)return;var f=Math.round(mframes/sec),k=Math.round(mbytes*8/1000/sec);mframes=0;mbytes=0;mat=now;lab.textContent=it.name+' · '+(f?(f+' fps · '+k+' kbps'):'等待画面…')},1000);
    try{dec=new VideoDecoder({output:function(f){if(c.width!==f.displayWidth||c.height!==f.displayHeight){c.width=f.displayWidth;c.height=f.displayHeight}c.getContext('2d',{alpha:false,desynchronized:true}).drawImage(f,0,0,c.width,c.height);f.close();mframes++},error:function(e){lab.textContent=it.name+' · 解码失败'}})}catch(e){lab.textContent=it.name+' · 浏览器不支持 WebCodecs';clearInterval(mtimer);return}
		var proto=location.protocol==='https:'?'wss:':'ws:',base=location.pathname.replace(/\/?$/,'/');var ep=it.camera?'camera/stream.h264?source=camera&target='+encodeURIComponent(it.target)+'&facing='+encodeURIComponent(it.facing||'back')+'&zoom='+encodeURIComponent(it.zoom||1):(it.app?'apps/stream.h264?target='+encodeURIComponent(it.target)+'&package='+encodeURIComponent(it.app):'multi/stream.h264?target='+encodeURIComponent(it.target));
			var wtRel=it.camera?'wt/camera':(it.app?'wt/apps':'wt/multi');
			var wtQuery=it.camera?'source=camera&target='+encodeURIComponent(it.target)+'&facing='+encodeURIComponent(it.facing||'back')+'&zoom='+encodeURIComponent(it.zoom||1):(it.app?'target='+encodeURIComponent(it.target)+'&package='+encodeURIComponent(it.app):'target='+encodeURIComponent(it.target));
			var sock=null,gotFrame=false,entry={ws:null,dec:dec,item:it,timer:mtimer};
			entry.openTile=function(useWT){if(entry.stopped)return;if(useWT)sock=wtOpenChannel(wtRel,wtQuery);else{sock=new WebSocket(proto+'//'+location.host+base+ep);sock.binaryType='arraybuffer'}entry.ws=sock;var cur=sock;cur.onmessage=handleTileMsg;cur.onerror=function(){if(entry.stopped||cur!==sock)return;if(useWT&&!entry.wtFailed){entry.wtFailed=true;lab.textContent=it.name+' · WebTransport 不可用，改用 WebSocket…';try{cur.close()}catch(e){};setTimeout(function(){if(!entry.stopped&&sock===cur)entry.openTile(false)},80);return}if(!entry.wsFailed){entry.wsFailed=true;lab.textContent=it.name+' · 连接失败'}};cur.onclose=function(){if(entry.stopped||cur!==sock)return;if(useWT&&!entry.wtFailed){entry.wtFailed=true;lab.textContent=it.name+' · WebTransport 已断开，改用 WebSocket…';setTimeout(function(){if(!entry.stopped&&sock===cur)entry.openTile(false)},200)}}};
		if(it.app){var drag=false,last=0,pos=function(e){var r=c.getBoundingClientRect();return{x:Math.max(0,Math.min(1,(e.clientX-r.left)/r.width)),y:Math.max(0,Math.min(1,(e.clientY-r.top)/r.height))}};c.style.touchAction='none';
  c.onpointerdown=function(e){if(!e.isPrimary||e.button!==0||sock.readyState!==1)return;drag=e.pointerId;c.setPointerCapture(e.pointerId);var p=pos(e);sock.send(JSON.stringify({type:'down',x:p.x,y:p.y}))};c.onpointermove=function(e){if(drag!==e.pointerId||performance.now()-last<8)return;last=performance.now();var p=pos(e);sock.send(JSON.stringify({type:'move',x:p.x,y:p.y}))};c.onpointerup=c.onpointercancel=c.onlostpointercapture=function(e){if(drag!==e.pointerId)return;drag=false;var p=pos(e);sock.send(JSON.stringify({type:'up',x:p.x,y:p.y}))}}
    function handleTileMsg(ev){if(typeof ev.data==='string')return;if(!(ev.data instanceof ArrayBuffer)){if(ev.data&&ev.data.arrayBuffer){var _ms=sock;ev.data.arrayBuffer().then(function(b){_ms.onmessage({data:b})},function(){});}return;}var u=new Uint8Array(ev.data);if(u.length<10)return;gotFrame=true;mbytes+=u.length;var key=!!(u[0]&1),pts=Number(new DataView(u.buffer,u.byteOffset+1,8).getBigUint64(0));var ns=splitAnnexB(u.subarray(9)),slices=[];ns.forEach(function(n){if(!n.length)return;var t=n[0]&31;if(t===7)sps=n;else if(t===8)pps=n;else if(t===5||t===1)slices.push(n)});if(sps&&pps&&!configured){var d=new Uint8Array(11+sps.length+pps.length);d[0]=1;d[1]=sps[1];d[2]=sps[2];d[3]=sps[3];d[4]=255;d[5]=225;d[6]=sps.length>>8;d[7]=sps.length&255;d.set(sps,8);var q=8+sps.length;d[q]=1;d[q+1]=pps.length>>8;d[q+2]=pps.length&255;d.set(pps,q+3);try{dec.configure({codec:'avc1.'+[sps[1],sps[2],sps[3]].map(function(x){return x.toString(16).padStart(2,'0')}).join(''),description:d,optimizeForLatency:true,hardwareAcceleration:'prefer-hardware'});configured=true}catch(e){lab.textContent=it.name+' · 编码不兼容'}}if(!configured||!slices.length)return;var total=0;slices.forEach(function(n){total+=4+n.length});var av=new Uint8Array(total),o=0;slices.forEach(function(n){av[o]=n.length>>>24;av[o+1]=n.length>>>16;av[o+2]=n.length>>>8;av[o+3]=n.length;av.set(n,o+4);o+=4+n.length});try{dec.decode(new EncodedVideoChunk({type:key?'key':'delta',timestamp:pts,data:av}))}catch(e){}};
		multiViews.push(entry);entry.openTile(wtAvailable());
  });
}
var appTabs=[],appTabSeq=0,appTabActive=0,APP_TAB_MAX=8;
// 2026-12-13：单应用投屏的连接方式必须可选；4.0.3 起自动模式优先走 WebTransport（WebCodecs 可用时），失败回退 WebSocket。
function appConnPref(){try{return localStorage.getItem('fncast_app_mode')||'auto'}catch(e){return 'auto'}}
function setAppConnPref(m){try{localStorage.setItem('fncast_app_mode',m)}catch(e){}}
function renderAppTabs(){
  var bar=$('appTabBar');if(!bar)return;bar.innerHTML='';
  appTabs.forEach(function(t){
    var b=document.createElement('div');b.className='tab'+(t.id===appTabActive?' on':'');b.title=t.name+'（'+t.target+'）';
    var s=document.createElement('span');s.textContent=t.name+(t.state?' · '+t.state:'');b.appendChild(s);
    var x=document.createElement('span');x.className='x';x.textContent='✕';x.title='关闭这个标签页';
    x.onclick=function(e){e.stopPropagation();closeAppTab(t.id)};b.appendChild(x);
    b.onclick=function(){switchAppTab(t.id)};
    bar.appendChild(b);
  });
  if(appTabs.length&&!displayLaunch){
    var all=document.createElement('button');all.textContent='关闭全部';all.onclick=closeAllAppTabs;bar.appendChild(all);
  }
  appTabs.forEach(function(t){t.el.classList.toggle('on',t.id===appTabActive)});
  var stage=$('appStage');
  // 设备页会异步重建面板，重建后旧 stage 里的画面节点会脱管：这里补挂回当前 stage
  if(stage)appTabs.forEach(function(t){if(t.el&&t.id===appTabActive&&t.el.parentNode!==stage)stage.appendChild(t.el)});
  if(stage&&!appTabs.length)stage.innerHTML='<p class="muted">当前没有页内画面。</p>';
}
function switchAppTab(id){appTabActive=id;renderAppTabs()}
function closeAppTab(id){
  var i=appTabs.findIndex(function(t){return t.id===id});if(i<0)return;
  var t=appTabs[i];if(t.statTimer)clearInterval(t.statTimer);if(t.watch)clearTimeout(t.watch);try{if(t.ws)t.ws.close()}catch(e){}try{if(t.dec)t.dec.close()}catch(e){}
  if(t.peer)t.peer.close();
  t.closed=true;
  try{t.el.remove()}catch(e){}
  appTabs.splice(i,1);
  if(appTabActive===id){var n=appTabs[Math.min(i,appTabs.length-1)];appTabActive=n?n.id:0}
  renderAppTabs();
}
function closeAllAppTabs(){appTabs.slice().forEach(function(t){closeAppTab(t.id)})}
function newAppTab(pkg,target,mode){
  if(appTabs.length>=APP_TAB_MAX)return alert('最多同时打开 '+APP_TAB_MAX+' 个标签页，请先关闭不用的');
  var dev=target||$('appDevSel').value;if(!dev)return alert('没有可用设备');
  var container=String(dev||'').indexOf('container:')===0;
  var pref=mode||appConnPref();
  var canWT=wtAvailable()&&typeof VideoDecoder==='function';
  var isWT=pref==='wt'||(pref==='auto'&&canWT);
  var rtc=!isWT&&(pref==='rtc'||(pref==='auto'&&typeof VideoDecoder!=='function'&&typeof RTCPeerConnection==='function'));
  var connName=isWT?'WebTransport':(rtc?'WebRTC':'WebSocket');
  var id=++appTabSeq;
  var t={id:id,name:pkg,target:dev,app:pkg,state:'连接中',ws:null,dec:null,configured:false,sps:null,pps:null,mode:isWT?'wt':(rtc?'rtc':'ws'),connName:connName,pref:pref,frames:0,bytes:0,pictured:false,statAt:performance.now()};
  var stage=$('appStage');if(stage&&!appTabs.length)stage.innerHTML='';
  var wrap=document.createElement('div');wrap.className='app-tabview';
  var row=document.createElement('div');row.className='row';
  function btn(txt,fn){var b=document.createElement('button');b.textContent=txt;b.onclick=fn;row.appendChild(b);return b}
  btn('返回',function(){t.send({type:'key',keycode:4})});
  btn('主页',function(){t.send({type:'key',keycode:3})});
  btn('最近任务',function(){t.send({type:'key',keycode:187})});
  btn('菜单',function(){t.send({type:'key',keycode:82})});
  var inp=document.createElement('input');inp.placeholder='输入文本后回车发送';inp.style.minWidth='200px';
  inp.onkeydown=function(e){if(e.key==='Enter'){var v=inp.value;if(v){t.send({type:'text',text:v});inp.value=''}}};
  row.appendChild(inp);
  var st=document.createElement('span');st.className='muted';st.textContent='连接中…';row.appendChild(st);
  var stat=document.createElement('span');stat.className='muted';stat.style.marginLeft='10px';stat.textContent='';row.appendChild(stat);
  var switchBtn=btn('切换连接方式（当前 '+connName+'）',function(){var curMode=t.ws&&t.ws._isWT?'wt':t.mode;var next=curMode==='wt'?'ws':(curMode==='ws'?(typeof RTCPeerConnection==='function'?'rtc':'wt'):'wt');closeAppTab(t.id);newAppTab(pkg,dev,next)});
  function updateSwitchLabel(){if(switchBtn)switchBtn.textContent='切换连接方式（当前 '+t.connName+'）'}
  wrap.appendChild(row);
  var c=document.createElement(rtc?'video':'canvas');
  if(rtc){c.autoplay=true;c.muted=true;c.playsInline=true}else{c.width=576;c.height=1280}
  c.draggable=false;c.ondragstart=function(e){e.preventDefault()};wrap.appendChild(c);
  stage.appendChild(wrap);
  t.el=wrap;t.canvas=c;t.statusEl=st;t.statEl=stat;
  t.send=function(o){
    if(!t.pictured||!t.ws||t.ws.readyState!==1)return;
    if(o.type==='move'&&t.ws.bufferedAmount>8192)return;
    if(container&&o.type==='key')o={type:'key',key:o.keycode};
    if(container&&o.type==='scroll')o={type:'swipe',x1:o.x,y1:o.y,x2:o.x,y2:Math.max(0,Math.min(1,o.y+o.v*.22)),ms:160};
    t.ws.send(JSON.stringify(o))
  };
  t.setState=function(s){t.state=s;if(t.statusEl)t.statusEl.textContent=s;renderAppTabs()};
  // 2026-12-13：单应用投屏也要有真实帧率/码率，并且黑屏要看得见。
  // 帧率只统计「真的解码/呈现出来的帧」，没画面就显示「等待画面…」，不再空白。
  t.statTimer=setInterval(async function(){
    if(rtc&&t.peer&&!t.reading){
      t.reading=true;
      try{(await t.peer.getStats()).forEach(function(r){
        if(r.type!=='inbound-rtp'||(r.kind||r.mediaType)!=='video')return;
        t.bytes=Math.max(0,r.bytesReceived-(t.prevBytes||0));t.prevBytes=r.bytesReceived;
        if(!c.requestVideoFrameCallback){t.frames=Math.max(0,r.framesDecoded-(t.prevFrames||0));t.prevFrames=r.framesDecoded}
      })}catch(e){}finally{t.reading=false}
    }
    var now=performance.now(),sec=(now-t.statAt)/1000;if(sec<=0)return;var f=Math.round(t.frames/sec),k=Math.round(t.bytes*8/1000/sec);t.frames=0;t.bytes=0;t.statAt=now;if(t.statEl)t.statEl.textContent=t.pictured?(f+' fps · '+k+' kbps'):'等待画面…'},1000);
  t.watch=setTimeout(function(){if(t.pictured)return;
    // 自动模式下超时无画面就自动换一种连接方式重试一次（WebTransport → WebSocket → WebRTC）；用户手动选的方式不擅自改。
    if(pref==='auto'&&!t.closed&&!t.failure&&(isWT?typeof RTCPeerConnection==='function':(rtc?typeof VideoDecoder==='function':typeof RTCPeerConnection==='function'))){closeAppTab(t.id);newAppTab(pkg,dev,isWT?'ws':(rtc?'ws':'rtc'));return}
    t.failure='未收到画面（'+t.connName+'），可点上方「切换连接方式」重试';t.setState(t.failure)},12000);
  if(rtc&&c.requestVideoFrameCallback){var onVF=function(){t.frames++;t.pictured=true;c.requestVideoFrameCallback(onVF)};c.requestVideoFrameCallback(onVF)}
  appTabs.push(t);appTabActive=id;renderAppTabs();
  if(!rtc)try{t.dec=new VideoDecoder({output:function(f){if(c.width!==f.displayWidth||c.height!==f.displayHeight){c.width=f.displayWidth;c.height=f.displayHeight}c.getContext('2d',{alpha:false,desynchronized:true}).drawImage(f,0,0,c.width,c.height);f.close();t.frames++;t.pictured=true},error:function(){t.setState('解码失败')}})}catch(e){t.setState('浏览器不支持 WebCodecs');return}
  var proto=location.protocol==='https:'?'wss:':'ws:',base=location.pathname.replace(/\/?$/,'/');
  var wsEp='apps/stream.h264?target='+encodeURIComponent(dev)+'&package='+encodeURIComponent(pkg)+(rtc?'&rtc=1':'');
  var wtAppQuery='target='+encodeURIComponent(dev)+'&package='+encodeURIComponent(pkg);
  var sock=null;
  var drag=false,last=0,pos=function(e){var r=c.getBoundingClientRect();return{x:Math.max(0,Math.min(1,(e.clientX-r.left)/r.width)),y:Math.max(0,Math.min(1,(e.clientY-r.top)/r.height))}};
  c.onpointerdown=function(e){if(!e.isPrimary||e.button!==0||!t.pictured)return;drag=e.pointerId;try{c.setPointerCapture(e.pointerId)}catch(x){}var p=pos(e);t.send({type:'down',x:p.x,y:p.y})};
  c.onpointermove=function(e){if(drag!==e.pointerId||performance.now()-last<8)return;last=performance.now();var p=pos(e);t.send({type:'move',x:p.x,y:p.y})};
  c.onpointerup=c.onpointercancel=c.onlostpointercapture=function(e){if(drag!==e.pointerId)return;drag=false;var p=pos(e);t.send({type:'up',x:p.x,y:p.y})};
  c.onwheel=function(e){e.preventDefault();var p=pos(e);t.send({type:'scroll',x:p.x,y:p.y,h:e.deltaX>0?1:(e.deltaX<0?-1:0),v:e.deltaY>0?1:(e.deltaY<0?-1:0)})};
  function appFallbackToWS(cur){
    if(t.wtFallback||t.closed)return;
    t.wtFallback=true;t.mode='ws';t.connName='WebSocket';updateSwitchLabel();t.setState('WebTransport 不可用，改用 WebSocket…');
    try{cur.close()}catch(e){};t.ws=null;
    setTimeout(function(){if(!t.closed)connectAppSock(false)},120);
  }
  function connectAppSock(useWT){
    if(t.closed)return;
    if(useWT){sock=wtOpenChannel('wt/apps',wtAppQuery)}
    else{sock=new WebSocket(proto+'//'+location.host+base+wsEp);sock.binaryType='arraybuffer'}
    t.ws=sock;var cur=sock;
    cur.onopen=async function(){
      if(cur!==t.ws||t.closed)return;
      t.setState('正在启动画面');
      if(!rtc)return;
      try{
        var peer=t.peer=new RTCPeerConnection({iceServers:iceServers});
        peer.addTransceiver('video',{direction:'recvonly'});
        peer.ontrack=function(e){c.srcObject=new MediaStream([e.track]);c.onplaying=function(){t.pictured=true;t.setState('已连接 · WebRTC')}};
        peer.onconnectionstatechange=function(){if(peer.connectionState==='failed'){t.failure='视频协商失败，请检查网络或使用 HTTPS';try{cur.close()}catch(e){}}};
        await peer.setLocalDescription(await peer.createOffer());
        if(peer.iceGatheringState!=='complete')await new Promise(function(done){var tmr=setTimeout(done,1200);peer.onicegatheringstatechange=function(){if(peer.iceGatheringState==='complete'){clearTimeout(tmr);done()}}});
        cur.send(JSON.stringify(peer.localDescription));
      }catch(e){t.failure='浏览器视频协商失败';try{cur.close()}catch(x){}}
    };
    cur.onerror=function(){
      if(cur!==t.ws||t.closed)return;
      if(useWT){appFallbackToWS(cur);return}
      t.failure='连接失败';
    };
    cur.onclose=function(){
      if(cur!==t.ws||t.closed)return;
      if(useWT&&!t.wtFallback){appFallbackToWS(cur);return}
      if(t.statTimer)clearInterval(t.statTimer);if(t.watch)clearTimeout(t.watch);if(t.peer)t.peer.close();if(t.dec&&t.dec.state!=='closed')t.dec.close();t.setState(t.failure||'已断开');if(t.statEl)t.statEl.textContent=''
    };
    cur.onmessage=function(ev){
      if(cur!==t.ws||t.closed)return;
      if(typeof ev.data==='string'){
        try{var msg=JSON.parse(ev.data);if(msg.error)t.failure=msg.error;
          else if(msg.notice){t.notice=msg.notice;if(t.statusEl)t.statusEl.textContent=msg.notice}
          else if(rtc&&msg.type==='answer')t.peer.setRemoteDescription(msg).catch(function(){t.failure='视频应答无效';try{cur.close()}catch(e){}});
        }catch(e){t.failure='视频信令错误';try{cur.close()}catch(x){}}return
      }
      if(rtc)return;
      if(!(ev.data instanceof ArrayBuffer)){if(ev.data&&ev.data.arrayBuffer){var _as=cur;ev.data.arrayBuffer().then(function(b){if(_as===t.ws){var d={data:b};cur.onmessage(d)}},function(){});}return;}
      var u=new Uint8Array(ev.data);if(u.length<10)return;t.bytes+=u.length;
      var key=!!(u[0]&1),pts=Number(new DataView(u.buffer,u.byteOffset+1,8).getBigUint64(0));
      var ns=splitAnnexB(u.subarray(9)),slices=[];
      ns.forEach(function(n){if(!n.length)return;var ty=n[0]&31;if(ty===7)t.sps=n;else if(ty===8)t.pps=n;else if(ty===5||ty===1)slices.push(n)});
      if(t.sps&&t.pps&&!t.configured){var sps=t.sps,pps=t.pps,d=new Uint8Array(11+sps.length+pps.length);d[0]=1;d[1]=sps[1];d[2]=sps[2];d[3]=sps[3];d[4]=255;d[5]=225;d[6]=sps.length>>8;d[7]=sps.length&255;d.set(sps,8);var q=8+sps.length;d[q]=1;d[q+1]=pps.length>>8;d[q+2]=pps.length&255;d.set(pps,q+3);try{t.dec.configure({codec:'avc1.'+[sps[1],sps[2],sps[3]].map(function(x){return x.toString(16).padStart(2,'0')}).join(''),description:d,optimizeForLatency:true,hardwareAcceleration:'prefer-hardware'});t.configured=true;t.setState('已连接 · '+t.connName)}catch(e){t.setState('编码不兼容')}}
      if(!t.configured||!slices.length)return;
      var total=0;slices.forEach(function(n){total+=4+n.length});var av=new Uint8Array(total),o=0;
      slices.forEach(function(n){av[o]=n.length>>>24;av[o+1]=n.length>>>16;av[o+2]=n.length>>>8;av[o+3]=n.length;av.set(n,o+4);o+=4+n.length});
      try{t.dec.decode(new EncodedVideoChunk({type:key?'key':'delta',timestamp:pts,data:av}))}catch(e){}
    };
  }
  connectAppSock(isWT);
}
async function fillAppPickers(){
  try{
    var dr=await fetch('./api/devices'),dj=await dr.json();
    var sel=(dj.devices||[]).filter(function(d){return (d.kind==='container'&&d.state==='running')||(d.kind==='adb'&&d.state==='online')});
    var cur=$('appDevSel').value,opts=sel.map(function(d){var t=d.kind==='adb'?'adb:'+d.id:'container:'+d.id;return '<option value="'+esc(t)+'" '+(d.selected?'selected':'')+'>'+esc(d.name)+(d.kind==='adb'?'（局域网）':'（本机）')+'</option>'}).join('');
    $('appDevSel').innerHTML=opts||'<option value="">暂无可用设备</option>';
    if(cur&&sel.some(function(d){return (d.kind==='adb'?'adb:'+d.id:'container:'+d.id)===cur}))$('appDevSel').value=cur;
    await fillDeviceApps();
  }catch(e){$('appTabsMsg').textContent='读取设备失败，请刷新重试'}
}
var pickerSeq=0;
async function fillDeviceApps(){
  var seq=++pickerSeq,target=$('appDevSel').value,picker=$('appPick2');
  $('appNewTab').disabled=$('appInline').disabled=true;
  picker.innerHTML='';
  if(!target){$('appTabsMsg').textContent='没有在线设备';return}
  $('appTabsMsg').textContent='正在读取设备应用…';
  try{
    var q='?target='+encodeURIComponent(target),res=await Promise.all([jget('./api/capabilities'+q),jget('./api/apps'+q+'&launchable=1')]);
    if(seq!==pickerSeq||target!==$('appDevSel').value)return;
    var cap=res[0].capabilities||{},apps=res[1].apps||[];
    if(!cap.single_app_supported||!apps.length){$('appTabsMsg').textContent=cap.reason||'没有可用的应用';return}
    apps.forEach(function(pkg){
      picker.add(new Option(pkg,pkg));
    });
    $('appTabsMsg').textContent=cap.multi_session_supported?'支持独立虚拟屏，可用新标签页或在页内打开。':'本机容器共用主屏，打开应用会切换前台。请先选择本机为投屏目标。';
    $('appNewTab').disabled=$('appInline').disabled=false;
  }catch(e){if(seq===pickerSeq)$('appTabsMsg').textContent='读取应用失败，请确认设备在线后刷新'}
}
async function loadApps(){
  // 「设备与功能」页才会渲染功能块；别的页面进来直接跳过，避免 DOM 不存在时报错。
  if(!$('p-apps'))return;
  if(!$('appTabBar')){
    $('p-apps').innerHTML='<div class="card"><h3>单应用投屏</h3><div class="row"><select id="appDevSel"></select><select id="appPick2"></select><select id="appConnMode" title="单应用投屏的连接方式"><option value="auto">连接方式：自动（优先 WebTransport）</option><option value="wt">WebTransport</option><option value="ws">WebSocket</option><option value="rtc">WebRTC</option></select><button id="appNewTab" class="primary">新开浏览器标签页</button><button id="appInline" disabled>页内打开</button><button id="appReload">刷新应用列表</button></div><p id="appTabsMsg" class="muted"></p><div id="appTabBar" class="tabbar"></div><div id="appStage" class="app-stage"></div>'
      +'<div class="card"><h3>批量操作</h3><div class="row"><button id="batchStart">批量启动</button><button id="batchStop">批量停止</button><button id="batchInstall">批量安装APK</button></div><p id="appMsg" class="muted">作用于「设备与功能」页里已勾选的设备；应用取上方下拉选中的那个。</p></div>';
    $('appConnMode').value=appConnPref();
    // 设备页每次重建都会换掉 #appStage，已打开的单应用标签要重新挂回去
    if(typeof renderAppTabs==='function')renderAppTabs();
    $('appConnMode').onchange=function(){setAppConnPref(this.value)};
    $('appNewTab').onclick=function(){var p=$('appPick2').value;if(!p)return alert('请先选择应用');openAppWindow(p,$('appDevSel').value,$('appConnMode').value)};
    $('appInline').onclick=function(){if($('appPick2').value)newAppTab($('appPick2').value,$('appDevSel').value,$('appConnMode').value)};
    $('appDevSel').onchange=fillDeviceApps;
    $('appReload').onclick=function(){fillAppPickers()};
    var batchFile=document.createElement('input');batchFile.type='file';batchFile.accept='.apk';
    var batchMsg=$('appMsg'),buttons=[$('batchStart'),$('batchStop'),$('batchInstall')];
    batchMsg.style.whiteSpace='pre-line';batchMsg.setAttribute('role','status');
    async function appBatch(action,file){
      var a=Array.from(document.querySelectorAll('.multiPick:checked:not(:disabled)'),function(el){return el.dataset.target});
      if(!a.length||a.length>8){batchMsg.textContent='请先勾选 1 至 8 台在线设备';return}
      if(action==='install'&&!file){batchFile.value='';batchFile.click();return}
      var pkg=$('appPick2').value;
      if(file&&(!/\.apk$/i.test(file.name)||!file.size||file.size>1024*1048576)){batchMsg.textContent='请选择不超过 1 GB 的独立 APK';return}
      if(!file&&!pkg){batchMsg.textContent='请先选择应用';return}
      if(!confirm('确认在以下设备'+(file?'安装 '+file.name:(action==='start'?'启动 ':'停止 ')+pkg)+'？\n'+a.join('\n')))return;
      buttons.forEach(function(b){b.disabled=true});batchMsg.textContent=file?'正在上传…':'正在执行…';
      try{
        var r=file?await new Promise(function(resolve,reject){
          var x=xhrAuthed('POST','./api/apps/batch?'+a.map(function(s){return 'target='+encodeURIComponent(s)}).join('&'));
          x.setRequestHeader('Content-Type','application/vnd.android.package-archive');
          x.upload.onprogress=function(e){if(e.lengthComputable)batchMsg.textContent='正在上传 '+Math.round(100*e.loaded/e.total)+'%'};
          x.upload.onload=function(){batchMsg.textContent='上传完成，正在逐台安装…'};
          x.onerror=x.onabort=function(){reject(Error('上传中断，请检查网络'))};
          x.onload=function(){resolve({ok:x.status>=200&&x.status<300,status:x.status,text:function(){return x.responseText}})};x.send(file)
        }):await fetch('./api/apps/batch',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:action,targets:a,package:pkg})});
        var d=await appReply(r);
        if(!d.results)throw Error(d.reason||'没有收到设备结果');
        batchMsg.textContent=Object.keys(d.results).map(function(x){return x+' · '+d.results[x]}).join('\n')
      }catch(e){batchMsg.textContent='批量操作失败：'+e.message}finally{buttons.forEach(function(b){b.disabled=false})}
    }
    batchFile.onchange=function(){if(this.files[0])appBatch('install',this.files[0])};
    buttons.forEach(function(b,i){b.onclick=function(){appBatch(['start','stop','install'][i])}});
  }
  renderAppTabs();
  await fillAppPickers();
}
async function loadDev(){
  stopMultiViews();
	$('p-dev').innerHTML='<div class="card"><h3>设备</h3><p class="muted">加载中…</p></div>';
  var r=await fetch('./api/devices');
  if(!r.ok){$('p-dev').innerHTML='<div class="card"><p class="muted">无权限</p></div>';return}
  var j=await r.json();
  function devStateText(d){var s=String(d.state||'');if(d.kind==='container')return s==='running'?'运行中':(s||'-');if(s==='device'||s==='online')return '在线';if(s==='offline')return '离线';if(s==='unauthorized')return '未授权';return s||'-'}
  var rows=j.devices.map(function(d){var usable=(d.kind==='container'&&d.state==='running')||(d.kind==='adb'&&d.state==='online');var mt=d.kind==='adb'?'adb:'+d.id:'container:'+d.id;return '<tr><td><input class="multiPick" type="checkbox" data-target="'+esc(mt)+'" data-name="'+esc(d.name)+'" '+(usable?'':'disabled')+'> '+esc(d.name)+'</td><td class="muted">'+d.kind+
    '</td><td><span class="tag '+(usable?'ok':'bad')+'">'+
	devStateText(d)+'</span></td><td class="muted">'+(d.image||'-')+'</td><td><div class="file-actions">'+(d.selected?'<span class="tag ok">当前投屏</span>':'<button class="devSelect" data-id="'+esc(d.id)+'" '+((d.kind==='adb'&&d.state!=='online')?'disabled':'')+'>选择</button>')+'<button type="button" class="devProfile" data-id="'+esc(d.id)+'" data-name="'+esc(d.name)+'" data-note="'+esc(d.note||'')+'" data-fav="'+(d.favorite?'1':'0')+'">备注</button></div></td></tr>'}).join('');
	var selectable=(j.devices||[]).filter(function(d){return (d.kind==='container'&&d.state==='running')||(d.kind==='adb'&&d.state==='online')});
	$('targetSel').innerHTML=selectable.map(function(d){return '<option value="'+esc(d.id)+'" '+(d.selected?'selected':'')+'>'+esc(d.name)+(d.kind==='adb'?'（局域网）':'（本机）')+'</option>'}).join('')||'<option value="">暂无可用设备</option>';
	$('p-dev').innerHTML='<div class="card"><h3>设备 · '+j.devices.length+' 台</h3><div class="table-scroll"><table><thead><tr><th>名称</th><th>类型</th><th>状态</th><th>镜像</th><th>投屏目标</th></tr></thead><tbody>'+
    (rows||'<tr><td colspan="5" class="muted">暂无设备</td></tr>')+'</tbody></table></div></div>'
    +'<div class="card device-group"><h3>设备连接与多屏</h3><div class="row"><button id="lanScan">发现局域网设备</button><input id="lanAddr" placeholder="也可填写 192.168.1.20:5555"><button id="lanConnect">连接</button><button id="multiStart">启动多设备同屏</button><button id="layoutSave">保存布局</button><button id="layoutLoad">恢复布局</button><button id="multiStop">停止多画面</button><button id="cameraStart">摄像头画面</button></div><p id="lanMsg" class="muted">通过 ADB mDNS 发现 AOSP 11+ 无线调试随机端口，并补充扫描当前私有局域网的传统 5555/5556；勾选设备后可同时显示，点击画面右上角“控制此设备”切换主投屏。</p><div id="lanFound"></div><div id="multiGrid" class="multi-grid"></div></div>'
    // 2026-12-13：设备与应用合并成一页「设备与功能」——上面是设备，下面是功能（单应用投屏 + 批量操作），
    // 侧栏不再单列「应用」，也不再出现「应用与批量操作」两块重复内容。
    +'<div class="action-section" id="fnSection"><h3>功能</h3><div id="p-apps"></div></div>';
	async function selectTarget(id){var r=await fetch('./api/devices/select',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:id})});if(!r.ok)throw new Error(await r.text());pill(false,'正在切换设备');await loadHomeDev();try{if(pc||ws||attempt>0)retry(true)}catch(e){}setTimeout(loadDev,350)}
	document.querySelectorAll('.devSelect').forEach(function(b){b.onclick=async function(){this.disabled=true;try{await selectTarget(this.dataset.id)}catch(e){alert('切换失败：'+e.message);this.disabled=false}}});
	document.querySelectorAll('.devProfile').forEach(function(b){b.onclick=async function(){var r=await yxForm('设备信息',[{name:'alias',label:'设备名称（留空恢复默认）',type:'text',value:this.dataset.name||'',placeholder:'设备名称'},{name:'note',label:'设备备注',type:'text',value:this.dataset.note||'',placeholder:'备注'},{name:'favorite',label:'收藏这台设备',type:'checkbox',value:this.dataset.fav==='1'}],'保存');if(!r)return;var resp=await fetch('./api/devices/profile',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:this.dataset.id,alias:r.alias||'',note:r.note||'',favorite:!!r.favorite})});if(!resp.ok)return alert('保存失败：'+await resp.text());loadDev()}});
	$('targetSel').onchange=async function(){this.disabled=true;try{await selectTarget(this.value)}catch(e){alert('切换失败：'+e.message)}finally{this.disabled=false}};
	$('lanScan').onclick=async function(){this.disabled=true;$('lanMsg').textContent='正在扫描当前局域网…';try{var r=await fetch('./api/devices/discover'),d=await r.json();if(!r.ok)throw new Error(d.reason||r.status);$('lanFound').innerHTML=(d.candidates||[]).map(function(a){return '<button class="lanCandidate" data-a="'+esc(a)+'">'+esc(a)+'</button>'}).join(' ')||'<span class="muted">未发现开放 ADB 端口的设备</span>';document.querySelectorAll('.lanCandidate').forEach(function(b){b.onclick=function(){$('lanAddr').value=this.dataset.a}});$('lanMsg').textContent='扫描完成，选择地址后再点连接。'}catch(e){$('lanMsg').textContent='扫描失败：'+e.message}finally{this.disabled=false}};
	$('lanConnect').onclick=async function(){var a=$('lanAddr').value.trim();if(!a)return;this.disabled=true;try{var r=await fetch('./api/devices/connect',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({address:a})}),d=await r.json();$('lanMsg').textContent=d.output||(d.ok?'连接成功':'连接失败');if(d.ok)setTimeout(loadDev,500)}catch(e){$('lanMsg').textContent='连接失败：'+e.message}finally{this.disabled=false}};
	$('multiStart').onclick=function(){var a=[];document.querySelectorAll('.multiPick:checked').forEach(function(c){a.push({target:c.dataset.target,name:c.dataset.name})});if(!a.length)return alert('请先勾选至少一台运行中的设备');startMultiViews(a)};
	$('layoutSave').onclick=async function(){var a=multiViews.map(function(x){return x.item}).filter(Boolean);if(!a.length)return alert('当前没有多画面布局');var r=await fetch('./api/layout',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({items:a})});$('lanMsg').textContent=r.ok?'布局已保存到服务端':'布局保存失败'};
	$('layoutLoad').onclick=async function(){try{var r=await fetch('./api/layout'),d=await r.json();if(!r.ok||!d.items||!d.items.length)return alert('服务端没有已保存布局');startMultiViews(d.items)}catch(e){alert('布局读取失败：'+e.message)}};
	$('cameraStart').onclick=async function(){var selected=(j.devices||[]).find(function(d){return d.selected})||selectable[0];if(!selected)return alert('没有可用设备');var r=await yxForm('摄像头画面',[{name:'facing',label:'摄像头方向',type:'select',value:'back',options:[{value:'back',label:'后置（back）'},{value:'front',label:'前置（front）'},{value:'external',label:'外接（external）'}]},{name:'zoom',label:'缩放倍数（1-20）',type:'number',value:'1',min:'1',max:'20',step:'0.5'}],'开始');if(!r)return;var facing=r.facing,zoom=Number(r.zoom);if(!zoom||zoom<1||zoom>20)return alert('缩放倍数无效');var t=selected.kind==='adb'?'adb:'+selected.id:'container:'+selected.id,existing=multiViews.map(function(x){return x.item}).filter(Boolean);existing.push({target:t,name:'摄像头 · '+facing+' · '+zoom+'×',camera:true,facing:facing,zoom:zoom});startMultiViews(existing)};
	// 2026-12-13：批量操作已迁到「应用」页，这里不再重复绑定。
	$('multiStop').onclick=stopMultiViews;
	// 2026-12-13：功能区块（单应用投屏 + 批量操作）随设备页一起渲染。
	await loadApps();
}
$('run').onclick=async function(){
  var c=$('cmd').value.trim();if(!c)return;
  $('out').textContent='执行中…';
  var r=await fetch('./api/exec',{method:'POST',headers:{'Content-Type':'application/json'},
    body:JSON.stringify({cmd:c})});
  var j=await r.json();$('out').textContent=j.out||j.reason||'(无输出)';
};
$('cmd').addEventListener('keydown',function(e){if(e.key==='Enter')$('run').click()});
function fmtSize(e){
  if(e.is_dir)return '-';
  var n=Number(e.size||0);
  if(!n)return '0 B';
  var u=['B','KB','MB','GB','TB'],i=0,v=n;
  while(v>=1024&&i<u.length-1){v/=1024;i++}
  return (i?(v>=100?v.toFixed(0):v.toFixed(1)):v)+' '+u[i];
}
function mimeOf(e){
  if(e.is_dir)return '目录';
  var t=(e.type||'');
  if(/^[A-Za-z0-9.+-]+\/[A-Za-z0-9.+-]+$/.test(t))return t;
  var n=(e.name||'').toLowerCase(),x=n.split('.').pop(),m={png:'image/png',jpg:'image/jpeg',jpeg:'image/jpeg',gif:'image/gif',webp:'image/webp',bmp:'image/bmp',svg:'image/svg+xml',mp4:'video/mp4',mkv:'video/x-matroska',webm:'video/webm','3gp':'video/3gpp',mp3:'audio/mpeg',wav:'audio/wav',ogg:'audio/ogg',m4a:'audio/mp4',apk:'application/vnd.android.package-archive',txt:'text/plain',log:'text/plain',md:'text/markdown',json:'application/json',xml:'application/xml',html:'text/html',htm:'text/html',css:'text/css',js:'text/javascript',zip:'application/zip',gz:'application/gzip',tar:'application/x-tar',pdf:'application/pdf',db:'application/vnd.sqlite3',sqlite:'application/vnd.sqlite3',so:'application/octet-stream',bin:'application/octet-stream',sh:'application/x-sh',rc:'text/plain',ini:'text/plain',prop:'text/plain',ttf:'font/ttf',otf:'font/otf',woff:'font/woff',woff2:'font/woff2'};
  return m[x]||t||'regular file';
}async function loadFiles(p){
  $('fp').value=p;
  var r=await fetch('./api/files?path='+encodeURIComponent(p));
  if(!r.ok){$('flist').innerHTML='<p class="muted">无权限或路径不存在</p>';return}
  var j=await r.json();
  var h='<div class="table-scroll"><table><thead><tr><th>名称</th><th>大小</th><th>类型</th><th>操作</th></tr></thead><tbody>';
  if(p!=='/sdcard'){var up=p.replace(/\/[^\/]+$/,'')||'/sdcard';
    h+='<tr><td colspan="4"><a href="#" onclick="loadFiles(\''+up+'\');return false">.. 上级目录</a></td></tr>'}
  h+=j.entries.map(function(e){
    var full=p.replace(/\/$/,'')+'/'+e.name;
    var nm=e.is_dir?'<a href="#" onclick="loadFiles(\''+full+'\');return false">'+e.name+'/</a>':e.name;
    return '<tr><td>'+nm+'</td><td class="muted">'+fmtSize(e)+'</td><td class="muted">'+mimeOf(e)+'</td><td><div class="file-actions">'+
      (e.is_dir?'':'<button type="button" onclick="location.href=\'./api/file?path='+encodeURIComponent(full)+'\'">下载</button>')+
      '<button type="button" class="danger" onclick="rmf(\''+full+'\')">删除</button></div></td></tr>';
  }).join('');
  $('flist').innerHTML=h+'</tbody></table></div>';
}
async function rmf(p){if(!confirm('删除 '+p+' ?'))return;
  await fetch('./api/files/rm?path='+encodeURIComponent(p),{method:'POST'});loadFiles($('fp').value)}
$('fgo').onclick=function(){loadFiles($('fp').value)};
$('fmk').onclick=async function(){
  var r=await yxForm('新建目录',[{name:'name',label:'目录名称',type:'text',placeholder:'例如 Download2'}],'创建');
  var n=r&&r.name?r.name.trim():'';if(!n)return;
  await fetch('./api/files/mkdir?path='+encodeURIComponent($('fp').value.replace(/\/$/,'')+'/'+n),
    {method:'POST'});loadFiles($('fp').value);};
$('fup').onclick=function(){$('ffile').click()};
var dropAPK=$('apkDrop');
dropAPK.onclick=function(){$('apkPick').click()};
$('apkPick').onchange=function(e){uploadLocal(e,true)};
['dragenter','dragover','dragleave','drop'].forEach(function(type){
  dropAPK.addEventListener(type,function(e){
    e.preventDefault();e.stopPropagation();dropAPK.style.borderColor=/enter|over/.test(type)?'var(--accent2)':'';
    if(type==='drop')uploadLocal({target:{files:e.dataTransfer.files}},true)
  })
});
$('ffile').onchange=function(e){uploadLocal(e,false)};
async function uploadLocal(e,apkOnly){
  if($('fup').disabled)return;
  if(apkOnly&&(e.target.files.length!==1||!e.target.files[0].size||!/\.apk$/i.test(e.target.files[0].name)||e.target.files[0].size>1024*1048576)){e.target.value='';return alert('请一次选择一个不超过 1 GB 的 APK 文件')}
  var f=e.target.files[0];if(!f)return;
  if(!f.size||f.size>1024*1048576){e.target.value='';return alert('单个文件不能超过 1 GB，请选择较小的文件')}
  var dst=apkOnly?'/sdcard/Download/'+Date.now()+'_'+f.name:$('fp').value.replace(/\/$/,'')+'/'+f.name,btn=$('fup'),box=$('fprog'),bar=$('fbar'),txt=$('fprogText');
  btn.disabled=true;box.classList.add('on');bar.classList.remove('busy');bar.style.width='0';txt.textContent='正在上传：0%';
  var r;
  try{r=await new Promise(function(resolve,reject){
    var x=xhrAuthed('POST','./api/file?path='+encodeURIComponent(dst));
    x.upload.onprogress=function(ev){if(!ev.lengthComputable)return;var n=Math.min(100,Math.round(ev.loaded*100/ev.total));bar.style.width=n+'%';txt.textContent='正在上传：'+n+'%（'+(ev.loaded/1048576).toFixed(1)+' / '+(ev.total/1048576).toFixed(1)+' MB）'};
    x.onload=function(){var msg='';try{var j=JSON.parse(x.responseText||'{}');msg=j.error||j.detail||'';}catch(err){}resolve({ok:x.status>=200&&x.status<300,status:x.status,msg:msg})};x.onerror=function(){reject(new Error('网络中断'))};x.send(f);
  })}catch(err){txt.textContent='上传失败：'+err.message;btn.disabled=false;e.target.value='';return}
  if(!r.ok){txt.textContent='上传失败：'+(r.msg||('请检查存储空间和文件权限（HTTP '+r.status+'）'));btn.disabled=false;e.target.value='';return}
  bar.style.width='100%';txt.textContent='上传完成';
  loadFiles(apkOnly?'/sdcard/Download':$('fp').value);
  if(/\.apk$/i.test(f.name)&&confirm('APK 已上传。是否立即安装到本机容器？')){
    bar.style.width='35%';bar.classList.add('busy');txt.textContent='正在校验并安装 APK，请勿关闭页面…';btn.textContent='正在安装…';
    try{
      var ir=await fetch('./api/apk/install?path='+encodeURIComponent(dst),{method:'POST'}),j=await appReply(ir);
      bar.classList.remove('busy');bar.style.width=ir.ok&&j.ok?'100%':'0';
      if(ir.ok&&j.ok){txt.textContent='安装完成，可在应用列表中打开';alert(j.warning?('应用安装成功。\n\n温馨提示：\n'+j.warning):'安装成功，可在应用列表中打开。')}
      else{txt.textContent='安装失败';alert('应用安装失败：\n'+(j.output||ir.status))}
    }catch(err){bar.classList.remove('busy');bar.style.width='0';txt.textContent='安装失败：'+err.message;alert('应用安装失败：'+err.message)}
    finally{btn.disabled=false;btn.textContent='上传文件'}
  }else{btn.disabled=false}
  e.target.value='';
};
function decodeLogPayload(text){
  try{return JSON.parse(text)}catch(error){
    if(!/^[0-9a-f]+\r\n/i.test(text))throw error;
  }
  var bytes=new TextEncoder().encode(text), decoder=new TextDecoder(), json="", pos=0;
  while(pos<bytes.length){
    var end=bytes.indexOf(13,pos);
    if(end<0||bytes[end+1]!==10)break;
    var sizeLine=new TextDecoder().decode(bytes.subarray(pos,end));
    if(!/^[0-9a-f]+$/i.test(sizeLine))break;
    var size=parseInt(sizeLine,16);pos=end+2;
    if(size===0)return JSON.parse(json+decoder.decode());
    if(size>bytes.length-pos-2||bytes[pos+size]!==13||bytes[pos+size+1]!==10)break;
    json+=decoder.decode(bytes.subarray(pos,pos+size),{stream:true});pos+=size+2;
  }
  throw new Error("网关返回了不完整的分块日志");
}
var logRequest=0;
async function loadLog(){
  var current=++logRequest, source=$("src").value, out=$("lout"), status=$("logStatus");
  status.textContent="正在读取日志…";
  try{
    var r=await fetch("./api/logs?src="+encodeURIComponent(source)+"&lines=400",{cache:"no-store"});
    if(!r.ok)throw new Error("HTTP "+r.status+(r.status===401||r.status===403?"，请检查登录状态和权限":""));
    var raw=await r.text();
    if(/^\s*</.test(raw))throw new Error("网关返回了网页，请从应用入口重新打开");
    var j=decodeLogPayload(raw);
    if(!Array.isArray(j.lines))throw new Error("日志响应缺少内容");
    if(current!==logRequest)return;
    if(Array.isArray(j.sources)){
      var selected=source;$('src').replaceChildren();j.sources.forEach(function(s){var o=document.createElement('option');o.value=s.id;o.textContent=s.label;$('src').append(o)});$('src').value=selected;
    }
    var content=document.createDocumentFragment();
    var kinds=Array.isArray(j.kinds)?j.kinds:null;
    j.lines.forEach(function(line,idx){
      var item=document.createElement("div");
      // 2026-12-13：分级以服务端 kinds 为准（提醒类不再被涂成红色错误）；
      // 老服务端没有 kinds 时才退回本地正则。
      var cls=kinds?(kinds[idx]==='error'?"log-error":kinds[idx]==='warn'?"log-warn":kinds[idx]==='ok'?"log-ok":""):(/^----/.test(line)?"log-section":/错误|异常|失败|无法|unauthorized|permission denied|connection refused|abort|panic|fatal|oom|out of memory|\berror\b/i.test(line)?"log-error":/警告|超时|重试|退避|回退|降级|卡住|timeout|timed out|retry|fallback|degrad|warn/i.test(line)?"log-warn":/\bok\b|ready|healthy|connected|success|started|running|enabled|完成|成功|正常|健康|就绪|已连接|已启动|运行中|已启用/i.test(line)?"log-ok":"");
      item.className=(/^----/.test(line)?"log-section ":"")+cls;
      item.textContent=line||" ";content.append(item);
    });
    out.replaceChildren(content);out.scrollTop=0;
    var s=j.summary||{};$('logSummary').textContent='错误 '+(s.error||0)+' · 警告 '+(s.warn||0)+' · 正常 '+(s.ok||0)+' · 其他 '+(s.info||0);
    status.textContent=j.lines.length?"显示 "+j.lines.length+" 行 · 已扫描 "+((j.sources||[]).filter(function(x){return /^file:/.test(x.id)}).length)+" 个日志文件 · 可上下滚动":"暂无日志";
  }catch(e){if(current===logRequest)status.textContent="日志读取失败："+e.message}
}
$("lgo").onclick=loadLog;$("src").onchange=loadLog;
$('lexport').onclick=async function(){var b=this;b.disabled=true;b.textContent='正在导出…';try{var r=await fetch('./api/logs/export',{cache:'no-store'});if(!r.ok)throw Error('HTTP '+r.status);var blob=await r.blob(),cd=r.headers.get('Content-Disposition')||'',m=cd.match(/filename="?([^";]+)"?/),name=m?m[1]:'yunxia-diagnostics.zip',a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download=name;document.body.append(a);a.click();a.remove();setTimeout(function(){URL.revokeObjectURL(a.href)},1000)}catch(e){alert('日志导出失败：'+e.message)}finally{b.disabled=false;b.textContent='导出诊断日志'}};
async function loadHomeDev(){
  try{var r=await fetch('./api/devices');var j=await r.json();
	var d=(j.devices||[]).filter(function(x){return x.selected})[0]||(j.devices||[]).filter(function(x){return x.kind==='container'})[0];
	$('homeDev').textContent=d?(d.name+' · '+(d.kind==='adb'?'局域网设备 · ':'')+(d.note||d.state)):'未发现可用投屏设备';
  }catch(e){$('homeDev').textContent=fncastNetErrText('设备读取失败',e);}
}
$('homeConn').onclick=function(){$('conn').click()};
if(!displayLaunch&&sessionStorage.getItem('fncast_reconnect')==='1'){
  sessionStorage.removeItem('fncast_reconnect');retry(true);
}
if(displayLaunch){
  document.title=displayLaunch.pkg+' · 云匣';
  var panel=$('p-apps')||document.createElement('div');panel.id='p-apps';panel.classList.add('on','detached');
  panel.innerHTML='<div id="appTabBar" class="tabbar"></div><div id="appStage" class="app-stage"></div>';
  document.body.appendChild(panel);$('app').style.display='none';
  newAppTab(displayLaunch.pkg,displayLaunch.target,displayLaunch.mode);
}else{loadHomeDev();loadDev()}
window.addEventListener('pagehide',closeAllAppTabs);
window.addEventListener('pageshow',function(e){if(e.persisted&&displayLaunch&&!appTabs.length)newAppTab(displayLaunch.pkg,displayLaunch.target,displayLaunch.mode)});
</script>
<script>
(function(){
  var q=function(x){return document.querySelector(x)};
  var qa=function(x){return [].slice.call(document.querySelectorAll(x))};
  var tabs=qa('[data-section]'),back=q('#settingsBack'),list=q('.settings-tabs');
  function section(i){
    if(!list||!back)return;
    list.hidden=i!==null;
    back.hidden=i===null;
    qa('[data-setting]').forEach(function(c){c.hidden=c.dataset.setting!==i});
    var ps=q('#p-settings');if(ps)ps.scrollTop=0;
  }
  tabs.forEach(function(b){b.onclick=function(){section(b.dataset.section)}});
  if(back){var bb=back.querySelector('button');if(bb)bb.onclick=function(){section(null)};}
  section(null);
  var aside=q('#aside'),ins=q('#inspectorToggle');
  if(ins&&aside){
    ins.onclick=function(){var open=aside.classList.toggle('expanded');ins.setAttribute('aria-expanded',String(open));if(open&&typeof loadFPS==='function')loadFPS()};
    ins.setAttribute('aria-expanded','false');
    qa('.nav').forEach(function(n){
      if(n.dataset.p==='settings')n.addEventListener('click',function(){section(null)});
      n.addEventListener('click',function(){
        ins.hidden=n.dataset.p!=='cast';
        aside.classList.remove('expanded');
        ins.setAttribute('aria-expanded','false');
        var mt=q('#moreTools');if(mt)mt.open=false;
      });
    });
    var on=q('.nav.on');
    ins.hidden=!on||on.dataset.p!=='cast';
  }
  var app=q('#app'),sb=q('#sidebarToggle');
  if(sb&&app){
    sb.onclick=function(){
      var col=app.classList.toggle('sidebar-collapsed');
      sb.setAttribute('aria-expanded',String(!col));
      sb.setAttribute('aria-label',col?'展开侧边栏':'收起侧边栏');
      sb.title=col?'展开侧边栏':'收起侧边栏';
      var sbt=sb.querySelector('span');if(sbt)sbt.textContent=col?'展开侧边栏':'收起侧边栏';
    };
  }
  document.addEventListener('click',function(e){
    var mt=q('#moreTools');if(mt&&!mt.contains(e.target))mt.open=false;
  });
})();
</script></body></html>`
