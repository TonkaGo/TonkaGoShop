package tonkagoshop

import "testing"

func TestBundleManifest(t *testing.T) {
	if BundleManifest.Key != "shop" {
		t.Fatalf("key = %q, want shop", BundleManifest.Key)
	}
	if len(BundleManifest.Navigation) != 3 {
		t.Fatalf("navigation items = %d, want 3", len(BundleManifest.Navigation))
	}
	if len(BundleManifest.ClassKeys) != 4 {
		t.Fatalf("class keys = %d, want 4", len(BundleManifest.ClassKeys))
	}
	if len(BundleManifest.BrickKeys) != 4 {
		t.Fatalf("brick keys = %d, want 4", len(BundleManifest.BrickKeys))
	}
}
