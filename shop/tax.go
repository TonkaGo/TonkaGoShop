package shop

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// Prices include the value added tax. The shop computes the share for the
// cart, the order and the invoice. Rates are shop_tax objects; without
// them no tax is shown.
const classTax = "shop_tax"

const (
	taxStandard = "standard"
	taxZero     = "zero"
	taxNone     = "none" // gift vouchers: no tax line at all
)

// countryEnv names the country of the shop; it applies until the visitor
// has chosen a destination.
const countryEnv = "TONKAGO_SHOP_COUNTRY"

func shopCountry() string {
	if code := strings.ToUpper(strings.TrimSpace(os.Getenv(countryEnv))); isCountryCode(code) {
		return code
	}
	return "CH"
}

type taxRule struct {
	category  string
	countries []string
	rate      float64
}

// TaxLine is the tax share of one rate.
type TaxLine struct {
	Rate   string `json:"rate"`
	Net    int64  `json:"net"`
	Tax    int64  `json:"tax"`
	Format string `json:"-"`
}

func loadTaxes(ctx context.Context, objects site.ObjectReader) []taxRule {
	if !FeatureEnabled(FeatureTaxes) {
		return nil
	}
	page, err := objects.List(ctx, site.ObjectFilter{ClassKey: classTax, PerPage: 200})
	if err != nil {
		return nil
	}
	rules := []taxRule{}
	for _, object := range page.Items {
		rate := float64FieldFloat(object.Data, "rate", -1)
		if !boolField(object.Data, "active", true) || rate < 0 || rate >= 100 {
			continue
		}
		rules = append(rules, taxRule{
			category:  stringField(object.Data, "category", taxStandard),
			countries: countryListField(object.Data, "countries"), rate: rate,
		})
	}
	return rules
}

// taxRate finds the rate for a category; a rule for the country comes
// before a rule without countries.
func taxRate(rules []taxRule, category, country string) (float64, bool) {
	if category == taxZero {
		return 0, len(rules) > 0
	}
	if country == "" {
		country = shopCountry()
	}
	for _, general := range []bool{false, true} {
		for _, rule := range rules {
			if rule.category == category && (general && len(rule.countries) == 0 || !general && slices.Contains(rule.countries, country)) {
				return rule.rate, true
			}
		}
	}
	return 0, false
}

// taxLines splits gross amounts by category into the shares per rate,
// highest rate first.
func taxLines(rules []taxRule, country, currency string, gross map[string]int64) []TaxLine {
	byRate := map[float64]int64{}
	for category, amount := range gross {
		if rate, ok := taxRate(rules, category, country); ok && amount > 0 {
			byRate[rate] += amount
		}
	}
	rates := make([]float64, 0, len(byRate))
	for rate := range byRate {
		rates = append(rates, rate)
	}
	slices.Sort(rates)
	slices.Reverse(rates)
	lines := make([]TaxLine, 0, len(rates))
	for _, rate := range rates {
		amount := byRate[rate]
		tax := int64(math.Round(float64(amount) * rate / (100 + rate)))
		lines = append(lines, TaxLine{
			Rate: strconv.FormatFloat(rate, 'f', -1, 64), Net: amount - tax, Tax: tax,
			Format: Price{Amount: tax, Currency: currency}.String(),
		})
	}
	return lines
}

// taxField is the stored form of the tax lines on an order.
func taxField(lines []TaxLine) string {
	if len(lines) == 0 {
		return ""
	}
	raw, _ := json.Marshal(lines)
	return string(raw)
}

func parseTaxField(data map[string]any, currency string) []TaxLine {
	var lines []TaxLine
	if json.Unmarshal([]byte(stringField(data, "tax_lines", "")), &lines) != nil {
		return nil
	}
	for i := range lines {
		lines[i].Format = Price{Amount: lines[i].Tax, Currency: currency}.String()
	}
	return lines
}
