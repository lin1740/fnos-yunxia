package main

// 在设备列表异步重绘后重新挂载群控面板，默认不接管画面上的触摸。
const groupPanel = `<script>
(function(){
  if(typeof displayLaunch==='undefined'||displayLaunch)return;
  var dev=document.getElementById('p-dev');
  function attachGroup(){
    var list=dev.querySelector('table');
    if(!list||dev.querySelector('#selectedGroup'))return;
    var panel=document.createElement('section');panel.className='card device-group';panel.id='selectedGroup';
    panel.innerHTML='<h3>多设备群控</h3><div class="row"><button data-pick="all">全选在线</button><button data-pick="clear">清空</button><span class="muted" id="groupCount"></span></div><div class="row"><button data-key="4">返回</button><button data-key="3">主页</button><button data-key="187">最近任务</button><button data-key="25">音量 −</button><button data-key="24">音量 ＋</button><button data-swipe="up">上滑</button><button data-swipe="down">下滑</button></div><p class="muted" aria-live="polite">先在上方勾选设备，再发送按键或手势。</p><details><summary>在主画面上同步点击与滑动</summary><p class="muted">以当前投屏为参照，松开后按比例同步到勾选设备。主设备也需勾选才会响应。</p><button id="groupPlay">连接主画面</button><span class="muted" id="groupHint"></span><canvas hidden style="max-width:100%;max-height:54vh;width:auto;height:auto;border-radius:10px;touch-action:none;user-select:none;cursor:crosshair"></canvas></details>';
    list.closest('.card').after(panel);
    var msg=panel.querySelector('p'),busy=false,pad=panel.querySelector('canvas'),start;
    var detail=panel.querySelector('details'),play=panel.querySelector('#groupPlay'),hint=panel.querySelector('#groupHint');
    var count=panel.querySelector('#groupCount'),picks=Array.from(dev.querySelectorAll('.multiPick:not(:disabled)'));
    var actions=panel.querySelectorAll('[data-key],[data-swipe]'),loop=0;
    function sync(){
      var n=selected().length;
      count.textContent='已选 '+n+' / 8 台';
      actions.forEach(function(b){b.disabled=busy||!n||n>8});
      if(!busy)msg.textContent=n?'将发送到 '+picks.filter(function(b){return b.checked}).map(function(b){return b.dataset.name}).join('、'):'请先在上方勾选设备或点「全选在线」';
    }
    picks.forEach(function(b){b.addEventListener('change',function(){
      if(selected().length>8){b.checked=false;sync();msg.textContent='每次最多选择 8 台设备';return}sync()
    })});
    panel.querySelectorAll('[data-pick]').forEach(function(b){b.onclick=function(){
      picks.forEach(function(x,i){x.checked=b.dataset.pick==='all'&&i<8});sync()
    }});
    function preview(){
      clearTimeout(loop);
      if(!panel.isConnected||!detail.open||!dev.classList.contains('on')){start=null;return}
      var src=wsMode?wc:v,w=wsMode?wc.width:v.videoWidth,h=wsMode?wc.height:v.videoHeight;
      var ok=w&&h&&src.style.display==='block'&&(wsMode?ws&&ws.readyState===1:pc&&pc.connectionState==='connected'&&v.readyState>=2);
      if(ok){
        if(pad.width!==w||pad.height!==h){pad.width=w;pad.height=h;start=null}
        try{pad.getContext('2d').drawImage(src,0,0,w,h)}catch(e){ok=false}
      }
      play.hidden=!!ok;play.style.display=ok?'none':'inline-flex';
      pad.hidden=!ok;pad.style.display=ok?'block':'none';
      if(!ok)start=null;
      hint.textContent=ok?'':' 在此处连接，或回投屏页检查主设备。';
      loop=setTimeout(preview,ok?66:500)
    }
    // 4.0.3：多设备群控的同步参照画面优先走 WebTransport（第三条投屏协议），不可用时自动回退 WebSocket。
    function preferWT(){try{if(typeof wtAvailable==='function'&&wtAvailable()&&transportPref!=='webtransport'&&videoCodecPref!=='h265'){transportPref='webtransport';if(typeof updateModeButton==='function')updateModeButton();return true}}catch(e){}return false}
    detail.ontoggle=function(){if(detail.open&&preferWT())retry(true);preview()};
    play.onclick=function(){play.disabled=true;preferWT();retry(true);setTimeout(function(){play.disabled=false},4000)};
    sync();
    function selected(){return Array.from(dev.querySelectorAll('.multiPick:checked:not(:disabled)'),function(el){return el.dataset.target})}
    async function dispatch(action){
      if(busy){msg.textContent='上一条指令仍在执行，请稍候';return}
      action.targets=selected();
      if(!action.targets.length||action.targets.length>8){msg.textContent='请勾选 1 到 8 台在线设备';return}
      busy=true;sync();msg.textContent='正在向 '+action.targets.length+' 台设备发送指令…';
      try{
        var response=await fetch('./api/group/selected',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(action)});
        if(!response.ok)throw Error(response.status===403?'仅管理员可群控':response.status===429?'已有群控任务在执行':'指令发送失败，请检查会话和设备状态');
        var data=await appReply(response);
        msg.textContent='指令成功 '+data.success+' / '+data.results.length+' 台。'+data.results.filter(function(x){return !x.ok}).map(function(x){return x.target+' '+x.reason}).join('，');
      }catch(e){msg.textContent=e.message}finally{busy=false;var result=msg.textContent;sync();msg.textContent=result}
    }
    actions.forEach(function(b){
      b.onclick=function(){
        if(b.dataset.key)return dispatch({action:'key',key:Number(b.dataset.key)});
        var up=b.dataset.swipe==='up';dispatch({action:'swipe',x:.5,y:up ? .75 : .25,x2:.5,y2:up ? .25 : .75,ms:240})
      }
    });
    function pos(e){
      var r=pad.getBoundingClientRect();
      return {x:Math.min(1,Math.max(0,(e.clientX-r.left)/r.width)),y:Math.min(1,Math.max(0,(e.clientY-r.top)/r.height))}
    }
    pad.onpointerdown=function(e){
      if(busy||!e.isPrimary||e.button!==0)return;
      if(!selected().length){msg.textContent='请先选择要控制的设备';return}
      pad.setPointerCapture(e.pointerId);start={p:pos(e),id:e.pointerId,time:performance.now(),ids:selected().join('|')};
    };
    pad.onpointercancel=pad.onlostpointercapture=function(e){if(start&&start.id===e.pointerId)start=null};
    pad.onpointerup=function(e){
      if(!start||start.id!==e.pointerId)return;
      var a=start,b=pos(e);start=null;
      if(a.ids!==selected().join('|')){msg.textContent='设备选择已变化，本次手势已取消';return}
      var ms=Math.min(2000,Math.max(30,Math.round(performance.now()-a.time)));
      if(Math.hypot(b.x-a.p.x,b.y-a.p.y)<.02&&ms<400)dispatch({action:'tap',x:b.x,y:b.y});
      else dispatch({action:'swipe',x:a.p.x,y:a.p.y,x2:b.x,y2:b.y,ms:ms});
    };
  }
  if(dev){new MutationObserver(attachGroup).observe(dev,{childList:true});attachGroup()}
  // 2026-12-13：Agent 密钥不再塞进「API 密钥」卡片里（原来是嵌套关系，用户要求拆开）。
  // 现在它由 ui.go 单独渲染成一张并列卡片，这里不再注入。
})();
</script>`
