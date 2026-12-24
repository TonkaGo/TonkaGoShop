package shop

import (
	"math"
	"reflect"
	"testing"
)

func TestParseMinorUnits(t *testing.T) {
	cases := []struct {
		name  string
		raw   any
		want  int64
		fails bool
	}{
		{"display string", "24.50", 2450, false},
		{"one decimal", "24.5", 2450, false},
		{"integer string is minor units", "2450", 2450, false},
		{"float from json", 24.5, 2450, false},
		{"int64", int64(1990), 1990, false},
		{"whole float is minor units", float64(2450), 2450, false},
		{"decimal float is major", float64(24.5), 2450, false},
		{"empty string", "", 0, true},
		{"garbage", "abc", 0, true},
		{"three decimals", "24.505", 0, true},
		{"nil", nil, 0, true},
		{"trailing dot", "24.", 2400, false},
		{"negative display string", "-24.50", 0, true},
		{"negative below one", "-0.50", 0, true},
		{"negative integer string", "-2450", 0, true},
		{"negative integer", int64(-1), 0, true},
		{"sign in the decimals", "24.-5", 0, true},
		{"overflowing display string", "92233720368547759.00", 0, true},
		{"too large integer string", "9223372036854775807", 0, true},
		{"too large float", 1e300, 0, true},
		{"not a number", math.NaN(), 0, true},
		{"infinite", math.Inf(1), 0, true},
	}
	for _, test := range cases {
		got, err := parseMinorUnits(test.raw)
		if test.fails {
			if err == nil {
				t.Fatalf("%s: expected error", test.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if got != test.want {
			t.Fatalf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
}

func TestPriceString(t *testing.T) {
	cases := []struct {
		price Price
		want  string
	}{
		{Price{Amount: 2450, Currency: "CHF"}, "CHF 24.50"},
		{Price{Amount: 5, Currency: "EUR"}, "EUR 0.05"},
		{Price{Amount: 100000, Currency: "CHF"}, "CHF 1000.00"},
	}
	for _, test := range cases {
		if got := test.price.String(); got != test.want {
			t.Fatalf("got %q, want %q", got, test.want)
		}
	}
}

func TestProductPricePerCurrencyFields(t *testing.T) {
	// Default currency from the "price" field (minor units).
	data := map[string]any{"price": "2450", "price_eur": 1990}
	chf, err := productPrice(data, "CHF")
	if err != nil || chf.Amount != 2450 || chf.Currency != "CHF" {
		t.Fatalf("chf = %+v, %v", chf, err)
	}
	// Additional currencies via price_<lower> fields.
	eur, err := productPrice(data, "EUR")
	if err != nil || eur.Amount != 1990 || eur.Currency != "EUR" {
		t.Fatalf("eur = %+v, %v", eur, err)
	}
	// A currency without a field fails loudly.
	if _, err := productPrice(data, "USD"); err == nil {
		t.Fatal("USD accepted without a field")
	}
	// Whole floats are minor units (JSON decode path).
	floatData := map[string]any{"price": float64(2450)}
	chf, err = productPrice(floatData, "CHF")
	if err != nil || chf.Amount != 2450 {
		t.Fatalf("float price = %+v, %v", chf, err)
	}
	// No price at all fails.
	if _, err := productPrice(map[string]any{}, "CHF"); err == nil {
		t.Fatal("empty data accepted")
	}
}

func TestDiscountQuantity(t *testing.T) {
	discount := Discount{Type: DiscountQuantity, Percent: 10, MinQty: 5, Active: true}
	amount, applied := discount.Apply(1000, 4, "")
	if applied || amount != 1000 {
		t.Fatalf("below minimum: %d, %v", amount, applied)
	}
	amount, applied = discount.Apply(1000, 5, "")
	if !applied || amount != 900 {
		t.Fatalf("at minimum: %d, %v", amount, applied)
	}
	// Zero-percent and over-hundred discounts never apply.
	inactive := Discount{Type: DiscountQuantity, Percent: 0, MinQty: 1, Active: true}
	if _, applied := inactive.Apply(1000, 5, ""); applied {
		t.Fatal("zero percent applied")
	}
}

func TestDiscountPeriod(t *testing.T) {
	restore := SetTodayForTests("2026-12-10")
	defer restore()
	discount := Discount{Type: DiscountPeriod, Percent: 20, Active: true, ValidFrom: "2026-12-01", ValidTo: "2026-12-31"}
	amount, applied := discount.Apply(2000, 1, "")
	if !applied || amount != 1600 {
		t.Fatalf("inside period: %d, %v", amount, applied)
	}
	discount.ValidFrom = "2026-12-11"
	if _, applied := discount.Apply(2000, 1, ""); applied {
		t.Fatal("before start applied")
	}
	discount.ValidFrom = "2026-12-01"
	discount.ValidTo = "2026-12-09"
	if _, applied := discount.Apply(2000, 1, ""); applied {
		t.Fatal("after end applied")
	}
}

func TestDiscountCode(t *testing.T) {
	discount := Discount{Type: DiscountCode, Percent: 15, Code: "Winter", Active: true}
	if _, applied := discount.Apply(1000, 1, ""); applied {
		t.Fatal("no code applied")
	}
	if _, applied := discount.Apply(1000, 1, "wrong"); applied {
		t.Fatal("wrong code applied")
	}
	amount, applied := discount.Apply(1000, 1, "winter")
	if !applied || amount != 850 {
		t.Fatalf("case-insensitive code: %d, %v", amount, applied)
	}
}

func TestDiscountTargetCustomerAndGroup(t *testing.T) {
	// Unrestricted (all) discounts apply to everyone, including
	// anonymous shoppers.
	all := Discount{Type: DiscountQuantity, Percent: 10, MinQty: 1, Active: true}
	if _, applied := all.ApplyFor(1000, 1, "", "", ""); !applied {
		t.Fatal("all-target should apply anonymously")
	}
	// Customer-targeted: only the named e-mail (case-insensitive).
	forCustomer := Discount{Type: DiscountQuantity, Percent: 10, MinQty: 1, Active: true,
		Target: DiscountTargetCustomer, CustomerEmail: "stamm@kunde.ch"}
	if _, applied := forCustomer.ApplyFor(1000, 1, "", "", ""); applied {
		t.Fatal("customer discount applied anonymously")
	}
	if _, applied := forCustomer.ApplyFor(1000, 1, "", "fremd@kunde.ch", ""); applied {
		t.Fatal("customer discount applied to another customer")
	}
	amount, applied := forCustomer.ApplyFor(1000, 1, "", "Stamm@Kunde.CH", "")
	if !applied || amount != 900 {
		t.Fatalf("owning customer: %d, %v", amount, applied)
	}
	// Group-targeted: only shoppers whose stored customer group matches.
	forGroup := Discount{Type: DiscountQuantity, Percent: 10, MinQty: 1, Active: true,
		Target: DiscountTargetGroup, Group: "stammkunden"}
	if _, applied := forGroup.ApplyFor(1000, 1, "", "a@b.ch", ""); applied {
		t.Fatal("group discount applied without group")
	}
	if _, applied := forGroup.ApplyFor(1000, 1, "", "a@b.ch", "neukunden"); applied {
		t.Fatal("group discount applied to wrong group")
	}
	amount, applied = forGroup.ApplyFor(1000, 1, "", "a@b.ch", "Stammkunden")
	if !applied || amount != 900 {
		t.Fatalf("group member: %d, %v", amount, applied)
	}
	// An unknown target never applies (defensive).
	unknown := Discount{Type: DiscountQuantity, Percent: 10, MinQty: 1, Active: true,
		Target: DiscountTarget("vip")}
	if _, applied := unknown.ApplyFor(1000, 1, "", "a@b.ch", "vip"); applied {
		t.Fatal("unknown target applied")
	}
	// resolvePriceFor separates targeted from general discounts.
	base := Price{Amount: 1000, Currency: "CHF"}
	price, appliedSteps := resolvePriceFor(base, 1, "", "a@b.ch", "stammkunden",
		[]Discount{all, forCustomer, forGroup})
	// all (10%) + group (10% of 900) = 810; customer discount skipped.
	if price.Amount != 810 || len(appliedSteps) != 2 {
		t.Fatalf("resolvePriceFor: %+v %v", price, appliedSteps)
	}
	// Anonymous resolvePrice never applies targeted discounts.
	price, appliedSteps = resolvePrice(base, 1, "", []Discount{all, forGroup})
	if price.Amount != 900 || len(appliedSteps) != 1 {
		t.Fatalf("resolvePrice anonymous: %+v %v", price, appliedSteps)
	}
}

func TestResolvePriceOrderAndBreakdown(t *testing.T) {
	base := Price{Amount: 5000, Currency: "CHF"}
	discounts := []Discount{
		{Type: DiscountPeriod, Percent: 10, Active: true},
		{Type: DiscountQuantity, Percent: 10, MinQty: 2, Active: true},
	}
	price, applied := resolvePrice(base, 2, "", discounts)
	// The discount list order decides: period runs first here, 5000 -> 4500 -> 4050.
	if price.Amount != 4050 || price.Currency != "CHF" {
		t.Fatalf("price = %+v", price)
	}
	want := []string{"period -10%", "quantity -10%"}
	if !reflect.DeepEqual(applied, want) {
		t.Fatalf("applied = %v", applied)
	}
	// Not applicable discounts are skipped.
	price, applied = resolvePrice(base, 1, "", discounts)
	if price.Amount != 4500 || len(applied) != 1 {
		t.Fatalf("single discount: %+v, %v", price, applied)
	}
}
