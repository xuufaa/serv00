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

func TestReplyThreadCreatesAccountAndLogin(t *testing.T) {
	s := newTestServer(t)
	body := []byte(`{"title":"标题","nickname":"访客","content":"请回复","need_reply":true,"username":"hello123","password":"12345678","lang":"zh-CN"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/threads", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit status=%d body=%s", rec.Code, rec.Body.String())
	}
	login := []byte(`{"username":"hello123","password":"12345678"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(login))
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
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
