package shop

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// visibilityProduct builds a published shop_product with the
// Stufe-4 visibility fields (countries + target).
func visibilityProduct(key string, extra map[string]any) *site.Object {
	data := map[string]any{
		"title":        "Sichtbar-Test",
		"price":        1000,
		"stock":        5,
		"active":       true,
		"product_type": "kauf",
	}
	for k, v := range extra {
		data[k] = v
	}
	return &site.Object{
		ID: 900, Key: key, Path: productsFolder + "/" + key,
		ClassKey: classProduct, Data: data,
	}
}

func visibilityFake(products ...*site.Object) *objectsFake {
	fake := &objectsFake{products: map[string]*site.Object{}}
	for _, product := range products {
		fake.products[product.Path] = product
	}
	return fake
}

func TestProductVisibleForRules(t *testing.T) {
	all := map[string]any{}
	if !productVisibleFor(all, "", "", "") {
		t.Fatal("unrestricted product must be visible anonymously")
	}
	chOnly := map[string]any{"countries": []any{"CH"}}
	if productVisibleFor(chOnly, "", "", "") {
		t.Fatal("CH-only product must stay hidden without a country")
	}
	if !productVisibleFor(chOnly, "CH", "", "") {
		t.Fatal("CH-only product must show for CH")
	}
	if productVisibleFor(chOnly, "DE", "", "") {
		t.Fatal("CH-only product must hide for DE")
	}
	groupOnly := map[string]any{"visible_target": "group", "group": "stammkunden"}
	if productVisibleFor(groupOnly, "", "vip@kunde.ch", "") {
		t.Fatal("group product must hide without the group")
	}
	if !productVisibleFor(groupOnly, "", "vip@kunde.ch", "stammkunden") {
		t.Fatal("group product must show for group members")
	}
	customerOnly := map[string]any{"visible_target": "customer", "customer_email": "Stamm@Kunde.CH"}
	if !productVisibleFor(customerOnly, "", "stamm@kunde.ch", "") {
		t.Fatal("customer product must show for that e-mail (case-insensitive)")
	}
	if productVisibleFor(customerOnly, "", "other@kunde.ch", "") {
		t.Fatal("customer product must hide for other e-mails")
	}
}

func TestProductPageVisibility(t *testing.T) {
	// A CH-only product does not exist on its detail page without a
	// country, and shows with ?country=CH.
	fake := visibilityFake(visibilityProduct("ch-only", map[string]any{"countries": []any{"CH"}}))
	anon, err := productPage(context.Background(), site.DocumentRequest{
		Objects: fake, Query: url.Values{"product": {"ch-only"}},
	})
	if err != nil {
		t.Fatalf("productPage: %v", err)
	}
	if _, ok := anon["Product"]; ok {
		t.Fatal("CH-only product must be hidden on the detail page anonymously")
	}
	forCH, err := productPage(context.Background(), site.DocumentRequest{
		Objects: fake, Query: url.Values{"product": {"ch-only"}, "country": {"CH"}},
	})
	if err != nil {
		t.Fatalf("productPage CH: %v", err)
	}
	if _, ok := forCH["Product"]; !ok {
		t.Fatal("CH-only product must show with ?country=CH")
	}
	forDE, err := productPage(context.Background(), site.DocumentRequest{
		Objects: fake, Query: url.Values{"product": {"ch-only"}, "country": {"DE"}},
	})
	if err != nil {
		t.Fatalf("productPage DE: %v", err)
	}
	if _, ok := forDE["Product"]; ok {
		t.Fatal("CH-only product must hide with ?country=DE")
	}
	// Unrestricted products stay reachable (legacy behaviour).
	fake2 := visibilityFake(visibilityProduct("open", nil))
	open, err := productPage(context.Background(), site.DocumentRequest{
		Objects: fake2, Query: url.Values{"product": {"open"}},
	})
	if err != nil {
		t.Fatalf("productPage open: %v", err)
	}
	if _, ok := open["Product"]; !ok {
		t.Fatal("unrestricted product must show anonymously")
	}
}

func TestCheckoutCountryRestrictedProduct(t *testing.T) {
	fake := visibilityFake(visibilityProduct("ch-only", map[string]any{"countries": []any{"CH"}}))
	values := url.Values{
		"product":  {"ch-only"},
		"quantity": {"1"},
		"name":     {"Maria Muster"},
		"email":    {"maria@kunde.ch"},
		"address":  {"Bahnhofstrasse 1, 8001 Zürich"},
		"country":  {"DE"},
	}
	_, errors, err := parseCheckout(fake, values, nil)
	if err != nil {
		t.Fatalf("parseCheckout: %v", err)
	}
	if errors["product"] == "" {
		t.Fatal("CH-only product must not be orderable into DE")
	}
	values.Set("country", "CH")
	input, errors, err := parseCheckout(fake, values, nil)
	if err != nil {
		t.Fatalf("parseCheckout CH: %v", err)
	}
	if len(errors) > 0 {
		t.Fatalf("CH checkout must validate, got %v", errors)
	}
	if input.Cart.Empty {
		t.Fatal("CH checkout cart must not be empty")
	}
}

func TestPaymentCountryTarget(t *testing.T) {
	payments := []map[string]any{
		{"provider": "prepay", "active": true, "target": "all"},
		{"provider": "invoice", "active": true, "target": "all", "countries": []any{"CH"}},
	}
	fake := paymentObjectsFake(payments, []string{"p-pre", "p-inv"}, nil)
	methods := loadPaymentMethods(fake)
	if len(methods) != 2 {
		t.Fatalf("methods = %d, want 2: %+v", len(methods), methods)
	}
	// Anonymous preview (no country): the CH-only method is hidden.
	preview := paymentMethodsFor(fake, "")
	if len(preview) != 1 || preview[0].Key != "prepay" {
		t.Fatalf("preview methods: %+v", preview)
	}
	// CH checkout: both methods.
	forCH := paymentMethodsForCountry(fake, "maria@kunde.ch", "CH")
	if len(forCH) != 2 {
		t.Fatalf("CH methods = %d, want 2: %+v", len(forCH), forCH)
	}
	// DE checkout: invoice (CH only) does not exist.
	forDE := paymentMethodsForCountry(fake, "maria@kunde.ch", "DE")
	if len(forDE) != 1 || forDE[0].Key != "prepay" {
		t.Fatalf("DE methods: %+v", forDE)
	}
	// Checkout end-to-end: submitting the CH-only method into DE is
	// a payment field error.
	product := visibilityFake(visibilityProduct("bohne", nil))
	for path, object := range fake.products {
		product.products[path] = object
	}
	values := url.Values{
		"product":  {"bohne"},
		"quantity": {"1"},
		"name":     {"Maria Muster"},
		"email":    {"maria@kunde.ch"},
		"address":  {"Bahnhofstrasse 1, 8001 Zürich"},
		"country":  {"DE"},
		"payment":  {"invoice"},
	}
	_, errors, err := parseCheckout(product, values, nil)
	if err != nil {
		t.Fatalf("parseCheckout payment: %v", err)
	}
	if errors["payment"] == "" {
		t.Fatal("CH-only payment submitted into DE must be a field error")
	}
}

func TestEditorialRelatedVisibility(t *testing.T) {
	main := visibilityProduct("bohne", map[string]any{"related": "ch-only,open"})
	chOnly := visibilityProduct("ch-only", map[string]any{"countries": []any{"CH"}})
	open := visibilityProduct("open", nil)
	fake := visibilityFake(main, chOnly, open)
	views := editorialRelated(fake, main)
	if len(views) != 1 || views[0].Object.Key != "open" {
		t.Fatalf("editorial related must hide CH-only anonymously: %+v", views)
	}
	if !strings.Contains("open", views[0].Object.Key) {
		t.Fatal("sanity")
	}
}
