package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
)

// PWA 支持：把 Web 控制台装成「应用」。
//
// 说明：
//   - Android/鸿蒙/桌面 Chrome、Edge 打开控制台后可直接「安装」；
//   - iOS 用 Safari 的「添加到主屏幕」，走 apple-mobile-web-app-* 那套 meta；
//   - Service Worker 只在 https 或 localhost 下可用，局域网 http 访问时浏览器会拒绝注册，
//     此时页面照常工作，只是没有离线壳，属于浏览器限制，不是应用问题。
//
// 2026-12-15：缓存名带上版本号。以前固定叫 yunxia-shell-v3，客户端升级后
// Service Worker 仍然把旧控制台 HTML 当离线壳发出来，表现为「服务端已经改好、
// 用户看到的还是老界面」，连声音那一栏都没有。版本一变缓存自然作废。
const pwaSWVersion = "yunxia-shell-" + VERSION

const pwaServiceWorker = `const C='` + pwaSWVersion + `';
const SHELL=['./manifest.webmanifest'];
self.addEventListener('install',function(e){
  self.skipWaiting();
  e.waitUntil(caches.open(C).then(function(c){return c.addAll(SHELL).catch(function(){})}));
});
self.addEventListener('activate',function(e){
  e.waitUntil(caches.keys().then(function(ks){
    return Promise.all(ks.filter(function(k){return k!==C}).map(function(k){return caches.delete(k)}));
  }).then(function(){return self.clients.claim()}));
});
self.addEventListener('message',function(e){if(e.data&&e.data.type==='skipwaiting'){self.skipWaiting()}});
self.addEventListener('fetch',function(e){
  var u=new URL(e.request.url);
  if(e.request.method!=='GET'||u.origin!==location.origin)return;
  var p=u.pathname;
  // 实时画面、WebSocket、接口、截图、上传下载都不进缓存
  if(p.indexOf('/stream')>=0||p.indexOf('/ws')>=0||p.indexOf('/api/')>=0||
     p.indexOf('/ext/')>=0||p.indexOf('/snapshot')>=0||p.indexOf('/upload')>=0||
     p.indexOf('/download')>=0||p.indexOf('/android/')>=0)return;
  // 页面本身不缓存：控制台是内嵌在二进制里的，升级后必须立刻看到新界面。
  var isDoc=e.request.mode==='navigate';
  e.respondWith(fetch(e.request,isDoc?{cache:'no-store'}:undefined).then(function(r){
    if(!isDoc&&r&&r.ok){var cp=r.clone();caches.open(C).then(function(c){c.put(e.request,cp).catch(function(){})});}
    return r;
  }).catch(function(){
    return caches.match(e.request).then(function(m){return m||Promise.reject(new Error('offline'))});
  }));
});
`

func handlePWAManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	// 图标走 /appicon.png：manifest 里的图标如果内嵌成 data URI，整份清单会涨到 170 KB+，
	// 每次安装 PWA 都要先下载一大坨 base64。改成同级相对路径后清单只剩几百字节。
	icons := []map[string]any{
		{"src": "appicon.png", "sizes": "256x256", "type": "image/png", "purpose": "any"},
		{"src": "appicon.png", "sizes": "256x256", "type": "image/png", "purpose": "maskable"},
	}
	m := map[string]any{
		"name":             "云匣",
		"short_name":       "云匣",
		"description":      "安卓容器投屏、多设备群控与远程控制",
		"lang":             "zh-CN",
		"start_url":        "./",
		"scope":            "./",
		"display":          "standalone",
		"orientation":      "any",
		"background_color": "#0f1620",
		"theme_color":      "#0f1620",
		"icons":            icons,
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(m)
}

func handlePWAServiceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "./")
	_, _ = w.Write([]byte(pwaServiceWorker))
}

// handlePWAAppIcon 输出 256x256 应用图标，manifest 与 apple-touch-icon 共用。
// 免鉴权：安装 PWA 时浏览器拉取清单和图标都不带页面 cookie。
func handlePWAAppIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if i := strings.Index(appIconData, ","); strings.HasPrefix(appIconData, "data:") && i > 0 {
		if raw, err := base64.StdEncoding.DecodeString(appIconData[i+1:]); err == nil && len(raw) > 0 {
			_, _ = w.Write(raw)
			return
		}
	}
	http.NotFound(w, r)
}
