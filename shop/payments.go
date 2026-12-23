package shop

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// classPayment is the configurable payment-methods class: one object
// per offerable payment method. The embedded providers below supply
// the behaviour (note text); the objects decide which methods are
// offered, to whom (all / one customer / one customer group) and via
// which label. Without any shop_payment objects the shop falls back
// to the built-in invoice-only behaviour, so existing installs keep
// working.
const classPayment = "shop_payment"

// PaymentMethod is one normalized, offerable payment method: a
// built-in provider key plus the shop-controlled presentation and
// availability (target) from its shop_payment object.
type PaymentMethod struct {
	Key    string // provider key (invoice, prepay, installment, ...)
	Label  string // display label (object label field or provider default)
	Note   string // operator note shown in admin ("" = provider default)
	Target DiscountTarget
	// CustomerEmail / Group mirror the discount target fields.
	CustomerEmail string
	Group         string
	// Countries restricts the method to destination countries
	// (ISO alpha-2, Stufe 4); empty = everywhere (legacy).
	Countries []string
	// built-in provider supplying Charge (never nil after loading).
	provider PaymentProvider
}

// Charge delegates to the built-in provider.
func (m PaymentMethod) Charge(amount Price) (string, error) {
	return m.provider.Charge(amount)
}

// --- built-in providers (behaviour only; availability is data) ---

// paymentProviders is the built-in provider registry keyed by
// provider key. Online methods need a gateway (RegisterGateway), which can
// also bring its own.
var paymentProviders = map[string]PaymentProvider{
	"invoice":     invoiceProvider{},
	"prepay":      prepayProvider{},
	"installment": installmentProvider{},
	"pickup":      pickupProvider{},
	MethodCard:    onlineProvider{MethodCard, "Credit or debit card"},
	MethodTWINT:   onlineProvider{MethodTWINT, "TWINT"},
}

type invoiceProvider struct{}

func (invoiceProvider) Key() string   { return "invoice" }
func (invoiceProvider) Label() string { return "Invoice" }
func (invoiceProvider) Charge(amount Price) (string, error) {
	return fmt.Sprintf("Invoice for %s", amount.String()), nil
}

// InvoiceProvider is kept for compatibility: the default provider
// (Rechnung) used when no shop_payment objects exist.
var InvoiceProvider PaymentProvider = paymentProviders["invoice"]

// providerByKey returns the built-in provider for a key or the method of a
// registered gateway.
func providerByKey(key string) (PaymentProvider, bool) {
	if provider, ok := paymentProviders[key]; ok {
		return provider, true
	}
	if gateway := gatewayForMethod(key); gateway != nil {
		return onlineProvider{key, methodLabel(gateway, key)}, true
	}
	return nil, false
}

type prepayProvider struct{}

func (prepayProvider) Key() string   { return "prepay" }
func (prepayProvider) Label() string { return "Prepayment" }
func (prepayProvider) Charge(amount Price) (string, error) {
	return fmt.Sprintf("Prepayment of %s: please transfer only after our payment request.", amount.String()), nil
}

// pickupProvider is paid at the counter, so it needs a pickup.
type pickupProvider struct{}

func (pickupProvider) Key() string   { return "pickup" }
func (pickupProvider) Label() string { return "Payment on pickup" }
func (pickupProvider) Charge(amount Price) (string, error) {
	return fmt.Sprintf("Please pay %s when you pick up the order.", amount.String()), nil
}

// methodsForShipping leaves out the payment on pickup for shipments.
func methodsForShipping(methods []PaymentMethod, pickup bool) []PaymentMethod {
	kept := make([]PaymentMethod, 0, len(methods))
	for _, method := range methods {
		if method.Key != "pickup" || pickup {
			kept = append(kept, method)
		}
	}
	return kept
}

type installmentProvider struct{}

func (installmentProvider) Key() string   { return "installment" }
func (installmentProvider) Label() string { return "Installments" }

// Charge splits the total into monthly installments. The split itself
// is operator bookkeeping (no gateway): the note records the computed
// monthly amount so the order mail carries it.
func (installmentProvider) Charge(amount Price) (string, error) {
	months := installmentMonths
	if months < 1 {
		months = 1
	}
	per := installmentMonthly(amount.Amount, months)
	return fmt.Sprintf("Installments for %s in %d monthly payments of %s", amount.String(), months,
		Price{Amount: per, Currency: amount.Currency}.String()), nil
}

// installmentMonthly splits total minor units into months parts;
// the remainder goes to the last installment.
func installmentMonthly(total int64, months int) int64 {
	if months < 1 {
		months = 1
	}
	return total / int64(months)
}

// installmentMonths is the default number of monthly installments
// (operator-tunable in code/tests; the shop_payment note can document
// a different agreement per customer).
var installmentMonths = 3

// defaultPaymentMethods is the no-objects fallback: invoice for
// everyone (previous behaviour).
func defaultPaymentMethods() []PaymentMethod {
	return []PaymentMethod{{
		Key:      InvoiceProvider.Key(),
		Label:    InvoiceProvider.Label(),
		Target:   DiscountTargetAll,
		provider: InvoiceProvider,
	}}
}

// loadPaymentMethods reads the shop_payment objects and normalizes
// them into offerable methods. Unknown provider keys are skipped
// (a typo must not break checkout); duplicate keys keep the first.
// When no usable objects exist, the invoice fallback applies.
func loadPaymentMethods(objects site.ObjectReader) []PaymentMethod {
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classPayment, PerPage: 100,
	})
	if err != nil {
		return defaultPaymentMethods()
	}
	methods := []PaymentMethod{}
	seen := map[string]bool{}
	for _, object := range page.Items {
		data := object.Data
		if !boolField(data, "active", true) {
			continue
		}
		key := strings.TrimSpace(stringField(data, "provider", ""))
		provider, ok := providerByKey(key)
		if !ok || seen[key] || isOnline(key) && gatewayForMethod(key) == nil {
			continue
		}
		seen[key] = true
		label := strings.TrimSpace(stringField(data, "label", ""))
		if label == "" {
			label = provider.Label()
		}
		methods = append(methods, PaymentMethod{
			Key:           key,
			Label:         label,
			Note:          stringField(data, "note", ""),
			Target:        DiscountTarget(stringField(data, "target", string(DiscountTargetAll))),
			CustomerEmail: stringField(data, "customer_email", ""),
			Group:         stringField(data, "group", ""),
			Countries:     countryListField(data, "countries"),
			provider:      provider,
		})
	}
	if len(methods) == 0 {
		return defaultPaymentMethods()
	}
	sort.SliceStable(methods, func(i, j int) bool { return methods[i].Key < methods[j].Key })
	return methods
}

// availableFor reports whether the method may be offered to a shopper
// identified by e-mail and (resolved) customer group. The target
// semantics are shared with discounts (Discount.targetMatches).
func (m PaymentMethod) availableFor(email, group string) bool {
	d := Discount{Target: m.Target, CustomerEmail: m.CustomerEmail, Group: m.Group}
	// The anonymous preview has no destination yet: country-
	// restricted methods stay hidden there (availableForCountry("")
	// matches only unrestricted methods). Checkout uses
	// paymentMethodsForCountry with the submitted country, where
	// the country check runs again against the real destination.
	return d.targetMatches(email, group) && m.availableForCountry("")
}

// availableForCountry reports whether the method may be used for a
// destination country (ISO alpha-2, Stufe 4). An empty restriction
// list allows every country; an empty country (unknown, e.g. the
// anonymous preview) matches only unrestricted methods.
func (m PaymentMethod) availableForCountry(country string) bool {
	if len(m.Countries) == 0 {
		return true
	}
	return countryInList(m.Countries, country)
}

// paymentMethodsFor filters the configured methods to those a shopper
// may use (empty identity = anonymous: only "all" targets).
func paymentMethodsFor(objects site.ObjectReader, email string) []PaymentMethod {
	return paymentMethodsForCountry(objects, email, "")
}

// paymentMethodsForCountry is paymentMethodsFor additionally
// restricted by the destination country (checkout). At submit time
// the country comes from the structured delivery address / the
// "country" select, so a CH-only method (e.g. Rechnung nur CH)
// does not exist for a DE checkout.
func paymentMethodsForCountry(objects site.ObjectReader, email, country string) []PaymentMethod {
	group := customerForEmail(objects, email)
	methods := loadPaymentMethods(objects)
	available := make([]PaymentMethod, 0, len(methods))
	for _, method := range methods {
		// Target (customer/group) via the shared discount rule,
		// country via the explicit destination — availableFor's
		// preview-time country check must not veto a real
		// destination here.
		d := Discount{Target: method.Target, CustomerEmail: method.CustomerEmail, Group: method.Group}
		if d.targetMatches(email, group) && method.availableForCountry(country) {
			available = append(available, method)
		}
	}
	return available
}

// findPaymentMethod resolves the submitted payment key against the
// methods available to this shopper. An empty submission picks the
// first available method; a submitted key that is not available is
// reported via ok=false so the caller can raise a field error.
func findPaymentMethod(methods []PaymentMethod, key string) (PaymentMethod, bool) {
	if key == "" {
		if len(methods) == 0 {
			return PaymentMethod{}, false
		}
		return methods[0], true
	}
	for _, method := range methods {
		if method.Key == key {
			return method, true
		}
	}
	return PaymentMethod{}, false
}
