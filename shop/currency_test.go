package shop

import (
	"context"
	"net/url"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

func currencyTestObjects() *objectsFake {
	return &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(),
		"/kurs-eur": {ID: 30, Key: "kurs-eur", Path: "/kurs-eur", ClassKey: "shop_currency",
			Data: map[string]any{"from": "CHF", "to": "EUR", "rate": 1.10}},
	}}
}

func TestCurrencyConversionAndFallback(t *testing.T) {
	rates := map[string]map[string]float64{"CHF": {"EUR": 1.10}}
	// Direct rate: 2450 CHF * 1.10 = 2695 EUR.
	if amount, ok := convertAmount(2450, "CHF", "EUR", rates); !ok || amount != 2695 {
		t.Fatalf("CHF->EUR = %d, %v", amount, ok)
	}
	// Inverse rate: 2695 EUR / 1.10 = 2450 CHF.
	if amount, ok := convertAmount(2695, "EUR", "CHF", rates); !ok || amount != 2450 {
		t.Fatalf("EUR->CHF = %d, %v", amount, ok)
	}
	// Unknown pair fails (no silent 1:1).
	if _, ok := convertAmount(1000, "CHF", "USD", rates); ok {
		t.Fatal("unknown pair converted")
	}
	// Explicit price field wins over conversion.
	explicit := map[string]any{"price": 2450, "price_eur": 1990}
	if price, err := productPriceIn(explicit, "EUR", rates); err != nil || price.Amount != 1990 {
		t.Fatalf("explicit EUR = %+v, %v", price, err)
	}
	// Without a field, conversion from the default price applies.
	converted, err := productPriceIn(map[string]any{"price": 2450}, "EUR", rates)
	if err != nil || converted.Amount != 2695 || converted.Currency != "EUR" {
		t.Fatalf("converted EUR = %+v, %v", converted, err)
	}
	// Without a rate the product is unpriced in that currency.
	if _, err := productPriceIn(map[string]any{"price": 2450}, "USD", rates); err == nil {
		t.Fatal("USD priced without rate or field")
	}
}

func TestCheckoutCurrencySelection(t *testing.T) {
	objects := currencyTestObjects()
	order := func(currency string) (site.NewObject, map[string]string) {
		request := site.DocumentFormRequest{
			Objects: objects, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
				"email": {"maria@example.test"}, "address": {"Musterstrasse 1"},
				"currency": {currency},
			},
		}
		result, err := checkoutForm(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		for i := len(objects.Created) - 1; i >= 0; i-- {
			if objects.Created[i].ClassKey == classOrder {
				return objects.Created[i], result.Errors
			}
		}
		return site.NewObject{}, result.Errors
	}
	// EUR via stored rate: 2450 CHF * 1.10 = 2695.
	created, errs := order("EUR")
	if len(errs) > 0 {
		t.Fatalf("EUR errors: %v", errs)
	}
	if got := created.Data["price"]; got != "2695" {
		t.Fatalf("EUR price = %v, want 2695", got)
	}
	if got := created.Data["currency"]; got != "EUR" {
		t.Fatalf("currency = %v, want EUR", got)
	}
	// Unknown currency is a field error and creates no order.
	before := len(objects.Created)
	_, errs = order("USD")
	if errs["currency"] == "" {
		t.Fatalf("missing currency error: %v", errs)
	}
	if len(objects.Created) != before {
		t.Fatal("order created despite currency error")
	}
	// Default (empty) prices in CHF as before.
	created, errs = order("")
	if len(errs) > 0 {
		t.Fatalf("default errors: %v", errs)
	}
	if got := created.Data["price"]; got != "2450" {
		t.Fatalf("CHF price = %v, want 2450", got)
	}
}

func TestShopCurrenciesDiscovery(t *testing.T) {
	objects := currencyTestObjects()
	currencies := shopCurrencies(objects)
	found := map[string]bool{}
	for _, currency := range currencies {
		found[currency] = true
	}
	if !found["CHF"] || !found["EUR"] {
		t.Fatalf("currencies = %v, want CHF+EUR", currencies)
	}
	if got := requestedCurrency(objects, "eur"); got != "EUR" {
		t.Fatalf("requestedCurrency(eur) = %q", got)
	}
	if got := requestedCurrency(objects, "USD"); got != defaultShopCurrency() {
		t.Fatalf("requestedCurrency(USD) = %q, want default", got)
	}
}
