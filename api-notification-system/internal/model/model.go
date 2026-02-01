package model

import "time"

// NotifyRequest 业务系统提交的通知请求
type NotifyRequest struct {
	Method               string            `json:"method"`
	URL                  string            `json:"url"`
	Headers              map[string]string `json:"headers,omitempty"`
	Body                 string            `json:"body,omitempty"`
	OnFailureCallbackURL string            `json:"on_failure_callback,omitempty"` // 投递最终失败时 POST 到此 URL，供业务方做补偿（如回滚库存）
	BizTxID              string            `json:"biz_tx_id,omitempty"`           // 业务事务/流水号，回调时原样带回，便于业务幂等补偿
}

// Task 持久化任务
type Task struct {
	ID                   int64     `json:"id"`
	Method               string    `json:"method"`
	URL                  string    `json:"url"`
	Headers              string    `json:"headers"` // JSON
	Body                 string    `json:"body"`
	Status               string    `json:"status"` // pending, success, failed
	RetryCount           int       `json:"retry_count"`
	LastError            string    `json:"last_error,omitempty"`
	OnFailureCallbackURL string    `json:"on_failure_callback,omitempty"`
	BizTxID              string    `json:"biz_tx_id,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

const (
	StatusPending = "pending"
	StatusSuccess = "success"
	StatusFailed  = "failed"
)
