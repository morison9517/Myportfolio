// =============================================================================
// main.go = アプリを起動する入口
//
// ▼ ★Goの決まり
//
//	package main と func main() があるファイルが「実行できるプログラム」になる。
//	docker compose up をすると、最終的にここが動く。
//
// ▼ ここは基本的に触らない
//
//	機能を足すときに触るのは handlers/ と models/ と web/templates/。
//
// ▼ やっていること(4ステップだけ)
//
//  1. .env を読む
//  2. DBに繋いで、表を用意する
//  3. URLの受付を組み立てる
//  4. 待ち受け開始
//
// =============================================================================
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"case_gin/internal/config"
	"case_gin/internal/database"
	"case_gin/internal/router"
)

// ヘッダーを受け取り終えるまで待つ長さ(main の http.Server で使う)。
const readHeaderTimeout = 10 * time.Second

func main() {
	// ▼ -reset-db を付けて起動すると、DBを作り直して終了する。
	//
	//	docker compose exec web go run ./cmd/server -reset-db
	//
	//	★中のデータは全部消える。列の型を変えて形が合わなくなったときに使う。
	resetDB := flag.Bool("reset-db", false, "DBの表を作り直す(中のデータは全部消える)")
	flag.Parse()

	// --- 1. 設定を読む ---
	cfg := config.Load()

	// ★本番で危ない設定(SECRET_KEY が見本のまま等)なら、ここで止める。
	//   DBに繋ぐより前に確かめるのは、原因のログを最初に出すため。
	if err := cfg.Validate(); err != nil {
		log.Fatalf("[起動失敗] %v", err)
	}

	// --- 2. DBに繋ぐ ---
	if err := database.Connect(cfg); err != nil {
		// log.Fatalf = メッセージを出してプログラムを終了する。
		// DBに繋がらないまま動かしても意味がないので、ここで止める。
		log.Fatalf("[起動失敗] DBに接続できません: %v", err)
	}

	if *resetDB {
		if err := database.Reset(); err != nil {
			log.Fatalf("[reset-db] 失敗しました: %v", err)
		}
		log.Println("[reset-db] DBの表を作り直しました")
		return
	}

	// models/ の設計図どおりに表を用意する。
	// ★起動のたびに自動で実行されるので、「表を作るコマンド」を打つ必要はない。
	if err := database.Migrate(); err != nil {
		log.Fatalf("[起動失敗] 表を作れません: %v", err)
	}

	// --- 3. 受付を組み立てる ---
	r, err := router.New(cfg)
	if err != nil {
		log.Fatalf("[起動失敗] %v", err)
	}

	// --- 4. 待ち受け開始 ---
	// ★":8080" の前にホスト名を書かない(= どこからの接続も受ける)。
	//   "localhost:8080" と書くと箱の中からしか繋がらず、
	//   「起動しているのに画面が出ない」状態になる。
	addr := ":" + cfg.Port
	log.Printf("[起動] http://localhost%s で待ち受けます", addr)

	// ★r.Run(addr) ではなく http.Server を自分で組み立てている理由
	//   router.Handler で包まないと、HEAD の依頼が全部404になるため(router.go 参照)。
	server := &http.Server{
		Addr:    addr,
		Handler: router.Handler(r),

		// ★見出し(ヘッダー)を少しずつしか送ってこない相手を、いつまでも待たない。
		//   待ち続けると、わざと遅く送る相手だけで接続が埋まってしまう。
		ReadHeaderTimeout: readHeaderTimeout,
	}

	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("[起動失敗] %v", err)
	}
}
