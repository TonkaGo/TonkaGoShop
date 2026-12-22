package shop

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// confirmTokenMaxAge bounds how long a confirmation link works.
const confirmTokenMaxAge = 30 * 24 * time.Hour

// errRentalWindowTooLong marks windows beyond the rental maximum.
var errRentalWindowTooLong = errors.New("rental window too long")

// maxRentalDays bounds one rental window (decades-long windows would
// block a product indefinitely and break the availability check).
const maxRentalDays = 90

// isRentalWindowTooLong reports the availability-cap error without
// colliding with form-code "errors" maps.
func isRentalWindowTooLong(err error) bool {
	return errors.Is(err, errRentalWindowTooLong)
}

const (
	classCartItem = "shop_cart_item"
	// cartEnv holds the HMAC key for cart tokens and order
	// confirmation tokens (falls back to the session secret).
	cartEnv = "TONKAGO_SHOP_CART_SECRET"
	// maxCartLines bounds one order.
	maxCartLines = 20
	// maxCartQuantity bounds one position.
	maxCartQuantity = 99
)

// CartLine is one requested position, as carried in the signed
// hidden cart token (product slug + quantity only; prices are never
// trusted from the client).
type CartLine struct {
	Product  string `json:"product"`
	Quantity int    `json:"quantity"`
}

// CartPosition is one repriced line: unit price after discounts,
// line total and the applied discount steps. This is what gets
// frozen on the order.
type CartPosition struct {
	Product     string
	Title       string
	Quantity    int
	UnitPrice   int64 // minor units, after discounts
	LineTotal   int64 // minor units
	Original    int64 // minor units, before discounts
	Discounts   string
	PriceFormat string
	LineFormat  string
}

// CartView is the rendered cart state for templates.
type CartView struct {
	Positions   []CartPosition
	Total       int64
	Currency    string
	TotalFormat string
	Discounts   string // joined applied steps over all lines
	Token       string // signed token carrying product+quantity
	Empty       bool
}

// cartSecret resolves the HMAC key: dedicated env first, then the
// core session secret (same process environment).
func cartSecret() []byte {
	if value := strings.TrimSpace(os.Getenv(cartEnv)); value != "" {
		return []byte(value)
	}
	if value := strings.TrimSpace(os.Getenv("TONKAGO_SESSION_SECRET")); value != "" {
		return []byte(value)
	}
	return nil
}

func signPayload(payload string) string {
	secret := cartSecret()
	if len(secret) == 0 {
		return ""
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// signCode signs a discount code for the address of the cart page.
func signCode(code string) string {
	return signPayload("shop-code:" + strings.ToLower(code))
}

// previewCode is the discount code of a cart page address. Only codes
// that came through the cart form count: its posts are rate limited,
// while page views could try out codes without a limit.
func previewCode(query url.Values) string {
	code := strings.TrimSpace(query.Get("code"))
	signature := signCode(code)
	if code == "" || signature == "" || !hmac.Equal([]byte(signature), []byte(query.Get("code_sig"))) {
		return ""
	}
	return code
}

// EncodeCart signs the requested lines into the hidden form token.
func EncodeCart(lines []CartLine) string {
	clean := normalizeCartLines(lines)
	if len(clean) == 0 {
		return ""
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return ""
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + signPayload(payload)
}

// DecodeCart verifies and decodes a cart token. A bad signature
// yields an empty cart (never an error the visitor can exploit).
func DecodeCart(token string) []CartLine {
	parts := strings.SplitN(strings.TrimSpace(token), ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil
	}
	if !hmac.Equal([]byte(signPayload(parts[0])), []byte(parts[1])) {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil
	}
	var lines []CartLine
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil
	}
	return normalizeCartLines(lines)
}

// normalizeCartLines merges duplicates, clamps quantities and
// bounds the line count. Output is sorted by product for a stable
// token and deterministic order layout.
func normalizeCartLines(lines []CartLine) []CartLine {
	byProduct := map[string]int{}
	for _, line := range lines {
		slug := strings.TrimSpace(strings.Trim(line.Product, "/"))
		if slug == "" || line.Quantity <= 0 {
			continue
		}
		quantity := byProduct[slug] + line.Quantity
		if quantity > maxCartQuantity {
			quantity = maxCartQuantity
		}
		byProduct[slug] = quantity
	}
	slugs := make([]string, 0, len(byProduct))
	for slug := range byProduct {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	if len(slugs) > maxCartLines {
		slugs = slugs[:maxCartLines]
	}
	out := make([]CartLine, 0, len(slugs))
	for _, slug := range slugs {
		out = append(out, CartLine{Product: slug, Quantity: byProduct[slug]})
	}
	return out
}

// parseCartLines reads the cart from form values: the signed
// "cart" token wins; the legacy single product/quantity pair is
// accepted as a one-line cart. The pair is merged only when no
// token is present — forms that submit both (cart add forms carry
// the current token plus a product/quantity) handle the pair
// explicitly in the cart controller.
func parseCartLines(values interface{ Get(string) string }) []CartLine {
	if lines := DecodeCart(values.Get("cart")); len(lines) > 0 {
		return lines
	}
	slug := strings.TrimSpace(values.Get("product"))
	if slug == "" {
		return nil
	}
	quantity, err := strconv.Atoi(strings.TrimSpace(values.Get("quantity")))
	if err != nil || quantity < 1 {
		quantity = 1
	}
	if quantity > maxCartQuantity {
		quantity = maxCartQuantity
	}
	return []CartLine{{Product: slug, Quantity: quantity}}
}

// repriceCart resolves every line against the published catalog.
// Prices and discounts are always recomputed server-side; unknown
// or unpriced products drop out (reported in missing). This is the
// anonymous variant (cart preview): targeted discounts (one customer
// / one group) do not apply without a checkout identity; use
// repriceCartFor at checkout.
func repriceCart(objects site.ObjectReader, lines []CartLine, code string) (CartView, []string) {
	return repriceCartFor(objects, lines, code, "")
}

// repriceCartFor is repriceCart with the shopper identity (checkout
// e-mail; the customer group is resolved from the stored
// shop_customer record by e-mail).
func repriceCartFor(objects site.ObjectReader, lines []CartLine, code, email string) (CartView, []string) {
	return repriceCartIdentity(objects, lines, code, email, customerForEmail(objects, email))
}

func repriceCartIdentity(objects site.ObjectReader, lines []CartLine, code, email, group string) (CartView, []string) {
	return repriceCartCurrencyCountry(objects, lines, code, email, group, defaultShopCurrency(), "")
}

// repriceCartCurrencyCountry is repriceCartCurrency additionally
// restricted by the destination country (Stufe 4): country-
// restricted products drop out of the cart when the checkout
// destination is known (submitted country / delivery address).
func repriceCartCurrencyCountry(objects site.ObjectReader, lines []CartLine, code, email, group, currency, country string) (CartView, []string) {
	if currency == "" {
		currency = defaultShopCurrency()
	}
	view := CartView{Currency: currency, Empty: true}
	if len(lines) == 0 {
		return view, nil
	}
	discounts := loadDiscounts(objects)
	rates := exchangeRates(objects)
	var missing []string
	steps := map[string]bool{}
	for _, line := range lines {
		product, err := objects.ByPath(context.Background(), productsFolder+"/"+line.Product)
		if err != nil || product == nil || product.ClassKey != classProduct {
			missing = append(missing, line.Product)
			continue
		}
		if isRentalProduct(product.Data) {
			// Rental products are reserved by date range, not sold through the cart.
			missing = append(missing, line.Product)
			continue
		}
		// Visibility (Stufe 4): products hidden for this shopper
		// (country/target) cannot enter the cart — same rule the
		// catalog applies, re-checked server-side at repricing.
		if !productVisibleFor(product.Data, country, email, group) {
			missing = append(missing, line.Product)
			continue
		}
		base, err := productPriceIn(product.Data, view.Currency, rates)
		if err != nil {
			missing = append(missing, line.Product)
			continue
		}
		resolved, applied := resolvePriceFor(base, int64(line.Quantity), code, email, group, discounts)
		position := CartPosition{
			Product:     line.Product,
			Title:       displayTitle(*product),
			Quantity:    line.Quantity,
			UnitPrice:   resolved.Amount,
			LineTotal:   resolved.Amount * int64(line.Quantity),
			Original:    base.Amount,
			Discounts:   strings.Join(applied, ", "),
			PriceFormat: resolved.String(),
			LineFormat:  Price{Amount: resolved.Amount * int64(line.Quantity), Currency: resolved.Currency}.String(),
		}
		for _, step := range applied {
			steps[step] = true
		}
		view.Positions = append(view.Positions, position)
		view.Total += position.LineTotal
	}
	if len(view.Positions) > 0 {
		view.Empty = false
		view.TotalFormat = Price{Amount: view.Total, Currency: view.Currency}.String()
		view.Token = EncodeCart(lines)
		keys := make([]string, 0, len(steps))
		for step := range steps {
			keys = append(keys, step)
		}
		sort.Strings(keys)
		view.Discounts = strings.Join(keys, ", ")
	}
	return view, missing
}

// repriceCartCurrency is repriceCartCurrencyCountry without an
// explicit destination country (legacy callers: cart preview).
func repriceCartCurrency(objects site.ObjectReader, lines []CartLine, code, email, group, currency string) (CartView, []string) {
	return repriceCartCurrencyCountry(objects, lines, code, email, group, currency, "")
}

// cartDataField renders the frozen positions for the shop_order
// fieldcollection (entries validate against the collection
// definition server-side in the core).
func cartDataField(positions []CartPosition) []any {
	entries := make([]any, 0, len(positions))
	for _, position := range positions {
		entries = append(entries, map[string]any{
			"type": "position",
			"data": map[string]any{
				"product":    position.Product,
				"title":      position.Title,
				"quantity":   strconv.Itoa(position.Quantity),
				"unit_price": strconv.FormatInt(position.UnitPrice, 10),
				"price":      strconv.FormatInt(position.LineTotal, 10),
				"discounts":  position.Discounts,
			},
		})
	}
	return entries
}

// cartSummary renders the order lines for the confirmation mail.
func cartSummary(positions []CartPosition) string {
	lines := make([]string, 0, len(positions))
	for _, position := range positions {
		lines = append(lines, fmt.Sprintf("%s x%d = %s", position.Title, position.Quantity, position.LineFormat))
	}
	return strings.Join(lines, "\n")
}

// --- order confirmation tokens -------------------------------------------

// confirmToken signs an order id for the confirmation link in the
// mail. The token is bound to the order id only; the status patch
// itself is idempotent.
func confirmToken(orderID int64) string {
	return signPayload("shop-confirm:" + strconv.FormatInt(orderID, 10))
}

func verifyConfirmToken(orderID int64, token string) bool {
	expected := confirmToken(orderID)
	return expected != "" && hmac.Equal([]byte(expected), []byte(strings.TrimSpace(token)))
}

// confirmPayload is the minimal order snapshot carried (signed) in
// the confirmation link, so the confirm page can render and the
// POST can patch the unpublished order without a public read.
type confirmPayload struct {
	OrderID        int64  `json:"order"`
	Product        string `json:"product"`
	Quantity       string `json:"quantity"`
	Price          string `json:"price"`
	UnitPrice      string `json:"unit_price"`
	Discounts      string `json:"discounts"`
	Code           string `json:"code"`
	Currency       string `json:"currency"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	Address        string `json:"address"`
	BillingAddress string `json:"billing_address"`
	AddrStreet     string `json:"addr_street,omitempty"`
	AddrHouse      string `json:"addr_house,omitempty"`
	AddrBox        string `json:"addr_box,omitempty"`
	AddrZip        string `json:"addr_zip,omitempty"`
	AddrCity       string `json:"addr_city,omitempty"`
	AddrCountry    string `json:"addr_country,omitempty"`
	BillStreet     string `json:"bill_street,omitempty"`
	BillHouse      string `json:"bill_house,omitempty"`
	BillBox        string `json:"bill_box,omitempty"`
	BillZip        string `json:"bill_zip,omitempty"`
	BillCity       string `json:"bill_city,omitempty"`
	BillCountry    string `json:"bill_country,omitempty"`
	ShippingMethod string `json:"shipping_method"`
	ShippingPrice  string `json:"shipping_price"`
	Payment        string `json:"payment"`
	PaymentNote    string `json:"payment_note"`
	// CartItems carries the frozen positions snapshot inside the
	// signed payload; the confirm form must not trust client values.
	CartItems string `json:"cart_items,omitempty"`
	// IssuedAt (unix seconds) expires the link.
	IssuedAt int64 `json:"issued_at"`
}

// encodeConfirmPayload signs the payload into the link token:
// base64url(json).hexhmac, same scheme as the cart token.
func encodeConfirmPayload(payload confirmPayload) string {
	payload.IssuedAt = time.Now().Unix()
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	return encoded + "." + signPayload("shop-confirm:"+encoded)
}

func decodeConfirmPayload(token string) (confirmPayload, bool) {
	parts := strings.SplitN(strings.TrimSpace(token), ".", 2)
	// An empty signature must never verify (empty secret would make
	// hmac.Equal("") == "" true — fail closed like DecodeCart).
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || len(cartSecret()) == 0 {
		return confirmPayload{}, false
	}
	if !hmac.Equal([]byte(signPayload("shop-confirm:"+parts[0])), []byte(parts[1])) {
		return confirmPayload{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return confirmPayload{}, false
	}
	var payload confirmPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return confirmPayload{}, false
	}
	if payload.OrderID < 1 || payload.IssuedAt == 0 {
		return confirmPayload{}, false
	}
	if time.Since(time.Unix(payload.IssuedAt, 0)) > confirmTokenMaxAge {
		return confirmPayload{}, false
	}
	return payload, true
}

// confirmLink builds the confirmation URL for the mail. Mail
// links must be absolute (the core rejects relative URLs in email
// bodies), so the site base comes from TONKAGO_SHOP_SITE_URL when
// set and falls back to http://localhost:8080 for local setups.
// The confirm page lives beside the checkout page
// (".../shop/bestaetigung").
func confirmLink(requestPath string, orderID int64, input *checkoutInput) string {
	path := strings.TrimRight(requestPath, "/")
	if index := strings.LastIndex(path, "/"); index >= 0 {
		path = path[:index]
	}
	path += "/bestaetigung"
	token := confirmToken(orderID)
	if input != nil {
		token = encodeConfirmPayload(confirmPayload{
			OrderID: orderID, Product: input.Slug, Quantity: strconv.Itoa(input.Quantity),
			Price: input.Price, UnitPrice: input.UnitPrice, Discounts: input.Discounts,
			Code: input.Code, Currency: input.Currency, Name: input.Name,
			Email: input.Email, Address: input.Address,
			BillingAddress: input.BillingAddress,
			AddrStreet:     input.Delivery.Street, AddrHouse: input.Delivery.HouseNumber,
			AddrBox: input.Delivery.PostalBox, AddrZip: input.Delivery.Zip,
			AddrCity: input.Delivery.City, AddrCountry: input.Delivery.Country,
			BillStreet: input.Billing.Street, BillHouse: input.Billing.HouseNumber,
			BillBox: input.Billing.PostalBox, BillZip: input.Billing.Zip,
			BillCity: input.Billing.City, BillCountry: input.Billing.Country,
			ShippingMethod: input.ShippingMethod,
			ShippingPrice:  strconv.FormatInt(input.ShippingAmount, 10),
			Payment:        input.Payment,
			PaymentNote:    input.PaymentNote,
			CartItems:      input.PositionsJSON,
		})
	}
	query := "?order=" + strconv.FormatInt(orderID, 10) + "&token=" + token
	siteURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TONKAGO_SHOP_SITE_URL")), "/")
	if siteURL == "" {
		siteURL = "http://localhost:8080"
	}
	return siteURL + path + query
}
