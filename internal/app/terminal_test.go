package app

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

func TestHostTerminalAccess(t *testing.T) {
	terminal := &hostTerminal{tailscaleIPs: []netip.Addr{
		netip.MustParseAddr("100.100.20.30"), netip.MustParseAddr("100.100.20.31"),
	}}
	for _, tc := range []struct {
		peer string
		host string
		want bool
	}{
		{"100.101.20.40:50000", "100.100.20.30:8081", true},
		{"100.101.20.40:50000", "100.100.20.31", true},
		{"[::ffff:100.101.20.40]:50000", "100.100.20.30:8081", true},
		{"192.168.50.1:50000", "100.100.20.30:8081", false},
		{"100.101.20.40:50000", "192.168.50.20:8081", false},
	} {
		r := httptest.NewRequest("GET", "/api/terminal", nil)
		r.RemoteAddr, r.Host = tc.peer, tc.host
		r.Header.Set("X-Forwarded-For", "100.101.20.40")
		if terminal.allows(r) != tc.want {
			t.Errorf("peer %s and host %s: want %v", tc.peer, tc.host, tc.want)
		}
	}
	var disabled *hostTerminal
	if disabled.allows(httptest.NewRequest("GET", "/api/terminal", nil)) {
		t.Fatal("terminal must be disabled without configuration")
	}
}

func TestHostTerminalSSHSession(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	config := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if meta.User() == "operator" && string(password) == "fixture-password" {
			return nil, nil
		}
		return nil, io.ErrUnexpectedEOF
	}}
	config.AddHostKey(signer)
	alternative, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	alternativeSigner, err := ssh.NewSignerFromKey(alternative)
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(alternativeSigner)
	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		conn, channels, requests, err := ssh.NewServerConn(raw, config)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		incoming, ok := <-channels
		if !ok {
			return
		}
		channel, events, err := incoming.Accept()
		if err != nil {
			return
		}
		defer channel.Close()
		for event := range events {
			switch event.Type {
			case "pty-req":
				event.Reply(true, nil)
			case "shell":
				event.Reply(true, nil)
				_, _ = io.Copy(channel, channel)
				return
			default:
				event.Reply(false, nil)
			}
		}
	}()

	terminal := &hostTerminal{
		tailscaleIPs: []netip.Addr{netip.MustParseAddr("100.100.20.30")},
		address:      listener.Addr().String(),
		username:     "operator",
		hostKey:      signer.PublicKey(),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "100.101.20.40:12345"
		terminal.connect(w, r, func() bool { return true })
	}))
	defer srv.Close()
	dialer := websocket.Dialer{HandshakeTimeout: time.Second}
	connect := func(origin string) (*websocket.Conn, *http.Response, error) {
		return dialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{
			"Host": {"100.100.20.30:8081"}, "Origin": {origin},
		})
	}
	if ws, response, err := connect("http://untrusted.example"); err == nil || response == nil || response.StatusCode != http.StatusForbidden {
		if ws != nil {
			ws.Close()
		}
		t.Fatalf("foreign Origin: response %v, error %v", response, err)
	}
	const origin = "http://100.100.20.30:8081"
	ws, _, err := connect(origin)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := ws.WriteJSON(terminalMessage{Password: "fixture-password", Rows: 24, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	if _, reply, err := ws.ReadMessage(); err != nil || string(reply) != "connected" {
		t.Fatalf("SSH setup: %q, %v", reply, err)
	}
	second, _, err := connect(origin)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	_ = second.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, reply, err := second.ReadMessage(); err != nil || string(reply) != "Sesi terminal sudah aktif." {
		t.Fatalf("second session: %q, %v", reply, err)
	}
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if kind, reply, err := ws.ReadMessage(); err != nil || kind != websocket.BinaryMessage || string(reply) != "hello" {
		t.Fatalf("SSH echo: %q, %v", reply, err)
	}
}
