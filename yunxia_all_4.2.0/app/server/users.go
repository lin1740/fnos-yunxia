package main

// 用户与权限管理（仅 admin 可调用）
// 角色：admin 全权；viewer 只能看画面，不能操控、不能终端/文件

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

func roleOf(r *http.Request) string {
	if s, ok := getSession(r); ok {
		return s.Role
	}
	return ""
}

func needAdmin(w http.ResponseWriter, r *http.Request) bool {
	if roleOf(r) != "admin" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"ok":false,"reason":"administrator required"}`))
		return false
	}
	return true
}

// GET /api/users 列出账号（不含口令）
func handleUsers(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	db := loadUsers()
	type item struct {
		Name       string `json:"name"`
		Role       string `json:"role"`
		MustChange bool   `json:"must_change"`
	}
	out := make([]item, 0, len(db.Users))
	for _, u := range db.Users {
		out = append(out, item{u.Name, u.Role, u.MustChange})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "users": out})
}

// POST /api/users 新建账号：name, pass, role
func handleUserCreate(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	var in struct {
		Name string `json:"name"`
		Pass string `json:"pass"`
		Role string `json:"role"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !validUsername(in.Name) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(400)
		w.Write([]byte(`{"ok":false,"reason":"账号 3-32 位，只能用字母、数字、下划线、点和短横线"}`))
		return
	}
	if bad := passwordProblem(in.Pass); bad != "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(400)
		w.Write([]byte(`{"ok":false,"reason":"` + bad + `"}`))
		return
	}
	if in.Role != "admin" && in.Role != "viewer" {
		in.Role = "viewer"
	}
	db := loadUsers()
	if _, exists := findUser(db, in.Name); exists {
		w.WriteHeader(409)
		w.Write([]byte(`{"ok":false,"reason":"账号已存在"}`))
		return
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	db.Users = append(db.Users, User{
		Name: in.Name, Salt: hex.EncodeToString(salt),
		Hash: hex.EncodeToString(pbkdf2(in.Pass, salt, iterCount)),
		Iter: iterCount, Role: in.Role, MustChange: true,
	})
	saveUsers(db)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write([]byte(`{"ok":true}`))
}

// POST /api/users/delete?name=xxx
func handleUserDelete(w http.ResponseWriter, r *http.Request) {
	if !needAdmin(w, r) {
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		if b, err := url.ParseQuery(r.URL.RawQuery); err == nil {
			name = b.Get("name")
		}
	}
	if name == "" || name == defUser {
		w.WriteHeader(400)
		w.Write([]byte(`{"ok":false,"reason":"不能删除默认管理员"}`))
		return
	}
	// 4.0.0：向导里可以把管理员改名（不一定还叫 admin），
	// 只认 defUser 的话「删掉自己」能过，删完就再也登不进来了。
	if s, ok := getSession(r); ok && s.User == name {
		w.WriteHeader(400)
		w.Write([]byte(`{"ok":false,"reason":"不能删除当前登录的账号"}`))
		return
	}
	db := loadUsers()
	out := db.Users[:0]
	for _, u := range db.Users {
		if u.Name != name {
			out = append(out, u)
		}
	}
	db.Users = out
	saveUsers(db)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write([]byte(`{"ok":true}`))
}
