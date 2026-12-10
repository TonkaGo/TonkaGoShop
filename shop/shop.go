// Package shop is the public site part of TonkaGoShop: catalog,
// product detail and a direct checkout built on the protected form
// pipeline. Orders are stored as validated unpublished objects with
// the system identity; the admin part of the bundle keeps the shop
// overview (products, orders).
package shop

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tonkago/tonkago/site"
)

const (
	classProduct   = "shop_product"
	classOrder     = "shop_order"
	productsFolder = "/shop"
	ordersFolder   = "/shop-bestellungen"
)

// Registrations returns the shop page registrations for the project
// binary (registered via tonkago.WithPageController /
// tonkago.WithPageFormController).
func Registrations() []site.Registration {
	return []site.Registration{
		{Template: "site/pages/shop-catalog.html", Controller: catalogPage},
		{Template: "site/pages/shop-product.html", Controller: productPage},
		{Template: "site/pages/shop-checkout.html", Controller: checkoutPage, Form: checkoutForm},
		{Template: "site/pages/shop-cart.html", Controller: cartPage, Form: cartForm},
		{Template: "site/pages/shop-confirm.html", Controller: confirmPage, Form: confirmForm},
		{Template: "site/pages/shop-rental.html", Controller: rentalPage, Form: reservationForm},
	}
}

// catalogPage lists the published products with resolved prices and
// the category tree; ?category=<key> filters the product list.
func catalogPage(ctx context.Context, request site.PageRequest) (map[string]any, error) {
	data, err := catalogData(request.Objects, strings.TrimSpace(request.Query.Get("category")))
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"Products":   data["Products"],
		"Categories": data["Categories"],
		"Category":   data["Category"],
		"Currency":   data["Currency"],
	}, nil
}

// productPage loads one product by ?product=slug (object path
// /shop/<slug>) and resolves its price view; variant child objects
// appear once the object inheritance ships.
func productPage(ctx context.Context, request site.PageRequest) (map[string]any, error) {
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
	variants, err := request.Objects.List(ctx, site.ObjectFilter{
		ClassKey: classVariant, PerPage: 50,
	})
	if err != nil {
		variants = site.ObjectPage{}
	}
	productVariants := make([]site.Object, 0, len(variants.Items))
	for _, variant := range variants.Items {
		// A variant of this product sits directly under the product path
		// (until the inheritance rollout makes the parent explicit).
		if parentPath(variant.Path) == object.Path {
			productVariants = append(productVariants, variant)
		}
	}
	return map[string]any{
		"Product":  object,
		"Price":    applyCatalogDiscounts(priceView(object.Data), loadDiscounts(request.Objects)),
		"Variants": productVariants,
		"Currency": currentCurrencyEnv(),
	}, nil
}

// checkoutPage loads the ordered product for the checkout form and
// the repriced cart (signed token in ?cart= or the legacy
// ?product=&quantity= pair).
func checkoutPage(ctx context.Context, request site.PageRequest) (map[string]any, error) {
	lines := parseCartLines(request.Query)
	cart, _ := repriceCart(request.Objects, lines, strings.TrimSpace(request.Query.Get("code")))
	data := map[string]any{
		"Cart":     cart,
		"Currency": cart.Currency,
	}
	if len(lines) > 0 {
		object, err := request.Objects.ByPath(ctx, productsFolder+"/"+lines[0].Product)
		if err != nil {
			return nil, fmt.Errorf("load shop product: %w", err)
		}
		data["Product"] = object
		if object != nil {
			data["Price"] = applyCatalogDiscounts(priceView(object.Data), loadDiscounts(request.Objects))
		}
	}
	return data, nil
}

// cartPage renders the cart (signed token in ?cart=) and the add
// form target. Adding happens over the cart form (POST).
func cartPage(ctx context.Context, request site.PageRequest) (map[string]any, error) {
	lines := parseCartLines(request.Query)
	cart, missing := repriceCart(request.Objects, lines, strings.TrimSpace(request.Query.Get("code")))
	return map[string]any{
		"Cart":     cart,
		"Currency": cart.Currency,
		"Missing":  missing,
	}, nil
}

// confirmPage shows the order for the confirmation link; the actual
// status change needs the form POST (like the newsletter double
// opt-in: GET shows, POST confirms).
func confirmPage(ctx context.Context, request site.PageRequest) (map[string]any, error) {
	orderID, token, ok := confirmParams(request.Query)
	if !ok {
		return map[string]any{"Valid": false}, nil
	}
	// Orders are unpublished, so the public reader cannot see them;
	// the signed payload token carries the order snapshot instead.
	if payload, valid := decodeConfirmPayload(token); valid && payload.OrderID == orderID {
		return map[string]any{
			"Valid":   true,
			"OrderID": orderID,
			"Token":   token,
			"Payload": payload,
			"Already": false,
		}, nil
	}
	if !verifyConfirmToken(orderID, token) {
		return map[string]any{"Valid": false}, nil
	}
	object, err := request.Objects.ByID(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("load shop order: %w", err)
	}
	if object == nil || object.ClassKey != classOrder {
		return map[string]any{"Valid": false}, nil
	}
	return map[string]any{
		"Valid":   true,
		"OrderID": orderID,
		"Token":   token,
		"Order":   object,
		"Already": stringField(object.Data, "status", "") == "confirmed",
	}, nil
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
func cartForm(ctx context.Context, request site.FormRequest) (site.FormResult, error) {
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
		target += "&code=" + url.QueryEscape(code)
	}
	return site.FormResult{Redirect: target}, nil
}

// confirmForm applies the confirmation: with a valid signed token
// the order moves to "confirmed" (idempotent). The reader only
// returns published objects, and orders are unpublished — so the
// patch goes through the ID plus the merged current data would be
// needed; the form writer validates the full data, therefore the
// order fields are read back through the mail payload copy stored
// on creation (name/email/address are part of the confirm data).
func confirmForm(ctx context.Context, request site.FormRequest) (site.FormResult, error) {
	orderID, token, ok := confirmParams(request.Values)
	payload, payloadOK := decodeConfirmPayload(token)
	if !ok || (!verifyConfirmToken(orderID, token) && !(payloadOK && payload.OrderID == orderID)) {
		return site.FormResult{Errors: map[string]string{"order": "Ungültiger Bestätigungslink."}}, nil
	}
	// The public reader cannot see unpublished orders; the update
	// merges by id through a dedicated read of the stored order copy
	// kept in the confirmation data (set at checkout time).
	object, err := request.Objects.ByID(ctx, orderID)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("load shop order: %w", err)
	}
	if object == nil || object.ClassKey != classOrder {
		// Unpublished order: fall back to the status-only patch data
		// assembled from the values the confirm page submitted.
		data := map[string]any{
			"product":    strings.TrimSpace(request.Values.Get("product")),
			"quantity":   strings.TrimSpace(request.Values.Get("quantity")),
			"price":      strings.TrimSpace(request.Values.Get("price")),
			"unit_price": strings.TrimSpace(request.Values.Get("unit_price")),
			"discounts":  strings.TrimSpace(request.Values.Get("discounts")),
			"code":       strings.TrimSpace(request.Values.Get("code")),
			"currency":   strings.TrimSpace(request.Values.Get("currency")),
			"name":       strings.TrimSpace(request.Values.Get("name")),
			"email":      strings.TrimSpace(request.Values.Get("email")),
			"address":    strings.TrimSpace(request.Values.Get("address")),
			"status":     "confirmed",
		}
		// The signed payload wins over submitted fields: it was frozen
		// at checkout time and cannot be tampered with.
		if payloadOK {
			data["product"] = payload.Product
			data["quantity"] = payload.Quantity
			data["price"] = payload.Price
			data["unit_price"] = payload.UnitPrice
			data["discounts"] = payload.Discounts
			data["code"] = payload.Code
			data["currency"] = payload.Currency
			data["name"] = payload.Name
			data["email"] = payload.Email
			data["address"] = payload.Address
		}
		if err := request.Objects.Update(ctx, orderID, data); err != nil {
			return site.FormResult{}, fmt.Errorf("confirm shop order: %w", err)
		}
	} else if stringField(object.Data, "status", "") != "confirmed" {
		data := map[string]any{}
		for key, value := range object.Data {
			data[key] = value
		}
		data["status"] = "confirmed"
		if err := request.Objects.Update(ctx, orderID, data); err != nil {
			return site.FormResult{}, fmt.Errorf("confirm shop order: %w", err)
		}
	}
	return site.FormResult{
		Redirect: request.RequestPath + "?order=" + strconv.FormatInt(orderID, 10) + "&token=" + url.QueryEscape(token) + "&confirmed=1",
		Flash:    "Danke! Deine Bestellung ist bestätigt.",
	}, nil
}

type checkoutInput struct {
	Slug        string
	Quantity    int
	Name        string
	Email       string
	Address     string
	Code        string // submitted discount code (optional)
	Price       string // minor units of the frozen order total
	UnitPrice   string // minor units of the discounted unit price
	UnitAmount  int64  // discounted unit price in minor units
	TotalAmount int64  // order total in minor units (unit price x quantity)
	Discounts   string // applied discount steps, comma separated
	Currency    string // currency of the frozen prices
	Cart        CartView
	Lines       []CartLine
}

// parseCheckout validates the submitted order; Errors carries
// per-field messages, productErrors the catalog level problem.
func parseCheckout(objects site.FormObjects, values url.Values) (*checkoutInput, map[string]string, error) {
	errors := map[string]string{}
	input := &checkoutInput{
		Slug:    strings.TrimSpace(values.Get("product")),
		Name:    strings.TrimSpace(values.Get("name")),
		Email:   strings.TrimSpace(values.Get("email")),
		Address: strings.TrimSpace(values.Get("address")),
		Code:    strings.TrimSpace(values.Get("code")),
	}
	quantity, err := strconv.Atoi(strings.TrimSpace(values.Get("quantity")))
	if err != nil || quantity < 1 || quantity > 99 {
		errors["quantity"] = "Bitte eine Stückzahl zwischen 1 und 99 eingeben."
	} else {
		input.Quantity = quantity
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 {
		errors["name"] = "Bitte einen Namen mit höchstens 100 Zeichen eingeben."
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || len(input.Email) > 254 {
		errors["email"] = "Bitte eine gültige E-Mail-Adresse eingeben."
	}
	if input.Address == "" || utf8.RuneCountInString(input.Address) > 500 {
		errors["address"] = "Bitte eine Lieferadresse mit höchstens 500 Zeichen eingeben."
	}
	if utf8.RuneCountInString(input.Code) > 50 {
		errors["code"] = "Bitte einen Rabattcode mit höchstens 50 Zeichen eingeben."
	}
	if input.Slug == "" {
		errors["product"] = "Bitte ein Produkt wählen."
		return input, errors, nil
	}
	product, err := objects.ByPath(context.Background(), productsFolder+"/"+input.Slug)
	if err != nil {
		return input, errors, fmt.Errorf("load shop product: %w", err)
	}
	if product == nil || product.ClassKey != classProduct {
		errors["product"] = "Bitte ein verfügbares Produkt wählen."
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
	cart, _ := repriceCart(objects, lines, input.Code)
	input.Cart = cart
	if cart.Empty {
		input.Price = fmt.Sprint(product.Data["price"])
		input.UnitPrice = input.Price
		return input, errors, nil
	}
	first := cart.Positions[0]
	input.UnitAmount = first.UnitPrice
	input.TotalAmount = cart.Total
	input.UnitPrice = strconv.FormatInt(first.UnitPrice, 10)
	input.Price = strconv.FormatInt(cart.Total, 10)
	input.Currency = cart.Currency
	input.Discounts = cart.Discounts
	return input, errors, nil
}

// checkoutForm files the order (ReferenceCMS-style: folder by path, unique
// key, create) and sends the optional confirmation email with Bcc.
func checkoutForm(ctx context.Context, request site.FormRequest) (site.FormResult, error) {
	input, errors, err := parseCheckout(request.Objects, request.Values)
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
	created, err := request.Objects.Create(ctx, site.NewObject{
		ParentID: &folder,
		Key:      key,
		ClassKey: classOrder,
		Data: map[string]any{
			"product":    input.Slug,
			"quantity":   fmt.Sprint(input.Quantity),
			"price":      input.Price,
			"unit_price": input.UnitPrice,
			"discounts":  input.Discounts,
			"code":       input.Code,
			"currency":   input.Currency,
			"name":       input.Name,
			"email":      input.Email,
			"address":    input.Address,
			"status":     "open",
			"cart_items": cartDataField(input.Cart.Positions),
		},
	})
	if err != nil {
		return site.FormResult{}, fmt.Errorf("create shop order: %w", err)
	}
	if err := sendOrderConfirmation(ctx, request, created.ID, input); err != nil {
		return site.FormResult{}, err
	}
	return site.FormResult{
		Redirect: request.RequestPath + "?product=" + url.QueryEscape(input.Slug) + "&ordered=1",
		Flash:    "Danke für deine Bestellung! Die Bestätigung ist unterwegs.",
	}, nil
}

func sendOrderConfirmation(ctx context.Context, request site.FormRequest, orderID int64, input *checkoutInput) error {
	if request.Email == nil {
		return nil
	}
	documentID, err := strconv.ParseInt(os.Getenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID"), 10, 64)
	if err != nil || documentID < 1 {
		slog.InfoContext(ctx, "shop confirmation email skipped (no document id)")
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
			"Name": input.Name, "Product": input.Slug,
			"Quantity": strconv.Itoa(input.Quantity), "Price": total,
			"UnitPrice": unit, "Discounts": input.Discounts, "Code": input.Code,
			"OrderID":     strconv.FormatInt(orderID, 10),
			"CartItems":   cartSummary(input.Cart.Positions),
			"ConfirmLink": confirmLink(request.RequestPath, orderID, input),
		},
	}); err != nil {
		return fmt.Errorf("send order confirmation: %w", err)
	}
	return nil
}
