package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"case_gin/internal/middleware"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newHeadTestServer = 本番と同じ並び(セッション → CSRF → ページ / ログイン必須)の
// 小さな受付を、Handler で包んで本物のHTTPサーバーとして立てる。
func newHeadTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	r := gin.New()
	r.Use(middleware.Session("test-secret-key-for-unit-tests-only", false), middleware.CSRF())
	r.GET("/", func(c *gin.Context) { c.String(http.StatusOK, "トップページの本文") })
	r.POST("/form", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	admin := r.Group("/admin", middleware.RequireAdmin())
	admin.GET("", func(c *gin.Context) { c.String(http.StatusOK, "管理ページの本文") })

	r.NoRoute(func(c *gin.Context) { c.String(http.StatusNotFound, "not found") })

	srv := httptest.NewServer(Handler(r))
	t.Cleanup(srv.Close)
	return srv
}

// リダイレクトを追わないクライアント(302 をそのまま見るため)。
var noRedirect = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func send(t *testing.T, method, url string) (*http.Response, string) {
	t.Helper()

	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

func TestHandler_HEADReturnsSameStatusAsGET(t *testing.T) {
	srv := newHeadTestServer(t)

	cases := []struct {
		path string
		want int
	}{
		{"/", http.StatusOK},
		{"/admin", http.StatusFound}, // ★ログイン必須がHEADでも効いている
		{"/no-such-page", http.StatusNotFound},
	}
	for _, tc := range cases {
		get, _ := send(t, http.MethodGet, srv.URL+tc.path)
		head, body := send(t, http.MethodHead, srv.URL+tc.path)

		if get.StatusCode != tc.want {
			t.Errorf("GET %s: status %d, want %d", tc.path, get.StatusCode, tc.want)
		}
		if head.StatusCode != tc.want {
			t.Errorf("HEAD %s: status %d, want %d", tc.path, head.StatusCode, tc.want)
		}
		if body != "" {
			t.Errorf("HEAD %s: 本文が返っています: %q", tc.path, body)
		}
	}
}

func TestHandler_HEADKeepsHeaders(t *testing.T) {
	srv := newHeadTestServer(t)

	head, _ := send(t, http.MethodHead, srv.URL+"/admin")

	if loc := head.Header.Get("Location"); loc != "/admin/login" {
		t.Fatalf("HEADでもリダイレクト先が返るはず: %q", loc)
	}
}

func TestHandler_GETStillReturnsBody(t *testing.T) {
	srv := newHeadTestServer(t)

	_, body := send(t, http.MethodGet, srv.URL+"/")

	if body != "トップページの本文" {
		t.Fatalf("GETの本文が変わっています: %q", body)
	}
}

// HEAD以外の依頼は書き換えないこと(POSTは今まで通りCSRFで弾かれる)。
func TestHandler_POSTIsNotRewritten(t *testing.T) {
	srv := newHeadTestServer(t)

	res, _ := send(t, http.MethodPost, srv.URL+"/form")

	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("整理券なしのPOSTは400のはず: status %d", res.StatusCode)
	}
}
