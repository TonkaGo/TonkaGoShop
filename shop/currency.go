package shop

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// classCurrency holds the shop_currency objects: one per directed
// currency pair with a stored conversion rate. Rates are operator
// maintained data (no live fetch): the shop converts prices for
// currencies a product does not carry explicitly.
const classCurrency = "shop_currency"

// defaultShopCurrency resolves the shop default currency: the
// TONKAGO_SHOP_CURRENCY env (operator setting), else CHF.
func defaultShopCurrency() string {
	return currentCurrencyEnv()
}

// shopCurrencies lists the currencies the shop can price in: the
// default plus every currency that appears as a product price_<ccy>
// field on the loaded products, a shipping method currency or a
// shop_currency endpoint. Sorted, de-duplicated, always containing
// the default. (Product fields are discovered from the catalog
// listing the checkout already loads for pricing.)
func shopCurrencies(objects site.ObjectReader) []string {
	seen := map[string]bool{defaultShopCurrency(): true}
	for _, method := range loadShippingMethods(objects) {
		if method.Currency != "" {
			seen[strings.ToUpper(method.Currency)] = true
		}
	}
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classCurrency, PerPage: 100,
	})
	if err == nil {
		for _, object := range page.Items {
			for _, field := range []string{"from", "to"} {
				if value := strings.ToUpper(strings.TrimSpace(stringField(object.Data, field, ""))); value != "" {
					seen[value] = true
				}
			}
		}
	}
	products, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classProduct, PerPage: 100,
	})
	if err == nil {
		for _, object := range products.Items {
			for key := range object.Data {
				// price_<ccy> = per-currency price (price_eur);
				// exclude rental rate fields (price_day/price_week).
				if !strings.HasPrefix(key, "price_") || len(key) != 9 {
					continue
				}
				currency := strings.ToUpper(key[len("price_"):])
				if strings.EqualFold(currency, "day") || strings.EqualFold(currency, "week") {
					continue
				}
				seen[currency] = true
			}
		}
	}
	currencies := make([]string, 0, len(seen))
	for currency := range seen {
		currencies = append(currencies, currency)
	}
	sort.Strings(currencies)
	return currencies
}

// exchangeRates loads the stored shop_currency pairs into a
// from→to→rate map (rate = multiplier from `from` to `to`, e.g.
// CHF→EUR 1.05). Later rows win on duplicates.
func exchangeRates(objects site.ObjectReader) map[string]map[string]float64 {
	rates := map[string]map[string]float64{}
	if objects == nil {
		return rates
	}
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classCurrency, PerPage: 100,
	})
	if err != nil {
		return rates
	}
	for _, object := range page.Items {
		from := strings.ToUpper(strings.TrimSpace(stringField(object.Data, "from", "")))
		to := strings.ToUpper(strings.TrimSpace(stringField(object.Data, "to", "")))
		rate := float64FieldFloat(object.Data, "rate", 0)
		if from == "" || to == "" || rate <= 0 {
			continue
		}
		if rates[from] == nil {
			rates[from] = map[string]float64{}
		}
		rates[from][to] = rate
	}
	return rates
}

// convertAmount converts minor units between currencies using the
// stored rates: direct pair wins, inverse pair is derived, otherwise
// the conversion fails (ok=false) so callers fall back gracefully.
// Rounding is half-away-from-zero to whole minor units.
func convertAmount(amount int64, from, to string, rates map[string]map[string]float64) (int64, bool) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == to {
		return amount, true
	}
	if rate, ok := rates[from][to]; ok && rate > 0 {
		return int64(math.Round(float64(amount) * rate)), true
	}
	if rate, ok := rates[to][from]; ok && rate > 0 {
		return int64(math.Round(float64(amount) / rate)), true
	}
	return 0, false
}

// requestedCurrency resolves the shopper-selected currency for a
// page/form request: the ?currency= / form currency value when it is
// a known shop currency, else the shop default. Unknown values fall
// back silently so a stale link never breaks pricing.
func requestedCurrency(objects site.ObjectReader, raw string) string {
	currency := strings.ToUpper(strings.TrimSpace(raw))
	if currency == "" {
		return defaultShopCurrency()
	}
	for _, known := range shopCurrencies(objects) {
		if known == currency {
			return currency
		}
	}
	return defaultShopCurrency()
}

// checkoutDestinationCurrency resolves the currency the checkout
// prices in: an explicitly submitted known currency wins, else the
// default. Unlike requestedCurrency it does not need the catalog
// listing because checkout validates availability below.
func checkoutDestinationCurrency(raw string) string {
	currency := strings.ToUpper(strings.TrimSpace(raw))
	if currency == "" {
		return defaultShopCurrency()
	}
	return currency
}

// productPriceIn resolves a product price in a target currency with
// the documented fallback chain:
//  1. explicit price_<ccy> field (or `price` for the default),
//  2. conversion from the default-currency price via stored rates,
//  3. error (the catalog treats the product as unpriced).
func productPriceIn(data map[string]any, target string, rates map[string]map[string]float64) (Price, error) {
	if price, err := productPrice(data, target); err == nil {
		return price, nil
	}
	base, err := productPrice(data, defaultShopCurrency())
	if err != nil {
		return Price{}, err
	}
	converted, ok := convertAmount(base.Amount, base.Currency, target, rates)
	if !ok {
		return Price{}, fmt.Errorf("no price for %s and no exchange rate", strings.ToUpper(strings.TrimSpace(target)))
	}
	return Price{Amount: converted, Currency: strings.ToUpper(strings.TrimSpace(target))}, nil
}
