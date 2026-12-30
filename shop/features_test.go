package shop

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func switchFeatures(t *testing.T, states map[string]bool) {
	t.Helper()
	if err := SaveFeatures(context.Background(), states); err != nil {
		t.Fatal(err)
	}
}

func allFeatures(state bool) map[string]bool {
	states := map[string]bool{}
	for _, feature := range features {
		states[feature.Key] = state
	}
	return states
}

func TestFeaturesAreStoredOnce(t *testing.T) {
	host, _ := newHost(t)
	if !FeatureEnabled(FeatureReviews) || FeatureEnabled("unknown") || !SectionEnabled("orders") {
		t.Fatal("standard state")
	}
	switchFeatures(t, map[string]bool{FeatureReviews: false})
	switchFeatures(t, map[string]bool{FeatureReturns: false})
	if FeatureEnabled(FeatureReviews) || FeatureEnabled(FeatureReturns) || !FeatureEnabled(FeatureStock) {
		t.Fatal("an unnamed feature must keep its state", featureMap())
	}
	if SectionEnabled("reviews") || !SectionEnabled("setup") || !SectionEnabled("features") {
		t.Fatal("sections")
	}
	if len(host.objects) != 1 {
		t.Fatal("one settings object expected", len(host.objects))
	}
	if err := SaveFeatures(context.Background(), map[string]bool{"admin": true}); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatal(err)
	}
	// A change in the object editor of the Studio counts as soon as it is published.
	if err := host.UpdateObject(context.Background(), bundle.Access{}, host.objects[0].ID, map[string]any{FeatureReviews: true}); err != nil || FeatureEnabled(FeatureReviews) {
		t.Fatal("a draft must not count", err)
	}
	if err := host.PublishObject(context.Background(), bundle.Access{}, host.objects[0].ID); err != nil || !FeatureEnabled(FeatureReviews) {
		t.Fatal(err)
	}
}

// Without any extra the shop still sells, and nothing that is off works
// through a form that somebody sends by hand.
func TestShopWithoutFeatures(t *testing.T) {
	host, _ := newHost(t)
	objects := formHost{host}
	host.add(productsFolder, classProduct, true, map[string]any{"key": "tasse", "title": "Cup", "price": "2500", "price_eur": "2000", "stock": "1"})
	host.add(productsFolder, classProduct, true, map[string]any{"key": "zelt", "title": "Tent", "price": "2500", "price_day": "900", "product_type": typeRental})
	host.add(productsFolder, classProduct, true, map[string]any{"key": "karte", "title": "Voucher", "price": "5000", "product_type": typeVoucher})
	host.add("/shop-rabatte", "shop_discount", true, map[string]any{"kind": "quantity", "percent": "10", "min_quantity": "1", "active": true})
	host.add("/shop-steuern", classTax, true, map[string]any{"title": "CH", "rate": "8.1", "category": "standard", "active": true})
	host.add(voucherFolder, classVoucher, false, map[string]any{"code": "AAAA-BBBB-CCCC-DDDD", "amount": "5000", "balance": "5000", "currency": "CHF", "active": true})

	lines := []CartLine{{Product: "tasse", Quantity: 3}, {Product: "zelt", Quantity: 1}, {Product: "karte", Quantity: 1}}
	cart, _ := repriceCartCurrency(objects, lines, "", "", "", "")
	if len(cart.Positions) != 2 || !cart.Short || !cart.NeedsShipping || cart.Total != 3*2250+5000 {
		t.Fatalf("with all features: %+v", cart)
	}
	if voucher, _, _ := usableVoucher(context.Background(), objects, "AAAA-BBBB-CCCC-DDDD", "CHF"); voucher == nil {
		t.Fatal("the voucher does not pay")
	}
	switchFeatures(t, allFeatures(false))
	cart, missing := repriceCartCurrency(objects, lines, "", "", "", "")
	if len(cart.Positions) != 1 || len(missing) != 2 || cart.Short || cart.NeedsShipping || cart.Total != 7500 {
		t.Fatalf("without features: %+v %v", cart, missing)
	}
	if voucher, _, _ := usableVoucher(context.Background(), objects, "AAAA-BBBB-CCCC-DDDD", "CHF"); voucher != nil {
		t.Error("a voucher still pays")
	}
	if len(loadTaxes(context.Background(), objects)) != 0 || len(shopCurrencies(objects)) != 1 {
		t.Error("taxes or currencies are still there")
	}
	if links := linksFor(context.Background(), "", "en"); links.Account != "" || links.Rental != "" || links.Cart == "" {
		t.Errorf("%+v", links)
	}
	if account := accountOf(map[string]site.FlowObject{accountFlow: {Path: customersFolder + "/a", Data: map[string]any{"email": "a@example.test"}}}); account != nil {
		t.Error("a former sign-in still counts")
	}
	for _, registration := range Registrations() {
		if registration.Template != templateAccount && registration.Template != templateRental {
			continue
		}
		result, err := registration.Form(context.Background(), site.DocumentFormRequest{Language: "de", Objects: objects, Values: url.Values{"action": {"link"}, "email": {"a@example.test"}}})
		if err != nil || len(result.Errors) != 1 {
			t.Errorf("%s answers %+v, %v", registration.Template, result, err)
		}
		data, err := registration.Controller(context.Background(), site.DocumentRequest{Objects: objects, Language: "de"})
		if err != nil || data["Off"] != true {
			t.Errorf("%s shows %v, %v", registration.Template, data, err)
		}
	}
}

func TestCancelledOrderReturnsOnlyBookedPieces(t *testing.T) {
	items := map[string]any{"cart_items": []any{map[string]any{"product": "bike", "quantity": 2}}}
	for name, test := range map[string]struct {
		rows any
		want int64
	}{"older order": {nil, 2}, "nothing booked": {stockRows(nil), 0}, "booked": {stockRows(map[string]int64{"bike": 1}), 1}, "damaged": {"{", 0}} {
		order := maps.Clone(items)
		if test.rows != nil {
			order["stock_rows"] = test.rows
		}
		if got := bookedPieces(order)["bike"]; got != test.want {
			t.Errorf("%s: %d pieces, want %d", name, got, test.want)
		}
	}
}
