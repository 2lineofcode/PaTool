package app

import (
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

var tailscaleIPv4 = netip.MustParsePrefix("100.64.0.0/10")

type hostTerminal struct {
	tailscaleIPs []netip.Addr
	address      string
	username     string
	hostKey      ssh.PublicKey
	active       atomic.Bool
}

func loadHostTerminal() *hostTerminal {
	var ips []netip.Addr
	for value := range strings.SplitSeq(os.Getenv("PATOOL_TERMINAL_TAILSCALE_IP"), ",") {
		ip, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || !tailscaleIPv4.Contains(ip) {
			return nil
		}
		ips = append(ips, ip)
	}
	address := os.Getenv("PATOOL_TERMINAL_SSH_ADDRESS")
	if host, port, err := net.SplitHostPort(address); err != nil || host == "" || port == "" {
		return nil
	}
	username := strings.TrimSpace(os.Getenv("PATOOL_TERMINAL_SSH_USER"))
	if username == "" || username == "root" {
		return nil
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(os.Getenv("PATOOL_TERMINAL_SSH_HOST_KEY")))
	if err != nil {
		return nil
	}
	return &hostTerminal{tailscaleIPs: ips, address: address, username: username, hostKey: key}
}

func (t *hostTerminal) allows(r *http.Request) bool {
	if t == nil {
		return false
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !tailscaleIPv4.Contains(peer.Addr().Unmap()) {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && slices.Contains(t.tailscaleIPs, ip)
}

type terminalMessage struct {
	Password string `json:"password"`
	Rows     int    `json:"rows"`
	Cols     int    `json:"cols"`
}

func (m terminalMessage) validSize() bool {
	return m.Rows >= 1 && m.Rows <= 300 && m.Cols >= 1 && m.Cols <= 500
}

type terminalOutput struct {
	mu sync.Mutex
	ws *websocket.Conn
}

func (o *terminalOutput) send(kind int, data []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	_ = o.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := o.ws.WriteMessage(kind, data)
	if err != nil {
		o.ws.Close()
	}
	return err
}

func (o *terminalOutput) Write(data []byte) (int, error) {
	if err := o.send(websocket.BinaryMessage, data); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (t *hostTerminal) connect(w http.ResponseWriter, r *http.Request, authenticated func() bool) {
	if !t.allows(r) {
		http.Error(w, "Terminal tersedia melalui alamat Tailscale yang dikonfigurasi.", http.StatusForbidden)
		return
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
		return r.Header.Get("Origin") == scheme+r.Host
	}}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	output := &terminalOutput{ws: ws}
	if !t.active.CompareAndSwap(false, true) {
		output.send(websocket.TextMessage, []byte("Sesi terminal sudah aktif."))
		return
	}
	defer t.active.Store(false)

	ws.SetReadLimit(64 << 10)
	_ = ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	var login terminalMessage
	if ws.ReadJSON(&login) != nil || !login.validSize() || login.Password == "" || len(login.Password) > 1024 {
		output.send(websocket.TextMessage, []byte("Login SSH tidak valid."))
		return
	}
	raw, err := net.DialTimeout("tcp", t.address, 5*time.Second)
	if err != nil {
		output.send(websocket.TextMessage, []byte("Host SSH tidak bisa dihubungi."))
		return
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
	hostKeyAlgorithms := []string{t.hostKey.Type()}
	switch t.hostKey.Type() {
	case ssh.KeyAlgoRSA:
		hostKeyAlgorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	case ssh.CertAlgoRSAv01:
		hostKeyAlgorithms = []string{ssh.CertAlgoRSASHA512v01, ssh.CertAlgoRSASHA256v01}
	}
	conn, channels, requests, err := ssh.NewClientConn(raw, t.address, &ssh.ClientConfig{
		User: t.username, Auth: []ssh.AuthMethod{ssh.Password(login.Password)},
		HostKeyAlgorithms: hostKeyAlgorithms, HostKeyCallback: ssh.FixedHostKey(t.hostKey),
	})
	login.Password = ""
	if err != nil {
		output.send(websocket.TextMessage, []byte("Login SSH gagal. Periksa kata sandi dan konfigurasi host."))
		return
	}
	client := ssh.NewClient(conn, channels, requests)
	defer client.Close()
	if !authenticated() {
		return
	}
	session, err := client.NewSession()
	if err != nil {
		output.send(websocket.TextMessage, []byte("Sesi SSH tidak bisa dibuka."))
		return
	}
	defer session.Close()
	stdin, err := session.StdinPipe()
	if err != nil {
		return
	}
	session.Stdout, session.Stderr = output, output
	if session.RequestPty("xterm-256color", login.Rows, login.Cols, nil) != nil || session.Shell() != nil {
		output.send(websocket.TextMessage, []byte("Shell SSH tidak bisa dimulai."))
		return
	}
	_ = raw.SetDeadline(time.Time{})
	if output.send(websocket.TextMessage, []byte("connected")) != nil {
		return
	}

	_ = ws.SetReadDeadline(time.Now().Add(30 * time.Second))
	var lastPong atomic.Int64
	lastPong.Store(time.Now().Unix())
	ws.SetPongHandler(func(string) error {
		lastPong.Store(time.Now().Unix())
		return ws.SetReadDeadline(time.Now().Add(30 * time.Second))
	})
	done := make(chan struct{})
	defer close(done)
	go func() {
		_ = session.Wait()
		ws.Close()
	}()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				now := time.Now()
				if now.Unix()-lastPong.Load() >= 30 || !authenticated() || ws.WriteControl(websocket.PingMessage, nil, now.Add(time.Second)) != nil {
					ws.Close()
					raw.Close()
					return
				}
			}
		}
	}()
	for {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		switch kind {
		case websocket.BinaryMessage:
			if _, err := stdin.Write(data); err != nil {
				return
			}
		case websocket.TextMessage:
			var size terminalMessage
			if json.Unmarshal(data, &size) == nil && size.validSize() {
				if session.WindowChange(size.Rows, size.Cols) != nil {
					return
				}
			}
		}
	}
}
