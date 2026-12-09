// =============================================================================
// router.go = URLの受付をまとめて組み立てる場所
//
// ★このファイルは土台です。普段は触りません。
//
//	URLを増やしたいときに触るのは handlers/ の中のファイルです。
//	ここを触るのは「新しい担当ファイルを増やしたとき」だけ(下に2行足す)。
//
// ▼ 上から順に「通り道」を作っていくイメージ
//
//	ブラウザ
//	  ↓
//	[静的ファイル] CSS・JS・画像はここで直接返す(下の仕掛けを通らない)
//	  ↓
//	[セッション]   ブラウザのメモを読めるようにする
//	  ↓
//	[成りすまし対策] 送信に整理券が付いているか確認する
//	  ↓
//	[各ページ]     handlers/ の中の関数
//
// =============================================================================
package router

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"case_gin/internal/config"
	"case_gin/internal/handlers"
	"case_gin/internal/mailer"
	"case_gin/internal/middleware"
	"case_gin/internal/models"
	"case_gin/internal/recaptcha"
	"case_gin/internal/view"
)

// ファイルの置き場所。プロジェクトの入口(compose.ymlのある場所)から見た位置。
const (
	templateDir = "web/templates"
	staticDir   = "web/static"

	// 作品の .md の置き場所(models/product_load.go が読む)。
	// ★web/ の下に置いているのは、本番の箱(Dockerfile)に入るのが web/ だけだから。
	productDir = "web/content/products"
)

// New = アプリの受付を組み立てて返す。
func New(cfg *config.Config) (*gin.Engine, error) {
	// 本番では起動ログを静かにし、デバッグ用の警告も出さないモードにする。
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	// gin.Default() = 「アクセスの記録」と「異常時に落ちない仕掛け」が
	// 最初から付いた受付。
	// 異常時に落ちない仕掛けがあるので、1か所でエラーが出てもアプリ全体は止まらない。
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	// アップロードの受け皿サイズ。
	// ★本当の上限は本番のNginx側でも設定する(でないと巨大ファイルで詰まる)。
	r.MaxMultipartMemory = 16 << 20 // 16MB

	// ★「アクセス元のIPをどこまで信用するか」の設定。
	//
	//   Nginxを前に置くと、Ginから見た相手はNginxになってしまう。
	//   本当のアクセス元はヘッダーに書いてあるが、それを無条件で信じると
	//   利用者が自分でヘッダーを詐称してIPを偽れてしまう。
	//   そこで「このアドレスから来たヘッダーなら信じてよい」を指定する。
	//
	//   開発中は空(誰も信用しない)。本番は .env の TRUSTED_PROXIES に
	//   Nginxのアドレス範囲を書く(手順は docs/DEPLOY.md)。
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, err
	}

	// --- メールを送る係に設定を渡す ---
	// ★設定が無ければ送らないだけなので、ここで失敗することはない。
	mailer.Setup(cfg)

	// --- 問い合わせのスパム対策(reCAPTCHA)に設定を渡す ---
	// ★こちらも鍵が無ければ検証しないだけで、失敗することはない。
	recaptcha.Setup(cfg)

	// --- 画面の型紙(base.html)を使えるようにする ---
	renderer, err := view.Setup(cfg, templateDir)
	if err != nil {
		return nil, err
	}
	r.HTMLRender = renderer

	// --- 作品(web/content/products/*.md)を読み込む ---
	// ★書き間違いがあればここで起動を止める。壊れたまま公開しないため。
	//   開発中だけ、ページを開くたびに読み直す(保存して更新すれば反映される)。
	if err := models.SetupProducts(productDir, !cfg.IsProduction()); err != nil {
		return nil, fmt.Errorf("作品の読み込みに失敗しました: %w", err)
	}

	// --- CSS / JS / 画像 ---
	// ★ここを Use より先に書いている理由
	//   Ginは「Useより後に登録したURL」にだけ仕掛けを適用する。
	//   先に書くことで、画像1枚読むたびに共通の仕掛けが走るのを避けられる。
	r.Static("/static", staticDir)

	// --- サイト直下の /favicon.ico ---
	// ★HTMLを返さないURL(/health のようなJSON)や、<link rel="icon"> を読む前の
	//   ブラウザは、最後の手段としてサイト直下の /favicon.ico を取りに来る。
	//   ここで応答しておくと、どのURLでもタブにアイコンが出る。
	r.StaticFile("/favicon.ico", staticDir+"/tabicon.png")

	// --- サイト直下の /robots.txt ---
	// ★検索エンジンはサイト直下しか見に来ない。
	//   /static/robots.txt に置いてあっても読まれないので、ここで配る。
	r.StaticFile("/robots.txt", staticDir+"/robots.txt")

	// --- 利用者が上げたファイル(プロフィールアイコンなど) ---
	// ★開発モードのときだけ、Ginが自分で画像を配る。
	//   本番ではNginxが配るので登録しない(compose.prod.yml 参照)。
	if !cfg.IsProduction() {
		r.Static("/media", cfg.UploadDir)
	}

	// --- 全ページ共通の仕掛け(順番に意味がある) ---
	// ★2つ目の引数が「HTTPSのときだけメモ(Cookie)を送る」の指定。
	//   本番でも練習中はHTTPなので、.env の SECURE_COOKIES で切り替えられる。
	r.Use(middleware.NoCache())
	r.Use(middleware.Session(cfg.SecretKey, cfg.IsProduction() && cfg.SecureCookies))
	r.Use(middleware.CSRF())

	// --- 担当ごとの受付を取り付ける ---
	// ★新しい担当ファイル(例:handlers/room.go)を作ったら、ここに1行足す。
	handlers.RegisterPageRoutes(r)
	handlers.RegisterAPIRoutes(r)
	handlers.RegisterContactRoutes(r, cfg)
	handlers.RegisterAdminRoutes(r, cfg)

	// エラー画面(404など)。どのURLにも当てはまらなかったときの受け皿なので、
	// 読む順が分かりやすいように最後に置いている。
	handlers.RegisterErrorRoutes(r)

	return r, nil
}

// Handler = 受付(Gin)を、HEADにも答えられる形で包んで返す。main.go から使う。
//
// ▼ なぜ必要か
//
//	HEAD は「中身は要らないので、返事の見出し(ヘッダー)だけください」という依頼。
//	死活監視やリンクチェッカーがよく使う。
//	ところが Gin は r.GET で登録したURLに HEAD を通さないので、
//	全ページが「404 見つからない」になり、サイトが落ちていると判断されてしまう。
//
// ▼ ★URLごとに r.HEAD を足さない理由
//
//	足し忘れが起きるうえ、/admin のように Group に付けたログイン必須の仕掛けを
//	写し漏らすと、HEAD だけ素通りになる。
//	ここで「HEAD は GET として処理する」と1か所で決めれば、
//	仕掛けもページもGETとまったく同じ道を通る。
//
// ▼ ★本文はどこで消えるのか
//
//	Goの http.Server は、元の依頼が HEAD なら書かれた本文を送らない。
//	Gin に渡すのは GET に書き換えた写しなので、元の依頼は HEAD のまま残り、
//	見出しだけが返る。
func Handler(engine *gin.Engine) http.Handler {
	inner := engine.Handler()

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodHead {
			// ★元の依頼は書き換えない(写しを作る)。
			//   書き換えると http.Server が HEAD だと分からなくなり、本文まで送ってしまう。
			asGet := req.Clone(req.Context())
			asGet.Method = http.MethodGet
			inner.ServeHTTP(w, asGet)
			return
		}

		inner.ServeHTTP(w, req)
	})
}
