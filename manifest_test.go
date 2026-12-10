package tonkagoshop

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBundleManifest(t *testing.T) {
	if BundleManifest.Key != "shop" {
		t.Fatalf("key = %q, want shop", BundleManifest.Key)
	}
	if len(BundleManifest.Navigation) != 4 {
		t.Fatalf("navigation items = %d, want 4", len(BundleManifest.Navigation))
	}
	if len(BundleManifest.ClassKeys) != 4 {
		t.Fatalf("class keys = %d, want 4", len(BundleManifest.ClassKeys))
	}
	if len(BundleManifest.BrickKeys) != 4 {
		t.Fatalf("brick keys = %d, want 4", len(BundleManifest.BrickKeys))
	}
}

func TestStudioModuleAndExistingPages(t *testing.T) {
	handler := Bundle().AdminHandler()
	for _, path := range []string{"/admin/plugins/shop/products", "/admin/plugins/shop/orders", "/admin/plugins/shop/reservations"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: status=%d type=%s", path, response.Code, response.Header().Get("Content-Type"))
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/plugins/shop"+BundleManifest.StudioModule, nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Header().Get("Content-Type"), "javascript") || !strings.Contains(response.Body.String(), "export function init(sdk)") {
		t.Fatalf("studio module: status=%d type=%s", response.Code, response.Header().Get("Content-Type"))
	}
}
