package shop

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// ownMethods is a payment service with methods the shop does not know.
type ownMethods struct {
	gatewayFake
	methods []string
}

func (g *ownMethods) Methods() []string { return g.methods }
func (g *ownMethods) MethodLabel(method string) string {
	return map[string]string{"ideal": "iDEAL"}[method]
}

func useMethods(t *testing.T, methods ...string) *ownMethods {
	t.Helper()
	previous := gateways.list
	gateways.list = nil
	t.Cleanup(func() { gateways.list = previous })
	gateway := &ownMethods{gatewayFake: gatewayFake{payments: map[string]*Payment{}}, methods: methods}
	if err := RegisterGateway(gateway); err != nil {
		t.Fatal(err)
	}
	return gateway
}

func TestGatewayBringsOwnMethods(t *testing.T) {
	host, _ := newHost(t)
	host.add("/shop-zahlungsarten", classPayment, true, map[string]any{"provider": "ideal", "active": true, "countries": []any{"NL"}})
	host.add("/shop-zahlungsarten", classPayment, true, map[string]any{"provider": "prepay", "active": true})
	offered := func(country string) (labels []string) {
		for _, method := range paymentMethodsForCountry(formHost{host}, "", country) {
			labels = append(labels, method.Label)
		}
		return labels
	}
	if got := offered("NL"); !slices.Equal(got, []string{"Prepayment"}) {
		t.Fatal("a method without its service is offered", got)
	}
	gateway := useMethods(t, "ideal", "bank-debit")
	if got := offered("NL"); !slices.Equal(got, []string{"iDEAL", "Prepayment"}) {
		t.Fatal(got)
	}
	if got := offered("DE"); !slices.Equal(got, []string{"Prepayment"}) {
		t.Fatal(got)
	}
	if got := GatewayMethods(); !slices.Equal(got, []GatewayMethod{{"ideal", "iDEAL"}, {"bank-debit", "bank-debit"}}) {
		t.Fatal(got)
	}
	schema, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range schema.SelectOptions {
		if list.Key == providerList && (!strings.Contains(string(list.Options), `"value":"ideal"`) || !strings.Contains(string(list.Options), `"value":"invoice"`)) {
			t.Fatal(string(list.Options))
		}
	}

	id := onlineOrder(host, map[string]any{"payment": "ideal", "currency": "EUR", "address_country": "NL"})
	if answer := pay(id, orderToken(linkView, id, time.Now())); answer.Code != http.StatusSeeOther || !strings.HasPrefix(answer.Header().Get("Location"), "https://pay.example.test/") {
		t.Fatal(answer.Code, answer.Header())
	}
	if request := gateway.started[0]; request.Method != "ideal" || request.Currency != "EUR" || request.Country != "NL" {
		t.Fatalf("%+v", request)
	}
}

func TestGatewayMethodKeys(t *testing.T) {
	previous := gateways.list
	t.Cleanup(func() { gateways.list = previous })
	for _, method := range []string{"invoice", "pickup", "", "Pay Pal", "a/b"} {
		if RegisterGateway(&ownMethods{methods: []string{method}}) == nil {
			t.Errorf("a gateway took over the method %q", method)
		}
	}
	// An order stays an online order when its service is removed.
	for method, online := range map[string]bool{"ideal": true, MethodCard: true, "invoice": false, "prepay": false, "installment": false, "pickup": false, "": false} {
		if isOnline(method) != online {
			t.Errorf("online %q", method)
		}
	}
}

func TestPaymentHours(t *testing.T) {
	host, store := newHost(t)
	useMethods(t, "ideal")
	old := map[string]any{"payment": "ideal", "ordered_at": time.Now().Add(-30 * time.Hour).Unix()}
	id := onlineOrder(host, old)
	t.Setenv(paymentHoursEnv, "72")
	if err := store.cancelUnpaid(context.Background()); err != nil || host.data(id)["status"] != "open" {
		t.Fatal("cancelled too early", err, host.data(id))
	}
	for _, wrong := range []string{"", "0", "-5", "x", "99999"} {
		t.Setenv(paymentHoursEnv, wrong)
		if paymentDeadline() != 24*time.Hour {
			t.Error(wrong, paymentDeadline())
		}
	}
	if err := store.cancelUnpaid(context.Background()); err != nil || host.data(id)["status"] != "cancelled" {
		t.Fatal(err, host.data(id))
	}
}

func TestDefaultsFollowTheCountry(t *testing.T) {
	for _, test := range []struct{ country, currency, tax, delivery string }{
		{"", "CHF", "CH 8.1 %,CH 2.6 %", "CH,LI"}, {"DE", "EUR", "DE 19 %", "DE"}, {"NL", "EUR", "NL 21 %", "NL"}, {"US", "USD", "", "US"},
	} {
		t.Setenv(countryEnv, test.country)
		t.Setenv("TONKAGO_SHOP_CURRENCY", test.currency)
		var taxes []string
		for _, entry := range defaults() {
			if entry.class == classTax {
				taxes = append(taxes, entry.data["title"].(string))
			}
			if currency, ok := entry.data["currency"]; ok && currency != test.currency {
				t.Error(test.country, currency)
			}
			if countries, ok := entry.data["countries"]; ok && entry.class == classShipping && strings.Join(countryListField(map[string]any{"countries": countries}, "countries"), ",") != test.delivery {
				t.Error(test.country, countries)
			}
		}
		if strings.Join(taxes, ",") != test.tax {
			t.Error(test.country, taxes)
		}
	}
}

func TestPricesFollowTheShopCurrency(t *testing.T) {
	t.Setenv(currencyEnv, "eur")
	rates := map[string]map[string]float64{"EUR": {"GBP": 0.5}}
	for _, test := range []struct {
		data     map[string]any
		currency string
		want     string
	}{
		{map[string]any{"price": 4900}, "EUR", "EUR 49.00"},
		{map[string]any{"price": 4900}, "", "EUR 49.00"},
		{map[string]any{"price": 4900}, "GBP", "GBP 24.50"},
		{map[string]any{"price": 4900}, "CHF", ""},
		{map[string]any{"price": 4900, "price_chf": 5100}, "CHF", "CHF 51.00"},
		// Shops that filled the named field keep that price.
		{map[string]any{"price": 1, "price_eur": 4900}, "EUR", "EUR 49.00"},
		{map[string]any{"price": 4900, "price_eur": ""}, "EUR", "EUR 49.00"},
	} {
		price, err := productPriceIn(test.data, test.currency, rates)
		if got := price.String(); (test.want == "") != (err != nil) || err == nil && got != test.want {
			t.Errorf("%v in %q: %s, %v", test.data, test.currency, got, err)
		}
	}
	if rental, err := rentalPriceOf(map[string]any{"price_day": 1800}, ""); err != nil || rental.Currency != "EUR" || rental.Day != 1800 {
		t.Fatal(rental, err)
	}
}
