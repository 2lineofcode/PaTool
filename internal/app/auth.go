package app

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const sessionCookie = "patool_session"
const passwordRounds = 600000
const databaseName = "patool.sqlite"

var authUsername = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`)

type authStore struct {
	db        *sql.DB
	setupKey  string
	setupFile string
	mu        sync.Mutex
	attempts  int
	window    time.Time
}

func migrateDatabase(directory, target string) error {
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	legacy := filepath.Join(directory, "auth.sqlite")
	if _, err := os.Stat(legacy); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	temporary, err := os.CreateTemp(directory, ".patool-migrate-*.sqlite")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err := temporary.Close(); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", legacy)
	if err != nil {
		return err
	}
	defer db.Close()
	// Copy through SQLite so any committed transactions in a journal are included.
	if _, err := db.Exec("VACUUM INTO ?", temporary.Name()); err != nil {
		return err
	}
	if err := os.Link(temporary.Name(), target); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

func openAuth(directory string) (*authStore, error) {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(directory, 0700); err != nil {
		return nil, err
	}
	database := filepath.Join(directory, databaseName)
	if err := migrateDatabase(directory, database); err != nil {
		return nil, fmt.Errorf("migrate Patool database: %w", err)
	}
	file, err := os.OpenFile(database, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	file.Close()
	if err := os.Chmod(database, 0600); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", database)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*authStore, error) { db.Close(); return nil, err }
	if _, err = db.Exec(`PRAGMA busy_timeout=5000;
 CREATE TABLE IF NOT EXISTS account (id INTEGER PRIMARY KEY CHECK(id=1), username TEXT NOT NULL, salt BLOB NOT NULL, password_hash BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY, expires INTEGER NOT NULL);`); err != nil {
		return fail(err)
	}
	a := &authStore{db: db, setupFile: filepath.Join(directory, "setup-token")}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM account").Scan(&count); err != nil {
		return fail(err)
	}
	if count == 0 {
		data, err := os.ReadFile(a.setupFile)
		if errors.Is(err, os.ErrNotExist) {
			key := make([]byte, 32)
			if _, err = rand.Read(key); err != nil {
				return fail(err)
			}
			data = []byte(hex.EncodeToString(key) + "\n")
			f, err := os.OpenFile(a.setupFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return fail(err)
			}
			_, err = f.Write(data)
			closeErr := f.Close()
			if err != nil {
				return fail(err)
			}
			if closeErr != nil {
				return fail(closeErr)
			}
		} else if err != nil {
			return fail(err)
		}
		a.setupKey = strings.TrimSpace(string(data))
		decoded, err := hex.DecodeString(a.setupKey)
		if err != nil || len(decoded) != 32 {
			return fail(fmt.Errorf("invalid setup-token file"))
		}
	}
	return a, nil
}

func passwordHash(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, passwordRounds, 32)
}
func sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func (a *authStore) username(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || len(cookie.Value) != 64 {
		return ""
	}
	var name string
	if a.db.QueryRow("SELECT username FROM account WHERE id=1 AND EXISTS (SELECT 1 FROM sessions WHERE token_hash=? AND expires>?)", sessionHash(cookie.Value), time.Now().Unix()).Scan(&name) != nil {
		return ""
	}
	return name
}
func (a *authStore) issue(w http.ResponseWriter, r *http.Request) error {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	value := hex.EncodeToString(token)
	expires := time.Now().Add(7 * 24 * time.Hour)
	if _, err := a.db.Exec("DELETE FROM sessions WHERE expires<=?", time.Now().Unix()); err != nil {
		return err
	}
	if _, err := a.db.Exec("INSERT INTO sessions(token_hash,expires) VALUES(?,?)", sessionHash(value), expires.Unix()); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: 7 * 24 * 3600, Expires: expires})
	return nil
}
func (a *authStore) handler(w http.ResponseWriter, r *http.Request) {
	reply := func(value any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(value) }
	if r.URL.Path == "/api/auth/status" {
		var count int
		if a.db.QueryRow("SELECT count(*) FROM account").Scan(&count) != nil {
			http.Error(w, "Auth tidak tersedia.", 503)
			return
		}
		name := a.username(r)
		reply(map[string]any{"setupRequired": count == 0, "authenticated": name != "", "username": name})
		return
	}
	if r.URL.Path == "/api/auth/logout" {
		if c, err := r.Cookie(sessionCookie); err == nil {
			if _, err = a.db.Exec("DELETE FROM sessions WHERE token_hash=?", sessionHash(c.Value)); err != nil {
				http.Error(w, "Logout gagal.", 503)
				return
			}
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		reply(map[string]bool{"ok": true})
		return
	}
	changingPassword := r.URL.Path == "/api/auth/password"
	if changingPassword && a.username(r) == "" {
		http.Error(w, "Login diperlukan.", 401)
		return
	}
	// One personal account: a global limit also bounds simultaneous password hashing.
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.window) >= time.Minute {
		a.window = time.Now()
		a.attempts = 0
	}
	if a.attempts >= 10 {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Terlalu banyak percobaan. Tunggu satu menit.", 429)
		return
	}
	a.attempts++
	var input struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		SetupKey    string `json:"setupKey"`
		NewPassword string `json:"newPassword"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || (!changingPassword && !authUsername.MatchString(input.Username)) || len(input.Password) == 0 || len(input.Password) > 1024 {
		http.Error(w, "Username dan password wajib diisi. Username maksimal 64 karakter (huruf, angka, ._-); password maksimal 1024 byte.", 400)
		return
	}
	if changingPassword && (len(input.NewPassword) == 0 || len(input.NewPassword) > 1024) {
		http.Error(w, "Password baru wajib diisi, maksimal 1024 byte.", 400)
		return
	}
	if r.URL.Path == "/api/auth/setup" {
		var count int
		if a.db.QueryRow("SELECT count(*) FROM account").Scan(&count) != nil {
			http.Error(w, "Auth tidak tersedia.", 503)
			return
		}
		if count != 0 {
			http.Error(w, "Akun sudah dibuat.", 409)
			return
		}
		if a.setupKey == "" || !hmac.Equal([]byte(input.SetupKey), []byte(a.setupKey)) {
			http.Error(w, "Kunci setup salah.", 403)
			return
		}
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			http.Error(w, "Setup gagal.", 503)
			return
		}
		hash, err := passwordHash(input.Password, salt)
		if err != nil {
			http.Error(w, "Setup gagal.", 503)
			return
		}
		if _, err = a.db.Exec("INSERT INTO account(id,username,salt,password_hash) VALUES(1,?,?,?)", input.Username, salt, hash); err != nil {
			http.Error(w, "Setup gagal.", 503)
			return
		}
		a.setupKey = ""
		_ = os.Remove(a.setupFile)
	} else {
		var name string
		var salt, hash []byte
		err := a.db.QueryRow("SELECT username,salt,password_hash FROM account WHERE id=1").Scan(&name, &salt, &hash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Auth tidak tersedia.", 503)
			return
		}
		candidate, hashErr := passwordHash(input.Password, salt)
		if err != nil || hashErr != nil || !hmac.Equal(candidate, hash) || (!changingPassword && !hmac.Equal([]byte(input.Username), []byte(name))) {
			http.Error(w, "Username atau password salah.", 401)
			return
		}
		if changingPassword {
			salt = make([]byte, 16)
			if _, err = rand.Read(salt); err != nil {
				http.Error(w, "Ganti password gagal.", 503)
				return
			}
			newHash, err := passwordHash(input.NewPassword, salt)
			if err != nil {
				http.Error(w, "Ganti password gagal.", 503)
				return
			}
			tx, err := a.db.Begin()
			if err != nil {
				http.Error(w, "Ganti password gagal.", 503)
				return
			}
			defer tx.Rollback()
			result, err := tx.Exec("UPDATE account SET salt=?,password_hash=? WHERE id=1 AND password_hash=?", salt, newHash, hash)
			if err != nil {
				http.Error(w, "Ganti password gagal.", 503)
				return
			}
			count, err := result.RowsAffected()
			if err != nil || count != 1 {
				http.Error(w, "Password sudah berubah. Coba lagi.", 409)
				return
			}
			cookie, _ := r.Cookie(sessionCookie)
			if _, err = tx.Exec("DELETE FROM sessions WHERE token_hash<>?", sessionHash(cookie.Value)); err != nil {
				http.Error(w, "Ganti password gagal.", 503)
				return
			}
			if tx.Commit() != nil {
				http.Error(w, "Ganti password gagal.", 503)
				return
			}
			reply(map[string]bool{"ok": true})
			return
		}
	}
	if a.issue(w, r) != nil {
		http.Error(w, "Sesi gagal dibuat. Coba login kembali.", 503)
		return
	}
	reply(map[string]bool{"ok": true})
}
func (a *authStore) protect(next http.Handler) http.Handler {
	authMux := http.NewServeMux()
	authMux.HandleFunc("GET /api/auth/status", a.handler)
	for _, route := range []string{"setup", "login", "logout", "password"} {
		authMux.HandleFunc("POST /api/auth/"+route, a.handler)
	}
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Add("Vary", "Cookie")
			if strings.HasPrefix(r.URL.Path, "/api/auth/") {
				authMux.ServeHTTP(w, r)
				return
			}
			if a.username(r) == "" {
				http.Error(w, "Login diperlukan.", 401)
				return
			}
		}
		next.ServeHTTP(w, r)
	}))
}

// NewAuthenticatedServer fails closed when persistent auth cannot be opened.
func NewAuthenticatedServer(dist fs.FS, directory string) (*http.Server, error) {
	a, err := openAuth(directory)
	if err != nil {
		return nil, err
	}
	history := &jobHistory{a.db}
	if err := history.init(); err != nil {
		a.db.Close()
		return nil, err
	}
	if err := (workflowStore{db: a.db}).init(); err != nil {
		a.db.Close()
		return nil, err
	}
	subtitle := newSubtitleJobs("/host/disk", "http://whisper:9000", "http://subtitles:9001")
	if err := subtitle.restore(history); err != nil {
		a.db.Close()
		return nil, err
	}
	mux := http.NewServeMux()
	if err := (todoStore{a.db}).register(mux); err != nil {
		a.db.Close()
		return nil, err
	}
	server := newServer(dist, history, "/job-logs", subtitle)
	terminal := loadHostTerminal()
	mux.HandleFunc("GET /api/settings/environment", settingsEnvironment)
	mux.HandleFunc("GET /api/gpu/snapshot", gpuSnapshot)
	mux.HandleFunc("GET /api/terminal", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"available": terminal.allows(r)})
	})
	mux.HandleFunc("GET /api/terminal/connect", func(w http.ResponseWriter, r *http.Request) {
		terminal.connect(w, r, func() bool { return a.username(r) != "" })
	})
	mux.Handle("/", server.Handler)
	server.Handler = a.protect(mux)
	server.RegisterOnShutdown(func() { a.db.Close() })
	return server, nil
}
