package shop

import "strings"

// Product visibility (Stufe 4): a product may be restricted to
// destination countries and/or to shopper groups/customers. The
// fields live on shop_product and are optional — without them the
// product is visible to everyone (legacy behaviour):
//
//   countries:      countries-typed list (empty = everywhere)
//   visible_target: "all" | "customer" | "group" (empty = all)
//   customer_email: the one customer (target customer)
//   group:          the customer group (target group)
//
// At catalog/product time the shopper is anonymous (no e-mail), so
// only country + all-target products show. At checkout the full
// identity (e-mail + resolved group) is known and the same check
// re-runs server-side — a hidden product can never be ordered by
// guessing its slug.

// productVisibleFor reports whether a product may be shown to a
// shopper identified by destination country, e-mail and group. Products of
// a feature that is switched off do not exist for visitors.
func productVisibleFor(data map[string]any, country, email, group string) bool {
	if !soldType(data) {
		return false
	}
	if len(countryListField(data, "countries")) > 0 {
		if !countryInList(countryListField(data, "countries"), country) {
			return false
		}
	}
	discount := Discount{
		Target:        DiscountTarget(stringField(data, "visible_target", string(DiscountTargetAll))),
		CustomerEmail: stringField(data, "customer_email", ""),
		Group:         stringField(data, "group", ""),
	}
	return discount.targetMatches(email, group)
}

func countryInList(list []string, country string) bool {
	code := strings.ToUpper(strings.TrimSpace(country))
	if code == "" {
		return false
	}
	for _, allowed := range list {
		if strings.EqualFold(allowed, code) {
			return true
		}
	}
	return false
}
