package shop

import (
	"strings"
)

// AddressParts is one structured postal address. It is the shop-side
// mirror of the studio AddressFields form element: the checkout
// collects street/house number/postal box/ZIP/city/country, the
// order and customer objects store one field per part
// (<prefix>_street, <prefix>_zip, … plus country), and the legacy
// free-text "address"/"billing_address" fields keep the formatted
// one-liner for mails and old templates.
type AddressParts struct {
	Street      string
	HouseNumber string
	PostalBox   string
	Zip         string
	City        string
	Country     string // ISO alpha-2, "" = unset
}

// Empty reports whether no part is set.
func (a AddressParts) Empty() bool {
	return a.Street == "" && a.HouseNumber == "" && a.PostalBox == "" &&
		a.Zip == "" && a.City == "" && a.Country == ""
}

// String formats the address as a one-liner (mail/display), falling
// back to the postal box when present.
func (a AddressParts) String() string {
	lines := []string{}
	if a.PostalBox != "" {
		lines = append(lines, "Postfach "+a.PostalBox)
	} else if a.Street != "" {
		line := a.Street
		if a.HouseNumber != "" {
			line += " " + a.HouseNumber
		}
		lines = append(lines, line)
	}
	city := strings.TrimSpace(a.Zip + " " + a.City)
	if city != "" {
		lines = append(lines, city)
	}
	if a.Country != "" {
		lines = append(lines, strings.ToUpper(a.Country))
	}
	return strings.Join(lines, ", ")
}

// data returns the <prefix>_* storage fields for an object create/
// update payload (country/city/zip/street/house/postal box).
func (a AddressParts) data(prefix string) map[string]any {
	data := map[string]any{
		prefix + "_street":       a.Street,
		prefix + "_house_number": a.HouseNumber,
		prefix + "_postal_box":   a.PostalBox,
		prefix + "_zip":          a.Zip,
		prefix + "_city":         a.City,
	}
	// The country field type rejects an empty option, so only write
	// the country key when a code is present (absent = unset).
	if a.Country != "" {
		data[prefix+"_country"] = a.Country
	}
	return data
}

// mergeInto writes the parts into an existing data map (order and
// customer records), skipping the country key when unset.
func (a AddressParts) mergeInto(data map[string]any, prefix string) {
	for key, value := range a.data(prefix) {
		data[key] = value
	}
}

// addressFromValues reads the structured parts (prefix_street, …)
// plus the legacy free-text field from submitted form values. When
// structured parts are present they win; otherwise the legacy
// single-line address seeds Street so old forms keep working.
func addressFromValues(values interface{ Get(string) string }, prefix string) AddressParts {
	parts := AddressParts{
		Street:      strings.TrimSpace(values.Get(prefix + "_street")),
		HouseNumber: strings.TrimSpace(values.Get(prefix + "_house_number")),
		PostalBox:   strings.TrimSpace(values.Get(prefix + "_postal_box")),
		Zip:         strings.TrimSpace(values.Get(prefix + "_zip")),
		City:        strings.TrimSpace(values.Get(prefix + "_city")),
		Country:     strings.ToUpper(strings.TrimSpace(values.Get(prefix + "_country"))),
	}
	// Legacy free-text fallback: the checkout submits delivery as
	// "address" and billing as "billing_address"; the structured
	// prefixes are "address"/"billing", so billing's legacy key is
	// billing_address (not "billing").
	if parts.Empty() {
		legacyKey := prefix
		if prefix == "billing" {
			legacyKey = "billing_address"
		}
		if legacy := strings.TrimSpace(values.Get(legacyKey)); legacy != "" {
			parts.Street = legacy
		}
	}
	return parts
}

// validateAddress checks the structured parts and records per-field
// errors under the "<prefix>_<field>" keys the template reads.
// required=true demands street/zip/city (postal box alone is not a
// deliverable address). Country/code lengths are capped like the
// legacy address field.
func validateAddress(parts AddressParts, prefix string, required bool, errors map[string]string) {
	if utf8RuneLen(parts.Street) > 200 {
		errors[prefix+"_street"] = "Bitte eine Strasse mit höchstens 200 Zeichen eingeben."
	}
	if utf8RuneLen(parts.HouseNumber) > 20 {
		errors[prefix+"_house_number"] = "Bitte eine Hausnummer mit höchstens 20 Zeichen eingeben."
	}
	if utf8RuneLen(parts.PostalBox) > 30 {
		errors[prefix+"_postal_box"] = "Bitte ein Postfach mit höchstens 30 Zeichen eingeben."
	}
	if utf8RuneLen(parts.Zip) > 20 {
		errors[prefix+"_zip"] = "Bitte eine PLZ mit höchstens 20 Zeichen eingeben."
	}
	if utf8RuneLen(parts.City) > 100 {
		errors[prefix+"_city"] = "Bitte einen Ort mit höchstens 100 Zeichen eingeben."
	}
	if parts.Country != "" && !isCountryCode(parts.Country) {
		errors[prefix+"_country"] = "Bitte ein gültiges Land wählen."
	}
	if !required {
		return
	}
	// Structured requirement: a deliverable address needs a street
	// (or postal box) plus ZIP and city. The legacy single-line
	// submission seeds Street only (addressFromValues) — ZIP/city
	// stay empty there and the legacy required check in
	// parseCheckout (formatted address non-empty) governs, so old
	// forms/templates keep working unchanged. Only enforce the
	// structured parts when the submission actually used them
	// (any structured part present beyond the legacy seed).
	structured := parts.HouseNumber != "" || parts.PostalBox != "" ||
		parts.Zip != "" || parts.City != "" || parts.Country != ""
	if parts.Street == "" && parts.PostalBox == "" {
		errors[prefix+"_street"] = "Bitte eine Strasse oder ein Postfach eingeben."
	}
	if structured {
		if parts.Zip == "" {
			errors[prefix+"_zip"] = "Bitte eine PLZ eingeben."
		}
		if parts.City == "" {
			errors[prefix+"_city"] = "Bitte einen Ort eingeben."
		}
	}
}

func utf8RuneLen(s string) int {
	return len([]rune(s))
}
