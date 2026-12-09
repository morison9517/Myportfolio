---
name: Chorus
date: 2024-03
event: Kloudハッカソン#4
award: デザイン賞
image: Chorus-dark.png
outline: true
summary: 音楽が、人と人・まだ知らない音楽との架け橋になるSNS。Spotify の楽曲にコメントを添えて投稿し、ユーザー同士で共有できます。

tech:
  - Django
  - SQLite
  - { name: Spotify Web API, icon: skills/spotify.png }
  - Nginx
  - { name: gunicorn, icon: skills/gunicorn.png }
infra:
  - { name: Azure Virtual Machine, icon: infra/VM.png }
  - { name: Amazon S3, icon: infra/s3.png }
  - { name: Amazon Route 53, icon: infra/route53.png }
members:
  - { name: somando, url: "https://github.com/somando" }
links:
  - { label: GitHub, url: "https://github.com/Ersteller-team/Chorus" }
  - { label: Speaker Deck, url: "https://speakerdeck.com/somando/chorus-kloudhatukason-number-4" }
  - { label: Kloudハッカソン#4 イベントレポート, url: "https://kloud.community/Report/kloud-hackathon-4" }
---

## 搭載した機能

Spotify Web API を使っているので、Spotify にある楽曲はすべて扱えます。
どのページもスマホとPCの両方に対応しており、メニューはスマホでは画面の下、PCでは画面の左に出ます。

### Home

- ユーザーが投稿した楽曲が並びます
- アルバムアートを押すと、その楽曲のページへ移ります

![Chorus のホーム画面。投稿された楽曲のアルバムアートが3列のタイルで並び、左側にメニューがある](Chorus/home.png "Home")

### Song

- 楽曲ごとの情報と、その楽曲への投稿を見られます
- Spotify の埋め込みプレイヤーで試聴できます
- アーティスト名・アルバム名から、それぞれのページへ移れます
- 同じ曲がほかのアルバムにも入っているときは、それも確認できます
- このページから、そのまま投稿ページへ進めます

![楽曲のページ。アルバムアートと曲名、フォローボタン、Spotify の埋め込みプレイヤーが並ぶ](Chorus/song1.png "楽曲の情報と試聴") ![同じ楽曲のページの下のほう。ほかのアルバムに入っている同じ曲と、ユーザーの投稿が並ぶ](Chorus/song2.png "ほかのアルバムに入っている同じ曲と投稿")

### Search

- 検索結果を、楽曲・アーティスト・アルバム・プレイリストに分けて表示します
- Spotify のリンクを貼り付けると、対応するページへ直接移ります

![検索画面。アーティスト名で検索した結果が、Tracks・Artists・Albums・Playlists のタブに分かれて並ぶ](Chorus/search.png "Search")

### Spotify

- Spotify のアカウントでログインすると(OAuth 2.0)、最近再生した楽曲を取り込めます
- 再生中は、いま流れている曲と再生キューを表示します
- Spotify Premium の利用者は、再生・一時停止・曲戻し・曲送りを Chorus から操作できます

![Spotify のページ。最近再生した楽曲が並び、再生中の曲に音符の印が付き、下に再生・一時停止・曲送りのボタンがある](Chorus/spotify.png "再生中の曲と、再生の操作")

### My Library

- Spotify のライブラリ(お気に入り・フォローしたもの)を、種類ごとに分けて表示します
- ライブラリにある楽曲を、まとめて Chorus でフォローできます

![マイライブラリの画面。Tracks のタブが選ばれ、「Tracksの楽曲を全てフォロー」ボタンの下に楽曲が並ぶ](Chorus/library.png "My Library")

## ハッカソン

高専生限定の [Kloudハッカソン#4](https://kloud.community/Report/kloud-hackathon-4) に2人チームで参加しました。
2週間の開発期間で、Django を使ったモデルなどバックエンド部分を担当しました。

見た目だけでなく「音楽でつながる」というアイデアも評価され、デザイン賞をいただきました。

![授賞の様子。「Ersteller」のスライドの前で、賞を受け取っている](Chorus/award.jpg "デザイン賞の授賞")
