package shop

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestCheckRedemptionCapRefusesExhaustedCode(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{}}
	objects.products["/cap"] = &site.Object{Key: "cap", ClassKey: "shop_discount", Data: map[string]any{
		"kind": "code", "percent": int64(10), "code": "captest", "max_redemptions": int64(2), "active": true,
	}}
	// the fake serves List from products; a ledger row is a discount-like
	// object with the redemption class (only the count matters)
	for i := 0; i < 2; i++ {
		objects.products["/einloesung-"+string(rune('1'+i))] = &site.Object{
			Key: "einloesung", ClassKey: classRedemption, Data: map[string]any{"code": "captest"},
		}
	}
	if err := checkRedemptionCap(context.Background(), objects, "CAPTEST"); err == nil {
		t.Fatal("exhausted code accepted")
	}
	if err := checkRedemptionCap(context.Background(), objects, "other"); err != nil {
		t.Fatalf("uncapped code refused: %v", err)
	}
}
