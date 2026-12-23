package shop

import (
	"context"
	"crypto/hmac"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// An order link carries the order id, its age and a signature, no personal
// data. The mail holds the right to confirm; the browser of the buyer only
// gets the right to look, because nobody has shown yet that the address
// belongs to the buyer.
const (
	linkConfirm = "confirm"
	linkView    = "view"

	viewTokenMaxAge = 180 * 24 * time.Hour
)

func orderToken(kind string, orderID int64, issued time.Time) string {
	stamp := strconv.FormatInt(issued.Unix(), 10)
	signature := signPayload("shop-" + kind + "-v2:" + strconv.FormatInt(orderID, 10) + ":" + stamp)
	if signature == "" {
		return ""
	}
	return "v2." + stamp + "." + signature
}

func verifyOrderToken(kind string, orderID int64, token string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(token), "v2.")
	stamp, signature, found := strings.Cut(rest, ".")
	issued, err := strconv.ParseInt(stamp, 10, 64)
	if !ok || !found || err != nil || signature == "" || len(cartSecret()) == 0 {
		return false
	}
	limit := viewTokenMaxAge
	if kind == linkConfirm {
		limit = confirmTokenMaxAge
	}
	if age := time.Since(time.Unix(issued, 0)); age > limit || age < -time.Hour {
		return false
	}
	return hmac.Equal([]byte(orderToken(kind, orderID, time.Unix(issued, 0))), []byte("v2."+stamp+"."+signature))
}

// mayConfirm accepts the link of the mail, also those from before v2.
func mayConfirm(orderID int64, token string) bool {
	if verifyOrderToken(linkConfirm, orderID, token) || verifyConfirmToken(orderID, token) {
		return true
	}
	payload, ok := decodeConfirmPayload(token)
	return ok && payload.OrderID == orderID
}

func orderQuery(orderID int64, token string) string {
	return "?order=" + strconv.FormatInt(orderID, 10) + "&token=" + url.QueryEscape(token)
}

// OrderItem is one line of a stored order.
type OrderItem struct {
	Product, Title, Discounts string
	Type                      string // product type
	Quantity                  int
	UnitPrice, Total          int64
	UnitFormat, TotalFormat   string
}

// OrderView is a stored order for the order page, the invoice and mails.
type OrderView struct {
	Number, Date, Status    string
	Items                   []OrderItem
	Goods, Shipping, Total  string
	ShippingTitle           string
	Taxes                   []TaxLine
	Name, Company, Phone    string
	Address, BillingName    string
	Billing, Email, Note    string
	Payment, PaymentNote    string
	TrackingCode, Tracking  string
	Location                string // name of the location that carries it out
	Discounts, Code         string
	Currency                string
	Cancelled, Pickup, Open bool
	// Held orders have terms of one customer or group: prices are only
	// shown to who confirmed through the mail.
	Held bool
	// Voucher is what a gift voucher paid, Due the rest.
	Voucher, Due string
}

func orderItems(data map[string]any) []OrderItem {
	currency := stringField(data, "currency", defaultShopCurrency())
	raw, _ := data["cart_items"].([]any)
	items := make([]OrderItem, 0, len(raw))
	for _, entry := range raw {
		row, _ := entry.(map[string]any)
		if nested, ok := row["data"].(map[string]any); ok {
			row = nested
		}
		product := stringField(row, "product", "")
		if product == "" {
			continue
		}
		quantity, _ := wholeField(row, "quantity")
		unit, _ := wholeField(row, "unit_price")
		total, _ := wholeField(row, "price")
		items = append(items, OrderItem{
			Product: product, Title: stringField(row, "title", product), Discounts: stringField(row, "discounts", ""),
			Type: stringField(row, "product_type", ""), Quantity: int(quantity), UnitPrice: unit, Total: total,
			UnitFormat:  Price{Amount: unit, Currency: currency}.String(),
			TotalFormat: Price{Amount: total, Currency: currency}.String(),
		})
	}
	return items
}

func viewOrder(order *site.Object, language string) OrderView {
	data := order.Data
	currency := stringField(data, "currency", defaultShopCurrency())
	format := func(field string) string {
		amount, ok := wholeField(data, field)
		if !ok {
			return ""
		}
		return Price{Amount: amount, Currency: currency}.String()
	}
	status := stringField(data, "status", "open")
	note := stringField(data, "payment_note", "")
	held := false
	for _, prefix := range []string{heldTermsNote, heldTermsNoteGerman} {
		if rest, found := strings.CutPrefix(note, prefix); found {
			note, held = rest, true
		}
	}
	view := OrderView{
		Number: stringField(data, "number", strconv.FormatInt(order.ID, 10)),
		Date:   dayOf(stringField(data, "order_date", "")), Status: localize(language, orderStatusText(status)),
		Items: orderItems(data), Goods: format("goods_price"), Shipping: format("shipping_price"), Total: format("price"),
		ShippingTitle: stringField(data, "shipping_title", stringField(data, "shipping_method", "")),
		Taxes:         parseTaxField(data, currency),
		Name:          stringField(data, "name", ""), Company: stringField(data, "company", ""), Phone: stringField(data, "phone", ""),
		Address: stringField(data, "address", ""), BillingName: stringField(data, "billing_name", ""),
		Billing: stringField(data, "billing_address", ""), Email: stringField(data, "email", ""), Note: stringField(data, "note", ""),
		Payment:     localize(language, stringField(data, "payment_label", stringField(data, "payment", ""))),
		PaymentNote: localize(language, note), TrackingCode: stringField(data, "tracking_code", ""),
		Discounts: localizeDiscounts(language, stringField(data, "discounts", "")), Code: stringField(data, "code", ""),
		Currency: currency, Cancelled: status == "cancelled" || status == "refunded", Open: status == "open" || status == "requested",
		Pickup: boolField(data, "pickup", false), Held: held, Location: stringField(data, "location_title", ""),
	}
	if voucher, _ := wholeField(data, "voucher_amount"); voucher > 0 {
		due, _ := amountDue(data)
		view.Voucher, view.Due = Price{Amount: voucher, Currency: currency}.String(), Price{Amount: due, Currency: currency}.String()
	}
	for i := range view.Items {
		view.Items[i].Discounts = localizeDiscounts(language, view.Items[i].Discounts)
	}
	if address, err := url.Parse(stringField(data, "tracking_url", "")); err == nil && (address.Scheme == "https" || address.Scheme == "http") {
		view.Tracking = address.String()
	}
	return view
}

// withoutTerms removes what only the owner of the address may see.
func (v OrderView) withoutTerms() OrderView {
	if !v.Held {
		return v
	}
	for i := range v.Items {
		v.Items[i].UnitFormat, v.Items[i].TotalFormat, v.Items[i].Discounts = "", "", ""
	}
	v.Goods, v.Shipping, v.Total, v.Discounts, v.Taxes, v.PaymentNote = "", "", "", "", nil, ""
	v.Voucher, v.Due = "", ""
	return v
}

// orderStatusText is the English name of a status.
func orderStatusText(status string) string {
	switch status {
	case "confirmed":
		return "Confirmed"
	case "paid":
		return "Paid"
	case "shipped":
		return "Shipped"
	case "cancelled":
		return "Cancelled"
	case "refunded":
		return "Refunded"
	}
	return "Received"
}

// localizeDiscounts names the stored steps ("quantity -10%") for visitors.
func localizeDiscounts(language, steps string) string {
	if steps == "" {
		return ""
	}
	parts := strings.Split(steps, ", ")
	for i, part := range parts {
		kind, percent, _ := strings.Cut(part, " ")
		if name, ok := map[string]string{"quantity": "Volume discount", "period": "Promotion", "code": "Discount code"}[kind]; ok {
			parts[i] = localize(language, name) + " " + percent
		}
	}
	return strings.Join(parts, ", ")
}

// orderForLink loads the order of a signed link.
func orderForLink(ctx context.Context, objects site.ObjectReader, query url.Values) (order *site.Object, token string, confirm bool, err error) {
	orderID, token, ok := confirmParams(query)
	if !ok {
		return nil, "", false, nil
	}
	confirm = mayConfirm(orderID, token)
	if !confirm && !verifyOrderToken(linkView, orderID, token) {
		return nil, "", false, nil
	}
	order, err = storedObject(ctx, objects, orderID)
	if err != nil {
		return nil, "", false, fmt.Errorf("load shop order: %w", err)
	}
	if order == nil || order.ClassKey != classOrder {
		return nil, "", false, nil
	}
	return order, token, confirm, nil
}

// privatePage keeps personal pages and carts out of search engines and
// shared caches, and their signed address out of the Referer header.
func privatePage(request site.DocumentRequest) {
	if request.Response == nil {
		return
	}
	header := request.Response.Header()
	header.Set("X-Robots-Tag", "noindex")
	header.Set("Cache-Control", "private, no-store")
	header.Set("Referrer-Policy", "same-origin")
}

// invoicePage prints the invoice of an order. Everyone with the link sees
// what the buyer typed; terms of a customer need the link of the mail.
func invoicePage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	privatePage(request)
	links := linksFor(ctx, request.SiteKey, request.Language)
	order, token, confirm, err := orderForLink(ctx, request.Objects, request.Query)
	if err != nil {
		return nil, err
	}
	data := map[string]any{"Valid": false, "Links": links}
	if order == nil {
		return data, nil
	}
	view := viewOrder(order, request.Language)
	if view.Cancelled || view.Held && !confirm {
		return data, nil
	}
	data["Valid"], data["View"], data["Back"] = true, view, links.Confirm+orderQuery(order.ID, token)
	if _, known := sellerOf(ctx, request.Objects, order); known {
		data["PDF"] = invoiceURL(order.ID, token)
	}
	return data, nil
}

// anyTitle is the title of an object read through the host, where
// localized fields hold all languages.
func anyTitle(object site.Object) string {
	values, ok := object.Data["title"].(map[string]any)
	if !ok {
		return displayTitle(object)
	}
	for _, language := range []string{"en", "de", "fr", "it", "es"} {
		if text, _ := values[language].(string); text != "" {
			return text
		}
	}
	return object.Key
}
