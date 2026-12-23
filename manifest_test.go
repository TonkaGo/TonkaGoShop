package tonkagoshop

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoShop/shop"
)

func TestBundleManifest(t *testing.T) {
	manifest := BundleManifest
	if manifest.Key != "shop" || len(manifest.Navigation) != len(sections) || len(manifest.BrickKeys) != 3 {
		t.Fatalf("manifest: %+v", manifest)
	}
	for i, item := range manifest.Navigation {
		if item.Permission != permissionManage || (i == 0) != item.Sidebar || i > 0 && item.Parent != "shop" {
			t.Errorf("navigation: %+v", item)
		}
	}
	schema, err := shop.Schema()
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, class := range schema.Classes {
		keys = append(keys, class.Key)
	}
	slices.Sort(keys)
	declared := slices.Clone(manifest.ClassKeys)
	slices.Sort(declared)
	if !slices.Equal(keys, declared) {
		t.Errorf("class keys %v, schema %v", declared, keys)
	}
}

func TestAdminPages(t *testing.T) {
	handler := Bundle().AdminHandler()
	get := func(method, path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader("{}")))
		return response
	}
	for _, entry := range sections {
		response := get(http.MethodGet, entry.Route())
		if !shop.SectionEnabled(entry.Key) {
			if response.Code != http.StatusFound || response.Header().Get("Location") != adminRoute+"/features" {
				t.Errorf("%s is off, but answers %d", entry.Route(), response.Code)
			}
			continue
		}
		if response.Code != http.StatusOK || strings.Count(response.Body.String(), `aria-current="page"`) != 1 {
			t.Errorf("%s: %d", entry.Route(), response.Code)
		}
	}
	for path, want := range map[string]int{
		"/orders/7": 200, "/static/admin.js": 200, "/static/shop.css": 200,
		"/unknown": 404, "/static/../admin.go": 404, "/orders/../setup/x": 404,
	} {
		if response := get(http.MethodGet, adminRoute+path); response.Code != want {
			t.Errorf("%s = %d, want %d", path, response.Code, want)
		}
	}
	// Without the access of a signed-in user the endpoints refuse.
	for _, call := range [][2]string{{"GET", "summary"}, {"GET", "stock"}, {"POST", "stock"}, {"GET", "gateways"}, {"GET", "voucher-code"}, {"GET", "setup"}, {"POST", "setup"}} {
		if response := get(call[0], adminRoute+"/api/"+call[1]); response.Code != http.StatusForbidden {
			t.Errorf("%v = %d", call, response.Code)
		}
	}
}

func TestPublicFiles(t *testing.T) {
	for _, route := range (shopBundle{}).PublicRoutes() {
		if !strings.HasPrefix(route.Path, "/shop.") {
			// Without a signed link or a gateway the other routes hide.
			response := httptest.NewRecorder()
			route.Handler.ServeHTTP(response, httptest.NewRequest(route.Method, "/x", nil))
			if response.Code != http.StatusNotFound {
				t.Errorf("%s: %d", route.Path, response.Code)
			}
			continue
		}
		response := httptest.NewRecorder()
		route.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route.Path, nil))
		if response.Code != http.StatusOK || response.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d", route.Path, response.Code)
		}
	}
}

func TestSetupTextsTranslated(t *testing.T) {
	for _, name := range shop.PageNames() {
		if adminLabels[name][0] == "" {
			t.Errorf("missing translation: %q", name)
		}
	}
}
