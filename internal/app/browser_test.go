package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestBrowserProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/websockify" || r.URL.RawQuery != "test=1" {
			t.Errorf("wrong target: %s", r.URL)
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials leaked")
		}
		w.Header().Set("Set-Cookie", "upstream=bad")
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\nhello")
			rw.Flush()
			return
		}
		w.Write([]byte("browser"))
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	proxy := httptest.NewServer(browserHandler(target))
	defer proxy.Close()
	for _, websocket := range []bool{false, true} {
		req, _ := http.NewRequest("GET", proxy.URL+"/api/browser/websockify?test=1", nil)
		req.Header.Set("Cookie", "patool_session=secret")
		req.Header.Set("Authorization", "secret")
		req.Header.Set("Origin", proxy.URL)
		if websocket {
			req.Header.Set("Connection", "Upgrade")
			req.Header.Set("Upgrade", "websocket")
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if websocket {
			if response.StatusCode != 101 {
				t.Fatal(response.StatusCode)
			}
			data := make([]byte, 5)
			if _, err := io.ReadFull(response.Body, data); err != nil || string(data) != "hello" {
				t.Fatalf("upgrade failed: %s %v", data, err)
			}
		} else if response.StatusCode != 200 || response.Header.Get("Set-Cookie") != "" {
			t.Fatal("invalid proxy response")
		}
		response.Body.Close()
	}
	req := httptest.NewRequest("GET", "http://patool/api/browser/", nil)
	req.Header.Set("Origin", "http://evil.invalid")
	response := httptest.NewRecorder()
	browserHandler(target).ServeHTTP(response, req)
	if response.Code != 403 {
		t.Fatal("cross origin allowed")
	}
	auth, err := openAuth(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer auth.db.Close()
	response = httptest.NewRecorder()
	auth.protect(browserHandler(target)).ServeHTTP(response, httptest.NewRequest("GET", "http://patool/api/browser/", nil))
	if response.Code != 401 {
		t.Fatal("unauthenticated browser access allowed")
	}
}
