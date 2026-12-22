package shop

import (
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestPaymentProvidersBuiltIn(t *testing.T) {
	if _, ok := providerByKey("invoice"); !ok {
		t.Fatal("invoice provider missing")
	}
	if _, ok := providerByKey("prepay"); !ok {
		t.Fatal("prepay provider missing")
	}
	if _, ok := providerByKey("installment"); !ok {
		t.Fatal("installment provider missing")
	}
	if _, ok := providerByKey("spark"); ok {
		t.Fatal("unknown provider must not resolve")
	}
	note, err := providerByKeyMust(t, "prepay").Charge(Price{Amount: 4410, Currency: "CHF"})
	if err != nil || !strings.Contains(note, "44.10") {
		t.Fatalf("prepay note: %q %v", note, err)
	}
	note, err = providerByKeyMust(t, "installment").Charge(Price{Amount: 9000, Currency: "CHF"})
	if err != nil || !strings.Contains(note, "30.00") || !strings.Contains(note, "3 monthly payments") {
		t.Fatalf("installment note: %q %v", note, err)
	}
	if per := installmentMonthly(10000, 3); per != 3333 {
		t.Fatalf("installmentMonthly = %d", per)
	}
}

func providerByKeyMust(t *testing.T, key string) PaymentProvider {
	t.Helper()
	provider, ok := providerByKey(key)
	if !ok {
		t.Fatalf("provider %q not registered", key)
	}
	return provider
}

// paymentObjectsFake builds a fake reader holding shop_payment (and
// optionally shop_customer) objects.
func paymentObjectsFake(payments []map[string]any, keys []string, customers []map[string]any) *objectsFake {
	fake := &objectsFake{products: map[string]*site.Object{}}
	for i, data := range payments {
		key := "x"
		if i < len(keys) {
			key = keys[i]
		}
		fake.products["/"+key] = &site.Object{Key: key, Path: "/" + key, ClassKey: "shop_payment", Data: data}
	}
	for _, data := range customers {
		key := "kunde-x"
		if email, ok := data["email"].(string); ok && email != "" {
			key = "kunde-" + email
		}
		fake.products["/"+key] = &site.Object{Key: key, Path: "/" + key, ClassKey: "shop_customer", Data: data}
	}
	return fake
}

func TestLoadPaymentMethodsFallbackAndTargets(t *testing.T) {
	// No shop_payment objects: invoice for everyone (legacy behaviour).
	fake := &objectsFake{products: map[string]*site.Object{}}
	methods := loadPaymentMethods(fake)
	if len(methods) != 1 || methods[0].Key != "invoice" {
		t.Fatalf("fallback methods: %+v", methods)
	}
	if !methods[0].availableFor("", "") {
		t.Fatal("fallback invoice must be available anonymously")
	}

	// Configured: prepay for all, invoice only for the known customer,
	// installment only for the stammkunden group.
	payments := []map[string]any{
		{"provider": "prepay", "active": true, "target": "all"},
		{"provider": "invoice", "active": true, "target": "customer", "customer_email": "Stamm@Kunde.CH"},
		{"provider": "installment", "active": true, "target": "group", "group": "stammkunden"},
		{"provider": "unbekannt", "active": true},
		{"provider": "prepay", "active": true}, // duplicate key: skipped
	}
	fake = paymentObjectsFake(payments, []string{"p200", "p100", "p300", "p400", "p500"}, nil)
	methods = loadPaymentMethods(fake)
	if len(methods) != 3 {
		t.Fatalf("configured methods = %d, want 3: %+v", len(methods), methods)
	}
	// Invoice is NOT offered anonymously, prepay is.
	anon := paymentMethodsFor(fake, "")
	if len(anon) != 1 || anon[0].Key != "prepay" {
		t.Fatalf("anonymous methods: %+v", anon)
	}
	// The known customer gets prepay + invoice (not installment).
	forKnown := paymentMethodsFor(fake, "stamm@kunde.ch")
	keys := map[string]bool{}
	for _, m := range forKnown {
		keys[m.Key] = true
	}
	if !keys["invoice"] || !keys["prepay"] || keys["installment"] {
		t.Fatalf("known customer methods: %v", keys)
	}
	// A group member gets prepay + installment (not invoice).
	fakeGroup := paymentObjectsFake(payments, []string{"p200", "p100", "p300", "p400", "p500"},
		[]map[string]any{{"email": "vip@kunde.ch", "group": "stammkunden"}})
	forGroup := paymentMethodsFor(fakeGroup, "vip@kunde.ch")
	keys = map[string]bool{}
	for _, m := range forGroup {
		keys[m.Key] = true
	}
	if !keys["installment"] || !keys["prepay"] || keys["invoice"] {
		t.Fatalf("group methods: %v", keys)
	}
	// findPaymentMethod: empty picks first available; restricted key fails.
	if _, ok := findPaymentMethod(forKnown, ""); !ok {
		t.Fatal("empty payment must pick first available")
	}
	if _, ok := findPaymentMethod(forKnown, "installment"); ok {
		t.Fatal("restricted installment must not resolve for non-member")
	}
	if _, ok := findPaymentMethod(nil, ""); ok {
		t.Fatal("no methods must not resolve")
	}
}
