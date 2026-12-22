// Package shop is the public site part of TonkaGoShop: catalog,
// product detail and a direct checkout built on the protected form
// pipeline. Orders are stored as validated unpublished objects with
// the system identity; the admin part of the bundle keeps the shop
// overview (products, orders).
package shop

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/mail"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site"
)

const (
	classProduct   = "shop_product"
	classOrder     = "shop_order"
	productsFolder = "/shop"
	ordersFolder   = "/shop-bestellungen"
)

// Registrations returns the shop page registrations for the project
// binary (registered via tonkago.WithDocumentController /
// tonkago.WithDocumentFormController).
func Registrations() []site.Registration {
	return []site.Registration{
		{Template: "site/documents/shop-catalog.html", Controller: catalogPage},
		{Template: "site/documents/shop-product.html", Controller: productPage},
		{Template: "site/documents/shop-checkout.html", Controller: checkoutPage, Form: localizedForm(checkoutForm)},
		{Template: "site/documents/shop-cart.html", Controller: cartPage, Form: localizedForm(cartForm)},
		{Template: "site/documents/shop-confirm.html", Controller: confirmPage, Form: localizedForm(confirmForm)},
		{Template: "site/documents/shop-rental.html", Controller: rentalPage, Form: localizedForm(reservationForm)},
	}
}

// catalogPage lists the published products with resolved prices and
// the category tree; ?category=<key> filters the product list.
func catalogPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	currency := requestedCurrency(request.Objects, request.Query.Get("currency"))
	data, err := catalogDataIn(request.Objects, strings.TrimSpace(request.Query.Get("category")), currency)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"Products":   data["Products"],
		"Categories": data["Categories"],
		"Category":   data["Category"],
		"Currency":   data["Currency"],
		"Currencies": shopCurrencies(request.Objects),
	}, nil
}

// productPage loads one product by ?product=slug (object path
// /shop/<slug>) and resolves its price view; variant child objects
// appear once the object inheritance ships.
func productPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	slug := strings.TrimSpace(request.Query.Get("product"))
	if slug == "" {
		return map[string]any{}, nil
	}
	object, err := request.Objects.ByPath(ctx, productsFolder+"/"+strings.Trim(slug, "/"))
	if err != nil {
		return nil, fmt.Errorf("load shop product: %w", err)
	}
	if object == nil {
		return map[string]any{}, nil
	}
	// Visibility (Stufe 4): a country/customer/group-restricted
	// product does not exist for the anonymous shopper — the same
	// rule the catalog applies. ?country= (ISO alpha-2) narrows it
	// further when the shopper already picked a destination.
	visibleCountry := strings.ToUpper(strings.TrimSpace(request.Query.Get("country")))
	if !productVisibleFor(object.Data, visibleCountry, "", "") {
		return map[string]any{}, nil
	}
	// Variants are same-class children created through the object
	// inheritance automation; their data resolves the product's values.
	variants, err := request.Objects.List(ctx, site.ObjectFilter{
		ClassKey: classProduct, ParentID: &object.ID, PerPage: 50,
	})
	if err != nil {
		variants = site.ObjectPage{}
	}
	productVariants := variants.Items
	related := relatedProducts(ctx, request.Objects, object.Key)
	// ProductPageCurrencyIn is the currency-aware twin used by
	// productPage below; keep the default-currency shape for the
	// legacy callers that pass no ?currency= (priceView defaults).
	currency := requestedCurrency(request.Objects, request.Query.Get("currency"))
	return map[string]any{
		"Product":  object,
		"Price":    applyCatalogDiscounts(priceViewIn(object.Data, currency, exchangeRates(request.Objects)), loadDiscounts(request.Objects)),
		"Variants": productVariants,
		"Related":  related,
		"Currency": currency,
	}, nil
}

// relatedProducts ranks products that were bought together with
// the given one in confirmed orders (co-occurrence over the frozen
// cart_items snapshots). Editorial "related" relations on the
// product win when present.
func relatedProducts(ctx context.Context, objects site.ObjectReader, slug string) []ProductView {
	// Editorial picks first.
	if product, err := objects.ByPath(ctx, productsFolder+"/"+slug); err == nil && product != nil {
		if picks := editorialRelated(objects, product); len(picks) > 0 {
			return picks
		}
	}
	page, err := objects.List(ctx, site.ObjectFilter{
		ClassKey: classOrder, PerPage: 100,
		Fields: []site.ObjectCondition{{Field: "status", Value: "confirmed"}},
	})
	if err != nil || page.Total == 0 {
		// Fall back to paid/shipped orders when none are confirmed yet.
		page, err = objects.List(ctx, site.ObjectFilter{
			ClassKey: classOrder, PerPage: 100,
			Fields: []site.ObjectCondition{{Field: "status", Value: "paid"}},
		})
		if err != nil || page.Total == 0 {
			return nil
		}
	}
	counts := map[string]int{}
	for _, order := range page.Items {
		items, _ := order.Data["cart_items"].([]any)
		slugs := map[string]bool{}
		for _, entry := range items {
			if m, ok := entry.(map[string]any); ok {
				if data, ok := m["data"].(map[string]any); ok {
					if p, ok := data["product"].(string); ok && p != "" {
						slugs[p] = true
					}
				}
			}
		}
		if !slugs[slug] {
			continue
		}
		for other := range slugs {
			if other != slug {
				counts[other]++
			}
		}
	}
	if len(counts) == 0 {
		return nil
	}
	ranked := make([]string, 0, len(counts))
	for other := range counts {
		ranked = append(ranked, other)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if counts[ranked[i]] != counts[ranked[j]] {
			return counts[ranked[i]] > counts[ranked[j]]
		}
		return ranked[i] < ranked[j]
	})
	discounts := loadDiscounts(objects)
	views := []ProductView{}
	for _, other := range ranked {
		if len(views) >= 3 {
			break
		}
		object, err := objects.ByPath(ctx, productsFolder+"/"+other)
		if err != nil || object == nil || object.ClassKey != classProduct {
			continue
		}
		// Visibility (Stufe 4): restricted products stay out of the
		// recommendations for the anonymous shopper as well.
		if !productVisibleFor(object.Data, "", "", "") {
			continue
		}
		views = append(views, ProductView{
			Object: *object,
			Price:  applyCatalogDiscounts(priceView(object.Data), discounts),
		})
	}
	return views
}

func editorialRelated(objects site.ObjectReader, product *site.Object) []ProductView {
	raw, ok := product.Data["related"]
	if !ok {
		return nil
	}
	slugs := []string{}
	switch value := raw.(type) {
	case string:
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				slugs = append(slugs, part)
			}
		}
	case []any:
		for _, item := range value {
			if text, ok := item.(string); ok && text != "" {
				slugs = append(slugs, text)
			}
		}
	}
	if len(slugs) == 0 {
		return nil
	}
	discounts := loadDiscounts(objects)
	views := []ProductView{}
	for _, slug := range slugs {
		object, err := objects.ByPath(context.Background(), productsFolder+"/"+strings.Trim(slug, "/"))
		if err != nil || object == nil || object.ClassKey != classProduct {
			continue
		}
		// Visibility (Stufe 4): editorial picks obey the same rule
		// as the catalog (anonymous shopper; country known only
		// when the shopper picked one — kept anonymous here).
		if !productVisibleFor(object.Data, "", "", "") {
			continue
		}
		views = append(views, ProductView{
			Object: *object,
			Price:  applyCatalogDiscounts(priceView(object.Data), discounts),
		})
	}
	return views
}

// checkoutPage loads the ordered product for the checkout form and
// the repriced cart (signed token in ?cart= or the legacy
// ?product=&quantity= pair).
func checkoutPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	lines := parseCartLines(request.Query)
	currency := requestedCurrency(request.Objects, request.Query.Get("currency"))
	cart, _ := repriceCartCurrency(request.Objects, lines,
		previewCode(request.Query), "", "", currency)
	methods := loadShippingMethods(request.Objects)
	weight := cartWeight(request.Objects, cart)
	for i := range methods {
		methods[i].BasePrice = methods[i].PriceFor(weight)
	}
	// Payment methods available to this shopper. The checkout page
	// is anonymous (no e-mail yet), so only unrestricted ("all")
	// methods are listed here; customer/group-restricted methods
	// (e.g. invoice for known customers) become selectable at
	// checkout, where the submitted e-mail resolves the customer.
	paymentMethods := []PaymentMethod{}
	for _, method := range loadPaymentMethods(request.Objects) {
		if method.availableFor("", "") {
			method.Label = localize(request.Document.Language, method.Label)
			paymentMethods = append(paymentMethods, method)
		}
	}
	data := map[string]any{
		"Cart":            cart,
		"Currency":        cart.Currency,
		"Currencies":      shopCurrencies(request.Objects),
		"ShippingMethods": methods,
		"Countries":       shopCountryList(),
		"PaymentMethods":  paymentMethods,
		"PaymentLabel":    localize(request.Document.Language, InvoiceProvider.Label()),
		"PaymentKey":      InvoiceProvider.Key(),
	}
	if len(lines) > 0 {
		object, err := request.Objects.ByPath(ctx, productsFolder+"/"+lines[0].Product)
		if err != nil {
			return nil, fmt.Errorf("load shop product: %w", err)
		}
		// The same rule as on the product page: other objects and
		// products hidden from this visitor do not exist here.
		country := strings.ToUpper(strings.TrimSpace(request.Query.Get("country")))
		if object != nil && object.ClassKey == classProduct && productVisibleFor(object.Data, country, "", "") {
			data["Product"] = object
			data["Price"] = applyCatalogDiscounts(priceViewIn(object.Data, currency, exchangeRates(request.Objects)), loadDiscounts(request.Objects))
		}
	}
	return data, nil
}

// cartPage renders the cart (signed token in ?cart=) and the add
// form target. Adding happens over the cart form (POST).
func cartPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	lines := parseCartLines(request.Query)
	currency := requestedCurrency(request.Objects, request.Query.Get("currency"))
	cart, missing := repriceCartCurrency(request.Objects, lines,
		previewCode(request.Query), "", "", currency)
	return map[string]any{
		"Cart":       cart,
		"Currency":   cart.Currency,
		"Currencies": shopCurrencies(request.Objects),
		"Missing":    missing,
	}, nil
}

// confirmPage shows the order for the confirmation link; the actual
// status change needs the form POST (like the newsletter double
// opt-in: GET shows, POST confirms).
func confirmPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	orderID, token, ok := confirmParams(request.Query)
	if !ok {
		return map[string]any{"Valid": false}, nil
	}
	payload, payloadOK := decodeConfirmPayload(token)
	payloadOK = payloadOK && payload.OrderID == orderID
	if !payloadOK && !verifyConfirmToken(orderID, token) {
		return map[string]any{"Valid": false}, nil
	}
	object, err := storedObject(ctx, request.Objects, orderID)
	if err != nil {
		return nil, fmt.Errorf("load shop order: %w", err)
	}
	if object == nil || object.ClassKey != classOrder {
		return map[string]any{"Valid": false}, nil
	}
	data := map[string]any{
		"Valid":   true,
		"OrderID": orderID,
		"Token":   token,
		"Order":   object,
		"Already": stringField(object.Data, "status", "") == "confirmed",
	}
	if payloadOK {
		data["Payload"] = payload
	}
	return data, nil
}

func confirmParams(values url.Values) (int64, string, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(values.Get("order")), 10, 64)
	if err != nil || id < 1 {
		return 0, "", false
	}
	return id, strings.TrimSpace(values.Get("token")), true
}

// cartForm adds/removes lines in the signed cart token and renders
// the updated cart. The form result re-renders this template (422
// path is not used; the cart page reads ?cart= after redirect).
func cartForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	lines := parseCartLines(request.Values)
	product := strings.TrimSpace(request.Values.Get("product"))
	quantity := 1
	if raw := strings.TrimSpace(request.Values.Get("quantity")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			quantity = parsed
		}
	}
	switch strings.TrimSpace(request.Values.Get("action")) {
	case "remove":
		out := lines[:0]
		for _, line := range lines {
			if line.Product != product {
				out = append(out, line)
			}
		}
		lines = out
	case "clear":
		lines = nil
	default: // add (default): set the line to the submitted quantity
		if product != "" {
			found := false
			for i := range lines {
				if lines[i].Product == product {
					lines[i].Quantity = quantity
					found = true
				}
			}
			if !found {
				lines = append(lines, CartLine{Product: product, Quantity: quantity})
			}
		}
	}
	target := request.RequestPath + "?cart=" + url.QueryEscape(EncodeCart(lines))
	if code := strings.TrimSpace(request.Values.Get("code")); code != "" {
		target += "&code=" + url.QueryEscape(code) + "&code_sig=" + signCode(code)
	}
	return site.FormResult{Redirect: target}, nil
}

// confirmForm applies the confirmation: with a valid signed token the
// stored order moves to "confirmed" (idempotent). Only the status
// changes; what the operator edited in the meantime stays.
func confirmForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	orderID, token, ok := confirmParams(request.Values)
	payload, payloadOK := decodeConfirmPayload(token)
	if !ok || (!verifyConfirmToken(orderID, token) && !(payloadOK && payload.OrderID == orderID)) {
		return site.FormResult{Errors: map[string]string{"order": "Invalid confirmation link."}}, nil
	}
	unlock, err := lockStore(ctx, "order:"+strconv.FormatInt(orderID, 10))
	if err != nil {
		return site.FormResult{}, err
	}
	defer unlock()
	object, err := storedObject(ctx, request.Objects, orderID)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("load shop order: %w", err)
	}
	if object == nil || object.ClassKey != classOrder {
		return site.FormResult{Errors: map[string]string{"order": "This order no longer exists."}}, nil
	}
	back := request.RequestPath + "?order=" + strconv.FormatInt(orderID, 10) + "&token=" + url.QueryEscape(token)
	switch stringField(object.Data, "status", "open") {
	case "confirmed":
	case "open", "requested":
		data := maps.Clone(object.Data)
		data["status"] = "confirmed"
		for _, prefix := range []string{heldTermsNote, heldTermsNoteGerman} {
			if note, held := strings.CutPrefix(stringField(data, "payment_note", ""), prefix); held {
				data["payment_note"] = note
			}
		}
		if err := request.Objects.Update(ctx, orderID, data); err != nil {
			return site.FormResult{}, fmt.Errorf("confirm shop order: %w", err)
		}
		if err := updateCustomer(ctx, request.Objects, data); err != nil {
			slog.WarnContext(ctx, "shop customer update failed", "order", orderID, "error", err)
		}
	default:
		// Confirmation links stay valid for weeks; operator decisions
		// (cancelled, paid, shipped) must not be reverted by them.
		return site.FormResult{Redirect: back, Flash: "This order can no longer be confirmed."}, nil
	}
	return site.FormResult{Redirect: back + "&confirmed=1", Flash: "Thank you! Your order is confirmed."}, nil
}

// heldTermsNote marks an order whose price, payment method or products
// are only for one customer or customer group. Until the confirmation
// link from the mail is used, nobody has shown that the order comes from
// that customer.
const heldTermsNote = "ATTENTION, customer terms: carry out only after the customer has confirmed. "

// heldTermsNoteGerman is the prefix of orders from before v0.2.0-beta.2;
// their confirmation links are still valid.
const heldTermsNoteGerman = "ACHTUNG, Kundenkonditionen: erst nach Bestätigung durch den Kunden ausführen. "

// personalTerms reports whether the order differs from what an unknown
// shopper would get.
func personalTerms(objects site.ObjectReader, input *checkoutInput, method PaymentMethod) bool {
	if method.Target != "" && method.Target != DiscountTargetAll {
		return true
	}
	general, _ := repriceCartCurrencyCountry(objects, input.Lines, input.Code, "", "", input.Cart.Currency, input.Country)
	return general.Total != input.Cart.Total || len(general.Positions) != len(input.Cart.Positions)
}

type checkoutInput struct {
	Slug           string
	Quantity       int
	Name           string
	Email          string
	Address        string // formatted delivery address (legacy one-liner)
	BillingAddress string // formatted billing address (optional)
	// Structured parts (address_* / billing_* on the order and
	// customer objects); Address/BillingAddress stay as the
	// formatted display/migration form.
	Delivery    AddressParts
	Billing     AddressParts
	Code        string // submitted discount code (optional)
	Price       string // minor units of the frozen order total (incl. shipping)
	UnitPrice   string // minor units of the discounted unit price
	UnitAmount  int64  // discounted unit price in minor units
	TotalAmount int64  // order total in minor units (goods + shipping)
	GoodsAmount int64  // goods total in minor units (without shipping)
	Discounts   string // applied discount steps, comma separated
	Currency    string // currency of the frozen prices
	// PositionsJSON is the frozen cart_items snapshot (signed into the
	// confirmation link).
	PositionsJSON  string
	Cart           CartView
	Lines          []CartLine
	ShippingMethod string // shop_shipping object key
	ShippingTitle  string
	ShippingAmount int64  // minor units
	Country        string // destination country (ISO alpha-2; "" = none submitted)
	Payment        string // provider key (invoice)
	PaymentNote    string
	// PersonalTerms marks an order with terms for one customer or group
	// (see heldTermsNote).
	PersonalTerms bool
}

// parseCheckout validates the submitted order; Errors carries
// per-field messages, productErrors the catalog level problem.
func parseCheckout(objects site.FormObjects, values url.Values) (*checkoutInput, map[string]string, error) {
	errors := map[string]string{}
	input := &checkoutInput{
		Slug:           strings.TrimSpace(values.Get("product")),
		Name:           strings.TrimSpace(values.Get("name")),
		Email:          strings.TrimSpace(values.Get("email")),
		Delivery:       addressFromValues(values, "address"),
		Billing:        addressFromValues(values, "billing"),
		Code:           strings.TrimSpace(values.Get("code")),
		ShippingMethod: strings.TrimSpace(values.Get("shipping")),
		Country:        strings.ToUpper(strings.TrimSpace(values.Get("country"))),
		// Payment is resolved below against the methods available to
		// this shopper; the submitted key ("" = first available)
		// comes from the checkout form's payment select.
		Payment: strings.TrimSpace(values.Get("payment")),
		// Currency: the shopper-selected checkout currency (known
		// shop currencies only); empty = shop default. Validated
		// below against shopCurrencies.
		Currency: strings.ToUpper(strings.TrimSpace(values.Get("currency"))),
	}
	if input.Currency == "" {
		input.Currency = defaultShopCurrency()
	}
	quantity, err := strconv.Atoi(strings.TrimSpace(values.Get("quantity")))
	if err != nil || quantity < 1 || quantity > 99 {
		errors["quantity"] = "Please enter a quantity between 1 and 99."
	} else {
		input.Quantity = quantity
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 {
		errors["name"] = "Please enter a name with at most 100 characters."
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || len(input.Email) > 254 {
		errors["email"] = "Please enter a valid email address."
	}
	// Structured delivery/billing addresses (address_* / billing_*).
	// The legacy free-text fields stay required-compatible: a legacy
	// submission seeds Street in addressFromValues, and the formatted
	// String() feeds the legacy fields for mails/templates.
	validateAddress(input.Delivery, "address", true, errors)
	validateAddress(input.Billing, "billing", false, errors)
	input.Address = input.Delivery.String()
	input.BillingAddress = input.Billing.String()
	if input.Address == "" || utf8.RuneCountInString(input.Address) > 500 {
		errors["address"] = "Please enter a delivery address."
	}
	if utf8.RuneCountInString(input.Code) > 50 {
		errors["code"] = "Please enter a discount code with at most 50 characters."
	}
	if utf8.RuneCountInString(input.BillingAddress) > 500 {
		errors["billing_address"] = "Please enter a billing address with at most 500 characters."
	}
	// Destination country: the structured address country wins; the
	// dedicated Zielland select stays as the shipping input.
	if input.Country == "" {
		input.Country = input.Delivery.Country
	}
	if input.Country != "" && !isCountryCode(input.Country) {
		errors["country"] = "Please choose a valid destination country."
	} else if input.Country != "" && input.Delivery.Country == "" {
		// Products, shipping fee and payment follow the destination, so
		// it belongs to the address the order is delivered to.
		input.Delivery.Country = input.Country
		input.Address = input.Delivery.String()
	} else if input.Country != input.Delivery.Country {
		errors["country"] = "The destination country must match the country of the delivery address."
	}
	if utf8.RuneCountInString(input.ShippingMethod) > 100 {
		errors["shipping"] = "Please choose a shipping method."
	}
	if input.Slug == "" {
		errors["product"] = "Please choose a product."
		return input, errors, nil
	}
	product, err := objects.ByPath(context.Background(), productsFolder+"/"+input.Slug)
	if err != nil {
		return input, errors, fmt.Errorf("load shop product: %w", err)
	}
	if product == nil || product.ClassKey != classProduct {
		errors["product"] = "Please choose an available product."
		return input, errors, nil
	}
	if isRentalProduct(product.Data) {
		errors["product"] = "Rental products cannot be bought. Please request a reservation."
		return input, errors, nil
	}
	// Reprice the whole cart server-side (single-product checkout is
	// a one-line cart). The signed cart token supplies slugs and
	// quantities only; every price is recomputed here.
	lines := parseCartLines(values)
	if len(lines) == 0 {
		lines = []CartLine{{Product: input.Slug, Quantity: input.Quantity}}
	}
	input.Lines = lines
	// Targeted discounts (one customer / one group) resolve against
	// the submitted checkout e-mail; the group comes from the stored
	// shop_customer record for that e-mail. Pricing runs in the
	// shopper-selected currency (validated against the shop's known
	// currencies; unknown codes are a field error).
	currencyKnown := false
	for _, known := range shopCurrencies(objects) {
		if known == input.Currency {
			currencyKnown = true
			break
		}
	}
	if !currencyKnown {
		errors["currency"] = "Please choose an available currency."
		return input, errors, nil
	}
	group := customerForEmail(objects, input.Email)
	cart, _ := repriceCartCurrencyCountry(objects, lines, input.Code, input.Email, group, input.Currency, input.Country)
	if cart.Empty {
		// A stale/poisoned cart token with only unknown lines: fall
		// back to the submitted single product; anything still unpriced
		// is refused instead of freezing raw stored display strings.
		lines = []CartLine{{Product: input.Slug, Quantity: input.Quantity}}
		cart, _ = repriceCartCurrencyCountry(objects, lines, input.Code, input.Email, group, input.Currency, input.Country)
	}
	input.Cart = cart
	input.Lines = lines
	if cart.Empty {
		errors["product"] = "Please choose an available product."
		return input, errors, nil
	}
	// Coded discounts with a redemption cap: count the ledger before
	// freezing the price; an exhausted code is a field error.
	if input.Code != "" {
		if err := checkRedemptionCap(context.Background(), objects, input.Code); err == errCodeExhausted {
			errors["code"] = err.Error()
			return input, errors, nil
		} else if err != nil {
			return input, errors, err
		}
	}
	if raw, err := json.Marshal(cartDataField(cart.Positions)); err == nil {
		input.PositionsJSON = string(raw)
	}
	first := cart.Positions[0]
	input.UnitAmount = first.UnitPrice
	input.GoodsAmount = cart.Total
	input.UnitPrice = strconv.FormatInt(first.UnitPrice, 10)
	input.Currency = cart.Currency
	input.Discounts = cart.Discounts

	// Shipping: resolve the chosen method and freeze its fee
	// (per-country price wins over the weight grid) on top of the
	// goods total. Methods restricted to other destination
	// countries do not exist for this checkout. No method selected
	// (or none configured) means no shipping fee.
	methods := loadShippingMethods(objects)
	// Methods priced in another currency cannot be summed with the
	// goods total; they do not exist for this checkout.
	filtered := make([]ShippingMethod, 0, len(methods))
	for _, candidate := range methods {
		if candidate.Currency == "" || candidate.Currency == input.Currency {
			filtered = append(filtered, candidate)
		}
	}
	methods = filtered
	// Destination restriction: with a submitted country, only
	// methods shipping there remain; without one, only unrestricted
	// methods are candidates (the page preview behaves the same).
	countryFiltered := make([]ShippingMethod, 0, len(methods))
	for _, candidate := range methods {
		if candidate.ShipsTo(input.Country) {
			countryFiltered = append(countryFiltered, candidate)
		}
	}
	methods = countryFiltered
	if len(methods) > 0 {
		method, ok := findShippingMethod(methods, input.ShippingMethod)
		if !ok {
			if input.ShippingMethod != "" {
				errors["shipping"] = "Please choose an available shipping method."
				return input, errors, nil
			}
			method = methods[0]
			input.ShippingMethod = method.Key
		}
		input.ShippingTitle = method.Title
		input.ShippingAmount = method.PriceForCountry(input.Country, cartWeight(objects, cart))
		if method.Currency != "" {
			input.Currency = method.Currency
		}
	} else if input.ShippingMethod != "" {
		// A method was submitted but none is available for this
		// destination (all filtered out by currency/country).
		errors["shipping"] = "Please choose an available shipping method."
		return input, errors, nil
	}
	input.TotalAmount = input.GoodsAmount + input.ShippingAmount
	input.Price = strconv.FormatInt(input.TotalAmount, 10)
	// Payment: resolve against the methods this shopper may use
	// (identity = submitted e-mail + stored customer group). A
	// submitted key that is not available (unknown provider or
	// restricted to another customer/group) is a field error; no
	// submission picks the first available method.
	available := paymentMethodsForCountry(objects, input.Email, input.Country)
	paymentMethod, ok := findPaymentMethod(available, input.Payment)
	if !ok {
		errors["payment"] = "Please choose an available payment method."
		return input, errors, nil
	}
	input.Payment = paymentMethod.Key
	if note, err := paymentMethod.Charge(Price{Amount: input.TotalAmount, Currency: input.Currency}); err == nil {
		input.PaymentNote = note
	}
	input.PersonalTerms = personalTerms(objects, input, paymentMethod)
	return input, errors, nil
}

// checkoutForm files the order (editor-style: folder by path, unique
// key, create) and sends the optional confirmation email with Bcc.
func checkoutForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	input, errors, err := parseCheckout(request.Objects, request.Values)
	if input != nil {
		input.PaymentNote = localize(request.Language, input.PaymentNote)
	}
	if err != nil {
		slog.ErrorContext(ctx, "shop checkout product lookup failed", "error", err)
		return site.FormResult{}, err
	}
	if len(errors) > 0 {
		return site.FormResult{Errors: errors}, nil
	}
	folder, err := request.Objects.EnsureFolder(ctx, ordersFolder)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("ensure orders folder: %w", err)
	}
	key, err := request.Objects.UniqueKey(ctx, &folder, "bestellung")
	if err != nil {
		return site.FormResult{}, fmt.Errorf("order key: %w", err)
	}
	orderData := map[string]any{
		"product":         input.Slug,
		"quantity":        fmt.Sprint(input.Quantity),
		"price":           input.Price,
		"unit_price":      input.UnitPrice,
		"discounts":       input.Discounts,
		"code":            input.Code,
		"currency":        input.Currency,
		"name":            input.Name,
		"email":           input.Email,
		"address":         input.Address,
		"billing_address": input.BillingAddress,
		// Structured parts (address_*/billing_*): the formatted
		// fields above stay for mails/legacy templates.
		"address_street":       input.Delivery.Street,
		"address_house_number": input.Delivery.HouseNumber,
		"address_postal_box":   input.Delivery.PostalBox,
		"address_zip":          input.Delivery.Zip,
		"address_city":         input.Delivery.City,
		"billing_street":       input.Billing.Street,
		"billing_house_number": input.Billing.HouseNumber,
		"billing_postal_box":   input.Billing.PostalBox,
		"billing_zip":          input.Billing.Zip,
		"billing_city":         input.Billing.City,
		"shipping_method":      input.ShippingMethod,
		"shipping_price":       strconv.FormatInt(input.ShippingAmount, 10),
		"payment":              input.Payment,
		"payment_note":         input.PaymentNote,
		"status":               "open",
		"cart_items":           cartDataField(input.Cart.Positions),
	}
	// Country keys only when a code is set (empty option is
	// rejected by the country field type).
	if input.Country != "" {
		orderData["country"] = input.Country
	}
	if input.Delivery.Country != "" {
		orderData["address_country"] = input.Delivery.Country
	}
	if input.Billing.Country != "" {
		orderData["billing_country"] = input.Billing.Country
	}
	if input.PersonalTerms {
		orderData["payment_note"] = heldTermsNote + input.PaymentNote
	}
	// The code is redeemed first: its ledger row reserves the use.
	undoRedemption, err := redeemCode(ctx, request.Objects, input)
	if err == errCodeExhausted {
		return site.FormResult{Errors: map[string]string{"code": err.Error()}}, nil
	}
	if err != nil {
		return site.FormResult{}, err
	}
	created, err := request.Objects.Create(ctx, site.NewObject{
		ParentID: &folder,
		Key:      key,
		ClassKey: classOrder,
		Data:     orderData,
	})
	if err != nil {
		undoRedemption()
		return site.FormResult{}, fmt.Errorf("create shop order: %w", err)
	}
	// Guest-first customer record (no login). Repeat buyers get their
	// addresses refreshed when they confirm the order.
	if err := createCustomer(ctx, request.Objects, input); err != nil {
		slog.WarnContext(ctx, "shop customer create failed", "error", err)
	}
	if err := sendOrderConfirmation(ctx, request, created.ID, input); err != nil {
		return site.FormResult{}, err
	}
	return site.FormResult{
		Redirect: request.RequestPath + "?product=" + url.QueryEscape(input.Slug) + "&ordered=1",
		Flash:    "Thank you for your order! The confirmation is on its way.",
	}, nil
}

func sendOrderConfirmation(ctx context.Context, request site.DocumentFormRequest, orderID int64, input *checkoutInput) error {
	if request.Email == nil {
		return nil
	}
	documentID, err := strconv.ParseInt(os.Getenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID"), 10, 64)
	if err != nil || documentID < 1 {
		slog.InfoContext(ctx, "shop confirmation email skipped (no document id)")
		return nil
	}
	if !mailAllowed(ctx, input.Email, "order", orderID) {
		return nil
	}
	var bcc []string
	if operator := os.Getenv("TONKAGO_SHOP_BCC"); operator != "" {
		bcc = []string{operator}
	}
	total := input.Price
	unit := input.UnitPrice
	if input.Currency != "" {
		total = Price{Amount: input.TotalAmount, Currency: input.Currency}.String()
		unit = Price{Amount: input.UnitAmount, Currency: input.Currency}.String()
	}
	if _, err := request.Email.Send(ctx, site.EmailMessage{
		DocumentID: documentID,
		Recipients: []string{input.Email},
		Bcc:        bcc,
		Data: map[string]any{
			"Name": mailText(input.Name), "Product": input.Slug,
			"Quantity": strconv.Itoa(input.Quantity), "Price": total,
			"UnitPrice": unit, "Discounts": input.Discounts, "Code": mailText(input.Code),
			"OrderID":        strconv.FormatInt(orderID, 10),
			"CartItems":      cartSummary(input.Cart.Positions),
			"ConfirmLink":    confirmLink(request.RequestPath, orderID, input),
			"ShippingMethod": input.ShippingTitle,
			"ShippingPrice":  Price{Amount: input.ShippingAmount, Currency: input.Currency}.String(),
			"Payment":        input.PaymentNote,
			"BillingAddress": mailText(input.BillingAddress),
		},
	}); err != nil {
		return fmt.Errorf("send order confirmation: %w", err)
	}
	return nil
}
