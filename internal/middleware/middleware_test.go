package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const testSecret = "test-secret-key-for-unit-tests-only"

func init() {
	gin.SetMode(gin.TestMode)
}

// newTestEngine = 本番と同じ順番(NoCache → Session → CSRF)で仕掛けを付けた受付。
func newTestEngine() *gin.Engine {
	r := gin.New()
	r.Use(NoCache(), Session(testSecret, false), CSRF())

	r.GET("/token", func(c *gin.Context) {
		c.String(http.StatusOK, CSRFToken(c))
	})
	r.POST("/form", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	r.POST("/api/thing", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	r.POST("/login", func(c *gin.Context) {
		if err := LoginAdmin(c); err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		c.String(http.StatusOK, "ok")
	})
	r.POST("/logout", func(c *gin.Context) {
		if err := LogoutAdmin(c); err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		c.String(http.StatusOK, "ok")
	})

	admin := r.Group("/admin", RequireAdmin())
	admin.GET("", func(c *gin.Context) { c.String(http.StatusOK, "secret") })

	return r
}

// fetchToken = GET で整理券とセッションCookieを受け取る。
func fetchToken(t *testing.T, r *gin.Engine) (string, []*http.Cookie) {
	t.Helper()

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/token", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /token: status %d", w.Code)
	}

	token := w.Body.String()
	if token == "" {
		t.Fatal("整理券が空です")
	}
	return token, w.Result().Cookies()
}

func do(r *gin.Engine, req *http.Request, cookies []*http.Cookie) *httptest.ResponseRecorder {
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func postForm(path string, values url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestCSRF_GETIsNotChecked(t *testing.T) {
	r := newTestEngine()

	w := do(r, httptest.NewRequest(http.MethodGet, "/token", nil), nil)

	if w.Code != http.StatusOK {
		t.Fatalf("GETは整理券なしで通るはず: status %d", w.Code)
	}
}

func TestCSRF_RejectsPOSTWithoutToken(t *testing.T) {
	r := newTestEngine()
	_, cookies := fetchToken(t, r)

	w := do(r, postForm("/form", url.Values{}), cookies)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("整理券なしのPOSTは400のはず: status %d", w.Code)
	}
}

func TestCSRF_RejectsPOSTWithoutSession(t *testing.T) {
	r := newTestEngine()
	token, _ := fetchToken(t, r)

	// 罠のサイトからの送信を想定:整理券の値を知っていても、本人のCookieが無い。
	w := do(r, postForm("/form", url.Values{"csrf_token": {token}}), nil)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("セッションが無いPOSTは400のはず: status %d", w.Code)
	}
}

func TestCSRF_RejectsWrongToken(t *testing.T) {
	r := newTestEngine()
	token, cookies := fetchToken(t, r)

	w := do(r, postForm("/form", url.Values{"csrf_token": {token + "x"}}), cookies)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("違う整理券のPOSTは400のはず: status %d", w.Code)
	}
}

func TestCSRF_RejectsTokenFromAnotherSession(t *testing.T) {
	r := newTestEngine()
	attackerToken, _ := fetchToken(t, r)
	_, victimCookies := fetchToken(t, r)

	w := do(r, postForm("/form", url.Values{"csrf_token": {attackerToken}}), victimCookies)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("他人の整理券は使えないはず: status %d", w.Code)
	}
}

func TestCSRF_AcceptsFormToken(t *testing.T) {
	r := newTestEngine()
	token, cookies := fetchToken(t, r)

	w := do(r, postForm("/form", url.Values{"csrf_token": {token}}), cookies)

	if w.Code != http.StatusOK {
		t.Fatalf("正しい整理券のPOSTは通るはず: status %d body %q", w.Code, w.Body.String())
	}
}

func TestCSRF_AcceptsHeaderToken(t *testing.T) {
	r := newTestEngine()
	token, cookies := fetchToken(t, r)

	req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", token)
	w := do(r, req, cookies)

	if w.Code != http.StatusOK {
		t.Fatalf("ヘッダーの整理券でも通るはず: status %d", w.Code)
	}
}

func TestCSRF_APIRejectionIsJSON(t *testing.T) {
	r := newTestEngine()
	_, cookies := fetchToken(t, r)

	req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := do(r, req, cookies)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("APIへの拒否はJSONのはず: Content-Type %q", ct)
	}
}

func TestCSRF_TokenIsRandomPerSession(t *testing.T) {
	r := newTestEngine()
	a, _ := fetchToken(t, r)
	b, _ := fetchToken(t, r)

	if a == b {
		t.Fatal("別のセッションに同じ整理券が出ています")
	}
	// 32バイトを base64url(パディング無し)にすると43文字。
	if len(a) != 43 {
		t.Fatalf("整理券の長さが想定と違います: %d", len(a))
	}
}

func TestRequireAdmin_RedirectsAnonymous(t *testing.T) {
	r := newTestEngine()

	w := do(r, httptest.NewRequest(http.MethodGet, "/admin", nil), nil)

	if w.Code != http.StatusFound {
		t.Fatalf("未ログインはリダイレクトのはず: status %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/admin/login" {
		t.Fatalf("リダイレクト先が違います: %q", loc)
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Fatal("未ログインなのに中身が返っています(Abort漏れ)")
	}
}

func TestRequireAdmin_AllowsAfterLoginAndBlocksAfterLogout(t *testing.T) {
	r := newTestEngine()
	token, cookies := fetchToken(t, r)

	login := do(r, postForm("/login", url.Values{"csrf_token": {token}}), cookies)
	if login.Code != http.StatusOK {
		t.Fatalf("login: status %d", login.Code)
	}
	cookies = login.Result().Cookies()

	w := do(r, httptest.NewRequest(http.MethodGet, "/admin", nil), cookies)
	if w.Code != http.StatusOK || w.Body.String() != "secret" {
		t.Fatalf("ログイン後は通るはず: status %d", w.Code)
	}

	logout := do(r, postForm("/logout", url.Values{"csrf_token": {token}}), cookies)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout: status %d", logout.Code)
	}

	w = do(r, httptest.NewRequest(http.MethodGet, "/admin", nil), logout.Result().Cookies())
	if w.Code != http.StatusFound {
		t.Fatalf("ログアウト後は通らないはず: status %d", w.Code)
	}
}

func TestRequireAdmin_RejectsForgedCookie(t *testing.T) {
	r := newTestEngine()
	token, cookies := fetchToken(t, r)
	login := do(r, postForm("/login", url.Values{"csrf_token": {token}}), cookies)

	// 別の鍵で署名された「ログイン済み」のCookieを作る(SECRET_KEYを知らない攻撃者)。
	forger := gin.New()
	forger.Use(Session("attacker-guessed-key", false))
	forger.GET("/", func(c *gin.Context) { _ = LoginAdmin(c) })
	fw := httptest.NewRecorder()
	forger.ServeHTTP(fw, httptest.NewRequest(http.MethodGet, "/", nil))

	w := do(r, httptest.NewRequest(http.MethodGet, "/admin", nil), fw.Result().Cookies())
	if w.Code != http.StatusFound {
		t.Fatalf("別の鍵で作ったCookieは通らないはず: status %d", w.Code)
	}

	// 本物のCookieは通る(テスト自体が正しく組めていることの確認)。
	w = do(r, httptest.NewRequest(http.MethodGet, "/admin", nil), login.Result().Cookies())
	if w.Code != http.StatusOK {
		t.Fatalf("本物のCookieは通るはず: status %d", w.Code)
	}
}

func TestSession_CookieAttributes(t *testing.T) {
	r := gin.New()
	r.Use(Session(testSecret, true))
	r.GET("/", func(c *gin.Context) { _ = LoginAdmin(c) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("Cookieが出ていません")
	}
	ck := cookies[0]
	if !ck.HttpOnly {
		t.Error("HttpOnly が付いていません")
	}
	if !ck.Secure {
		t.Error("secure=true なのに Secure が付いていません")
	}
	if ck.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite が Lax ではありません: %v", ck.SameSite)
	}
}

func TestNoCache(t *testing.T) {
	cases := map[string]string{
		"/admin":           "no-store",
		"/admin/login":     "no-store",
		"/api/contact":     "no-store",
		"/":                "private, no-cache",
		"/administrator":   "private, no-cache",
		"/products/Chorus": "private, no-cache",
	}

	for path, want := range cases {
		r := gin.New()
		r.Use(NoCache())
		r.GET(path, func(c *gin.Context) { c.Status(http.StatusOK) })

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))

		if got := w.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}
