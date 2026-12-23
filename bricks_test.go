package tonkagoshop

import (
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

// The shop bricks ship inside the bundle binary; the host loads them
// before the project bricks directory (disk folders override).
func TestBundleShipsBricks(t *testing.T) {
	provider, ok := Bundle().(bundle.BrickProvider)
	if !ok {
		t.Fatal("shop bundle does not implement bundle.BrickProvider")
	}
	source := provider.Bricks()
	if source.FS == nil {
		t.Fatal("brick source FS is nil")
	}
	for _, key := range BundleManifest.BrickKeys {
		manifest, err := fs.ReadFile(source.FS, key+"/brick.json")
		if err != nil {
			t.Fatalf("brick %s manifest: %v", key, err)
		}
		if !strings.Contains(string(manifest), `"key": "`+key+`"`) {
			t.Fatalf("brick %s manifest key mismatch: %s", key, manifest)
		}
		if _, err := fs.ReadFile(source.FS, key+"/render.html"); err != nil {
			t.Fatalf("brick %s render template: %v", key, err)
		}
	}
}

// The host skips a brick whose template uses a function that bricks do not
// have, so an error would only show as a missing brick.
func TestBrickTemplatesParse(t *testing.T) {
	source := Bundle().(bundle.BrickProvider).Bricks()
	functions := template.FuncMap{
		"dict":     func(...any) map[string]any { return nil },
		"slice":    func(...any) []any { return nil },
		"contains": strings.Contains,
		"html":     func(any) template.HTML { return "" },
	}
	for _, key := range BundleManifest.BrickKeys {
		view, err := fs.ReadFile(source.FS, key+"/render.html")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := template.New(key).Funcs(functions).Parse(string(view)); err != nil {
			t.Errorf("brick %s: %v", key, err)
		}
	}
}
