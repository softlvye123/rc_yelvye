package worker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"api-notification-system/internal/model"
	"api-notification-system/internal/store"
)

// failureCallbackPayload 投递最终失败时 POST 到 on_failure_callback 的 Body
type failureCallbackPayload struct {
	TaskID    int64  `json:"task_id"`
	Status    string `json:"status"`
	LastError string `json:"last_error"`
	BizTxID   string `json:"biz_tx_id"`
	Body      string `json:"body"`
}

type Worker struct {
	store           *store.Store
	maxRetries      int
	requestTimeout  time.Duration
	callbackTimeout time.Duration
	interval        time.Duration
	stopCh          chan struct{}
}

func New(s *store.Store, maxRetries int, requestTimeout, interval time.Duration) *Worker {
	callbackTimeout := 10 * time.Second
	if requestTimeout > callbackTimeout {
		callbackTimeout = requestTimeout
	}
	return &Worker{
		store:           s,
		maxRetries:      maxRetries,
		requestTimeout:  requestTimeout,
		callbackTimeout: callbackTimeout,
		interval:        interval,
		stopCh:          make(chan struct{}),
	}
}

func (w *Worker) Start() {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.runOnce()
		}
	}
}

func (w *Worker) Stop() {
	close(w.stopCh)
}

func (w *Worker) runOnce() {
	tasks, err := w.store.GetPending(10)
	if err != nil || len(tasks) == 0 {
		return
	}
	for _, t := range tasks {
		w.deliver(t)
	}
}

func (w *Worker) deliver(t *model.Task) {
	headers, err := store.HeadersMap(t)
	if err != nil {
		w.markFailedAndCallback(t, err.Error())
		return
	}

	req, err := http.NewRequest(t.Method, t.URL, bytes.NewBufferString(t.Body))
	if err != nil {
		w.markFailedAndCallback(t, err.Error())
		return
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("Content-Type") == "" && t.Body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: w.requestTimeout}
	resp, err := client.Do(req)
	if err != nil {
		retryCount := t.RetryCount + 1
		if retryCount >= w.maxRetries {
			w.markFailedAndCallback(t, err.Error())
		} else {
			_ = w.store.MarkRetry(t.ID, retryCount, err.Error())
		}
		return
	}
	defer resp.Body.Close()

	// 2xx 视为成功
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_ = w.store.MarkSuccess(t.ID)
		return
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	errMsg := fmt.Sprintf("http %d: %s", resp.StatusCode, string(body))
	retryCount := t.RetryCount + 1

	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		if retryCount >= w.maxRetries {
			w.markFailedAndCallback(t, errMsg)
		} else {
			_ = w.store.MarkRetry(t.ID, retryCount, errMsg)
		}
		return
	}
	if retryCount >= w.maxRetries {
		w.markFailedAndCallback(t, errMsg)
	} else {
		_ = w.store.MarkRetry(t.ID, retryCount, errMsg)
	}
}

// markFailedAndCallback 标记任务失败并若配置了 on_failure_callback 则 POST 一次，供业务方做补偿（如回滚库存）
func (w *Worker) markFailedAndCallback(t *model.Task, lastError string) {
	_ = w.store.MarkFailed(t.ID, lastError)
	if t.OnFailureCallbackURL == "" {
		return
	}
	payload := failureCallbackPayload{
		TaskID:    t.ID,
		Status:    model.StatusFailed,
		LastError: lastError,
		BizTxID:   t.BizTxID,
		Body:      t.Body,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, t.OnFailureCallbackURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: w.callbackTimeout}
	_, _ = client.Do(req) // fire-and-forget，不阻塞 worker；业务方需保证回调幂等与可重试
}
