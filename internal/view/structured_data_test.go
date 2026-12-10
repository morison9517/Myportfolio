package view

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
)

// ldJSONPattern = トップページの <script type="application/ld+json"> の中身を取り出す。
var ldJSONPattern = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

// トップページの人物情報が、JSONとして読めて、ひらがなの読みを含んでいること。
// ★テンプレートの書き間違い(カンマ抜けなど)は画面に何も出ないので、ここで気づく。
func TestIndex_PersonStructuredData(t *testing.T) {
	r, err := NewRenderer("../../web/templates", false)
	if err != nil {
		t.Fatalf("テンプレートを読み込めません: %v", err)
	}

	w := httptest.NewRecorder()
	data := gin.H{"SiteURL": "https://example.com"}

	if err := r.Instance("index.html", data).Render(w); err != nil {
		t.Fatalf("index.html を描けません: %v", err)
	}

	match := ldJSONPattern.FindStringSubmatch(w.Body.String())
	if match == nil {
		t.Fatal("JSON-LD が見つかりません")
	}

	var person struct {
		Type          string   `json:"@type"`
		Name          string   `json:"name"`
		AlternateName []string `json:"alternateName"`
		URL           string   `json:"url"`
	}
	if err := json.Unmarshal([]byte(match[1]), &person); err != nil {
		t.Fatalf("JSON-LD がJSONとして読めません: %v\n%s", err, match[1])
	}

	if person.Type != "Person" || person.Name != "森藤 滉太" {
		t.Errorf("@type / name が違います: %q / %q", person.Type, person.Name)
	}

	for _, want := range []string{"もりとう こうた", "もりとうこうた"} {
		if !slices.Contains(person.AlternateName, want) {
			t.Errorf("alternateName に %q がありません: %v", want, person.AlternateName)
		}
	}

	if person.URL != "https://example.com/" {
		t.Errorf("url = %q, want %q", person.URL, "https://example.com/")
	}
}
