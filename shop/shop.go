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

// checkoutPage loads the ordered product for the checkout form.
func checkoutPage(ctx context.Context, request site.PageRequest) (map[string]any, error) {
	slug := strings.TrimSpace(request.Query.Get("product"))
	if slug == "" {
		return map[string]any{}, nil
	}
	object, err := request.Objects.ByPath(ctx, productsFolder+"/"+strings.Trim(slug, "/"))
	if err != nil {
		return nil, fmt.Errorf("load shop product: %w", err)
	}
	if object == nil {
		return map[string]any{"Product": object}, nil
	}
	return map[string]any{
		"Product": object,
		"Price":   applyCatalogDiscounts(priceView(object.Data), loadDiscounts(request.Objects)),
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
	price, priceErr := productPrice(product.Data, currentCurrencyEnv())
	if priceErr != nil {
		input.Price = fmt.Sprint(product.Data["price"])
		input.UnitPrice = input.Price
	} else {
		// Freeze the effective prices in minor units: applicable
		// shop_discount objects (quantity, period, code) reduce the
		// unit price first; the order total is the discounted unit
		// price times the quantity. The breakdown is stored with the
		// order for the admin overview.
		resolved, applied := resolvePrice(price, int64(input.Quantity), input.Code, loadDiscounts(objects))
		input.UnitAmount = resolved.Amount
		input.TotalAmount = resolved.Amount * int64(input.Quantity)
		input.UnitPrice = strconv.FormatInt(input.UnitAmount, 10)
		input.Price = strconv.FormatInt(input.TotalAmount, 10)
		input.Currency = resolved.Currency
		input.Discounts = strings.Join(applied, ", ")
	}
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
			"OrderID": strconv.FormatInt(orderID, 10),
		},
	}); err != nil {
		return fmt.Errorf("send order confirmation: %w", err)
	}
	return nil
}
