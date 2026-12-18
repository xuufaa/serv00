package guestbook

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/xuufaa/serv00/internal/db"
)

func newTestServer(t *testing.T) *Server {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Migrate(); err != nil {
		t.Fatal(err)
	}
	return &Server{DB: store, AdminKey: "test-admin-secret", HostName: "测试主机", MediaDir: t.TempDir()}
}

func TestNoReplyThreadDoesNotCreateAccount(t *testing.T) {
	s := newTestServer(t)
	body := []byte(`{"title":"标题","nickname":"访客","content":"这是留言","need_reply":false,"lang":"zh-CN"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/threads", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var count int
	if err := s.DB.SQL.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("no-reply submission created %d accounts", count)
	}
}

func TestHomepageRendersPersonalSiteAndGuestbookInChinese(t *testing.T) {
	s := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, content := range [][]byte{
		[]byte(`<html lang="zh-CN">`),
		[]byte("法律人 / 博客作者"),
		[]byte("law.xuufaa.com"),
		[]byte("github.com/xuufaa"),
		[]byte("个人网站"),
		[]byte(`href="/guestbook.html"`),
		[]byte("测试主机"),
	} {
		if !bytes.Contains(rec.Body.Bytes(), content) {
			t.Errorf("homepage missing %q", content)
		}
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("Go 驱动")) {
		t.Fatal("implementation language should not appear as homepage copy")
	}
}

func TestBasePathIsAppliedToPageLinksAndAssets(t *testing.T) {
	s := newTestServer(t)
	s.BasePath = "/guestbook"
	pages := []struct {
		path string
		link string
	}{
		{path: "/", link: `href="/guestbook/guestbook.html"`},
		{path: "/guestbook.html", link: `href="/guestbook/"`},
		{path: "/reply.html", link: `href="/guestbook/"`},
		{path: "/admin.html"},
	}
	for _, page := range pages {
		req := httptest.NewRequest(http.MethodGet, page.path, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", page.path, rec.Code, rec.Body.String())
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte(`data-base-path="/guestbook"`)) {
			t.Errorf("GET %s missing base path", page.path)
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte(`/guestbook/static/app.js`)) {
			t.Errorf("GET %s did not prefix its script URL", page.path)
		}
		if page.path != "/" && !bytes.Contains(rec.Body.Bytes(), []byte(`/guestbook/static/app.css`)) {
			t.Errorf("GET %s did not prefix its stylesheet URL", page.path)
		}
		if page.link != "" && !bytes.Contains(rec.Body.Bytes(), []byte(page.link)) {
			t.Errorf("GET %s missing prefixed internal link %q", page.path, page.link)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/static/app.js", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if !bytes.Contains(rec.Body.Bytes(), []byte("const appPath=")) ||
		!bytes.Contains(rec.Body.Bytes(), []byte("fetch(appPath('/api/threads'),")) {
		t.Fatal("frontend API requests do not use the configured base path")
	}
}

func TestNormalizeBasePath(t *testing.T) {
	tests := []struct {
		input string
		want  string
		valid bool
	}{
		{input: "", want: "", valid: true},
		{input: "/", want: "", valid: true},
		{input: "/guestbook/", want: "/guestbook", valid: true},
		{input: "guestbook", valid: false},
		{input: "//guestbook", valid: false},
		{input: "/guestbook//", valid: false},
		{input: "/guestbook/../admin", valid: false},
		{input: "/guestbook?next=admin", valid: false},
	}
	for _, test := range tests {
		got, err := NormalizeBasePath(test.input)
		if test.valid && err != nil {
			t.Errorf("NormalizeBasePath(%q) error=%v", test.input, err)
		}
		if !test.valid && err == nil {
			t.Errorf("NormalizeBasePath(%q) unexpectedly succeeded", test.input)
		}
		if test.valid && got != test.want {
			t.Errorf("NormalizeBasePath(%q)=%q, want %q", test.input, got, test.want)
		}
	}
}

func TestTrustedProxyClientIP(t *testing.T) {
	s := newTestServer(t)
	s.TrustProxy = true
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:2404"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := s.clientIP(req); got != "203.0.113.9" {
		t.Fatalf("clientIP()=%q, want forwarded client IP", got)
	}
	req.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := s.clientIP(req); got != "127.0.0.1" {
		t.Fatalf("clientIP()=%q, want socket peer for invalid forwarded IP", got)
	}
}

func TestReplyThreadCreatesAccountAndLogin(t *testing.T) {
	s := newTestServer(t)
	s.BasePath = "/guestbook"
	body := []byte(`{"title":"标题","nickname":"访客","content":"请回复","need_reply":true,"username":"hello123","password":"12345678","lang":"zh-CN"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/threads", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit status=%d body=%s", rec.Code, rec.Body.String())
	}
	login := []byte(`{"username":"hello123","password":"12345678"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(login))
	req.Header.Set("X-Forwarded-Proto", "https")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login response did not set a session cookie")
	}
	cookie := cookies[0]
	if cookie.Path != "/guestbook/" {
		t.Fatalf("session cookie path=%q, want /guestbook/", cookie.Path)
	}
	if !cookie.Secure {
		t.Fatal("HTTPS proxy login did not set a Secure session cookie")
	}
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated lookup status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDuplicateUsernameReturnsSuggestion(t *testing.T) {
	s := newTestServer(t)
	if _, err := s.DB.SQL.Exec(`INSERT INTO accounts(username,password_hash) VALUES(?,?)`, "taken", "not-a-password-hash"); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"title":"标题","nickname":"访客","content":"请回复","need_reply":true,"username":"taken","password":"12345678","lang":"zh-CN"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/threads", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"suggested_username"`)) {
		t.Fatalf("missing username suggestion: %s", rec.Body.String())
	}
}
