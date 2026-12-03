package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func authRequest(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}
func TestAuthLifecycle(t *testing.T) {
	dir := t.TempDir()
	a, err := openAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { a.db.Close() }()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("private")) })
	h := a.protect(next)
	if got := authRequest(h, "GET", "/api/files?path=.", "", nil); got.Code != 401 {
		t.Fatal(got.Code)
	}
	for _, route := range []string{"/api/files/metadata?path=video.mp4", "/api/compress", "/api/kiyo", "/api/files/download?path=a.mp4", "/api/files/stream?path=a.mp4", "/api/files/text?path=job.json", "/api/metrics"} {
		if got := authRequest(h, "GET", route, "", nil); got.Code != 401 {
			t.Fatal(route, got.Code)
		}
	}
	status := authRequest(h, "GET", "/api/auth/status", "", nil)
	if !strings.Contains(status.Body.String(), `"setupRequired":true`) {
		t.Fatal(status.Body.String())
	}
	key, err := os.ReadFile(filepath.Join(dir, "setup-token"))
	if err != nil {
		t.Fatal(err)
	}
	body := func(key, password string) string {
		b, _ := json.Marshal(map[string]string{"username": "personal", "password": password, "setupKey": strings.TrimSpace(key)})
		return string(b)
	}
	if got := authRequest(h, "POST", "/api/auth/setup", body("wrong", "a long test password"), nil); got.Code != 403 {
		t.Fatal(got.Code)
	}
	if got := authRequest(h, "POST", "/api/auth/setup", body(string(key), ""), nil); got.Code != 400 {
		t.Fatal(got.Code)
	}
	req := httptest.NewRequest("POST", "/api/auth/setup", strings.NewReader(body(string(key), "a long test password")))
	req.Header.Set("Origin", "http://evil.example")
	cross := httptest.NewRecorder()
	h.ServeHTTP(cross, req)
	if cross.Code != 403 {
		t.Fatal(cross.Code)
	}
	setup := authRequest(h, "POST", "/api/auth/setup", body(string(key), "a long test password"), nil)
	if setup.Code != 200 {
		t.Fatal(setup.Code, setup.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "setup-token")); !os.IsNotExist(err) {
		t.Fatal("setup key remains", err)
	}
	cookie := setup.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 7*24*3600 {
		t.Fatal("insecure cookie")
	}
	if got := authRequest(h, "GET", "/api/files", "", cookie); got.Code != 200 {
		t.Fatal(got.Code)
	}
	if got := authRequest(h, "POST", "/api/auth/setup", body(string(key), "a long test password"), nil); got.Code != 409 {
		t.Fatal(got.Code)
	}
	var salt, hash []byte
	if err = a.db.QueryRow("SELECT salt,password_hash FROM account").Scan(&salt, &hash); err != nil || len(salt) != 16 || len(hash) != 32 || strings.Contains(string(hash), "test password") {
		t.Fatal("password not hashed", err)
	}
	var stored string
	if err = a.db.QueryRow("SELECT token_hash FROM sessions").Scan(&stored); err != nil || stored == cookie.Value {
		t.Fatal("session not hashed", err)
	}
	for _, name := range []string{databaseName, "."} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("insecure permissions", name, err)
		}
	}
	a.db.Close()
	a, err = openAuth(dir)
	if err != nil {
		t.Fatal(err)
	}
	h = a.protect(next)
	if got := authRequest(h, "GET", "/api/files", "", cookie); got.Code != 200 {
		t.Fatal("session not persistent", got.Code)
	}
	if got := authRequest(h, "POST", "/api/auth/logout", "", cookie); got.Code != 200 {
		t.Fatal(got.Code)
	}
	if got := authRequest(h, "GET", "/api/files", "", cookie); got.Code != 401 {
		t.Fatal("logout did not revoke")
	}
	if got := authRequest(h, "POST", "/api/auth/login", body("", "wrong password here"), nil); got.Code != 401 {
		t.Fatal(got.Code)
	}
	login := authRequest(h, "POST", "/api/auth/login", body("", "a long test password"), nil)
	if login.Code != 200 {
		t.Fatal(login.Code, login.Body.String())
	}
	cookie = login.Result().Cookies()[0]
	if _, err = a.db.Exec("UPDATE sessions SET expires=?", time.Now().Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if got := authRequest(h, "GET", "/api/files", "", cookie); got.Code != 401 {
		t.Fatal("expired cookie accepted")
	}
	a.mu.Lock()
	a.attempts = 10
	a.window = time.Now()
	a.mu.Unlock()
	if got := authRequest(h, "POST", "/api/auth/login", body("", "a long test password"), nil); got.Code != 429 {
		t.Fatal("no rate limit", got.Code)
	}
}

func TestSingleCharacterCredentials(t *testing.T) {
	a, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	data, _ := json.Marshal(map[string]string{"username": "1", "password": "1", "setupKey": a.setupKey})
	setup := authRequest(h, "POST", "/api/auth/setup", string(data), nil)
	if setup.Code != 200 {
		t.Fatal(setup.Code, setup.Body.String())
	}
	login := authRequest(h, "POST", "/api/auth/login", `{"username":"1","password":"1"}`, nil)
	if login.Code != 200 {
		t.Fatal(login.Code, login.Body.String())
	}
	if got := authRequest(h, "GET", "/api/files", "", login.Result().Cookies()[0]); got.Code != 200 {
		t.Fatal(got.Code)
	}
	for _, body := range []string{`{"username":"","password":"1"}`, `{"username":"1","password":""}`} {
		if got := authRequest(h, "POST", "/api/auth/login", body, nil); got.Code != 400 {
			t.Fatal(got.Code)
		}
	}
}

func TestChangePassword(t *testing.T) {
	a, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	body, _ := json.Marshal(map[string]string{"username": "1", "password": "1", "setupKey": a.setupKey})
	setup := authRequest(h, "POST", "/api/auth/setup", string(body), nil)
	if setup.Code != 200 {
		t.Fatal(setup.Code, setup.Body.String())
	}
	cookie := setup.Result().Cookies()[0]
	other := authRequest(h, "POST", "/api/auth/login", `{"username":"1","password":"1"}`, nil).Result().Cookies()[0]
	if got := authRequest(h, "POST", "/api/auth/password", `{"password":"1","newPassword":"2"}`, nil); got.Code != 401 {
		t.Fatal(got.Code)
	}
	req := httptest.NewRequest("POST", "/api/auth/password", strings.NewReader(`{"password":"1","newPassword":"2"}`))
	req.AddCookie(cookie)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	cross := httptest.NewRecorder()
	h.ServeHTTP(cross, req)
	if cross.Code != 403 {
		t.Fatal(cross.Code)
	}
	for _, tc := range []struct {
		body string
		code int
	}{{`{"password":"wrong","newPassword":"2"}`, 401}, {`{"password":"1","newPassword":""}`, 400}, {`{"password":"1","newPassword":"2"}`, 200}} {
		got := authRequest(h, "POST", "/api/auth/password", tc.body, cookie)
		if got.Code != tc.code {
			t.Fatal(got.Code, got.Body.String())
		}
	}
	if got := authRequest(h, "GET", "/api/files", "", cookie); got.Code != 200 {
		t.Fatal("current session revoked", got.Code)
	}
	if got := authRequest(h, "GET", "/api/files", "", other); got.Code != 401 {
		t.Fatal("other session retained", got.Code)
	}
	if got := authRequest(h, "POST", "/api/auth/login", `{"username":"1","password":"1"}`, nil); got.Code != 401 {
		t.Fatal("old password accepted", got.Code)
	}
	if got := authRequest(h, "POST", "/api/auth/login", `{"username":"1","password":"2"}`, nil); got.Code != 200 {
		t.Fatal("new password rejected", got.Code)
	}
}
