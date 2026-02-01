package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-notification-system/internal/model"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func New(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			method TEXT NOT NULL,
			url TEXT NOT NULL,
			headers TEXT NOT NULL DEFAULT '{}',
			body TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			on_failure_callback_url TEXT NOT NULL DEFAULT '',
			biz_tx_id TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
	`)
	if err != nil {
		return err
	}
	// 兼容已存在的库：追加新列（若已存在会报 duplicate column，忽略即可）
	for _, col := range []string{"on_failure_callback_url", "biz_tx_id"} {
		_, err := s.db.Exec(fmt.Sprintf("ALTER TABLE tasks ADD COLUMN %s TEXT NOT NULL DEFAULT ''", col))
		if err != nil && !strings.Contains(err.Error(), "duplicate") {
			return err
		}
	}
	return nil
}

func (s *Store) Enqueue(method, url string, headers map[string]string, body, callbackURL, bizTxID string) (int64, error) {
	headersJSON, _ := json.Marshal(headers)
	if headersJSON == nil {
		headersJSON = []byte("{}")
	}
	res, err := s.db.Exec(
		`INSERT INTO tasks (method, url, headers, body, status, on_failure_callback_url, biz_tx_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		method, url, string(headersJSON), body, model.StatusPending, callbackURL, bizTxID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetPending(limit int) ([]*model.Task, error) {
	rows, err := s.db.Query(
		`SELECT id, method, url, headers, body, status, retry_count, last_error, on_failure_callback_url, biz_tx_id, created_at, updated_at
		 FROM tasks WHERE status = ? ORDER BY id LIMIT ?`,
		model.StatusPending, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []*model.Task
	for rows.Next() {
		var t model.Task
		err := rows.Scan(&t.ID, &t.Method, &t.URL, &t.Headers, &t.Body, &t.Status, &t.RetryCount, &t.LastError, &t.OnFailureCallbackURL, &t.BizTxID, &t.CreatedAt, &t.UpdatedAt)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, &t)
	}
	return tasks, rows.Err()
}

func (s *Store) MarkSuccess(id int64) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		model.StatusSuccess, id,
	)
	return err
}

func (s *Store) MarkRetry(id int64, retryCount int, lastError string) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET retry_count = ?, last_error = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		retryCount, lastError, id,
	)
	return err
}

func (s *Store) MarkFailed(id int64, lastError string) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET status = ?, last_error = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		model.StatusFailed, lastError, id,
	)
	return err
}

func (s *Store) GetTask(id int64) (*model.Task, error) {
	var t model.Task
	err := s.db.QueryRow(
		`SELECT id, method, url, headers, body, status, retry_count, last_error, on_failure_callback_url, biz_tx_id, created_at, updated_at
		 FROM tasks WHERE id = ?`, id,
	).Scan(&t.ID, &t.Method, &t.URL, &t.Headers, &t.Body, &t.Status, &t.RetryCount, &t.LastError, &t.OnFailureCallbackURL, &t.BizTxID, &t.CreatedAt, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ListTasks(status string, limit int) ([]*model.Task, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT id, method, url, headers, body, status, retry_count, last_error, on_failure_callback_url, biz_tx_id, created_at, updated_at FROM tasks`
	args := []interface{}{}
	if status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []*model.Task
	for rows.Next() {
		var t model.Task
		if err := rows.Scan(&t.ID, &t.Method, &t.URL, &t.Headers, &t.Body, &t.Status, &t.RetryCount, &t.LastError, &t.OnFailureCallbackURL, &t.BizTxID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, &t)
	}
	return tasks, rows.Err()
}

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Ping() error {
	return s.db.Ping()
}

// HeadersMap 从 Task 解析 Headers
func HeadersMap(t *model.Task) (map[string]string, error) {
	var m map[string]string
	if err := json.Unmarshal([]byte(t.Headers), &m); err != nil {
		return nil, fmt.Errorf("headers json: %w", err)
	}
	if m == nil {
		m = make(map[string]string)
	}
	return m, nil
}
