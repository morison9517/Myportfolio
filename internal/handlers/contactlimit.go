// =============================================================================
// contactlimit.go = 問い合わせの送りすぎを止める仕掛け
//
// ▼ なぜ必要か
//
//	問い合わせを1件受けるたびに、入力されたアドレスへ自動返信を送っている。
//	回数に上限が無いと、他人のアドレスを入れて何百回も送信するだけで、
//	こちらのドメインから迷惑メールを送らせることができてしまう
//	(相手に迷惑がかかるうえ、ドメインの評判が落ちて普通のメールまで届かなくなる)。
//	reCAPTCHA が効いていても、Googleに繋がらないときは素通しにしているので、
//	回数の上限は別に持っておく。
//
// ▼ 決めごと
//
//	同じアクセス元(IP)からは、1時間に5件まで。
//	数えるのは「入力チェックとスパム対策を通って、実際に保存する」ときだけ。
//	入力の間違いで弾かれた分は数えない(直して送り直せるように)。
//
// ▼ ★記録はアプリの中にしか無い
//
//	loginlimit.go と同じ。再起動すると数え直しになる。
//	サーバーを複数台にするときは、DBやRedisなど共通の置き場に移すこと。
//
// =============================================================================
package handlers

import (
	"sync"
	"time"
)

const (
	// 時間内に受け付ける件数。
	maxContactsPerWindow = 5

	// 数える時間の幅。
	contactWindow = time.Hour
)

var (
	contactLogMu sync.Mutex

	// IPごとの「受け付けた時刻」の一覧。
	contactLog = make(map[string][]time.Time)
)

// reserveContactSlot = 受け付けてよければ1件分を記録して true を返す。
//
// ★「確かめる」と「記録する」を1回のロックの中でまとめてやる。
//
//	別々の関数にすると、同時に送られた何件もが「まだ枠がある」と判断され、
//	全部通ってしまう(確かめてから記録するまでの隙間を突かれる)。
func reserveContactSlot(ip string, now time.Time) bool {
	contactLogMu.Lock()
	defer contactLogMu.Unlock()

	sweepOldContacts(now)

	recent := contactLog[ip]
	if len(recent) >= maxContactsPerWindow {
		return false
	}

	contactLog[ip] = append(recent, now)
	return true
}

// sweepOldContacts = 時間の幅から外れた記録を捨てる。
//
// ★呼び出し側で contactLogMu.Lock() 済みであること。
//
// ★捨てないと、IPを変えながら送られた分だけ記録が増え続け、
//
//	アプリの使うメモリが際限なく膨らむ。
func sweepOldContacts(now time.Time) {
	cutoff := now.Add(-contactWindow)

	for ip, times := range contactLog {
		var kept []time.Time
		for _, t := range times {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}

		if len(kept) == 0 {
			delete(contactLog, ip)
		} else {
			contactLog[ip] = kept
		}
	}
}
