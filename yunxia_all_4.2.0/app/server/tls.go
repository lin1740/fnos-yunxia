package main

// HTTPS 支持：自签名证书自动生成到 VAR_DIR，独立监听 FNCAST_TLS_ADDR（默认 0.0.0.0:18446）。
// 不改动现有 HTTP 18445，网关/旧客户端不受影响；浏览器首次会提示"自签名证书"，用户确认即可。
// 密钥用 ECDSA P-256，证书 825 天，内存与磁盘占用都极小。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func ensureCert(dir string) (string, string, error) {
	certPath := filepath.Join(dir, "fncast.crt")
	keyPath := filepath.Join(dir, "fncast.key")
	if _, e1 := os.Stat(certPath); e1 == nil {
		if _, e2 := os.Stat(keyPath); e2 == nil {
			// 文件存在不代表可读：历史版本用 root 生成过，包用户读不到私钥。
			if _, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
				// 4.1.2：4.1.1 及以前生成的自签证书误标成 CA，部分浏览器无法“继续访问”。
				// 仅重建这种旧证书；已是正常叶子证书的保持不动，避免让用户重复信任。
				if raw, rerr := os.ReadFile(certPath); rerr == nil {
					if blk, _ := pem.Decode(raw); blk != nil {
						if crt, perr := x509.ParseCertificate(blk.Bytes); perr == nil && crt.IsCA {
							log.Printf("HTTPS 证书为旧版 CA 标记，自动重建为服务器叶子证书")
						} else {
							return certPath, keyPath, nil
						}
					} else {
						return certPath, keyPath, nil
					}
				} else {
					return certPath, keyPath, nil
				}
			} else {
				log.Printf("HTTPS 证书不可读，自动重建")
			}
			_ = os.Remove(certPath)
			_ = os.Remove(keyPath)
		}
	}
	_ = os.MkdirAll(dir, 0o755)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	tpl := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "fncast"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(825 * 24 * time.Hour),
		// 4.1.2：以前把自签服务器证书标成 CA（IsCA=true），Firefox/Chrome 会按
		// “CA 证书被当作服务器证书”处理，部分版本连“继续访问”都点不过去，
		// 页面请求全部报 NetworkError。改成普通叶子证书，浏览器才能正常信任一次。
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	if ips, err := net.InterfaceAddrs(); err == nil {
		for _, a := range ips {
			if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
				tpl.IPAddresses = append(tpl.IPAddresses, ipnet.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tpl, &tpl, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	certOut, err := os.Create(certPath)
	if err != nil {
		return "", "", err
	}
	_ = pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	_ = certOut.Close()

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", err
	}
	keyOut, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", "", err
	}
	_ = pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	_ = keyOut.Close()
	return certPath, keyPath, nil
}

// ensureWTCert 为 WebTransport(HTTP/3) 生成短有效期（13 天）ECDSA P-256 证书，
// 满足浏览器 serverCertificateHashes 要求，避免自签名长证书被 QUIC 证书校验拒绝；
// 同时返回证书 DER 的 SHA-256（base64），页面注入后用 serverCertificateHashes 建连。
func ensureWTCert(dir string) (string, string, string, error) {
	certPath := filepath.Join(dir, "fncast-wt.crt")
	keyPath := filepath.Join(dir, "fncast-wt.key")
	if c, err := os.ReadFile(certPath); err == nil {
		if _, err2 := tls.LoadX509KeyPair(certPath, keyPath); err2 == nil {
			if blk, _ := pem.Decode(c); blk != nil {
				if crt, e3 := x509.ParseCertificate(blk.Bytes); e3 == nil && time.Until(crt.NotAfter) > 24*time.Hour {
					sum := sha256.Sum256(crt.Raw)
					return certPath, keyPath, base64.StdEncoding.EncodeToString(sum[:]), nil
				}
			}
		}
	}
	_ = os.MkdirAll(dir, 0o755)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	tpl := x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "fncast-wt"},
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().Add(13 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	if ips, err := net.InterfaceAddrs(); err == nil {
		for _, a := range ips {
			if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
				tpl.IPAddresses = append(tpl.IPAddresses, ipnet.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tpl, &tpl, &key.PublicKey, key)
	if err != nil {
		return "", "", "", err
	}
	certOut, err := os.Create(certPath)
	if err != nil {
		return "", "", "", err
	}
	_ = pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	_ = certOut.Close()
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", "", err
	}
	keyOut, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", "", "", err
	}
	_ = pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	_ = keyOut.Close()
	sum := sha256.Sum256(der)
	return certPath, keyPath, base64.StdEncoding.EncodeToString(sum[:]), nil
}

func startHTTPS(handler http.Handler) {
	tlsAddr := env("FNCAST_TLS_ADDR", "0.0.0.0:18446")
	if tlsAddr == "-" {
		return
	}
	cert, key, err := ensureCert(varDir())
	if err != nil {
		log.Printf("HTTPS 证书生成失败，HTTPS 未启用: %v", err)
		return
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		log.Printf("HTTPS 证书加载失败: %v", err)
		return
	}
	srv := &http.Server{
		Addr:              tlsAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{pair},
			// 【2026-12-15 修】只谈 HTTP/1.1。Go 只要看到 TLSConfig 就自动协商 h2，
			// 而 x/net/websocket 的握手要靠 Hijack —— h2 的 ResponseWriter 没有 Hijack，
			// 于是 fncast.log 里出现
			//   http2: panic serving ...: *http.http2responseWriter is not http.Hijacker
			// 这一次 panic 会连带把整条 h2 连接上的请求全部打断，浏览器表现就是
			// 「WebSocket 协商中…」→「通道已关闭」，过一会儿又自己好了。
			// 用户反馈的「低延迟通道时好时坏」根因就在这里。
			NextProtos: []string{"http/1.1"},
		},
		// 非 nil 的空 map = 明确关闭 h2（Go 只有在它为 nil 时才自动挂 h2）。
		TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){},
	}
	// 4.0.3：先启动同一端口号（UDP）的 HTTP/3 + WebTransport 第三投屏通道，
	// 同时生成短证书哈希供页面注入；与 TCP HTTPS 互不冲突，失败不影响原有通道。
	startWebTransport(handler, tlsAddr, cert, key)
	go func() {
		log.Printf("HTTPS 已监听 %s（自签名证书，浏览器需确认一次）", tlsAddr)
		if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTPS 退出: %v", err)
		}
	}()
}
