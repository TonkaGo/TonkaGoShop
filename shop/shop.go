// Package shop is the public site part of TonkaGoShop: catalog,
// product detail and a direct checkout built on the protected form
// pipeline. Orders are stored as validated unpublished objects with
// the system identity; the admin part of the bundle keeps the shop
// overview (products, orders).
package shop

import (
	"context"
	goerrors "errors"
	"fmt"
	"log/slog"
	"maps"
	"net/mail"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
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
		{Template: templateCatalog, Controller: withFeatures("", catalogPage)},
		{Template: templateProduct, Controller: withFeatures("", productPage), Form: localizedForm(addForm)},
		{Template: templateCheckout, Controller: withFeatures("", checkoutPage), Form: localizedForm(checkoutForm)},
		{Template: templateCart, Controller: withFeatures("", cartPage), Form: localizedForm(cartForm)},
		{Template: templateConfirm, Controller: withFeatures("", confirmPage), Form: localizedForm(confirmForm)},
		{Template: templateInvoice, Controller: withFeatures("", invoicePage)},
		{Template: templateAccount, Controller: withFeatures(FeatureCustomers, accountPage), Form: localizedForm(onlyWith(FeatureCustomers, "email", accountForm))},
		{Template: templateRental, Controller: withFeatures(FeatureRental, rentalPage), Form: localizedForm(onlyWith(FeatureRental, "product", reservationForm))},
	}
}

// catalogPage lists the published products with resolved prices and
// the category tree. ?category=, ?q=, ?sort= and ?page= select from it.
func catalogPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	query := request.Query
	currency := requestedCurrency(request.Objects, query.Get("currency"))
	shopper := accountOf(request.Flows)
	data, err := catalogDataVisible(request.Objects, strings.TrimSpace(query.Get("category")), currency, "", shopper.email(), shopper.group())
	if err != nil {
		return nil, err
	}
	views, _ := data["Products"].([]ProductView)
	search := truncate(strings.TrimSpace(query.Get("q")), 100)
	views = searchProducts(views, search)
	order := sortProducts(views, query.Get("sort"))
	total := len(views)
	pages := max((total+catalogPageSize-1)/catalogPageSize, 1)
	page, _ := strconv.Atoi(query.Get("page"))
	page = min(max(page, 1), pages)
	views = views[(page-1)*catalogPageSize : min(page*catalogPageSize, total)]
	for i := range views {
		views[i].Image = productImage(request, views[i].Object.Data)
	}
	links := linksFor(ctx, request.SiteKey, request.Language)
	numbers := make([]PageLink, 0, pages)
	for number := 1; number <= pages; number++ {
		target := url.Values{}
		for _, key := range []string{"category", "q", "sort", "currency"} {
			if value := query.Get(key); value != "" {
				target.Set(key, value)
			}
		}
		if number > 1 {
			target.Set("page", strconv.Itoa(number))
		}
		numbers = append(numbers, PageLink{Number: number, URL: links.Catalog + "?" + target.Encode(), Current: number == page})
	}
	return map[string]any{
		"Products":   views,
		"Categories": data["Categories"],
		"Category":   data["Category"],
		"Currency":   data["Currency"],
		"Currencies": shopCurrencies(request.Objects),
		"Links":      links,
		"Search":     search,
		"Sort":       order,
		"Total":      total,
		"Pages":      numbers,
	}, nil
}

// PageLink is one number of the catalog pages.
type PageLink struct {
	Number  int
	URL     string
	Current bool
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

// thumbnailEnv names the thumbnail configuration of the project for
// product images; without it the original file is shown.
const thumbnailEnv = "TONKAGO_SHOP_THUMBNAIL"

func imageURL(request site.DocumentRequest, id any) string {
	if name := strings.TrimSpace(os.Getenv(thumbnailEnv)); name != "" {
		return request.ThumbnailURL(id, name)
	}
	return request.AssetURL(id)
}

// productImages are the addresses of the images of a product.
func productImages(request site.DocumentRequest, data map[string]any) []string {
	values, _ := data["images"].([]any)
	images := make([]string, 0, len(values))
	for _, value := range values {
		if entry, ok := value.(map[string]any); ok {
			value = entry["id"]
		}
		if address := imageURL(request, value); address != "" {
			images = append(images, address)
		}
	}
	return images
}

func productImage(request site.DocumentRequest, data map[string]any) string {
	if images := productImages(request, data); len(images) > 0 {
		return images[0]
	}
	return ""
}

// VariantView is one choice of a product with variants.
type VariantView struct {
	Slug, Title, Format string
	Limited, SoldOut    bool
	Available           int64
}

// productPage loads one product by ?product=slug (object path
// /shop/<slug>) with its variants, price, stock and images.
func productPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	links := linksFor(ctx, request.SiteKey, request.Language)
	missing := map[string]any{"Links": links}
	slug := strings.Trim(strings.TrimSpace(request.Query.Get("product")), "/")
	if slug == "" {
		return missing, nil
	}
	object, err := request.Objects.ByPath(ctx, productsFolder+"/"+slug)
	if err != nil {
		return nil, fmt.Errorf("load shop product: %w", err)
	}
	// Visibility: a product for one country, customer or group does not
	// exist for the anonymous shopper, as in the catalog.
	country := strings.ToUpper(strings.TrimSpace(request.Query.Get("country")))
	account := accountOf(request.Flows)
	email, group := account.email(), account.group()
	if object == nil || object.ClassKey != "" && object.ClassKey != classProduct || !productVisibleFor(object.Data, country, email, group) {
		if request.Response != nil {
			request.Response.SetStatus(404)
		}
		return missing, nil
	}
	currency := requestedCurrency(request.Objects, request.Query.Get("currency"))
	rates, discounts := exchangeRates(request.Objects), loadDiscounts(request.Objects)
	locations := loadLocations(ctx, request.Objects)
	variants := productVariants(request.Objects, object)
	names := rowNames(locations, slug)
	for _, variant := range variants {
		names = append(names, rowNames(locations, strings.TrimPrefix(variant.Path, productsFolder+"/"))...)
	}
	levels, err := loadStock(ctx, request.Objects, names...)
	if err != nil {
		slog.WarnContext(ctx, "shop stock is not readable", "error", err)
	}
	choices := make([]VariantView, 0, len(variants))
	for _, variant := range variants {
		if !productVisibleFor(variant.Data, country, email, group) {
			continue
		}
		path := strings.TrimPrefix(variant.Path, productsFolder+"/")
		left, limited := levels.best(locations, country, path, variant.Data)
		choices = append(choices, VariantView{
			Slug: path, Title: displayTitle(variant), Limited: limited, Available: left, SoldOut: limited && left == 0,
			Format: catalogPrice(variant.Data, currency, rates, discounts, email, group).Format,
		})
	}
	left, limited := levels.best(locations, country, slug, object.Data)
	price := catalogPrice(object.Data, currency, rates, discounts, email, group)
	kind := stringField(object.Data, "product_type", "")
	if kind == typeRental {
		limited = false
		price = rentalPriceView(object.Data, currency, rates)
	}
	taxCategory := stringField(object.Data, "tax_category", taxStandard)
	if kind == typeVoucher {
		taxCategory = taxNone
	}
	reviews, rating := productReviews(ctx, request.Objects, slug)
	reviewable, err := mayReview(ctx, request.Objects, account, slug)
	if err != nil {
		slog.WarnContext(ctx, "shop: reviews are not readable", "error", err)
	}
	related := relatedProducts(ctx, request.Objects, object.Key)
	for i := range related {
		related[i].Image = productImage(request, related[i].Object.Data)
	}
	return map[string]any{
		"Product":   object,
		"Slug":      slug,
		"Price":     price,
		"Variants":  variants,
		"Choices":   choices,
		"Related":   related,
		"Currency":  currency,
		"Links":     links,
		"Images":    productImages(request, object.Data),
		"Limited":   limited && len(choices) == 0,
		"Available": left,
		"SoldOut":   limited && left == 0 && len(choices) == 0,
		"Rental":    kind == typeRental,
		"Service":   kind == typeService,
		"Voucher":   kind == typeVoucher,
		"Account":   account,
		"Wished":    slices.Contains(wishes(account), slug),
		"Reviews":   reviews,
		"Rating":    rating,
		"CanReview": reviewable,
		"Volume":    volumeDiscounts(discounts),
		"TaxLines":  taxLines(loadTaxes(ctx, request.Objects), country, currency, map[string]int64{taxCategory: price.Price.Amount}),
	}, nil
}

// volumeDiscounts are the public quantity discounts, for the hint beside
// the price.
func volumeDiscounts(discounts []Discount) []Discount {
	found := []Discount{}
	for _, discount := range discounts {
		if discount.Active && discount.Type == DiscountQuantity && discount.MinQty > 1 && discount.targetMatches("", "") {
			found = append(found, discount)
		}
	}
	return found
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

// checkoutPage shows the cart (signed token in ?cart= or the legacy
// ?product=&quantity= pair) with the total for the chosen destination,
// shipping and payment method. The order recomputes all of it.
func checkoutPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	privatePage(request)
	query, objects := request.Query, request.Objects
	lines := parseCartLines(query)
	currency := requestedCurrency(objects, query.Get("currency"))
	country := strings.ToUpper(strings.TrimSpace(query.Get("country")))
	account := accountOf(request.Flows)
	email, group := account.email(), account.group()
	countries := deliveryCountries(ctx, objects)
	if !isCountryCode(country) {
		country = shopCountry()
		if !slices.Contains(countries, country) && len(countries) > 0 {
			country = countries[0]
		}
		if account != nil {
			home := stringField(account.Data, "address_country", "")
			if slices.Contains(countries, home) {
				country = home
			}
		}
	}
	code := previewCode(query)
	cart, missing := repriceCartCurrencyCountry(objects, lines, code, email, group, currency, country)
	addImages(request, &cart)
	methods := shippingFor(objects, cart, currency, country)
	chosen := ShippingMethod{}
	if method, ok := findShippingMethod(methods, query.Get("shipping")); ok {
		chosen = method
	} else if len(methods) > 0 {
		// Delivery comes first; the visitor chooses to pick the order up.
		chosen = methods[max(slices.IndexFunc(methods, func(method ShippingMethod) bool { return !method.Pickup }), 0)]
	}
	// Without an account the page knows no address yet, so only methods
	// for everyone are listed. Methods for one customer or group appear in the order when
	// the submitted email address has them.
	payments := methodsForShipping(paymentMethodsForCountry(objects, email, country), chosen.Pickup)
	for i := range payments {
		payments[i].Label = localize(request.Language, payments[i].Label)
	}
	payment, _ := findPaymentMethod(payments, query.Get("payment"))
	if payment.Key == "" {
		payment, _ = findPaymentMethod(payments, "")
	}
	total := cart.Total + chosen.Fee
	data := map[string]any{
		"Cart": cart, "Missing": missing, "Code": code,
		"Currency": cart.Currency, "Currencies": shopCurrencies(objects),
		"ShippingMethods": methods, "Shipping": chosen,
		"Countries": countries, "Country": country,
		"PaymentMethods": payments, "Payment": payment,
		"PaymentLabel": payment.Label, "PaymentKey": payment.Key,
		"TotalAmount": strconv.FormatInt(total, 10), "TotalFormat": Price{Amount: total, Currency: cart.Currency}.String(),
		"TaxLines": cartTaxes(loadTaxes(ctx, objects), cart, chosen.Fee, chosen.taxedIn(country)),
		"Links":    linksFor(ctx, request.SiteKey, request.Language),
		"Account":  account, "Fill": prefill(account), "NoFill": map[string]string{},
	}
	if places, err := cart.places(country, chosen); err == nil && len(places) > 0 {
		if _, err := cart.levels.choose(places, cart.Positions); err != nil {
			data["Unavailable"] = localize(request.Language, err.Error())
		}
	}
	if len(lines) > 0 {
		object, err := objects.ByPath(ctx, productsFolder+"/"+lines[0].Product)
		if err != nil {
			return nil, fmt.Errorf("load shop product: %w", err)
		}
		// Other objects and products hidden from this visitor do not
		// exist here, as on the product page.
		if object != nil && object.ClassKey == classProduct && productVisibleFor(object.Data, strings.ToUpper(strings.TrimSpace(query.Get("country"))), email, group) {
			data["Product"] = object
			data["Price"] = catalogPrice(object.Data, currency, exchangeRates(objects), loadDiscounts(objects), email, group)
		}
	}
	return data, nil
}

// methodCountries are the destinations of the shipping methods, or all
// countries when one of them has no limit.
func methodCountries(objects site.ObjectReader) []string {
	if !FeatureEnabled(FeatureShipping) {
		return shopCountryList()
	}
	known := map[string]bool{shopCountry(): true}
	methods := loadShippingMethods(objects)
	for _, method := range methods {
		if len(method.Countries) == 0 && !method.Pickup {
			return shopCountryList()
		}
		for _, code := range method.Countries {
			known[code] = true
		}
	}
	if len(methods) == 0 {
		return shopCountryList()
	}
	return sortedKeys(known)
}

func sortedKeys[V any](values map[string]V) []string { return slices.Sorted(maps.Keys(values)) }

// cartTaxes is the tax in the goods and the shipping fee.
func cartTaxes(rules []taxRule, cart CartView, shipping int64, country string) []TaxLine {
	gross := map[string]int64{taxStandard: shipping}
	for _, position := range cart.Positions {
		gross[position.TaxCategory] += position.LineTotal
	}
	return taxLines(rules, country, cart.Currency, gross)
}

func addImages(request site.DocumentRequest, cart *CartView) {
	for i := range cart.Positions {
		cart.Positions[i].Image = productImage(request, cart.Positions[i].data)
		cart.Positions[i].Discounts = localizeDiscounts(request.Language, cart.Positions[i].Discounts)
	}
}

// cartPage renders the cart (signed token in ?cart=).
func cartPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	links := linksFor(ctx, request.SiteKey, request.Language)
	privatePage(request)
	currency := requestedCurrency(request.Objects, request.Query.Get("currency"))
	code := previewCode(request.Query)
	account := accountOf(request.Flows)
	cart, missing := repriceCartCurrency(request.Objects, parseCartLines(request.Query), code, account.email(), account.group(), currency)
	addImages(request, &cart)
	state := url.Values{"cart": {cart.Token}}
	if code != "" {
		state.Set("code", code)
		state.Set("code_sig", signCode(code))
	}
	return map[string]any{
		"Cart":       cart,
		"Currency":   cart.Currency,
		"Currencies": shopCurrencies(request.Objects),
		"Missing":    missing,
		"Code":       code,
		// State is the query that carries the cart to the checkout.
		"State": state.Encode(),
		// One address: the template would encode a state behind its own "?".
		"CheckoutURL": links.Checkout + "?" + state.Encode(),
		"TaxLines":    cartTaxes(loadTaxes(ctx, request.Objects), cart, 0, ""),
		"Links":       links,
	}, nil
}

// confirmPage shows the order of a signed link. The status changes only
// with the form (GET shows, POST confirms) and with the link of the mail.
func confirmPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	privatePage(request)
	links := linksFor(ctx, request.SiteKey, request.Language)
	order, token, confirm, err := orderForLink(ctx, request.Objects, request.Query)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return map[string]any{"Valid": false, "Links": links}, nil
	}
	store, _ := currentStore().(*hostStore)
	if store != nil && !request.Preview && paymentState(order.Data) == PaymentPending && stringField(order.Data, "payment_ref", "") != "" && maySync(order.ID) {
		if err := store.syncPayment(ctx, order.ID); err != nil {
			slog.WarnContext(ctx, "shop: the payment state is not readable", "order", order.ID, "error", err)
		} else if fresh, err := store.Object(ctx, order.ID); err == nil && fresh != nil {
			order = fresh
		}
	}
	view := viewOrder(order, request.Language)
	if !confirm {
		view = view.withoutTerms()
	}
	invoice := ""
	if links.Invoice != "" && !view.Cancelled && (confirm || !view.Held) {
		invoice = links.Invoice + orderQuery(order.ID, token)
	}
	pay, file := "", ""
	if mayPay(order, confirm) && gatewayForMethod(stringField(order.Data, "payment", "")) != nil {
		pay = "/b/shop/pay" + orderQuery(order.ID, token)
	}
	if !view.Cancelled && (confirm || !view.Held) {
		if _, known := sellerOf(ctx, request.Objects, order); known && store != nil {
			file = invoiceURL(order.ID, token)
		}
	}
	// What only the owner of the address may see or do.
	returnable, back, issued := []ReturnItem{}, "", []IssuedVoucher{}
	if confirm {
		existing, err := returnOf(ctx, request.Objects, order.ID)
		if err != nil {
			return nil, fmt.Errorf("load shop return: %w", err)
		}
		if existing != nil {
			back = localize(request.Language, returnStatusTexts[stringField(existing.Data, "status", "")])
		}
		if existing == nil || stringField(existing.Data, "status", "") == "declined" {
			returnable = returnItems(order.Data)
		}
		vouchers, err := storedObjects(ctx, request.Objects, classVoucher, "order", strconv.FormatInt(order.ID, 10))
		if err != nil {
			return nil, fmt.Errorf("load gift vouchers: %w", err)
		}
		issued = viewVouchers(vouchers)
	}
	return map[string]any{
		"PayURL": pay, "PDF": file, "PaymentError": pay != "" && (request.Query.Get("payment") == "error" || paymentState(order.Data) == PaymentFailed),
		"Online": isOnline(stringField(order.Data, "payment", "")), "Returnable": returnable, "Return": back, "Vouchers": issued,
		"Valid":      true,
		"OrderID":    order.ID,
		"Token":      token,
		"Order":      order,
		"Already":    stringField(order.Data, "status", "") == "confirmed",
		"CanConfirm": confirm && view.Open && (view.Held || !isOnline(stringField(order.Data, "payment", ""))),
		"View":       view,
		"InvoiceURL": invoice,
		"Ordered":    request.Query.Get("ordered") != "",
		"MailFailed": request.Query.Get("mail") == "failed",
		"Links":      links,
	}, nil
}

func confirmParams(values url.Values) (int64, string, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(values.Get("order")), 10, 64)
	if err != nil || id < 1 {
		return 0, "", false
	}
	return id, strings.TrimSpace(values.Get("token")), true
}

// addForm puts a product from its page into the cart and opens the cart.
func addForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	product := strings.Trim(strings.TrimSpace(request.Values.Get("product")), "/")
	if action := request.Values.Get("action"); action == "wish" || action == "review" {
		return accountAction(ctx, request, action, product)
	}
	object, err := request.Objects.ByPath(ctx, productsFolder+"/"+product)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("load shop product: %w", err)
	}
	if product == "" || object == nil || object.ClassKey != classProduct || isRentalProduct(object.Data) {
		return site.FormResult{Errors: map[string]string{"product": "Please choose an available product."}}, nil
	}
	if hasVariants(request.Objects, object) {
		return site.FormResult{Errors: map[string]string{"product": "Please choose a variant."}}, nil
	}
	request.Values.Set("action", "add")
	links := linksFor(ctx, request.SiteKey, request.Language)
	if links.Cart == "" {
		return site.FormResult{}, fmt.Errorf("the shop has no cart page")
	}
	return changeCart(ctx, request, links.Cart)
}

// cartForm changes the signed cart token and opens the cart again.
func cartForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	return changeCart(ctx, request, request.RequestPath)
}

func changeCart(ctx context.Context, request site.DocumentFormRequest, cartPath string) (site.FormResult, error) {
	values := request.Values
	lines := DecodeCart(values.Get("cart"))
	product := strings.Trim(strings.TrimSpace(values.Get("product")), "/")
	quantity := 1
	if parsed, err := strconv.Atoi(strings.TrimSpace(values.Get("quantity"))); err == nil {
		quantity = parsed
	}
	code, flash := strings.TrimSpace(values.Get("code")), ""
	account := accountOf(request.Flows)
	index := slices.IndexFunc(lines, func(line CartLine) bool { return line.Product == product })
	switch strings.TrimSpace(values.Get("action")) {
	case "remove":
		if index >= 0 {
			lines = slices.Delete(lines, index, index+1)
		}
	case "clear":
		lines, code = nil, ""
	case "code":
		if code != "" && !knownCode(ctx, request.Objects, code) {
			code, flash = "", "This discount code is not valid."
		}
	case "update":
		if index >= 0 {
			lines[index].Quantity = quantity // 0 removes the line
		}
	default: // add
		switch {
		case product == "" || quantity < 1:
		case index >= 0:
			lines[index].Quantity += quantity
		case len(lines) >= maxCartLines:
			flash = "The cart is full."
		default:
			lines = append(lines, CartLine{Product: product, Quantity: quantity})
		}
	}
	// More than the stock goes back to what is there.
	cart, _ := repriceCartCurrency(request.Objects, lines, "", account.email(), account.group(), "")
	for _, position := range cart.Positions {
		if !position.Short {
			continue
		}
		flash = (&shortageError{title: position.Title, left: position.Available}).Error()
		for i := range lines {
			if lines[i].Product == position.Product {
				lines[i].Quantity = int(position.Available)
			}
		}
	}
	target := cartPath + "?cart=" + url.QueryEscape(EncodeCart(lines))
	if code != "" {
		target += "&code=" + url.QueryEscape(code) + "&code_sig=" + signCode(code)
	}
	return site.FormResult{Redirect: target, Flash: flash}, nil
}

// knownCode reports whether a discount code can be used by everyone or by
// some customer today.
func knownCode(ctx context.Context, objects site.ObjectReader, code string) bool {
	for _, discount := range loadDiscounts(objects) {
		if discount.Active && discount.Type == DiscountCode && strings.EqualFold(discount.Code, code) {
			return checkRedemptionCap(ctx, objects, code) == nil
		}
	}
	return false
}

// confirmForm applies the confirmation: with a valid signed token the
// stored order moves to "confirmed" (idempotent). Only the status
// changes; what the operator edited in the meantime stays.
func confirmForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	orderID, token, ok := confirmParams(request.Values)
	if !ok || !mayConfirm(orderID, token) {
		return site.FormResult{Errors: map[string]string{"order": "Invalid confirmation link."}}, nil
	}
	var result site.FormResult
	err := withOrder(ctx, request.Objects, orderID, func(ctx context.Context, order *site.Object) (err error) {
		if request.Values.Get("action") == "return" {
			result, err = requestReturn(ctx, request, order)
		} else {
			result, err = confirmOrder(ctx, request, order, token)
		}
		return err
	})
	if goerrors.Is(err, errOrderGone) {
		return site.FormResult{Errors: map[string]string{"order": "This order no longer exists."}}, nil
	}
	if err == nil && result.Redirect == "" && len(result.Errors) == 0 {
		result.Redirect = request.RequestPath + orderQuery(orderID, token)
	}
	return result, err
}

func confirmOrder(ctx context.Context, request site.DocumentFormRequest, object *site.Object, token string) (site.FormResult, error) {
	orderID := object.ID
	back := request.RequestPath + "?order=" + strconv.FormatInt(orderID, 10) + "&token=" + url.QueryEscape(token)
	switch stringField(object.Data, "status", "open") {
	case "confirmed":
	case "open", "requested":
		data := maps.Clone(object.Data)
		data["status"] = "confirmed"
		if voucher, _ := wholeField(data, "voucher_amount"); voucher > 0 {
			if due, _ := amountDue(data); due == 0 {
				data["status"], data["paid_date"] = "paid", currentDay()
			}
		}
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
	Company, Phone string
	Note           string // message of the buyer
	BillingName    string
	Address        string // formatted delivery address (legacy one-liner)
	BillingAddress string // formatted billing address (optional)
	// Structured parts (address_* / billing_* on the order and
	// customer objects); Address/BillingAddress stay as the
	// formatted display/migration form.
	Delivery       AddressParts
	Billing        AddressParts
	Code           string // submitted discount code (optional)
	Price          string // minor units of the frozen order total (incl. shipping)
	UnitPrice      string // minor units of the discounted unit price
	UnitAmount     int64  // discounted unit price in minor units
	TotalAmount    int64  // order total in minor units (goods + shipping)
	GoodsAmount    int64  // goods total in minor units (without shipping)
	Discounts      string // applied discount steps, comma separated
	Currency       string // currency of the frozen prices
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
	Pickup        bool
	// Places can carry out the order, Location is the one that does.
	Places       []Location
	Location     *Location
	PaymentLabel string
	Taxes        []TaxLine
	Number       string
	Date         string
	// Voucher is a gift voucher; VoucherAmount is what it pays.
	Voucher       string
	VoucherAmount int64
	// Proven orders come from a customer who is signed in.
	Proven bool
	// HasProfile reports that this account already has contact details.
	HasProfile bool
}

func (input *checkoutInput) due() Price {
	return Price{Amount: input.TotalAmount - input.VoucherAmount, Currency: input.Currency}
}

// parseCheckout validates the submitted order; Errors carries
// per-field messages, productErrors the catalog level problem.
func parseCheckout(objects site.FormObjects, values url.Values, account *Account) (*checkoutInput, map[string]string, error) {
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
	input.Voucher, input.Proven = strings.TrimSpace(values.Get("voucher")), account.owns(input.Email)
	input.HasProfile = input.Proven && account.Name != ""
	input.Company, input.Phone = strings.TrimSpace(values.Get("company")), strings.TrimSpace(values.Get("phone"))
	input.Note, input.BillingName = strings.TrimSpace(values.Get("note")), strings.TrimSpace(values.Get("billing_name"))
	for field, limit := range map[string]int{"company": 100, "phone": 40, "note": 1000, "billing_name": 200} {
		if utf8.RuneCountInString(values.Get(field)) > limit {
			errors[field] = fmt.Sprintf("Please enter at most %d characters.", limit)
		}
	}
	if values.Get("terms_required") == "1" && values.Get("terms") == "" {
		errors["terms"] = "Please accept the terms."
	}
	// The cart names the positions; the single product is for forms
	// without one.
	quantityText := strings.TrimSpace(values.Get("quantity"))
	if lines := DecodeCart(values.Get("cart")); len(lines) > 0 && input.Slug == "" {
		input.Slug, quantityText = lines[0].Product, strconv.Itoa(lines[0].Quantity)
	}
	quantity, err := strconv.Atoi(quantityText)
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
	validateAddress(input.Billing, "billing", !input.Billing.Empty() || input.BillingName != "", errors)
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
	if !cart.reaches(input.Country) {
		errors["country"] = errNoDelivery.Error()
		return input, errors, nil
	}
	for _, position := range cart.Positions {
		if position.Short {
			errors["product"] = (&shortageError{title: position.Title, left: position.Available}).Error()
			return input, errors, nil
		}
	}
	// Coded discounts with a redemption cap: count the ledger before
	// freezing the price; an exhausted code is a field error.
	if input.Code != "" {
		if err := checkRedemptionCap(context.Background(), objects, input.Code); err == errCodeExhausted {
			errors["code"] = codeExhausted
			return input, errors, nil
		} else if err != nil {
			return input, errors, err
		}
	}
	first := cart.Positions[0]
	input.UnitAmount = first.UnitPrice
	input.GoodsAmount = cart.Total
	input.UnitPrice = strconv.FormatInt(first.UnitPrice, 10)
	input.Currency = cart.Currency
	input.Discounts = cart.Discounts

	// Shipping: the fee of the chosen method comes on top of the goods.
	// Services need none.
	methods := shippingFor(objects, cart, input.Currency, input.Country)
	if !cart.NeedsShipping {
		input.ShippingMethod = ""
	}
	taxCountry := input.Country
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
		input.ShippingTitle = joinTexts(method.Title, method.Address)
		taxCountry = method.taxedIn(input.Country)
		input.Places, err = cart.places(input.Country, method)
		input.ShippingAmount = method.Fee
		input.Pickup = method.Pickup
	} else if input.ShippingMethod != "" {
		// A method was submitted but none is available for this
		// destination (all filtered out by currency/country).
		errors["shipping"] = "Please choose an available shipping method."
		return input, errors, nil
	} else if cart.NeedsShipping && len(loadShippingMethods(objects)) > 0 {
		// Without this, an order to a country without a shipping method
		// would go through with free delivery.
		err = errNoDelivery
	} else {
		input.Places, err = cart.places(input.Country, ShippingMethod{})
	}
	if err != nil {
		errors["country"] = err.Error()
		return input, errors, nil
	}
	if len(input.Places) > 0 {
		if _, err := cart.levels.choose(input.Places, cart.Positions); err != nil {
			errors["product"] = err.Error()
			return input, errors, nil
		}
	}
	input.TotalAmount = input.GoodsAmount + input.ShippingAmount
	input.Price = strconv.FormatInt(input.TotalAmount, 10)
	// Payment: resolve against the methods this shopper may use
	// (identity = submitted e-mail + stored customer group). A
	// submitted key that is not available (unknown provider or
	// restricted to another customer/group) is a field error; no
	// submission picks the first available method.
	available := methodsForShipping(paymentMethodsForCountry(objects, input.Email, input.Country), input.Pickup)
	paymentMethod, ok := findPaymentMethod(available, input.Payment)
	if !ok {
		errors["payment"] = "Please choose an available payment method."
		return input, errors, nil
	}
	input.Payment, input.PaymentLabel = paymentMethod.Key, paymentMethod.Label
	if input.Voucher != "" {
		voucher, balance, err := usableVoucher(context.Background(), objects, input.Voucher, input.Currency)
		if err != nil {
			return input, errors, err
		}
		if voucher == nil {
			errors["voucher"] = voucherInvalid
			return input, errors, nil
		}
		input.VoucherAmount = min(balance, input.TotalAmount)
	}
	if input.VoucherAmount > 0 && input.due().Amount == 0 {
		input.PaymentNote = "Paid with a gift voucher."
	} else if note, err := paymentMethod.Charge(input.due()); err == nil {
		input.PaymentNote = note
	}
	// A signed-in customer has shown that the address is theirs.
	input.PersonalTerms = !input.Proven && personalTerms(objects, input, paymentMethod)
	input.Taxes = cartTaxes(loadTaxes(context.Background(), objects), cart, input.ShippingAmount, taxCountry)
	// Nobody orders at a price that was not on the screen. Terms of a
	// customer are not shown to an unproven address; the mail has them.
	if seen := strings.TrimSpace(values.Get("expected_total")); seen != "" && seen != input.Price && !input.PersonalTerms {
		errors["total"] = fmt.Sprintf("The total is now %s. Please check your order and send it again.", Price{Amount: input.TotalAmount, Currency: input.Currency})
		errors["expected_total"] = input.Price
	}
	return input, errors, nil
}

// checkoutForm files the order (editor-style: folder by path, unique
// key, create) and sends the optional confirmation email with Bcc.
func checkoutForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	if request.Values.Get("action") == "voucher" {
		return checkVoucher(ctx, request)
	}
	input, errors, err := parseCheckout(request.Objects, request.Values, accountOf(request.Flows))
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
	for key, value := range map[string]string{
		"company": input.Company, "phone": input.Phone, "note": input.Note, "billing_name": input.BillingName,
		"shipping_title": input.ShippingTitle, "payment_label": input.PaymentLabel, "tax_lines": taxField(input.Taxes),
		"language": request.Language, "site_key": request.SiteKey, "goods_price": strconv.FormatInt(input.GoodsAmount, 10),
	} {
		if value != "" {
			orderData[key] = value
		}
	}
	if input.Pickup {
		orderData["pickup"] = true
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
	switch {
	case input.PersonalTerms:
		orderData["payment_note"] = heldTermsNote + input.PaymentNote
	case input.Proven:
		orderData["status"] = "confirmed"
	}
	online := isOnline(input.Payment) && input.due().Amount > 0
	if online {
		orderData["payment_state"], orderData["ordered_at"] = string(PaymentPending), strconv.FormatInt(time.Now().Unix(), 10)
	}
	// The code and the pieces are booked before the order exists: their
	// rows reserve the use.
	undoRedemption, err := redeemCode(ctx, request.Objects, input)
	if err == errCodeExhausted {
		return site.FormResult{Errors: map[string]string{"code": codeExhausted}}, nil
	}
	if err != nil {
		return site.FormResult{}, err
	}
	undoStock := func() {}
	if currentStore() != nil {
		var booked map[string]int64
		input.Location, booked, undoStock, err = reserveStock(ctx, request.Objects, input.Cart.Positions, input.Places)
		var short *shortageError
		if goerrors.As(err, &short) || goerrors.Is(err, errNoLocationHasAll) {
			undoRedemption()
			return site.FormResult{Errors: map[string]string{"product": err.Error()}}, nil
		}
		if err == nil {
			input.Number, err = orderNumber(ctx, request.Objects)
		}
		if err != nil {
			undoStock()
			undoRedemption()
			return site.FormResult{}, err
		}
		input.Date = currentDay()
		orderData["number"], orderData["order_date"], orderData["stock_booked"] = input.Number, input.Date, true
		orderData["stock_rows"] = stockRows(booked)
		if input.Location != nil {
			orderData["location"], orderData["location_title"] = strconv.FormatInt(input.Location.ID, 10), input.Location.Title
		}
	}
	undoVoucher := func() {}
	if input.VoucherAmount > 0 {
		code, amount, undo, err := spendVoucher(ctx, request.Objects, input.Voucher, input.Currency, input.TotalAmount)
		if undo != nil {
			undoVoucher = undo
		}
		if err != nil || amount != input.VoucherAmount {
			undoVoucher()
			undoStock()
			undoRedemption()
			if err != nil {
				return site.FormResult{}, err
			}
			return site.FormResult{Errors: map[string]string{"voucher": voucherUsed}}, nil
		}
		orderData["voucher_code"], orderData["voucher_amount"] = code, strconv.FormatInt(amount, 10)
	}
	created, err := storeNew(ctx, request.Objects, ordersFolder, strings.TrimSuffix("bestellung-"+input.Number, "-"), classOrder, orderData)
	if err != nil {
		undoVoucher()
		undoStock()
		undoRedemption()
		return site.FormResult{}, fmt.Errorf("create shop order: %w", err)
	}
	// Guest-first customer record (no login). Repeat buyers get their
	// addresses refreshed when they confirm the order.
	if err := createCustomer(ctx, request.Objects, input); err != nil {
		slog.WarnContext(ctx, "shop customer create failed", "error", err)
	}
	// A new account has no details yet; the first order brings them.
	if input.Proven && !input.HasProfile {
		if err := updateCustomer(ctx, request.Objects, orderData); err != nil {
			slog.WarnContext(ctx, "shop customer update failed", "error", err)
		}
	}
	// The order exists from here on. A failed mail must not look like a
	// failed order, or the visitor orders again.
	mailed, err := sendOrderConfirmation(ctx, request, &site.Object{ID: created.ID, ClassKey: classOrder, Data: orderData}, input)
	if err != nil {
		slog.ErrorContext(ctx, "shop: the order is stored, but its mail was not sent", "order", created.ID, "error", err)
	}
	if store, ok := currentStore().(*hostStore); ok && input.VoucherAmount > 0 && input.due().Amount == 0 && !input.PersonalTerms {
		if err := store.settleOrder(ctx, created.ID); err != nil {
			slog.ErrorContext(ctx, "shop: an order paid with a voucher is not marked as paid", "order", created.ID, "error", err)
		}
	}
	target := request.RequestPath + "?product=" + url.QueryEscape(input.Slug) + "&ordered=1"
	if links := linksFor(ctx, request.SiteKey, request.Language); links != legacyLinks && links.Confirm != "" {
		target = links.Confirm + orderQuery(created.ID, orderToken(linkView, created.ID, time.Now())) + "&ordered=1"
		if !mailed {
			target += "&mail=failed"
		}
		if online && !input.PersonalTerms {
			return site.FormResult{Redirect: target, Flash: "Thank you for your order! Please pay now."}, nil
		}
	}
	if !mailed {
		return site.FormResult{Redirect: target, Flash: "Thank you for your order! We have received it."}, nil
	}
	return site.FormResult{Redirect: target, Flash: "Thank you for your order! The confirmation is on its way."}, nil
}

// sendOrderConfirmation reports whether a mail was sent. Without a mail
// document or above the limit per recipient there is none.
func sendOrderConfirmation(ctx context.Context, request site.DocumentFormRequest, order *site.Object, input *checkoutInput) (bool, error) {
	orderID := order.ID
	if request.Email == nil {
		return false, nil
	}
	documentID := mailDocumentID(ctx, request.SiteKey, request.Language)
	if documentID < 1 {
		slog.InfoContext(ctx, "shop confirmation email skipped (no document id)")
		return false, nil
	}
	if !mailAllowed(ctx, input.Email, "order", orderID) {
		return false, nil
	}
	var bcc []string
	if operator := os.Getenv("TONKAGO_SHOP_BCC"); operator != "" {
		bcc = []string{operator}
	}
	if input.Location != nil && input.Location.OrderEmail != "" && !slices.Contains(bcc, input.Location.OrderEmail) {
		bcc = append(bcc, input.Location.OrderEmail)
	}
	total := input.Price
	unit := input.UnitPrice
	if input.Currency != "" {
		total = Price{Amount: input.TotalAmount, Currency: input.Currency}.String()
		unit = Price{Amount: input.UnitAmount, Currency: input.Currency}.String()
	}
	// Payment and sign-in confirm an order too; the link then only shows it.
	confirm, show := confirmLink(ctx, request.SiteKey, request.Language, request.RequestPath, orderID), ""
	if !input.PersonalTerms && (input.Proven || isOnline(input.Payment) || input.due().Amount == 0) {
		confirm, show = "", confirm
	}
	voucher := ""
	if input.VoucherAmount > 0 {
		voucher = Price{Amount: input.VoucherAmount, Currency: input.Currency}.String()
	}
	if _, err := request.Email.Send(ctx, site.EmailMessage{
		DocumentID:  documentID,
		Recipients:  []string{input.Email},
		Bcc:         bcc,
		Attachments: invoiceAttachment(ctx, request.Objects, order, request.Language),
		Data: map[string]any{
			"Name": mailText(input.Name), "Product": input.Slug,
			"Quantity": strconv.Itoa(input.Quantity), "Price": total,
			"UnitPrice": unit, "Discounts": input.Discounts, "Code": mailText(input.Code),
			"OrderID":        strconv.FormatInt(orderID, 10),
			"CartItems":      cartSummary(input.Cart.Positions),
			"ConfirmLink":    confirm,
			"OrderLink":      show,
			"PayNow":         show != "" && isOnline(input.Payment) && input.due().Amount > 0,
			"Voucher":        voucher,
			"Due":            input.due().String(),
			"ShippingMethod": input.ShippingTitle,
			"ShippingPrice":  Price{Amount: input.ShippingAmount, Currency: input.Currency}.String(),
			"Payment":        input.PaymentNote,
			"BillingAddress": mailText(input.BillingAddress),
			"Address":        mailText(input.Address),
			"Number":         input.Number,
			"Items":          mailItems(request.Language, input),
			"Goods":          Price{Amount: input.GoodsAmount, Currency: input.Currency}.String(),
			"Taxes":          input.Taxes,
			"PaymentLabel":   localize(request.Language, input.PaymentLabel),
			"PersonalTerms":  input.PersonalTerms,
		},
	}); err != nil {
		return false, fmt.Errorf("send order confirmation: %w", err)
	}
	return true, nil
}

// mailItems are the positions for the table of the order mail.
func mailItems(language string, input *checkoutInput) []OrderItem {
	items := make([]OrderItem, 0, len(input.Cart.Positions))
	for _, position := range input.Cart.Positions {
		items = append(items, OrderItem{
			Product: position.Product, Title: position.Title, Quantity: position.Quantity,
			Discounts: localizeDiscounts(language, position.Discounts), UnitFormat: position.PriceFormat, TotalFormat: position.LineFormat,
		})
	}
	return items
}

// checkVoucher answers the button beside the voucher field. The order
// checks the voucher again.
func checkVoucher(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	currency := requestedCurrency(request.Objects, request.Values.Get("currency"))
	voucher, balance, err := usableVoucher(ctx, request.Objects, request.Values.Get("voucher"), currency)
	if err != nil {
		return site.FormResult{}, err
	}
	if voucher == nil {
		return site.FormResult{Errors: map[string]string{"voucher": voucherInvalid}}, nil
	}
	return site.FormResult{Errors: map[string]string{
		"voucher_ok": fmt.Sprintf("This gift voucher pays up to %s.", Price{Amount: balance, Currency: currency}),
	}}, nil
}

// settleOrder marks an order as paid that a voucher covers completely.
func (s *hostStore) settleOrder(ctx context.Context, orderID int64) error {
	return withOrder(ctx, nil, orderID, func(ctx context.Context, order *site.Object) error {
		if due, _ := amountDue(order.Data); due > 0 {
			return nil
		}
		return s.changeOrder(ctx, order, map[string]any{"status": "paid", "paid_date": currentDay()})
	})
}
