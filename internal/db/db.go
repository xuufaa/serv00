package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	SQL *sql.DB
}

type Account struct {
	ID             int64
	Username       string
	PasswordHash   string
	Email          string
	FailedAttempts int
	LockedUntil    sql.NullTime
}

type Thread struct {
	ID        int64
	ThreadID  string
	AccountID sql.NullInt64
	Title     string
	Nickname  string
	Email     string
	Content   string
	NeedReply bool
	Reply     sql.NullString
	RepliedAt sql.NullTime
	Lang      string
	CreatedAt time.Time
	Username  string
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return nil, err
	}
	sqlDB, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return &Store{SQL: sqlDB}, nil
}

func (s *Store) Close() error { return s.SQL.Close() }

func (s *Store) Migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS accounts (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 username TEXT NOT NULL,
 password_hash TEXT NOT NULL,
 email TEXT NOT NULL DEFAULT '',
 failed_attempts INTEGER NOT NULL DEFAULT 0,
 locked_until DATETIME,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_username ON accounts(username COLLATE NOCASE);
CREATE TABLE IF NOT EXISTS threads (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 thread_id TEXT UNIQUE NOT NULL,
 account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
 title TEXT NOT NULL,
 nickname TEXT NOT NULL,
 email TEXT NOT NULL DEFAULT '',
 content TEXT NOT NULL,
 need_reply INTEGER NOT NULL DEFAULT 0,
 reply TEXT,
 replied_at DATETIME,
 lang TEXT NOT NULL DEFAULT 'zh-CN',
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS ip_login_limits (
 ip_hash TEXT PRIMARY KEY,
 failed_attempts INTEGER NOT NULL DEFAULT 0,
 locked_until DATETIME,
 updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS sessions (
 id TEXT PRIMARY KEY,
 account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 expires_at DATETIME NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
`
	_, err := s.SQL.Exec(schema)
	return err
}
