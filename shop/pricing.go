// Package shop pricing: all money math in one place. Amounts are
// integers in minor units (Rappen/Cent); a price carries its currency.
// Nothing here touches storage — the catalog controller feeds data in,
// the templates render the results.
package shop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the runtime image may lack time zone files

	"github.com/TonkaGo/TonkaGoCore/site"
)

// DefaultCurrency is used when neither the object data nor the
// environment defines one.
const DefaultCurrency = "CHF"

// Price is one resolved money amount.
type Price struct {
	Amount   int64 // minor units (Rappen/Cent)
	Currency string
}

// String renders the price with a comma decimal separator
// ("24.50" style kept simple: digits, dot, two decimals).
func (p Price) String() string {
	sign := ""
	amount := p.Amount
	if amount < 0 {
		sign, amount = "-", -amount
	}
	return fmt.Sprintf("%s%s %d.%02d", sign, p.Currency, amount/100, amount%100)
}

// maxMinorUnits bounds one stored amount, so that totals, discounts and
// taxes of a full cart stay inside int64.
const maxMinorUnits = 1_000_000_000_000

// parseMinorUnits converts stored price data into integer minor units.
// Text with a dot is a display price ("24.50" -> 2450), a plain integer
// already holds minor units ("2450"). JSON numbers follow the same rule.
// Negative amounts and amounts beyond maxMinorUnits are errors.
func parseMinorUnits(raw any) (int64, error) {
	amount, err := minorUnits(raw)
	if err != nil {
		return 0, err
	}
	if amount < 0 {
		return 0, errors.New("negative price")
	}
	if amount > maxMinorUnits {
		return 0, errors.New("price is too large")
	}
	return amount, nil
}

func minorUnits(raw any) (int64, error) {
	switch value := raw.(type) {
	case nil:
		return 0, errors.New("price is empty")
	case string:
		text := strings.TrimSpace(value)
		if text == "" {
			return 0, errors.New("price is empty")
		}
		if strings.HasPrefix(text, "-") {
			return 0, errors.New("negative price")
		}
		whole, fraction, display := strings.Cut(text, ".")
		amount, err := strconv.ParseInt(whole, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid price %q", text)
		}
		if !display {
			return amount, nil
		}
		if len(fraction) > 2 {
			return 0, fmt.Errorf("invalid price %q: too many decimals", text)
		}
		if amount > maxMinorUnits/100 {
			return 0, errors.New("price is too large")
		}
		// "24." and "24.5" are padded to two decimals.
		cents, err := strconv.ParseUint((fraction + "00")[:2], 10, 8)
		if err != nil {
			return 0, fmt.Errorf("invalid price %q", text)
		}
		return amount*100 + int64(cents), nil
	case float64:
		if value < 0 {
			return 0, errors.New("negative price")
		}
		// The negated comparison also refuses NaN.
		if !(value <= maxMinorUnits) {
			return 0, errors.New("price is too large")
		}
		if value == math.Trunc(value) {
			return int64(value), nil
		}
		return int64(value*100 + 0.5), nil
	case json.Number:
		return minorUnits(string(value))
	case int64:
		return value, nil
	case int:
		return int64(value), nil
	default:
		return 0, fmt.Errorf("unsupported price type %T", raw)
	}
}

// productPrice resolves the effective price of one product/variant
// object. Priority: prices map entry for the currency (preferred),
// legacy price string fallback. The currency comes from the data
// ("currency" field) or the shop default.
func productPrice(data map[string]any, currency string) (Price, error) {
	if currency == "" {
		currency = defaultShopCurrency()
	}
	// price is in the currency of the shop, price_<lower> in the named one;
	// the number fields hold minor units.
	if raw, ok := data["price_"+strings.ToLower(currency)]; ok && raw != nil && raw != "" {
		amount, err := parseMinorUnits(raw)
		if err != nil {
			return Price{}, fmt.Errorf("price_%s: %w", strings.ToLower(currency), err)
		}
		return Price{Amount: amount, Currency: currency}, nil
	}
	if currency != defaultShopCurrency() {
		return Price{}, fmt.Errorf("no price for %s", currency)
	}
	if raw, ok := data["price"]; ok {
		amount, err := parseMinorUnits(raw)
		if err != nil {
			return Price{}, fmt.Errorf("price: %w", err)
		}
		return Price{Amount: amount, Currency: currency}, nil
	}
	return Price{}, fmt.Errorf("no price stored")
}

// DiscountType enumerates the supported discount kinds.
type DiscountType string

const (
	DiscountQuantity DiscountType = "quantity"
	DiscountPeriod   DiscountType = "period"
	DiscountCode     DiscountType = "code"
)

// DiscountTarget enumerates whom a discount applies to.
type DiscountTarget string

const (
	// DiscountTargetAll applies to every shopper (default; existing
	// discounts without a target field behave this way).
	DiscountTargetAll DiscountTarget = "all"
	// DiscountTargetCustomer applies only to the shop_customer whose
	// e-mail matches CustomerEmail (case-insensitive).
	DiscountTargetCustomer DiscountTarget = "customer"
	// DiscountTargetGroup applies only to shop_customers whose group
	// field matches Group.
	DiscountTargetGroup DiscountTarget = "group"
)

// Discount is one normalized discount definition (from shop_discount
// objects or tests).
type Discount struct {
	Type      DiscountType
	Percent   int64  // 1-100
	MinAmount int64  // minor units; applies to the discounted base
	MinQty    int64  // applies when the cart quantity reaches this
	ValidFrom string // YYYY-MM-DD, optional
	ValidTo   string // YYYY-MM-DD, optional
	Code      string // optional required code
	Active    bool
	// MaxRedemptions caps how often a coded discount can be used
	// (0 = unbounded); enforced against the redemption ledger.
	MaxRedemptions int64
	// ID carries the discount object key for ledger bookkeeping.
	ID string
	// Target restricts the discount to one customer or customer
	// group (see the DiscountTarget* values; empty means all).
	Target        DiscountTarget
	CustomerEmail string // target customer e-mail (Target customer)
	Group         string // target customer group (Target group)
}

// classRedemption is the redemption ledger class key.
const classRedemption = "shopredemption"

// redemptionCount returns how often a code was redeemed. The ledger rows
// are unpublished because they name the customer.
func redemptionCount(ctx context.Context, objects site.ObjectReader, code string) (int64, error) {
	rows, err := storedObjects(ctx, objects, classRedemption, "code", strings.ToLower(strings.TrimSpace(code)))
	return int64(len(rows)), err
}

// redemptionCap is the limit of a code (0 = unbounded).
func redemptionCap(objects site.ObjectReader, code string) int64 {
	for _, discount := range loadDiscounts(objects) {
		if strings.EqualFold(discount.Code, code) && discount.MaxRedemptions > 0 {
			return discount.MaxRedemptions
		}
	}
	return 0
}

var errCodeExhausted = errors.New("discount code exhausted")

// codeExhausted is the text for the buyer.
const codeExhausted = "This discount code is no longer valid."

// checkRedemptionCap refuses a code whose redemptions reached its cap.
func checkRedemptionCap(ctx context.Context, objects site.ObjectReader, code string) error {
	limit := redemptionCap(objects, code)
	if limit <= 0 {
		return nil
	}
	count, err := redemptionCount(ctx, objects, code)
	if err != nil {
		return fmt.Errorf("count shop redemptions: %w", err)
	}
	if count >= limit {
		return errCodeExhausted
	}
	return nil
}

// redeemCode writes the ledger row of the submitted code before the
// order exists, so the row reserves the use: with a cap, counting and
// writing happen under a lock and a failure refuses the code. undo
// removes the row when the order cannot be stored.
func redeemCode(ctx context.Context, objects site.FormObjects, input *checkoutInput) (undo func(), err error) {
	undo = func() {}
	if input.Code == "" {
		return undo, nil
	}
	capped := redemptionCap(objects, input.Code) > 0
	if capped {
		unlock, err := lockStore(ctx, "code:"+input.Code)
		if err != nil {
			return undo, err
		}
		defer unlock()
		if err := checkRedemptionCap(ctx, objects, input.Code); err != nil {
			return undo, err
		}
	}
	id, err := recordRedemption(ctx, objects, input)
	if err != nil {
		if capped {
			return undo, fmt.Errorf("record shop redemption: %w", err)
		}
		slog.WarnContext(ctx, "shop redemption record failed", "error", err)
		return undo, nil
	}
	return func() {
		if err := objects.Delete(context.WithoutCancel(ctx), id); err != nil {
			slog.WarnContext(ctx, "shop redemption undo failed", "redemption", id, "error", err)
		}
	}, nil
}

// recordRedemption writes one ledger row for a used code.
func recordRedemption(ctx context.Context, objects site.FormObjects, input *checkoutInput) (int64, error) {
	created, err := storeNew(ctx, objects, "/shop-rabatte-einloesung", "einloesung", classRedemption, map[string]any{
		"code":   strings.ToLower(input.Code),
		"order":  input.Slug,
		"email":  input.Email,
		"amount": "0",
	})
	return created.ID, err
}

// targetMatches reports whether this discount may apply to a shopper
// identified by e-mail and (resolved) customer group. The shop has no
// login account: the checkout e-mail is the identity, and the group
// comes from the stored shop_customer record for that e-mail (see
// customerForEmail). Anyone can type an address, so an order with such
// terms waits for its confirmation link (heldTermsNote). An empty e-mail
// (cart preview before checkout) only matches unrestricted discounts.
func (d Discount) targetMatches(email, group string) bool {
	switch d.Target {
	case "", DiscountTargetAll:
		return true
	case DiscountTargetCustomer:
		return email != "" && d.CustomerEmail != "" &&
			strings.EqualFold(strings.TrimSpace(email), strings.TrimSpace(d.CustomerEmail))
	case DiscountTargetGroup:
		return group != "" && d.Group != "" &&
			strings.EqualFold(strings.TrimSpace(group), strings.TrimSpace(d.Group))
	default:
		return false
	}
}

// ApplyFor is Apply with the shopper identity: targeted discounts are
// skipped unless email/group match.
func (d Discount) ApplyFor(base int64, quantity int64, code, email, group string) (int64, bool) {
	if !d.targetMatches(email, group) {
		return base, false
	}
	return d.applyKind(base, quantity, code)
}

// Apply reduces base by the discount percentage; the result never goes
// negative.
func (d Discount) Apply(base int64, quantity int64, code string) (int64, bool) {
	return d.applyKind(base, quantity, code)
}

func (d Discount) applyKind(base int64, quantity int64, code string) (int64, bool) {
	if !d.Active || d.Percent <= 0 || d.Percent > 100 {
		return base, false
	}
	switch d.Type {
	case DiscountQuantity:
		if quantity < d.MinQty {
			return base, false
		}
	case DiscountPeriod:
		today := currentDay()
		if d.ValidFrom != "" && today < dayOf(d.ValidFrom) {
			return base, false
		}
		if d.ValidTo != "" && today > dayOf(d.ValidTo) {
			return base, false
		}
	case DiscountCode:
		if code == "" || !strings.EqualFold(strings.TrimSpace(code), d.Code) {
			return base, false
		}
	default:
		return base, false
	}
	reduction := base * d.Percent / 100
	result := base - reduction
	if result < 0 {
		result = 0
	}
	return result, true
}

// timezoneEnv names the time zone in which a discount starts and ends.
const timezoneEnv = "TONKAGO_SHOP_TIMEZONE"

// currentDay is today in the time zone of the shop (YYYY-MM-DD); tests
// replace it.
var currentDay = func() string {
	name := strings.TrimSpace(os.Getenv(timezoneEnv))
	if name == "" {
		name = "Europe/Zurich"
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		slog.Warn("shop: unknown time zone, using UTC", "variable", timezoneEnv, "value", name)
		location = time.UTC
	}
	return time.Now().In(location).Format(time.DateOnly)
}

// dayOf is the date of a stored date or timestamp.
func dayOf(value string) string { return value[:min(len(value), len(time.DateOnly))] }

// SetTodayForTests overrides the day used by period discounts.
func SetTodayForTests(day string) func() {
	previous := currentDay
	currentDay = func() string { return day }
	return func() { currentDay = previous }
}

// resolvePrice computes the effective price for one position: base
// price minus the first applicable discounts in a deterministic order
// (quantity, then period, then code). The returned breakdown documents
// every applied step for the cart view. It is the anonymous shopper
// variant: targeted discounts never apply (see resolvePriceFor).
func resolvePrice(base Price, quantity int64, code string, discounts []Discount) (Price, []string) {
	return resolvePriceFor(base, quantity, code, "", "", discounts)
}

// resolvePriceFor is resolvePrice with the shopper identity (checkout
// e-mail + resolved customer group); targeted discounts apply only to
// their customer/group.
func resolvePriceFor(base Price, quantity int64, code, email, group string, discounts []Discount) (Price, []string) {
	amount := base.Amount
	applied := []string{}
	for _, discount := range discounts {
		reduced, ok := discount.ApplyFor(amount, quantity, code, email, group)
		if !ok {
			continue
		}
		applied = append(applied, fmt.Sprintf("%s -%d%%", discount.Type, discount.Percent))
		amount = reduced
	}
	return Price{Amount: amount, Currency: base.Currency}, applied
}

// isCodeExhausted helps where a local variable hides the package errors.
func isCodeExhausted(err error) bool { return errors.Is(err, errCodeExhausted) }
