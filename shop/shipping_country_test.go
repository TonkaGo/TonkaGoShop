package shop

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestShippingCountryPricesAndRestrictions(t *testing.T) {
	method := ShippingMethod{
		Key: "versand", BasePrice: 900, Currency: "CHF",
		Countries:     []string{"CH", "DE", "AT"},
		CountryPrices: map[string]int64{"DE": 2490, "AT": 1990},
	}
	if !method.ShipsTo("CH") || !method.ShipsTo("de") || method.ShipsTo("FR") || method.ShipsTo("") {
		t.Fatal("ShipsTo filter wrong")
	}
	// Country price wins; other countries fall back to base.
	if got := method.PriceForCountry("DE", 10); got != 2490 {
		t.Fatalf("DE price = %d, want 2490", got)
	}
	if got := method.PriceForCountry("CH", 10); got != 900 {
		t.Fatalf("CH price = %d, want 900", got)
	}
	if got := method.PriceForCountry("", 10); got != 900 {
		t.Fatalf("empty country price = %d, want 900", got)
	}
	// Pickup stays free even with a country price.
	method.Pickup = true
	if got := method.PriceForCountry("DE", 10); got != 0 {
		t.Fatalf("pickup price = %d, want 0", got)
	}
	// Field readers: JSON string and studio array forms.
	rows := countryPricesField(map[string]any{
		"country_prices": `[{"country":"de","price":2490},{"country":"AT","price":1990},{"country":"","price":1}]`,
	})
	if rows["DE"] != 2490 || rows["AT"] != 1990 || len(rows) != 2 {
		t.Fatalf("countryPricesField = %v", rows)
	}
	codes := countryListField(map[string]any{"countries": []any{"ch", "DE", "ch"}}, "countries")
	if len(codes) != 2 || codes[0] != "CH" || codes[1] != "DE" {
		t.Fatalf("countryListField array = %v", codes)
	}
	codes = countryListField(map[string]any{"countries": "CH, DE AT"}, "countries")
	if len(codes) != 3 {
		t.Fatalf("countryListField string = %v", codes)
	}
	if got := countryPricesField(map[string]any{"country_prices": "kaputt"}); got != nil {
		t.Fatalf("malformed prices = %v, want nil", got)
	}
}

func TestCheckoutCountryShipping(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(),
		"/versand-eu": {ID: 20, Key: "versand-eu", Path: "/versand-eu", ClassKey: "shop_shipping",
			Data: map[string]any{
				"title":          map[string]any{"de": "EU Versand"},
				"price":          900,
				"currency":       "CHF",
				"active":         true,
				"countries":      []any{"DE", "AT"},
				"country_prices": `[{"country":"DE","price":2490},{"country":"AT","price":1990}]`,
			}},
	}}
	order := func(country string) (site.NewObject, map[string]string) {
		request := site.DocumentFormRequest{
			Objects: objects, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
				"email": {"maria@example.test"}, "address": {"Musterstrasse 1"},
				"country": {country}, "shipping": {"versand-eu"},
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
	// DE: country price 2490 on top of 2450 = 4940.
	created, errs := order("DE")
	if len(errs) > 0 {
		t.Fatalf("DE errors: %v", errs)
	}
	if got := created.Data["price"]; got != "4940" {
		t.Fatalf("DE total = %v, want 4940", got)
	}
	if got := created.Data["country"]; got != "DE" {
		t.Fatalf("country = %v, want DE", got)
	}
	if got := created.Data["shipping_price"]; got != "2490" {
		t.Fatalf("shipping_price = %v, want 2490", got)
	}
	// FR is not in the method's countries: shipping field error.
	before := len(objects.Created)
	_, errs = order("FR")
	if errs["shipping"] == "" {
		t.Fatalf("missing shipping error for FR: %v", errs)
	}
	if len(objects.Created) != before {
		t.Fatal("order created despite shipping error")
	}
	// Unknown country code is a country field error.
	_, errs = order("XX")
	if errs["country"] == "" {
		t.Fatalf("missing country error for XX: %v", errs)
	}
}

var _ = strings.TrimSpace
