package shop

import "testing"

func TestBelowFindsContentOfOthers(t *testing.T) {
	parents := []string{"/de/shop", "/de/shop/cart"}
	for path, want := range map[string]string{
		"/de/shop/terms": "/de/shop/terms", "/de/shop/cart/help": "/de/shop/cart/help",
		"/de/shopping": "", "/de": "", "/de/shop": "", "/en/shop/terms": "",
	} {
		if got := below(parents, []string{"/", path}); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}
