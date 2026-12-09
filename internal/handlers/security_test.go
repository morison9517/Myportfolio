package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"case_gin/internal/config"
	"case_gin/internal/middleware"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// resetLoginAttempts = テストごとに締め出しの記録を空にする。
func resetLoginAttempts(t *testing.T) {
	t.Helper()
	loginAttemptsMu.Lock()
	loginAttempts = make(map[string]*loginAttempt)
	loginAttemptsMu.Unlock()
}

// ---------------------------------------------------------------------------
// isAdminCredential
// ---------------------------------------------------------------------------

func TestIsAdminCredential(t *testing.T) {
	cfg := &config.Config{AdminEmail: "Admin@Example.com", AdminPassword: "correct horse"}

	cases := []struct {
		name     string
		email    string
		password string
		want     bool
	}{
		{"正しい組み合わせ", "admin@example.com", "correct horse", true},
		{"メールの大文字小文字は区別しない", "ADMIN@EXAMPLE.COM", "correct horse", true},
		{"パスワード違い", "admin@example.com", "correct horsE", false},
		{"パスワードの前方一致は不可", "admin@example.com", "correct", false},
		{"メール違い", "other@example.com", "correct horse", false},
		{"空の入力", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAdminCredential(tc.email, tc.password, cfg); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsAdminCredential_EmptyConfigNeverMatches(t *testing.T) {
	cases := []*config.Config{
		{AdminEmail: "", AdminPassword: ""},
		{AdminEmail: "admin@example.com", AdminPassword: ""},
		{AdminEmail: "", AdminPassword: "pw"},
	}
	for _, cfg := range cases {
		if isAdminCredential(cfg.AdminEmail, cfg.AdminPassword, cfg) {
			t.Fatalf("設定が欠けているのに通りました: %+v", cfg)
		}
		if isAdminCredential("", "", cfg) {
			t.Fatalf("空入力で通りました: %+v", cfg)
		}
	}
}

// ---------------------------------------------------------------------------
// ログインの締め出し(loginlimit.go)
// ---------------------------------------------------------------------------

func TestLoginLimit_LocksAfterMaxAttempts(t *testing.T) {
	resetLoginAttempts(t)
	const ip = "203.0.113.10"

	for i := 1; i < maxLoginAttempts; i++ {
		recordLoginFailure(ip)
		if wait := loginLockRemaining(ip); wait != 0 {
			t.Fatalf("%d回目でもう締め出されています", i)
		}
		if got, want := remainingLoginAttempts(ip), maxLoginAttempts-i; got != want {
			t.Fatalf("%d回目: 残り回数 %d, want %d", i, got, want)
		}
	}

	recordLoginFailure(ip)

	wait := loginLockRemaining(ip)
	if wait <= 0 || wait > loginLockDuration {
		t.Fatalf("%d回目で締め出されるはず: wait=%v", maxLoginAttempts, wait)
	}
	if got := remainingLoginAttempts(ip); got != 0 {
		t.Fatalf("締め出し中の残り回数は0のはず: %d", got)
	}
}

func TestLoginLimit_IsPerIP(t *testing.T) {
	resetLoginAttempts(t)

	for i := 0; i < maxLoginAttempts; i++ {
		recordLoginFailure("203.0.113.1")
	}

	if loginLockRemaining("203.0.113.2") != 0 {
		t.Fatal("別のIPまで締め出されています")
	}
}

func TestLoginLimit_SuccessClearsFailures(t *testing.T) {
	resetLoginAttempts(t)
	const ip = "203.0.113.20"

	for i := 0; i < maxLoginAttempts-1; i++ {
		recordLoginFailure(ip)
	}
	clearLoginFailures(ip)
	recordLoginFailure(ip)

	if loginLockRemaining(ip) != 0 {
		t.Fatal("成功で記録が消えていません")
	}
	if got := remainingLoginAttempts(ip); got != maxLoginAttempts-1 {
		t.Fatalf("残り回数 %d, want %d", got, maxLoginAttempts-1)
	}
}

func TestLoginLimit_ExpiredLockIsCleared(t *testing.T) {
	resetLoginAttempts(t)
	const ip = "203.0.113.30"

	loginAttemptsMu.Lock()
	loginAttempts[ip] = &loginAttempt{
		count:       maxLoginAttempts,
		lastFailure: time.Now().Add(-time.Hour),
		lockedUntil: time.Now().Add(-time.Second),
	}
	loginAttemptsMu.Unlock()

	if loginLockRemaining(ip) != 0 {
		t.Fatal("期限切れの締め出しが残っています")
	}
	if got := remainingLoginAttempts(ip); got != maxLoginAttempts {
		t.Fatalf("期限切れ後は数え直しのはず: %d", got)
	}
}

func TestLoginLimit_SweepDropsOldButKeepsLocked(t *testing.T) {
	resetLoginAttempts(t)

	loginAttemptsMu.Lock()
	loginAttempts["old"] = &loginAttempt{count: 1, lastFailure: time.Now().Add(-2 * loginAttemptWindow)}
	loginAttempts["locked"] = &loginAttempt{
		count:       maxLoginAttempts,
		lastFailure: time.Now().Add(-2 * loginAttemptWindow),
		lockedUntil: time.Now().Add(time.Minute),
	}
	loginAttemptsMu.Unlock()

	recordLoginFailure("new") // この中で掃除が走る

	loginAttemptsMu.Lock()
	defer loginAttemptsMu.Unlock()
	if _, ok := loginAttempts["old"]; ok {
		t.Error("古い記録が掃除されていません(メモリが膨らみ続ける)")
	}
	if _, ok := loginAttempts["locked"]; !ok {
		t.Error("締め出し中の記録まで消えています")
	}
}

// adminLogin を通して、締め出し中は正しい合言葉でも入れないことを確かめる。
func TestAdminLogin_LockedIPCannotLoginEvenWithCorrectPassword(t *testing.T) {
	resetLoginAttempts(t)
	cfg := &config.Config{AdminEmail: "admin@example.com", AdminPassword: "pw-123456"}

	r := gin.New()
	r.Use(middleware.Session("test-secret-key-for-unit-tests-only", false))
	r.POST("/admin/login", func(c *gin.Context) { adminLogin(c, cfg) })

	post := func(password string) *httptest.ResponseRecorder {
		body := "email=admin%40example.com&password=" + password
		req := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "198.51.100.7:12345"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	for i := 0; i < maxLoginAttempts; i++ {
		if w := post("wrong"); w.Header().Get("Location") != "/admin/login" {
			t.Fatalf("失敗時はログイン画面へ戻るはず: %q", w.Header().Get("Location"))
		}
	}

	if w := post("pw-123456"); w.Header().Get("Location") != "/admin/login" {
		t.Fatalf("締め出し中なのにログインできました: Location=%q", w.Header().Get("Location"))
	}

	// 別のIPからなら正しい合言葉で入れる(テストの組み立てが正しいことの確認)。
	body := "email=admin%40example.com&password=pw-123456"
	req := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "198.51.100.8:12345"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Header().Get("Location") != "/admin" {
		t.Fatalf("別IPからの正しいログインが通りません: %q", w.Header().Get("Location"))
	}
}

// ---------------------------------------------------------------------------
// アクセス元IPの判定(締め出しの「IPごと」が詐称で外せないこと)
// ---------------------------------------------------------------------------

func TestClientIP_CannotBeSpoofedThroughNginx(t *testing.T) {
	r := gin.New()
	// compose.prod.yml と同じ値。
	if err := r.SetTrustedProxies([]string{"172.16.0.0/12"}); err != nil {
		t.Fatal(err)
	}
	var got string
	r.GET("/", func(c *gin.Context) { got = c.ClientIP() })

	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		want       string
	}{
		{
			// 攻撃者が自分で X-Forwarded-For を付け、Nginx が本当のIPを後ろに足したもの。
			name:       "詐称したXFFはNginxが足した本物のIPで上書きされる",
			remoteAddr: "172.18.0.5:40000",
			xff:        "1.1.1.1, 203.0.113.99",
			want:       "203.0.113.99",
		},
		{
			name:       "内部アドレスを名乗っても通らない",
			remoteAddr: "172.18.0.5:40000",
			xff:        "172.18.0.9, 203.0.113.99",
			want:       "203.0.113.99",
		},
		{
			name:       "Nginxを通らない直接アクセスのXFFは無視される",
			remoteAddr: "203.0.113.50:40000",
			xff:        "1.1.1.1",
			want:       "203.0.113.50",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			req.Header.Set("X-Forwarded-For", tc.xff)
			r.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Fatalf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 問い合わせの入力チェック(contact.go)
// ---------------------------------------------------------------------------

func TestValidate(t *testing.T) {
	long := func(n int) string { return strings.Repeat("あ", n) }

	cases := []struct {
		name  string
		n     string
		email string
		body  string
		ok    bool
	}{
		{"正常", "山田", "taro@example.com", "こんにちは", true},
		{"名前が空", "", "taro@example.com", "x", false},
		{"名前が上限ちょうど(文字数で数える)", long(maxNameLength), "taro@example.com", "x", true},
		{"名前が上限超え", long(maxNameLength + 1), "taro@example.com", "x", false},
		{"メールが空", "山田", "", "x", false},
		{"メールの形が違う", "山田", "not-an-email", "x", false},
		{"メールが長すぎる", "山田", strings.Repeat("a", 250) + "@example.com", "x", false},
		{"本文が空", "山田", "taro@example.com", "", false},
		{"本文が上限ちょうど", "山田", "taro@example.com", long(maxBodyLength), true},
		{"本文が上限超え", "山田", "taro@example.com", long(maxBodyLength + 1), false},
		{"名前に改行(ヘッダインジェクション)", "山田\r\nBcc: victim@example.com", "taro@example.com", "x", false},
		{"名前にLFだけ", "山田\nBcc: victim@example.com", "taro@example.com", "x", false},
		{"メールに改行", "山田", "taro@example.com\r\nBcc: victim@example.com", "x", false},
		{"複数の宛先", "山田", "a@example.com, b@example.com", "x", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := validate(tc.n, tc.email, tc.body)
			if tc.ok && msg != "" {
				t.Fatalf("通るはずが弾かれました: %s", msg)
			}
			if !tc.ok && msg == "" {
				t.Fatal("弾かれるはずが通りました")
			}
		})
	}
}

// 入力チェックで弾かれる経路は、DBに触る前に400で返ることを確かめる。
func TestCreateInquiry_RejectsBadInputBeforeDB(t *testing.T) {
	cfg := &config.Config{}
	r := gin.New()
	r.POST("/api/contact", func(c *gin.Context) { createInquiry(c, cfg) })

	bodies := []string{
		`not json`,
		`{"name":"","email":"a@example.com","body":"x"}`,
		`{"name":"   ","email":"a@example.com","body":"x"}`,
		`{"name":"a","email":"bad","body":"x"}`,
		`{"name":"a\r\nBcc: x@example.com","email":"a@example.com","body":"x"}`,
	}
	for _, b := range bodies {
		req := httptest.NewRequest(http.MethodPost, "/api/contact", bytes.NewBufferString(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", b, w.Code)
		}
		if !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s: エラーのJSONが返っていません: %s", b, w.Body.String())
		}
	}
}

// ---------------------------------------------------------------------------
// エラー画面の振り分け(error.go)
// ---------------------------------------------------------------------------

func TestIsAssetPath(t *testing.T) {
	cases := map[string]bool{
		"/static/css/x.css": true,
		"/media/a.png":      true,
		"/favicon.ico":      true,
		"/robots.txt":       true,
		"/":                 false,
		"/staticx":          false,
		"/admin":            false,
	}
	for path, want := range cases {
		if got := isAssetPath(path); got != want {
			t.Errorf("isAssetPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestShowError_APIGetsJSON(t *testing.T) {
	r := gin.New()
	r.GET("/api/x", func(c *gin.Context) { ShowError(c, http.StatusNotFound) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/x", nil))

	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("APIはJSONのはず: %q", ct)
	}
}
