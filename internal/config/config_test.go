package config

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestEnvBool(t *testing.T) {
	cases := []struct {
		value    string
		fallback bool
		want     bool
	}{
		{"", true, true},
		{"", false, false},
		{"true", false, true},
		{" TRUE ", false, true},
		{"1", false, true},
		{"yes", false, true},
		{"on", false, true},
		{"false", true, false},
		{"0", true, false},
		// 書き間違いは false。SECURE_COOKIES の打ち間違いで true のつもりが外れる点に注意。
		{"ture", true, false},
	}
	for _, tc := range cases {
		t.Setenv("TEST_BOOL", tc.value)
		if got := envBool("TEST_BOOL", tc.fallback); got != tc.want {
			t.Errorf("envBool(%q, %v) = %v, want %v", tc.value, tc.fallback, got, tc.want)
		}
	}
}

func TestEnvList(t *testing.T) {
	cases := map[string][]string{
		"":                              nil,
		"   ":                           nil,
		"172.16.0.0/12":                 {"172.16.0.0/12"},
		" 10.0.0.0/8 , ,172.16.0.0/12 ": {"10.0.0.0/8", "172.16.0.0/12"},
	}
	for value, want := range cases {
		t.Setenv("TEST_LIST", value)
		if got := envList("TEST_LIST"); !reflect.DeepEqual(got, want) {
			t.Errorf("envList(%q) = %#v, want %#v", value, got, want)
		}
	}
}

// 読めない値で 0 になると、reCAPTCHA の点数がどんな値でも通ってしまう。
func TestEnvFloat_InvalidFallsBack(t *testing.T) {
	cases := map[string]float64{
		"":      0.5,
		"0.7":   0.7,
		"abc":   0.5,
		"0,7":   0.5,
		" 0.3 ": 0.3,
	}
	for value, want := range cases {
		t.Setenv("TEST_FLOAT", value)
		if got := envFloat("TEST_FLOAT", 0.5); got != want {
			t.Errorf("envFloat(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestFeatureFlags(t *testing.T) {
	c := &Config{}
	if c.MailEnabled() || c.RecaptchaEnabled() || c.IsProduction() {
		t.Fatal("空の設定で機能が有効になっています")
	}

	c = &Config{SMTPHost: "smtp.example.com"}
	if c.MailEnabled() {
		t.Error("MAIL_FROM が無いのに MailEnabled")
	}
	c = &Config{RecaptchaSiteKey: "site"}
	if c.RecaptchaEnabled() {
		t.Error("シークレットが無いのに RecaptchaEnabled")
	}
	if !(&Config{Env: "production"}).IsProduction() {
		t.Error("production が本番と判定されません")
	}
}

func TestDSN(t *testing.T) {
	c := &Config{DBUser: "u", DBPassword: "p", DBHost: "db", DBPort: "3306", DBName: "app"}
	want := "u:p@tcp(db:3306)/app?charset=utf8mb4&parseTime=true&loc=Asia%2FTokyo"
	if got := c.DSN(); got != want {
		t.Fatalf("DSN = %q, want %q", got, want)
	}
}

func TestValidate_SecretKey(t *testing.T) {
	cases := []struct {
		name    string
		env     string
		secret  string
		wantErr bool
	}{
		{"本番でコードの初期値", "production", "dev-secret-key-change-me", true},
		{"本番で.env.exampleの見本", "production", "please-change-this-to-a-long-random-string", true},
		{"本番で変更済み", "production", "x9Qm2-long-random-value-from-token-urlsafe", false},
		{"開発中は見本のままでよい", "development", "dev-secret-key-change-me", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (&Config{Env: tc.env, SecretKey: tc.secret}).Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// .env.example の見本が placeholderSecretKeys から漏れていないこと。
// 見本だけ書き換えて、こちらを直し忘れる事故を防ぐ。
func TestValidate_KnowsEnvExamplePlaceholder(t *testing.T) {
	data, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatalf(".env.example を読めません: %v", err)
	}

	for _, line := range strings.Split(string(data), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "SECRET_KEY=")
		if !ok {
			continue
		}
		if !placeholderSecretKeys[strings.TrimSpace(value)] {
			t.Fatalf(".env.example の SECRET_KEY(%q)が placeholderSecretKeys にありません", value)
		}
		return
	}
	t.Fatal(".env.example に SECRET_KEY の行がありません")
}
