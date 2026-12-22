package shop

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// Entries that follow the former Studio example with max_weight cost the
// same as entries with max_weight_kg.
func TestWeightBandsReadBothNames(t *testing.T) {
	for _, grid := range []string{
		`[{"max_weight_kg":1,"price":590},{"max_weight_kg":5,"price":1400}]`,
		`[{"max_weight":1,"price":590},{"max_weight":5,"price":1400}]`,
	} {
		objects := &objectsFake{products: map[string]*site.Object{"/post": {
			ID: 31, Key: "post", Path: "/post", ClassKey: classShipping,
			Data: map[string]any{"title": "Post", "price": 900, "active": true, "weight_grid": grid},
		}}}
		methods := loadShippingMethods(objects)
		if len(methods) != 1 {
			t.Fatalf("methods = %+v", methods)
		}
		for weight, want := range map[float64]int64{0.5: 590, 1: 590, 1.2: 1400, 9: 1400} {
			if got := methods[0].PriceFor(weight); got != want {
				t.Errorf("%s: %v kg costs %d, want %d", grid, weight, got, want)
			}
		}
	}
}
