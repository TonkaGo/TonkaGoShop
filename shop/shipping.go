package shop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/site"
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
}

// WeightStep prices shipments up to MaxWeight kilograms.
type WeightStep struct {
	MaxWeight float64 `json:"max_weight_kg"`
	Price     int64   `json:"price"`
}

// PriceFor returns the shipping fee for a total weight. Pickup is
// always free; without a grid the base price applies.
func (m ShippingMethod) PriceFor(weightKg float64) int64 {
	if m.Pickup {
		return 0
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

// PaymentProvider abstracts how an order is paid. The first
// implementation is invoice (Rechnung): payable after confirmation,
// no external call. External providers implement the same
// interface later without touching checkout or orders.
type PaymentProvider interface {
	Key() string
	Label() string
	// Charge is invoked at order creation; invoice charges nothing
	// now and records the due amount on the order.
	Charge(amount Price) (note string, err error)
}

type invoiceProvider struct{}

func (invoiceProvider) Key() string   { return "invoice" }
func (invoiceProvider) Label() string { return "Rechnung" }
func (invoiceProvider) Charge(amount Price) (string, error) {
	return fmt.Sprintf("Rechnung über %s", amount.String()), nil
}

// InvoiceProvider is the default provider (Rechnung).
var InvoiceProvider PaymentProvider = invoiceProvider{}

// loadShippingMethods reads active shop_shipping objects. The
// weight grid lives in a JSON textarea field "weight_grid".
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
			Currency:  stringField(data, "currency", DefaultCurrency),
			Pickup:    boolField(data, "pickup", false),
			Active:    true,
		}
		if raw := stringField(data, "weight_grid", ""); strings.TrimSpace(raw) != "" {
			var grid []WeightStep
			if err := json.Unmarshal([]byte(raw), &grid); err == nil {
				method.Grid = grid
			}
		}
		methods = append(methods, method)
	}
	return methods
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
	case string:
		var parsed float64
		if _, err := fmt.Sscan(value, &parsed); err == nil {
			return parsed
		}
	}
	return fallback
}

// upsertCustomer stores (or updates) the shop_customer object for
// the buyer email with the delivery and billing addresses. The
// checkout stays guest-first; the customer object is a convenience
// record for repeat orders (no login).
func upsertCustomer(ctx context.Context, objects site.FormObjects, input *checkoutInput) error {
	if input.Email == "" {
		return nil
	}
	page, err := objects.List(ctx, site.ObjectFilter{
		ClassKey: classCustomer, PerPage: 200,
		Fields: []site.ObjectCondition{{Field: "email", Value: input.Email}},
	})
	if err == nil && page.Total > 0 && len(page.Items) > 0 {
		existing := page.Items[0]
		data := map[string]any{}
		for key, value := range existing.Data {
			data[key] = value
		}
		data["name"] = input.Name
		data["email"] = input.Email
		data["address"] = input.Address
		if input.BillingAddress != "" {
			data["billing_address"] = input.BillingAddress
		}
		return objects.Update(ctx, existing.ID, data)
	}
	folder, err := objects.EnsureFolder(ctx, customersFolder)
	if err != nil {
		return fmt.Errorf("ensure customers folder: %w", err)
	}
	key, err := objects.UniqueKey(ctx, &folder, "kunde")
	if err != nil {
		return fmt.Errorf("customer key: %w", err)
	}
	data := map[string]any{
		"name":    input.Name,
		"email":   input.Email,
		"address": input.Address,
	}
	if input.BillingAddress != "" {
		data["billing_address"] = input.BillingAddress
	}
	_, err = objects.Create(ctx, site.NewObject{
		ParentID: &folder,
		Key:      key,
		ClassKey: classCustomer,
		Data:     data,
	})
	return err
}
