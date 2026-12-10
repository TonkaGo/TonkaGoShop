package shop

import (
	"os"
	"strings"
)

// categoriesFolder holds the category tree root.
const categoriesFolder = "/shop-kategorien"

// currentCurrencyEnv resolves the configured shop currency from the
// environment.
func currentCurrencyEnv() string {
	if value := strings.TrimSpace(os.Getenv(currencyEnv)); value != "" {
		return strings.ToUpper(value)
	}
	return DefaultCurrency
}
