package shop

import (
	"context"
	"fmt"
	"testing"
)

// A variant without its own stock has the stock of its product.
func TestStockOfVariantsIsInherited(t *testing.T) {
	host, _ := newHost(t)
	ctx := context.Background()
	host.add(productsFolder, classProduct, true, map[string]any{"key": "tent", "title": "Tent", "stock": "5"})
	host.add(productsFolder, classProduct, true, map[string]any{"key": "tent/red"})
	host.add(productsFolder, classProduct, true, map[string]any{"key": "tent/blue", "title": "Blue", "stock": "2"})
	host.add(productsFolder, classProduct, false, map[string]any{"key": "draft", "title": "Draft", "stock": "9"})
	levels := func() string {
		t.Helper()
		list, err := StockLevels(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(list)
	}
	if got, want := levels(), "[{tent Tent true 5 5 []} {tent/red Tent, red true 5 5 []} {tent/blue Tent, Blue true 2 2 []}]"; got != want {
		t.Errorf("levels = %s, want %s", got, want)
	}
	if err := SetAvailable(ctx, "tent/red", 3); err != nil {
		t.Fatal(err)
	}
	if got, want := levels(), "[{tent Tent true 5 5 []} {tent/red Tent, red true 5 3 []} {tent/blue Tent, Blue true 2 2 []}]"; got != want {
		t.Errorf("after the count = %s, want %s", got, want)
	}
	if err := SetAvailable(ctx, "missing", 3); err == nil {
		t.Error("an unknown product has a stock")
	}
}
