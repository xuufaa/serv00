package guestbook

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/xuufaa/serv00/internal/auth"
	"github.com/xuufaa/serv00/internal/db"
	webassets "github.com/xuufaa/serv00/web"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9]{2,9}$`)

type Server struct {
	DB         *db.Store
	AdminKey   string
	HostName   string
	MediaDir   string
	BasePath   string
	TrustProxy bool
}

func (s *Server) Migrate() error { return s.DB.Migrate() }

func NormalizeBasePath(path string) (string, error) {
	if path == "" || path == "/" {
		return "", nil
	}
	if !strings.HasPrefix(path, "/") {
		return "", errors.New("BASE_PATH must start with a slash")
	}
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		return "", errors.New("BASE_PATH must be a single absolute path")
	}
	for _, segment := range strings.Split(path[1:], "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", errors.New("BASE_PATH must contain non-empty path segments")
		}
		for _, r := range segment {
			if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
				!(r >= '0' && r <= '9') && r != '-' && r != '_' && r != '.' && r != '~' {
				return "", errors.New("BASE_PATH contains unsupported characters")
			}
		}
	}
	return path, nil
}

type pageTemplateData struct {
	HostName string
	BasePath string
}

func (s *Server) pageData() pageTemplateData {
	return pageTemplateData{HostName: s.HostName, BasePath: s.BasePath}
}

func (s *Server) sessionCookiePath() string {
	if s.BasePath == "" {
		return "/"
	}
	return s.BasePath + "/"
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/static/", http.FileServer(http.FS(webassets.Files)))
	if s.MediaDir != "" {
		mux.Handle("/mp3/", http.StripPrefix("/mp3/", http.FileServer(http.Dir(s.MediaDir+"/mp3"))))
		mux.Handle("/mp4/", http.StripPrefix("/mp4/", http.FileServer(http.Dir(s.MediaDir+"/mp4"))))
	}
	mux.HandleFunc("/", s.route)
	return s.securityHeaders(mux)
}

func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/", "/index.html":
		s.render(w, "index.html", s.pageData())
	case "/guestbook.html":
		s.render(w, "guestbook.html", s.pageData())
	case "/reply.html":
		s.render(w, "reply.html", s.pageData())
	case "/admin.html":
		s.render(w, "admin.html", s.pageData())
	case "/api/threads", "/api/guestbook":
		s.threads(w, r)
	case "/api/login":
		s.login(w, r)
	case "/api/me":
		s.me(w, r)
	case "/api/logout":
		s.logout(w, r)
	case "/api/admin/threads":
		s.adminThreads(w, r)
	default:
		if strings.HasPrefix(r.URL.Path, "/api/admin/threads/") {
			s.adminReply(w, r)
			return
		}
		http.NotFound(w, r)
	}
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	t, err := template.ParseFS(webassets.Files, "templates/"+name)
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, data); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		respond(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Invalid request"})
		return false
	}
	return true
}

func (s *Server) clientIP(r *http.Request) string {
	if s.TrustProxy {
		forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0])
		if ip := net.ParseIP(forwarded); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) ipHash(r *http.Request) string {
	sum := sha256.Sum256([]byte(s.AdminKey + "|" + s.clientIP(r)))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

type threadRequest struct {
	Title     string `json:"title"`
	Nickname  string `json:"nickname"`
	Email     string `json:"email"`
	Content   string `json:"content"`
	Lang      string `json:"lang"`
	NeedReply bool   `json:"need_reply"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

func (s *Server) threads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"})
		return
	}
	var req threadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Nickname = strings.TrimSpace(req.Nickname)
	req.Email = strings.TrimSpace(req.Email)
	req.Content = strings.TrimSpace(req.Content)
	if req.Title == "" || req.Nickname == "" || len(req.Content) < 2 || len(req.Content) > 1000 {
		respond(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请完整填写标题、称呼和留言内容"})
		return
	}
	if req.Lang != "zh-CN" && req.Lang != "zh-TW" && req.Lang != "en" {
		req.Lang = "zh-CN"
	}

	tx, err := s.DB.SQL.Begin()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
		return
	}
	defer tx.Rollback()

	var accountID int64
	var credentials any
	threadID, err := randomHex(8)
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
		return
	}
	threadID = "GB-" + strings.ToUpper(threadID)

	if req.NeedReply {
		if !usernamePattern.MatchString(req.Username) {
			respond(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "账号名需为 2～9 位英文或数字"})
			return
		}
		if len(req.Password) < 8 || len(req.Password) > 16 {
			respond(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "密码长度需为 8～16 位"})
			return
		}
		if req.Email != "" {
			address, err := mail.ParseAddress(req.Email)
			if err != nil || address.Address != req.Email {
				respond(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "邮箱格式不正确"})
				return
			}
		}
		var exists int
		err = tx.QueryRow(`SELECT COUNT(*) FROM accounts WHERE username = ? COLLATE NOCASE`, req.Username).Scan(&exists)
		if err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
			return
		}
		if exists > 0 {
			suggestion, err := s.usernameSuggestion(tx, req.Username)
			if err != nil {
				respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
				return
			}
			respond(w, http.StatusConflict, map[string]any{"ok": false, "error": "账号名已占用", "suggested_username": suggestion})
			return
		}
		hash, err := auth.Hash(req.Password)
		if err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
			return
		}
		res, err := tx.Exec(`INSERT INTO accounts(username,password_hash,email) VALUES(?,?,?)`, req.Username, hash, req.Email)
		if err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
			return
		}
		accountID, err = res.LastInsertId()
		if err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
			return
		}
		credentials = map[string]string{"username": req.Username, "password": req.Password, "email": req.Email}
	}

	var accountValue any
	if accountID != 0 {
		accountValue = accountID
	}
	_, err = tx.Exec(`INSERT INTO threads(thread_id,account_id,title,nickname,email,content,need_reply,lang)
		VALUES(?,?,?,?,?,?,?,?)`, threadID, accountValue, req.Title, req.Nickname, req.Email, req.Content, req.NeedReply, req.Lang)
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
		return
	}
	if err := tx.Commit(); err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "无法保存留言"})
		return
	}
	payload := map[string]any{"ok": true, "thread_id": threadID}
	if credentials != nil {
		payload["credentials"] = credentials
		payload["credentials_warning"] = "这是本次唯一明文展示，请立即复制并妥善保存；暂不支持找回密码。"
	}
	respond(w, http.StatusCreated, payload)
}

func (s *Server) usernameSuggestion(tx *sql.Tx, base string) (string, error) {
	clean := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(base, "")
	if clean == "" {
		clean = "user"
	}
	for i := 0; i < 20; i++ {
		suffix, err := randomHex(2)
		if err != nil {
			return "", err
		}
		suffix = strings.ToUpper(suffix[:2])
		candidate := clean
		if len(candidate)+len(suffix) > 9 {
			candidate = candidate[:9-len(suffix)]
		}
		candidate += suffix
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM accounts WHERE username=? COLLATE NOCASE`, candidate).Scan(&count); err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	candidate, err := randomHex(4)
	if err != nil {
		return "", err
	}
	if len(candidate) > 9 {
		candidate = candidate[:9]
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM accounts WHERE username=? COLLATE NOCASE`, candidate).Scan(&count); err != nil {
		return "", err
	}
	if count != 0 {
		return "", errors.New("unable to generate unique username")
	}
	return candidate, nil
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"})
		return
	}
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "账号或密码错误"})
		return
	}

	ipHash := s.ipHash(r)
	now := time.Now().UTC()
	var ipFails int
	var ipLockedUntil sql.NullTime
	err := s.DB.SQL.QueryRow(`SELECT failed_attempts,locked_until FROM ip_login_limits WHERE ip_hash=?`, ipHash).Scan(&ipFails, &ipLockedUntil)
	if err != nil && err != sql.ErrNoRows {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	if ipLockedUntil.Valid && ipLockedUntil.Time.After(now) {
		respond(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "尝试过于频繁，请 10 分钟后再试"})
		return
	}
	if !usernamePattern.MatchString(req.Username) || len(req.Password) < 8 || len(req.Password) > 16 {
		if err := s.failedLogin(ipHash, ipFails); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
			return
		}
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "账号或密码错误"})
		return
	}

	var account db.Account
	err = s.DB.SQL.QueryRow(`SELECT id,username,password_hash,email,failed_attempts,locked_until FROM accounts WHERE username=? COLLATE NOCASE`,
		req.Username).Scan(&account.ID, &account.Username, &account.PasswordHash, &account.Email, &account.FailedAttempts, &account.LockedUntil)
	if err == sql.ErrNoRows {
		if err := s.failedLogin(ipHash, ipFails); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
			return
		}
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "账号或密码错误"})
		return
	}
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	if account.LockedUntil.Valid && account.LockedUntil.Time.After(now) {
		respond(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "尝试过于频繁，请 10 分钟后再试"})
		return
	}

	valid, err := auth.Verify(req.Password, account.PasswordHash)
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	if !valid {
		if err := s.failedLogin(ipHash, ipFails); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
			return
		}
		newAccountFails := account.FailedAttempts + 1
		var lock any
		if newAccountFails >= 10 {
			lock = now.Add(10 * time.Minute)
		}
		if _, err := s.DB.SQL.Exec(`UPDATE accounts SET failed_attempts=?,locked_until=? WHERE id=?`, newAccountFails, lock, account.ID); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
			return
		}
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "账号或密码错误"})
		return
	}

	if _, err := s.DB.SQL.Exec(`DELETE FROM ip_login_limits WHERE ip_hash=?`, ipHash); err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	if _, err := s.DB.SQL.Exec(`UPDATE accounts SET failed_attempts=0,locked_until=NULL WHERE id=?`, account.ID); err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	token, err := randomHex(32)
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	_, err = s.DB.SQL.Exec(`INSERT INTO sessions(id,account_id,expires_at) VALUES(?,?,?)`, token, account.ID, now.Add(30*time.Minute))
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "登录失败"})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "gb_session", Value: token, Path: s.sessionCookiePath(), HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode, MaxAge: 1800})
	respond(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) failedLogin(ipHash string, previous int) error {
	attempts := previous + 1
	var locked any
	if attempts >= 10 {
		locked = time.Now().UTC().Add(10 * time.Minute)
	}
	_, err := s.DB.SQL.Exec(`INSERT INTO ip_login_limits(ip_hash,failed_attempts,locked_until,updated_at)
				VALUES(?,?,?,?) ON CONFLICT(ip_hash) DO UPDATE SET failed_attempts=excluded.failed_attempts,
				locked_until=excluded.locked_until,updated_at=excluded.updated_at`,
		ipHash, attempts, locked, time.Now().UTC())
	if err != nil {
		return err
	}
	time.Sleep(min(1200*time.Millisecond, time.Duration(attempts)*120*time.Millisecond))
	return nil
}

func (s *Server) accountIDFromSession(r *http.Request) (int64, bool) {
	cookie, err := r.Cookie("gb_session")
	if err != nil || cookie.Value == "" {
		return 0, false
	}
	var accountID int64
	err = s.DB.SQL.QueryRow(`SELECT account_id FROM sessions
				WHERE id=? AND expires_at>?`, cookie.Value, time.Now().UTC()).Scan(&accountID)
	return accountID, err == nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respond(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"})
		return
	}
	accountID, ok := s.accountIDFromSession(r)
	if !ok {
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "请先登录"})
		return
	}
	rows, err := s.DB.SQL.Query(`SELECT thread_id,title,nickname,content,need_reply,reply,replied_at,created_at
				FROM threads WHERE account_id=? ORDER BY id DESC`, accountID)
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "读取失败"})
		return
	}
	defer rows.Close()
	type result struct {
		ThreadID  string `json:"thread_id"`
		Title     string `json:"title"`
		Nickname  string `json:"nickname"`
		Content   string `json:"content"`
		NeedReply bool   `json:"need_reply"`
		Reply     string `json:"reply_content,omitempty"`
		RepliedAt any    `json:"replied_at,omitempty"`
		CreatedAt any    `json:"created_at"`
	}
	results := make([]result, 0)
	for rows.Next() {
		var item result
		var need int
		var reply sql.NullString
		var replied sql.NullTime
		var created time.Time
		if err := rows.Scan(&item.ThreadID, &item.Title, &item.Nickname, &item.Content, &need, &reply, &replied, &created); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "读取失败"})
			return
		}
		item.NeedReply = need == 1
		item.Reply = reply.String
		item.RepliedAt = replied.Time
		item.CreatedAt = created
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "读取失败"})
		return
	}
	respond(w, http.StatusOK, map[string]any{"ok": true, "threads": results})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"})
		return
	}
	if cookie, err := r.Cookie("gb_session"); err == nil {
		if _, err := s.DB.SQL.Exec(`DELETE FROM sessions WHERE id=?`, cookie.Value); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "退出失败"})
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "gb_session", Value: "", Path: s.sessionCookiePath(), HttpOnly: true, MaxAge: -1})
	respond(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) isAdmin(r *http.Request) bool {
	key := r.Header.Get("X-Admin-Key")
	return key != "" && subtle.ConstantTimeCompare([]byte(key), []byte(s.AdminKey)) == 1
}

func (s *Server) adminThreads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respond(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"})
		return
	}
	if !s.isAdmin(r) {
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Unauthorized"})
		return
	}
	rows, err := s.DB.SQL.Query(`SELECT t.thread_id,t.title,t.nickname,t.email,t.content,t.need_reply,t.reply,t.replied_at,t.created_at,
				COALESCE(a.username,'') FROM threads t LEFT JOIN accounts a ON a.id=t.account_id ORDER BY t.id DESC`)
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "读取失败"})
		return
	}
	defer rows.Close()
	type item struct {
		ThreadID  string    `json:"thread_id"`
		Title     string    `json:"title"`
		Nickname  string    `json:"nickname"`
		Email     string    `json:"email"`
		Content   string    `json:"content"`
		NeedReply bool      `json:"need_reply"`
		Reply     string    `json:"reply_content,omitempty"`
		RepliedAt any       `json:"replied_at,omitempty"`
		CreatedAt time.Time `json:"created_at"`
		Username  string    `json:"account_username"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var it item
		var need int
		var reply sql.NullString
		var replied sql.NullTime
		if err := rows.Scan(&it.ThreadID, &it.Title, &it.Nickname, &it.Email, &it.Content, &need, &reply, &replied, &it.CreatedAt, &it.Username); err != nil {
			respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "读取失败"})
			return
		}
		it.NeedReply = need == 1
		it.Reply = reply.String
		it.RepliedAt = replied.Time
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "读取失败"})
		return
	}
	respond(w, http.StatusOK, map[string]any{"ok": true, "threads": items})
}

func (s *Server) adminReply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch && r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "Method not allowed"})
		return
	}
	if !s.isAdmin(r) {
		respond(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "Unauthorized"})
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 5 || parts[0] != "api" || parts[1] != "admin" || parts[2] != "threads" {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Reply string `json:"reply_content"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Reply = strings.TrimSpace(req.Reply)
	if len(req.Reply) == 0 || len(req.Reply) > 10000 {
		respond(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "回复内容无效"})
		return
	}
	res, err := s.DB.SQL.Exec(`UPDATE threads SET reply=?,replied_at=? WHERE thread_id=? AND need_reply=1`,
		req.Reply, time.Now().UTC(), parts[3])
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存失败"})
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存失败"})
		return
	}
	if n == 0 {
		respond(w, http.StatusNotFound, map[string]any{"ok": false, "error": "留言不存在"})
		return
	}
	respond(w, http.StatusOK, map[string]any{"ok": true})
}
