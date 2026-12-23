package shop

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

const (
	classShipping   = "shop_shipping"
	classCustomer   = "shop_customer"
	customersFolder = "/shop-kunden"
)

// ShippingMethod is one normalized shop_shipping object.
type ShippingMethod struct {
	Key       string // object key
	Title     string
	BasePrice int64 // minor units
	Currency  string
	Pickup    bool
	Grid      []WeightStep // ascending by MaxWeight (kg); empty = base only
	Active    bool
	// Countries restricts the method to the given destination
	// countries (ISO alpha-2); empty means "everywhere" (legacy).
	Countries []string
	// CountryPrices overrides the fee per destination country
	// (minor units); keys are upper-case alpha-2 codes. A country
	// price wins over the weight grid/base price.
	CountryPrices map[string]int64
	// FreeFrom makes the shipment free from this goods total (0 = never).
	FreeFrom int64
	Delivery string // delivery time, shown as entered
	// Fee is the price for the cart at hand.
	Fee       int64
	FeeFormat string
	// Location and Address name the place of a pickup in a shop with
	// several locations.
	Location   int64
	Address    string
	taxCountry string // a pickup is sold where it is handed out
}

// taxedIn is the country whose tax applies to an order.
func (m ShippingMethod) taxedIn(destination string) string {
	if m.taxCountry != "" {
		return m.taxCountry
	}
	return destination
}

// shippingFor lists the methods for a destination with their fee for the
// cart. A method with prices in another currency cannot be added to the
// goods total, so it does not exist for this cart.
func shippingFor(objects site.ObjectReader, cart CartView, currency, country string) []ShippingMethod {
	if !cart.NeedsShipping {
		return nil
	}
	weight := cartWeight(objects, cart)
	methods := []ShippingMethod{}
	for _, method := range loadShippingMethods(objects) {
		if method.Currency != "" && method.Currency != currency || !method.ShipsTo(country) {
			continue
		}
		method.Fee = method.PriceForCountry(country, weight)
		if method.FreeFrom > 0 && cart.Total >= method.FreeFrom {
			method.Fee = 0
		}
		method.FeeFormat = Price{Amount: method.Fee, Currency: currency}.String()
		methods = append(methods, method)
	}
	return atLocations(methods, cart, country)
}

// WeightStep prices shipments up to MaxWeight kilograms.
type WeightStep struct {
	MaxWeight float64 `json:"max_weight_kg"`
	Price     int64   `json:"price"`
}

// UnmarshalJSON also reads max_weight, the name that the Studio dialog
// suggested up to v0.2.0-beta.8.
func (s *WeightStep) UnmarshalJSON(data []byte) error {
	type plain WeightStep
	step := struct {
		plain
		Former float64 `json:"max_weight"`
	}{}
	if err := json.Unmarshal(data, &step); err != nil {
		return err
	}
	*s = WeightStep(step.plain)
	if s.MaxWeight == 0 {
		s.MaxWeight = step.Former
	}
	return nil
}

// CountryPriceRow is one row of the country_prices JSON field
// (admin-editable in the shop backend; also storable as a structured
// fieldcollection in the studio).
type CountryPriceRow struct {
	Country string `json:"country"` // ISO alpha-2
	Price   int64  `json:"price"`   // minor units
}

// PriceFor returns the shipping fee for a weight-only shipment
// (no destination known): delegates to PriceForCountry with "".
func (m ShippingMethod) PriceFor(weightKg float64) int64 {
	return m.PriceForCountry("", weightKg)
}

// PriceForCountry returns the shipping fee for a shipment to country
// (ISO alpha-2, case-insensitive): a configured country price wins,
// otherwise the weight grid/base price applies. Pickup is free.
func (m ShippingMethod) PriceForCountry(country string, weightKg float64) int64 {
	if m.Pickup {
		return 0
	}
	if price, ok := m.CountryPrices[strings.ToUpper(strings.TrimSpace(country))]; ok {
		return price
	}
	if len(m.Grid) == 0 {
		return m.BasePrice
	}
	for _, step := range m.Grid {
		if weightKg <= step.MaxWeight {
			return step.Price
		}
	}
	// Over the heaviest step: last step price (documented behavior).
	return m.Grid[len(m.Grid)-1].Price
}

// ShipsTo reports whether the method may ship to country. An empty
// restriction list ships everywhere; an empty country (unknown at
// page-render time) only matches unrestricted methods.
func (m ShippingMethod) ShipsTo(country string) bool {
	if len(m.Countries) == 0 {
		return true
	}
	code := strings.ToUpper(strings.TrimSpace(country))
	if code == "" {
		return false
	}
	for _, allowed := range m.Countries {
		if strings.EqualFold(allowed, code) {
			return true
		}
	}
	return false
}

// PaymentProvider abstracts how an order is paid. Built-in
// implementations live in payments.go (invoice, prepay, installment);
// which of them a shop offers — and to whom — is shop data
// (shop_payment objects), not code.
type PaymentProvider interface {
	Key() string
	Label() string
	// Charge is invoked at order creation; invoice charges nothing
	// now and records the due amount on the order.
	Charge(amount Price) (note string, err error)
}

// loadShippingMethods reads active shop_shipping objects. The
// weight grid lives in a JSON textarea field "weight_grid"; the
// optional "countries" field (countries type: alpha-2 list in the
// studio, or a comma/JSON list) restricts destinations, and
// "country_prices" (JSON rows, see CountryPriceRow) overrides the
// fee per destination country.
func loadShippingMethods(objects site.ObjectReader) []ShippingMethod {
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classShipping, PerPage: 100,
	})
	if err != nil {
		return nil
	}
	methods := []ShippingMethod{}
	for _, object := range page.Items {
		data := object.Data
		if !boolField(data, "active", true) {
			continue
		}
		method := ShippingMethod{
			Key:       object.Key,
			Title:     displayTitle(object),
			BasePrice: int64Field(data, "price", 0),
			Currency:  stringField(data, "currency", defaultShopCurrency()),
			Pickup:    boolField(data, "pickup", false),
			Active:    true,
		}
		if raw := stringField(data, "weight_grid", ""); strings.TrimSpace(raw) != "" {
			var grid []WeightStep
			if err := json.Unmarshal([]byte(raw), &grid); err == nil {
				method.Grid = grid
			}
		}
		method.Countries = countryListField(data, "countries")
		method.FreeFrom = int64Field(data, "free_from", 0)
		method.Delivery = stringField(data, "delivery_time", "")
		method.CountryPrices = countryPricesField(data)
		methods = append(methods, method)
	}
	return methods
}

// countryListField reads a countries-typed field (JSON array of
// alpha-2 codes from the studio editor) or a plain comma/space
// separated string (hand-edited textarea). Codes are upper-cased
// and de-duplicated; invalid entries are dropped.
func countryListField(data map[string]any, key string) []string {
	raw, ok := data[key]
	if !ok || raw == nil {
		return nil
	}
	var items []string
	switch typed := raw.(type) {
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				items = append(items, text)
			}
		}
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		if strings.HasPrefix(text, "[") {
			var decoded []string
			if err := json.Unmarshal([]byte(text), &decoded); err == nil {
				items = decoded
			}
		}
		if len(items) == 0 {
			items = strings.FieldsFunc(text, func(r rune) bool {
				return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
			})
		}
	default:
		return nil
	}
	seen := map[string]bool{}
	countries := []string{}
	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(item))
		if code != "" && !seen[code] {
			seen[code] = true
			countries = append(countries, code)
		}
	}
	return countries
}

// countryPricesField reads the country_prices JSON rows into a
// upper-case alpha-2 → minor-units map. Malformed rows are skipped
// (a hand-edited textarea must not break checkout pricing).
func countryPricesField(data map[string]any) map[string]int64 {
	raw := stringField(data, "country_prices", "")
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var rows []CountryPriceRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil
	}
	prices := map[string]int64{}
	for _, row := range rows {
		code := strings.ToUpper(strings.TrimSpace(row.Country))
		if code != "" {
			prices[code] = row.Price
		}
	}
	if len(prices) == 0 {
		return nil
	}
	return prices
}

func findShippingMethod(methods []ShippingMethod, key string) (ShippingMethod, bool) {
	for _, method := range methods {
		if method.Key == key {
			return method, true
		}
	}
	return ShippingMethod{}, false
}

// cartWeight sums product weights (kg) over the repriced cart
// positions; products without a weight count as 0.
func cartWeight(objects site.ObjectReader, cart CartView) float64 {
	total := 0.0
	for _, position := range cart.Positions {
		product, err := objects.ByPath(context.Background(), productsFolder+"/"+position.Product)
		if err != nil || product == nil {
			continue
		}
		total += float64FieldFloat(product.Data, "weight", 0) * float64(position.Quantity)
	}
	return total
}

func float64FieldFloat(data map[string]any, key string, fallback float64) float64 {
	raw, ok := data[key]
	if !ok {
		return fallback
	}
	switch value := raw.(type) {
	case float64:
		return value
	case json.Number:
		if parsed, err := value.Float64(); err == nil {
			return parsed
		}
	case string:
		var parsed float64
		if _, err := fmt.Sscan(value, &parsed); err == nil {
			return parsed
		}
	}
	return fallback
}

// findCustomer returns the customer record of an address, published or
// not (nil when there is none).
func findCustomer(ctx context.Context, objects site.ObjectReader, email string) (*site.Object, error) {
	if email == "" {
		return nil, nil
	}
	found, err := storedObjects(ctx, objects, classCustomer, "email", email)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// updateCustomer takes the addresses of a confirmed order over into the
// record of its customer. The confirmation link went to the address, so
// only its owner gets here.
func updateCustomer(ctx context.Context, objects site.FormObjects, order map[string]any) error {
	existing, err := findCustomer(ctx, objects, stringField(order, "email", ""))
	if err != nil || existing == nil {
		return err
	}
	data := maps.Clone(existing.Data)
	for _, key := range []string{"name", "address"} {
		data[key] = order[key]
	}
	prefixes := []string{"address"}
	if stringField(order, "billing_address", "") != "" {
		prefixes = append(prefixes, "billing")
		data["billing_address"] = order["billing_address"]
	}
	for _, prefix := range prefixes {
		for _, part := range []string{"_street", "_house_number", "_postal_box", "_zip", "_city", "_country"} {
			if value, ok := order[prefix+part]; ok {
				data[prefix+part] = value
			} else {
				delete(data, prefix+part)
			}
		}
	}
	return objects.Update(ctx, existing.ID, data)
}

// createCustomer stores a shop_customer object for a new buyer. The
// checkout stays guest-first; the record is a convenience for repeat
// orders (no login). An existing record stays as it is until the order
// is confirmed (updateCustomer).
func createCustomer(ctx context.Context, objects site.FormObjects, input *checkoutInput) error {
	if input.Email == "" {
		return nil
	}
	if existing, err := findCustomer(ctx, objects, input.Email); err != nil || existing != nil {
		return err
	}
	data := map[string]any{
		"name":    input.Name,
		"email":   input.Email,
		"address": input.Address,
	}
	for key, value := range map[string]string{"company": input.Company, "phone": input.Phone} {
		if value != "" {
			data[key] = value
		}
	}
	for key, value := range input.Delivery.data("address") {
		data[key] = value
	}
	if input.BillingAddress != "" {
		data["billing_address"] = input.BillingAddress
		for key, value := range input.Billing.data("billing") {
			data[key] = value
		}
	}
	_, err := storeNew(ctx, objects, customersFolder, "kunde", classCustomer, data)
	return err
}
