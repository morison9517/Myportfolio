package mailer

import (
	"bytes"
	"encoding/base64"
	"mime"
	"net/mail"
	"strings"
	"testing"

	"case_gin/internal/config"
)

func withConfig(t *testing.T, c *config.Config) {
	t.Helper()
	prev := cfg
	cfg = c
	t.Cleanup(func() { cfg = prev })
}

func TestBuild_ProducesParsableMessage(t *testing.T) {
	withConfig(t, &config.Config{MailFrom: "contact@example.com", MailFromName: "mrrn.jp"})

	raw := build(Message{
		To:      "taro@example.com",
		Subject: "お問い合わせを受け付けました",
		Body:    "1行目\n2行目",
	})

	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("メールとして読めません: %v", err)
	}

	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil {
		t.Fatalf("From が壊れています: %v", err)
	}
	if from.Address != "contact@example.com" || from.Name != "mrrn.jp" {
		t.Fatalf("From = %+v", from)
	}

	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subject != "お問い合わせを受け付けました" {
		t.Fatalf("Subject = %q (err %v)", subject, err)
	}

	var body bytes.Buffer
	if _, err := body.ReadFrom(msg.Body); err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(body.String(), "\r\n", ""))
	if err != nil {
		t.Fatalf("本文のbase64が壊れています: %v", err)
	}
	if string(decoded) != "1行目\r\n2行目" {
		t.Fatalf("本文 = %q", decoded)
	}
}

// 件名に改行が混ざっても、ヘッダーが増えない(Bccを足されない)こと。
func TestBuild_SubjectCannotInjectHeaders(t *testing.T) {
	withConfig(t, &config.Config{MailFrom: "contact@example.com"})

	raw := build(Message{
		To:      "owner@example.com",
		Subject: "[お問い合わせ] x\r\nBcc: victim@example.com\r\n 様より",
		Body:    "x",
	})

	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("メールとして読めません: %v", err)
	}
	if bcc := msg.Header.Get("Bcc"); bcc != "" {
		t.Fatalf("件名からBccを足されました: %q", bcc)
	}
}

func TestBuild_NoReplyToUnlessSet(t *testing.T) {
	withConfig(t, &config.Config{MailFrom: "contact@example.com"})

	if strings.Contains(string(build(Message{To: "a@example.com"})), "Reply-To:") {
		t.Fatal("ReplyTo を指定していないのに付いています")
	}
	if !strings.Contains(string(build(Message{To: "a@example.com", ReplyTo: "b@example.com"})), "Reply-To: b@example.com\r\n") {
		t.Fatal("ReplyTo が付いていません")
	}
}

func TestWrapBase64_LinesAreShort(t *testing.T) {
	in := strings.Repeat("A", 76*3+5)
	out := wrapBase64(in)

	if !strings.HasSuffix(out, "\r\n") {
		t.Fatal("最後が改行で終わっていません")
	}
	lines := strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n")
	if len(lines) != 4 {
		t.Fatalf("行数 %d, want 4", len(lines))
	}
	for i, l := range lines {
		if len(l) > 76 {
			t.Fatalf("%d行目が長すぎます: %d", i, len(l))
		}
	}
	if strings.Join(lines, "") != in {
		t.Fatal("折り返しで中身が変わりました")
	}
}

func TestSend_NoConfigDoesNothing(t *testing.T) {
	withConfig(t, &config.Config{})

	if err := Send(Message{To: "a@example.com", Subject: "x", Body: "x"}); err != nil {
		t.Fatalf("設定が無いときは成功扱いのはず: %v", err)
	}
}
