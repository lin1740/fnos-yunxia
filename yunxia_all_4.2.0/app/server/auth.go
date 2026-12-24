package main

// 认证与权限：本地账号 + PBKDF2 口令 + HttpOnly 会话 Cookie
// 角色：admin（全部权限）、viewer（只看画面，不可操控/终端/文件）
// 安全：失败限速、恒定时间比较、口令最小长度、会话过期

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type User struct {
	Name       string `json:"name"`
	Salt       string `json:"salt"`
	Hash       string `json:"hash"`
	Iter       int    `json:"iter"`
	Role       string `json:"role"`
	MustChange bool   `json:"must_change"`
}

type userDB struct {
	Users []User `json:"users"`
}

type session struct {
	User    string    `json:"user"`
	Role    string    `json:"role"`
	Expires time.Time `json:"expires"`
}

var (
	userMu   sync.Mutex
	sessMu   sync.Mutex
	sessOnce sync.Once
	sessions = map[string]session{}
	fails    = map[string][]int64{}
)

const (
	defUser   = "admin"
	defPass   = "admin"
	iterCount = 200000
	sessTTL   = 7 * 24 * time.Hour
	maxFail   = 5
	failWin   = 600
)

func usersPath() string    { return filepath.Join(varDir(), "users.json") }
func sessionsPath() string { return filepath.Join(varDir(), "sessions.json") }

func varDir() string {
	if v := os.Getenv("FNCAST_VAR"); v != "" {
		return v
	}
	return filepath.Join(os.Getenv("TRIM_PKGVAR"), "")
}

func pbkdf2(pw string, salt []byte, it int) []byte {
	if it <= 0 {
		it = iterCount
	}
	return pbkdf2sha256([]byte(pw), salt, it, 32)
}

// 精简 PBKDF2-HMAC-SHA256 实现（避免引入依赖）
func pbkdf2sha256(password, salt []byte, iter, keyLen int) []byte {
	h := sha256.New
	prf := hmac.New(h, password)
	hashLen := prf.Size()
	blocks := (keyLen + hashLen - 1) / hashLen
	var buf [4]byte
	out := make([]byte, 0, blocks*hashLen)
	u := make([]byte, hashLen)
	for b := 1; b <= blocks; b++ {
		prf.Reset()
		prf.Write(salt)
		buf[0] = byte(b >> 24)
		buf[1] = byte(b >> 16)
		buf[2] = byte(b >> 8)
		buf[3] = byte(b)
		prf.Write(buf[:])
		dk := prf.Sum(nil)
		copy(u, dk)
		t := make([]byte, hashLen)
		copy(t, dk)
		for n := 2; n <= iter; n++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for i := range t {
				t[i] ^= u[i]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// takeInitCred 读取安装向导留下的一次性交接文件（$VAR_DIR/.admin_init，两行：账号、密码）。
// 4.0.0 起：用户在安装向导里填的账号密码直接成为控制台凭据，MustChange=false，
// 装完就能用自己的账密登录，不用先登 admin/admin 再被强制改密。
// 文件读完立刻删除（无论内容是否可用），明文只存在到首次建库这一瞬间。
func takeInitCred() (string, string, bool) {
	p := filepath.Join(varDir(), ".admin_init")
	b, err := os.ReadFile(p)
	if err != nil {
		return "", "", false
	}
	_ = os.Remove(p)
	lines := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	if len(lines) < 2 {
		return "", "", false
	}
	u := strings.TrimSpace(strings.TrimSuffix(lines[0], "\r"))
	pw := strings.TrimSuffix(lines[1], "\r")
	if !validUsername(u) {
		log.Printf("安装向导交接的账号不可用（账号 %q），回退默认 admin/admin", u)
		return "", "", false
	}
	if bad := passwordProblem(pw); bad != "" {
		log.Printf("安装向导交接的密码不可用（%s），回退默认 admin/admin", bad)
		return "", "", false
	}
	return u, pw, true
}

func loadUsers() userDB {
	userMu.Lock()
	defer userMu.Unlock()
	var db userDB
	b, err := os.ReadFile(usersPath())
	if err == nil && json.Unmarshal(b, &db) == nil && len(db.Users) > 0 {
		// 已有账号库（升级/重装保留数据）：向导交接文件没有意义，顺手清掉
		_ = os.Remove(filepath.Join(varDir(), ".admin_init"))
		return db
	}
	name, pass, mustChange := defUser, defPass, true
	if nu, np, ok := takeInitCred(); ok {
		name, pass, mustChange = nu, np, false
		log.Printf("首次建库：使用安装向导设置的管理员账号 %q（无需强制改密）", name)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	db = userDB{Users: []User{{
		Name: name, Salt: hex.EncodeToString(salt),
		Hash: hex.EncodeToString(pbkdf2(pass, salt, iterCount)),
		Iter: iterCount, Role: "admin", MustChange: mustChange,
	}}}
	saveUsers(db)
	return db
}

func saveUsers(db userDB) {
	p := usersPath()
	os.MkdirAll(filepath.Dir(p), 0o755)
	tmp := p + ".tmp"
	b, _ := json.MarshalIndent(db, "", "  ")
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, p)
	}
}

func checkPass(u User, pw string) bool {
	salt, err1 := hex.DecodeString(u.Salt)
	want, err2 := hex.DecodeString(u.Hash)
	if err1 != nil || err2 != nil {
		return false
	}
	return hmac.Equal(pbkdf2(pw, salt, u.Iter), want)
}

func findUser(db userDB, name string) (User, bool) {
	for _, u := range db.Users {
		if u.Name == name {
			return u, true
		}
	}
	return User{}, false
}

func newSession(user, role string) string {
	ensureSessions()
	t := make([]byte, 32)
	rand.Read(t)
	tok := hex.EncodeToString(t)
	sessMu.Lock()
	sessions[tok] = session{User: user, Role: role, Expires: time.Now().Add(sessTTL)}
	saveSessionsLocked()
	sessMu.Unlock()
	return tok
}

// gwSecretPath 是「网关进程 ↔ 画面服务进程」的本机共享密钥文件。
// 2026-12-08：网关以前靠 admin/admin123 这种内置口令去 POST /api/login，
// 等于把已知凭据写进产品源码。现在改成：画面服务在 var 目录生成一次性随机密钥（0600），
// 网关只凭这个密钥在本机 127.0.0.1 上换一个会话，全程不接触任何口令。
func gwSecretPath() string { return filepath.Join(varDir(), "gw_internal.secret") }

func gwSecret() string {
	p := gwSecretPath()
	if b, err := os.ReadFile(p); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 16 {
			return s
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	s := hex.EncodeToString(buf)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(s+"\n"), 0600); err != nil {
		return ""
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return ""
	}
	return s
}

func internalLoopback(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// handleGWInternalSession 只接受本机回环 + 密钥正确的请求，签一个管理员会话给网关用。
func handleGWInternalSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !internalLoopback(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	sec := gwSecret()
	got := r.Header.Get("X-GW-Secret")
	if sec == "" || len(got) != len(sec) || subtle.ConstantTimeCompare([]byte(got), []byte(sec)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	uname := "admin"
	db := loadUsers()
	if _, ok := findUser(db, uname); !ok {
		for _, u := range db.Users {
			if u.Role == "admin" {
				uname = u.Name
				break
			}
		}
	}
	tok := newSession(uname, "admin")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]string{
		"token":            tok,
		"username":         uname,
		"role":             "admin",
		"assigned_devices": "[\"*\"]",
	})
}

func lookupSession(tok string) (session, bool) {
	if tok == "" {
		return session{}, false
	}
	ensureSessions()
	sessMu.Lock()
	s, ok := sessions[tok]
	if !ok || time.Now().After(s.Expires) {
		if ok {
			delete(sessions, tok)
			saveSessionsLocked()
		}
		sessMu.Unlock()
		return session{}, false
	}
	sessMu.Unlock()
	return s, true
}

// 会话持久化使可信设备在投屏服务重启后仍可免密进入；文件仅包用户可读。
// 浏览器保存的是随机令牌而非密码，令牌到期后仍须重新验证口令。
func ensureSessions() {
	sessOnce.Do(func() {
		b, err := os.ReadFile(sessionsPath())
		if err != nil {
			return
		}
		var saved map[string]session
		if json.Unmarshal(b, &saved) != nil {
			return
		}
		now := time.Now()
		for tok, s := range saved {
			if tok != "" && now.Before(s.Expires) {
				sessions[tok] = s
			}
		}
	})
}

func saveSessionsLocked() {
	p := sessionsPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, err := json.Marshal(sessions)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, p)
	}
}

func revokeUserSessions(user string) {
	ensureSessions()
	sessMu.Lock()
	for tok, s := range sessions {
		if s.User == user {
			delete(sessions, tok)
		}
	}
	saveSessionsLocked()
	sessMu.Unlock()
}

// getSession 依次尝试三种凭证来源：
//  1. Cookie：直连 18445 或网关正常透传时用
//  2. Authorization: Bearer <token>：跨源/iframe 场景下 cookie 可能被浏览器拒收
//  3. ?t=<token>：登录成功后跳转用的一次性兜底（前端拿到 token 后立即用它跳转并清理 URL）
//
// 只要任意一种有效就算已登录。飞牛网关对 Set-Cookie 的处理不稳定，
// 单靠 cookie 会出现「登录返回 200 但页面又回到登录页」的死循环。
func getSession(r *http.Request) (session, bool) {
	if c, err := r.Cookie("fncast_sess"); err == nil {
		if s, ok := lookupSession(c.Value); ok {
			return s, true
		}
	}
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		if s, ok := lookupSession(strings.TrimSpace(h[7:])); ok {
			return s, true
		}
	}
	if t := r.URL.Query().Get("t"); t != "" {
		if s, ok := lookupSession(t); ok {
			return s, true
		}
	}
	return session{}, false
}

func rateLimited(ip string) bool {
	sessMu.Lock()
	defer sessMu.Unlock()
	now := time.Now().Unix()
	arr := fails[ip]
	cut := 0
	for _, t := range arr {
		if now-t < failWin {
			arr[cut] = t
			cut++
		}
	}
	arr = arr[:cut]
	fails[ip] = arr
	return len(arr) >= maxFail
}

func addFail(ip string) {
	sessMu.Lock()
	fails[ip] = append(fails[ip], time.Now().Unix())
	sessMu.Unlock()
}

func clearFail(ip string) {
	sessMu.Lock()
	delete(fails, ip)
	sessMu.Unlock()
}

func clientIP(r *http.Request) string {
	h := r.RemoteAddr
	if i := strings.LastIndex(h, ":"); i > 0 {
		h = h[:i]
	}
	return h
}

func serveLoginPage(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 4.1.1：登录页以前没有禁缓存，浏览器/反代会继续展示旧版 320px（或旧版 374px）样式；
	// 每次都必须拿最新页面，用户更新后才能立刻看到恢复后的登录界面。
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	io.WriteString(w, loginPage(msg))
}

// requireAuth 包一层：未登录一律打回登录页
func requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := getSession(r); !ok {
			// 接口与信令一律 401，页面回登录页。
			// 【3.9.9-r62】按「后缀」判信令，而不是只认根路径 /offer：
			// 飞牛网关转发时前缀不固定（/app/yunxia/offer、/yunxia/offer…），
			// 用 == 判断会让未登录的信令请求拿到 HTML 登录页，
			// 前端 JSON.parse 报「unexpected non-whitespace character… line 1 column 3」。
			_p := strings.TrimRight(r.URL.Path, "/")
			// 【2026-12-07 修】网关转发时前缀不固定，真实路径可能是
			// /app/yunxia/api/capabilities，只判 HasPrefix("/api/") 会漏掉，
			// 于是返回登录 HTML，前端拿到后 JSON.parse 报「line 2 column 1」，
			// 表现就是设备页「读取单应用能力失败」、可投屏应用列表为空。
			// 这里改成「路径里含 /api/ 段」都按接口返回 JSON 401。
			if strings.HasPrefix(r.URL.Path, "/api/") || strings.Contains(r.URL.Path, "/api/") || strings.HasSuffix(_p, "/offer") {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, `{"ok":false,"reason":"unauthorized"}`)
				return
			}
			serveLoginPage(w, "")
			return
		}
		next(w, r)
	}
}

func handleLoginPage(w http.ResponseWriter, r *http.Request) {
	serveLoginPage(w, "")
}

func handleLoginPost(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if rateLimited(ip) {
		log.Printf("LOGIN 429 限流 ip=%s", ip)
		w.WriteHeader(429)
		io.WriteString(w, `{"ok":false,"msg":"too many attempts"}`)
		return
	}
	var in struct {
		User string `json:"user"`
		Pass string `json:"pass"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		log.Printf("LOGIN 400 请求体解析失败 ip=%s", ip)
		w.WriteHeader(400)
		return
	}
	db := loadUsers()
	u, ok := findUser(db, in.User)
	if !ok || !checkPass(u, in.Pass) {
		log.Printf("LOGIN 401 凭据不符 user=%q found=%v ip=%s", in.User, ok, ip)
		addFail(ip)
		w.WriteHeader(401)
		io.WriteString(w, `{"ok":false,"msg":"bad credentials"}`)
		return
	}
	clearFail(ip)
	log.Printf("LOGIN 200 成功 user=%q mustchange=%v ip=%s", u.Name, u.MustChange, ip)
	tok := newSession(u.Name, u.Role)
	writeSessionCookie(w, r, tok)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "must_change": u.MustChange, "role": u.Role, "token": tok,
	})
}

// writeSessionCookie 统一写会话 Cookie。
// 【2026-12-19 修】旧代码用「Host 不以 :18445 结尾」猜测 HTTPS，外网走
// HTTP 反向代理 / 网关时 Host 是域名，于是误发 Secure Cookie 被浏览器直接丢弃，
// 表现为第一次登录成功跳转后又被 requireAuth 打回登录页（要输两遍）。
// 现在只认真实的 TLS 或反向代理明确声明的 X-Forwarded-Proto=https；
// 其余情况用 Lax + 非 Secure，页面同源请求照样能带上 Cookie。
func writeSessionCookie(w http.ResponseWriter, r *http.Request, tok string) {
	proto := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]))
	_secure := r.TLS != nil || proto == "https"
	_same := http.SameSiteLaxMode
	if _secure {
		_same = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name: "fncast_sess", Value: tok, Path: "/",
		HttpOnly: true, SameSite: _same, Secure: _secure,
		MaxAge: int(sessTTL.Seconds()),
	})
}

// requestToken 从 Cookie / Authorization / ?t= 中取出会话令牌（供 /api/session 重新绑定 Cookie）。
func requestToken(r *http.Request) string {
	if c, err := r.Cookie("fncast_sess"); err == nil && c.Value != "" {
		return c.Value
	}
	if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return r.URL.Query().Get("t")
}

// handleSessionBind：页面已拿到有效 token（localStorage/Bearer）但 Cookie 没落下时，
// 用一次 fetch 让服务端重新 Set-Cookie，随后再跳转首页，避免用户重复输入账号密码。
func handleSessionBind(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusMethodNotAllowed)
		io.WriteString(w, `{"ok":false,"reason":"method"}`)
		return
	}
	if _, ok := getSession(r); !ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"ok":false,"reason":"unauthorized"}`)
		return
	}
	if tok := requestToken(r); tok != "" {
		writeSessionCookie(w, r, tok)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, `{"ok":true}`)
}

func handleChangePw(w http.ResponseWriter, r *http.Request) {
	sess, ok := getSession(r)
	if !ok {
		w.WriteHeader(401)
		return
	}
	var in struct {
		Old     string `json:"old"`
		NewUser string `json:"new_user"`
		NewPass string `json:"new_password"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	in.NewUser = strings.TrimSpace(in.NewUser)
	if in.NewUser == "" && in.NewPass == "" {
		w.WriteHeader(400)
		io.WriteString(w, `{"ok":false,"msg":"nothing to change"}`)
		return
	}
	if in.NewUser != "" && !validUsername(in.NewUser) {
		w.WriteHeader(400)
		io.WriteString(w, `{"ok":false,"msg":"username 3-32 chars"}`)
		return
	}
	// 4.0.8：新账号不能和当前账号相同，避免用户以为改了账号实际没变。
	if in.NewUser != "" && in.NewUser == sess.User {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(400)
		io.WriteString(w, `{"ok":false,"msg":"新账号不能与当前账号相同"}`)
		return
	}
	if in.NewPass != "" {
		if bad := passwordProblem(in.NewPass); bad != "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "msg": bad})
			return
		}
	}
	db := loadUsers()
	if in.NewUser != "" && in.NewUser != sess.User {
		if _, exists := findUser(db, in.NewUser); exists {
			w.WriteHeader(409)
			io.WriteString(w, `{"ok":false,"msg":"username exists"}`)
			return
		}
	}
	for i := range db.Users {
		if db.Users[i].Name != sess.User {
			continue
		}
		if !checkPass(db.Users[i], in.Old) {
			w.WriteHeader(403)
			io.WriteString(w, `{"ok":false,"msg":"old password wrong"}`)
			return
		}
		// 4.0.8：新密码不能与当前密码相同（比较新密码对当前盐值的校验结果，不保存明文）。
		if in.NewPass != "" && checkPass(db.Users[i], in.NewPass) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(400)
			io.WriteString(w, `{"ok":false,"msg":"新密码不能与当前密码相同"}`)
			return
		}
		oldUser := db.Users[i].Name
		if in.NewUser != "" {
			db.Users[i].Name = in.NewUser
		}
		if in.NewPass != "" {
			salt := make([]byte, 16)
			rand.Read(salt)
			db.Users[i].Salt = hex.EncodeToString(salt)
			db.Users[i].Hash = hex.EncodeToString(pbkdf2(in.NewPass, salt, iterCount))
			db.Users[i].Iter = iterCount
			db.Users[i].MustChange = false
		}
		saveUsers(db)
		revokeUserSessions(oldUser)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
		return
	}
	w.WriteHeader(404)
}

func validUsername(s string) bool {
	if len(s) < 3 || len(s) > 32 {
		return false
	}
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

// weakPasswords 常见弱口令（小写比较）。安装向导、改密、新建账号三条入口共用一套规则，
// 避免出现「向导里过不去、改密时却能设成 admin」这种口径分裂。
var weakPasswords = map[string]bool{
	"admin": true, "admin123": true, "admin888": true, "admin@123": true, "administrator": true,
	"password": true, "passw0rd": true, "qwerty123": true, "qwertyuiop": true,
	"12345678": true, "123456789": true, "1234567890": true, "11111111": true,
	"88888888": true, "00000000": true, "abc12345": true, "a1234567": true,
	"1qaz2wsx": true, "iloveyou": true, "letmein1": true,
}

// weakSequences 明显的顺序片段（小写比较）。像 12345678a 这种「长串顺序数字 + 一个字母」
// 光靠长度和字符类挡不住，这里直接按片段判掉。
var weakSequences = []string{
	"0123", "1234", "2345", "3456", "4567", "5678", "6789",
	"9876", "8765", "7654", "6543", "5432", "4321", "3210",
	"abcd", "bcde", "cdef", "defg", "efgh", "qwer", "asdf", "zxcv",
}

// passwordProblem 返回口令不合规的原因（空字符串表示通过）。
// 规则：8~64 位、必须同时含字母和数字、不能是常见弱口令、不能带 1234/abcd 这类顺序片段
// 或 4 个以上连续相同字符。安装向导、首次建库、改密、新建账号四处共用。
func passwordProblem(pw string) string {
	if len(pw) < 8 {
		return "密码至少 8 位"
	}
	if len(pw) > 64 {
		return "密码最多 64 位"
	}
	hasLetter, hasDigit := false, false
	for _, c := range pw {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasLetter = true
		}
		if c >= '0' && c <= '9' {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return "密码必须同时包含字母和数字"
	}
	lower := strings.ToLower(pw)
	if weakPasswords[lower] {
		return "这个密码太常见了，换一个"
	}
	for _, s := range weakSequences {
		if strings.Contains(lower, s) {
			return "密码里不能有 1234、abcd 这类连续顺序片段"
		}
	}
	for i := 0; i+3 < len(pw); i++ {
		if pw[i] == pw[i+1] && pw[i+1] == pw[i+2] && pw[i+2] == pw[i+3] {
			return "密码里不能有 4 个及以上连续相同的字符"
		}
	}
	return ""
}

func normalizeIPToken(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ","); i >= 0 {
		s = s[:i]
	}
	s = strings.Trim(s, "\"")
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "]"); i >= 0 {
			s = s[1:i]
		}
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	if i := strings.Index(s, "%"); i >= 0 {
		s = s[:i]
	}
	return strings.Trim(strings.TrimSpace(s), "[]")
}

func privateIP(s string) bool {
	s = normalizeIPToken(s)
	ip := net.ParseIP(s)
	if ip == nil {
		return false
	}
	// 兼容 ::ffff:192.168.x.x 这种 IPv4-mapped IPv6，否则会被误判成外网。
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

func localHostName(host string) bool {
	h := strings.ToLower(normalizeIPToken(host))
	return h == "localhost" || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".home.arpa")
}

func forwardedClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); strings.TrimSpace(xff) != "" {
		for _, part := range strings.Split(xff, ",") {
			if p := strings.TrimSpace(part); p != "" {
				return p
			}
		}
	}
	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		return xr
	}
	if fw := r.Header.Get("Forwarded"); fw != "" {
		for _, seg := range strings.Split(fw, ";") {
			seg = strings.TrimSpace(seg)
			if len(seg) > 4 && strings.EqualFold(seg[:4], "for=") {
				return strings.Trim(seg[4:], "\"")
			}
		}
	}
	return ""
}

// localLANIPs 返回 NAS 当前可用的局域网 IPv4 地址（用于外网域名入口在局域网内改走直连）。
func localLANIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	skip := func(name string) bool {
		n := strings.ToLower(name)
		for _, p := range []string{"docker", "br-", "veth", "virbr", "lo"} {
			if strings.HasPrefix(n, p) || n == p {
				return true
			}
		}
		return false
	}
	rank := func(s string) int {
		switch {
		case strings.HasPrefix(s, "192.168."):
			return 0
		case strings.HasPrefix(s, "10."):
			return 1
		default:
			return 2
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || skip(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || !ip4.IsPrivate() || ip4.IsLoopback() {
				continue
			}
			s := ip4.String()
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && rank(out[j]) < rank(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// 仅用于界面提示，不参与鉴权。飞牛入口/反代可能传 X-Forwarded-For、X-Real-IP
// 或 Forwarded，且值可能带端口/引号/IPv4-mapped IPv6；旧实现解析失败时直接把
// 局域网访问误报成「外网／反向代理」。现在统一归一化解析；Host 本身是局域网
// IP/mDNS 名时优先判局域网，不再被代理头里的异常值覆盖。
func handleAccessMode(w http.ResponseWriter, r *http.Request) {
	host := normalizeIPToken(r.Host)
	client := forwardedClientIP(r)
	mode := "external"
	if privateIP(host) || localHostName(host) || privateIP(client) {
		mode = "lan"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"mode": mode, "lan_ips": localLANIPs(), "wt_port": 18446})
}

func loginPage(msg string) string {
	return `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>登录</title>
<!-- PWA：登录页也要能安装到主屏幕（浏览器只认页面里的 manifest 链接），
     相对路径在 /login 和 /app/yunxia/login 下都能正确解析。 -->
<link rel="manifest" href="manifest.webmanifest">
<link rel="apple-touch-icon" href="appicon.png">
<meta name="theme-color" content="#0b0e14">
<meta name="color-scheme" content="dark">
<meta name="mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">
<meta name="apple-mobile-web-app-title" content="云匣">
<style>html,body{margin:0;padding:0;width:100%;height:100%;overflow:hidden;overscroll-behavior:none;
background:#0b0e14;color:#e8edf5;font:14px system-ui;-webkit-text-size-adjust:100%}
body{position:fixed;inset:0;display:flex;align-items:center;justify-content:center;
box-sizing:border-box;padding:16px;touch-action:manipulation}
.card{width:374px;max-width:100%;box-sizing:border-box;padding:28px 28px 26px;background:#141a24;border:1px solid #1f2735;border-radius:14px}
h1{margin:0 0 18px;font-size:17px;font-weight:600}input{width:100%;box-sizing:border-box;padding:12px;font:inherit;font-size:16px;
margin-bottom:12px;background:#0d121a;color:#e8edf5;border:1px solid #26303f;border-radius:8px;outline:none}
input:focus{border-color:#2f6fed}
button{width:100%;padding:12px;font:inherit;font-size:16px;background:#2f6fed;color:#fff;border:0;border-radius:8px;cursor:pointer}
#e{color:#ff7b72;font-size:12px;min-height:16px;margin-bottom:8px}
@media (max-width:420px){body{padding:12px}.card{width:100%;padding:24px 20px 22px}}</style></head><body>
<div class="card"><h1>云匣 · 登录</h1><div id="e">` + msg + `</div>
<input id="u" placeholder="账号" autocomplete="username"><input id="p" type="password" placeholder="密码" autocomplete="current-password">
<button id="b">登录</button></div>
<script>
function bindSession(tok){
  return fetch('./api/session',{method:'POST',credentials:'include',
    headers:tok?{'Authorization':'Bearer '+tok}:{}}).then(function(r){return r.ok}).catch(function(){return false});
}
// 在飞牛桌面/内嵌窗口里，Set-Cookie 可能被浏览器或反代丢掉：bindSession 成功但 Cookie 实际
// 没有落下。再发一次不带 Authorization 的请求，只有服务端确实靠 Cookie 认出了会话才回首页，
// 否则退回 ?t= 令牌入口，避免「登录页→首页→登录页」无限闪屏。
function cookieReady(){
  return fetch('./api/session',{method:'POST',credentials:'include',cache:'no-store'})
    .then(function(r){return r.ok}).catch(function(){return false});
}
async function go(){
  var e=document.getElementById('e');e.textContent='';
  var b=document.getElementById('b');if(b.disabled)return;b.disabled=true;
  try{
    var r=await fetch('./login',{method:'POST',credentials:'include',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({user:u.value,pass:p.value})});
    var j=await r.json().catch(function(){return {}});
    if(r.ok&&j.ok){
      var tok=j.token||'';
      try{localStorage.setItem('fncast_token',tok);}catch(_){}
      // 登录成功后先在同一页面用 token 重新绑定一次 Cookie（反代改写 Set-Cookie 时也能兜底），
      // 再跳首页；旧做法只跳 ./?t=，一旦网关把查询串丢掉就会被 requireAuth 打回登录页。
      var bound=await bindSession(tok);
      var ok=bound&&await cookieReady();
      try{sessionStorage.removeItem('fncast_autologin_at')}catch(_){}
      location.replace(ok?'./':'./?t='+encodeURIComponent(tok));
      return;
    }
    e.textContent=r.status===429?'尝试过多，稍后再试':'账号或密码不正确';
  }catch(_){e.textContent='网络异常，请重试'}
  b.disabled=false;
}
document.getElementById('b').onclick=go;
document.addEventListener('keydown',function(ev){if(ev.key==='Enter')go()});
// 页面被服务端打回登录页时，如果本地还留着有效 token，自动重新绑定 Cookie 并回首页，
// 不让用户重新输一遍账号密码。每次自动跳转做 2 分钟节流，并且 Cookie 没落下时改走 ?t=；
// 即使内嵌窗口连查询串也丢掉，也只会稳定停在登录页，不再每 0.5 秒白屏/黑屏闪烁。
(function(){
  var tok='';try{tok=localStorage.getItem('fncast_token')||''}catch(_){}
  if(!tok)return;
  var now=Date.now(),last=0;
  try{last=Number(sessionStorage.getItem('fncast_autologin_at')||0)||0}catch(_){}
  if(last&&now-last<120000)return;
  try{sessionStorage.setItem('fncast_autologin_at',String(now))}catch(_){}
  bindSession(tok).then(function(ok){
    if(!ok)return;
    cookieReady().then(function(c){
      location.replace(c?'./':'./?t='+encodeURIComponent(tok));
    });
  });
})();
</script></body></html>`
}
