package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"case_gin/internal/config"
)

func resetContactLog(t *testing.T) {
	t.Helper()
	contactLogMu.Lock()
	contactLog = make(map[string][]time.Time)
	contactLogMu.Unlock()
}

func TestReserveContactSlot_LimitsPerIP(t *testing.T) {
	resetContactLog(t)
	now := time.Now()

	for i := 1; i <= maxContactsPerWindow; i++ {
		if !reserveContactSlot("203.0.113.1", now) {
			t.Fatalf("%d件目が弾かれました", i)
		}
	}
	if reserveContactSlot("203.0.113.1", now) {
		t.Fatalf("%d件目が通りました", maxContactsPerWindow+1)
	}
	if !reserveContactSlot("203.0.113.2", now) {
		t.Fatal("別のIPまで弾かれています")
	}
}

func TestReserveContactSlot_WindowSlides(t *testing.T) {
	resetContactLog(t)
	start := time.Now()

	for i := 0; i < maxContactsPerWindow; i++ {
		reserveContactSlot("203.0.113.1", start)
	}
	if reserveContactSlot("203.0.113.1", start.Add(contactWindow-time.Second)) {
		t.Fatal("時間内なのに通りました")
	}
	if !reserveContactSlot("203.0.113.1", start.Add(contactWindow+time.Second)) {
		t.Fatal("時間が過ぎたのに弾かれました")
	}
}

func TestReserveContactSlot_SweepsOldEntries(t *testing.T) {
	resetContactLog(t)
	start := time.Now()

	reserveContactSlot("old", start)
	reserveContactSlot("new", start.Add(2*contactWindow))

	contactLogMu.Lock()
	defer contactLogMu.Unlock()
	if _, ok := contactLog["old"]; ok {
		t.Fatal("古い記録が掃除されていません(メモリが膨らみ続ける)")
	}
}

// 同時に大量に送られても、上限を超えて通らないこと。
func TestReserveContactSlot_ConcurrentRequestsRespectLimit(t *testing.T) {
	resetContactLog(t)
	now := time.Now()

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if reserveContactSlot("203.0.113.1", now) {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := allowed.Load(); got != maxContactsPerWindow {
		t.Fatalf("通った件数 %d, want %d", got, maxContactsPerWindow)
	}
}

// 上限を超えたら、保存(DB)に進む前に429で返すこと。
func TestCreateInquiry_TooManyReturns429(t *testing.T) {
	resetContactLog(t)
	const ip = "198.51.100.77"
	for i := 0; i < maxContactsPerWindow; i++ {
		reserveContactSlot(ip, time.Now())
	}

	r := gin.New()
	r.POST("/api/contact", func(c *gin.Context) { createInquiry(c, &config.Config{}) })

	body := `{"name":"山田","email":"taro@example.com","body":"こんにちは"}`
	req := httptest.NewRequest(http.MethodPost, "/api/contact", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":5555"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429 (body %s)", w.Code, w.Body.String())
	}
}

// 入力の間違いで弾かれた分は、枠を使わないこと。
func TestCreateInquiry_InvalidInputDoesNotUseSlot(t *testing.T) {
	resetContactLog(t)
	const ip = "198.51.100.78"

	r := gin.New()
	r.POST("/api/contact", func(c *gin.Context) { createInquiry(c, &config.Config{}) })

	for i := 0; i < maxContactsPerWindow+3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/contact",
			bytes.NewBufferString(`{"name":"","email":"taro@example.com","body":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = ip + ":5555"
		r.ServeHTTP(httptest.NewRecorder(), req)
	}

	if !reserveContactSlot(ip, time.Now()) {
		t.Fatal("入力ミスだけで枠を使い切っています")
	}
}
