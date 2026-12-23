package tonkagoshop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoShop/shop"
)

var templateTextPattern = regexp.MustCompile(`\{\{-?\s*t\s+("(?:[^"\\]|\\.)*")`)

// scriptCommentPattern matches string literals too, so that "//" inside
// a string does not start a comment.
var scriptCommentPattern = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|//[^\n]*|/\*(?s:.*?)\*/`)

func TestAdminTextsTranslated(t *testing.T) {
	texts := append([]string{}, adminScriptTexts()...)
	if len(texts) == 0 {
		t.Fatal("no texts found in admin.js")
	}
	paths, err := filepath.Glob("admin/templates/*.html")
	if err != nil || len(paths) == 0 {
		t.Fatal(paths, err)
	}
	for _, path := range paths {
		page, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range templateTextPattern.FindAllSubmatch(page, -1) {
			var text string
			if err := json.Unmarshal(match[1], &text); err != nil {
				t.Fatal(path, string(match[1]), err)
			}
			texts = append(texts, text)
		}
	}
	for _, feature := range shop.Features() {
		texts = append(texts, feature.Label, feature.Hint)
	}
	for _, text := range texts {
		row := adminLabels[text]
		for i, lang := range []string{"de", "fr", "it", "es"} {
			if row[i] == "" {
				t.Errorf("missing %s translation: %q", lang, text)
			}
		}
	}
}

func TestAdminScriptIsEnglish(t *testing.T) {
	script, err := os.ReadFile("admin/static/admin.js")
	if err != nil {
		t.Fatal(err)
	}
	code := scriptCommentPattern.ReplaceAllStringFunc(string(script), func(match string) string {
		if strings.HasPrefix(match, "/") {
			return ""
		}
		return match
	})
	for _, line := range strings.Split(code, "\n") {
		if strings.ContainsAny(line, "äöüÄÖÜß") {
			t.Errorf("German text in admin.js: %s", strings.TrimSpace(line))
		}
	}
}
