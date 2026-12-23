package shop

import (
	"context"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// classCompany holds the seller: its address for invoices and its account
// for the QR bill. The first active object counts.
const (
	classCompany  = "shop_company"
	companyFolder = "/shop-firma"
)

// Company is the seller on the invoice.
type Company struct {
	Name, VAT, Email, Phone string
	Address                 AddressParts
	IBAN                    string // without spaces
	Terms                   string // payment terms on the invoice
}

func loadCompany(ctx context.Context, objects site.ObjectReader) (Company, bool) {
	page, err := objects.List(ctx, site.ObjectFilter{ClassKey: classCompany, PerPage: 20})
	if err != nil {
		return Company{}, false
	}
	for _, object := range page.Items {
		if company := companyFromData(object.Data, "name"); boolField(object.Data, "active", true) && company.Name != "" {
			return company, true
		}
	}
	return Company{}, false
}

func companyFromData(data map[string]any, name string) Company {
	return Company{
		Name: strings.TrimSpace(stringField(data, name, "")), VAT: stringField(data, "vat_number", ""),
		Email: stringField(data, "email", ""), Phone: stringField(data, "phone", ""),
		Address: addressFromData(data, "address"),
		IBAN:    strings.ToUpper(strings.ReplaceAll(stringField(data, "iban", ""), " ", "")),
		Terms:   stringField(data, "terms", ""),
	}
}

func addressFromData(data map[string]any, prefix string) AddressParts {
	return AddressParts{
		Street: stringField(data, prefix+"_street", ""), HouseNumber: stringField(data, prefix+"_house_number", ""),
		PostalBox: stringField(data, prefix+"_postal_box", ""), Zip: stringField(data, prefix+"_zip", ""),
		City: stringField(data, prefix+"_city", ""), Country: stringField(data, prefix+"_country", ""),
	}
}

// billParty is a name with address in the form of the QR bill.
type billParty struct{ name, street, number, zip, city, country string }

func (p billParty) lines() []string {
	return []string{"S", p.name, p.street, p.number, p.zip, p.city, p.country}
}

// newBillParty is empty when the standard would refuse the address.
func newBillParty(name string, address AddressParts) billParty {
	country := address.Country
	if country == "" {
		country = shopCountry()
	}
	party := billParty{
		name: billText(name, 70), street: billText(address.Street, 70), number: billText(address.HouseNumber, 16),
		zip: billText(address.Zip, 16), city: billText(address.City, 35), country: country,
	}
	if party.street == "" {
		party.street = billText(address.PostalBox, 70)
	}
	if party.name == "" || party.zip == "" || party.city == "" {
		return billParty{}
	}
	return party
}

// billText keeps one line of the characters the QR bill allows.
func billText(text string, limit int) string {
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r < ' ' || r > 0x17F && r != '€' && r != 'Ș' && r != 'ș' && r != 'Ț' && r != 'ț':
			return -1
		}
		return r
	}, text)), " ")
	if utf8.RuneCountInString(text) > limit {
		text = strings.TrimSpace(string([]rune(text)[:limit]))
	}
	return text
}

// swissBill is the content of the payment part.
type swissBill struct {
	iban, reference, kind string
	amount                int64
	currency              string
	creditor, debtor      billParty
	message               string
}

// newSwissBill builds the QR bill of an amount; ok is false when the
// account, the currency or the address of the seller does not allow one.
func newSwissBill(company Company, debtor billParty, amount int64, currency, number string) (bill swissBill, ok bool) {
	creditor := newBillParty(company.Name, company.Address)
	if !swissIBAN(company.IBAN) || currency != "CHF" && currency != "EUR" || amount < 1 || amount > 99_999_999_999 || creditor == (billParty{}) {
		return bill, false
	}
	bill = swissBill{iban: company.IBAN, amount: amount, currency: currency, creditor: creditor, debtor: debtor, message: billText(number, 140)}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, number)
	if digits == "" || len(digits) > 21 {
		return bill, false
	}
	if qrIBAN(company.IBAN) {
		bill.kind, bill.reference = "QRR", qrReference(digits)
	} else {
		bill.kind, bill.reference = "SCOR", creditorReference(digits)
	}
	return bill, true
}

// payload is the text of the QR code (Swiss Implementation Guidelines 2.3).
func (b swissBill) payload() string {
	lines := append([]string{"SPC", "0200", "1", b.iban}, b.creditor.lines()...)
	lines = append(lines, "", "", "", "", "", "", "", billAmount(b.amount, "."), b.currency)
	if b.debtor == (billParty{}) {
		lines = append(lines, "", "", "", "", "", "", "")
	} else {
		lines = append(lines, b.debtor.lines()...)
	}
	return strings.Join(append(lines, b.kind, b.reference, b.message, "EPD"), "\n")
}

func billAmount(amount int64, separator string) string {
	text := big.NewInt(amount).String()
	for len(text) < 3 {
		text = "0" + text
	}
	return text[:len(text)-2] + separator + text[len(text)-2:]
}

func mod97(text string) int {
	rest := 0
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			rest = (rest*10 + int(r-'0')) % 97
		case r >= 'A' && r <= 'Z':
			rest = (rest*100 + int(r-'A') + 10) % 97
		default:
			return -1
		}
	}
	return rest
}

func swissIBAN(iban string) bool {
	return len(iban) == 21 && (strings.HasPrefix(iban, "CH") || strings.HasPrefix(iban, "LI")) && mod97(iban[4:]+iban[:4]) == 1
}

// qrIBAN reports an account that needs the reference with 27 digits.
func qrIBAN(iban string) bool { return iban[4:9] >= "30000" && iban[4:9] <= "31999" }

// creditorReference is the reference of ISO 11649: RF18 2026 0004 2.
func creditorReference(digits string) string {
	check := 98 - mod97(digits+"RF00")
	return "RF" + string(rune('0'+check/10)) + string(rune('0'+check%10)) + digits
}

// qrReference fills up to 26 digits and adds the check digit (modulo 10,
// recursive).
func qrReference(digits string) string {
	digits = strings.Repeat("0", 26-len(digits)) + digits
	carry := 0
	for _, r := range digits {
		carry = [10]int{0, 9, 4, 6, 8, 2, 7, 1, 3, 5}[(carry+int(r-'0'))%10]
	}
	return digits + string(rune('0'+(10-carry)%10))
}

// spaced groups an account or a reference for reading.
func spaced(text string, size int, fromRight bool) string {
	var groups []string
	if head := len(text) % size; fromRight && head > 0 {
		groups, text = append(groups, text[:head]), text[head:]
	}
	for len(text) > size {
		groups, text = append(groups, text[:size]), text[size:]
	}
	return strings.Join(append(groups, text), " ")
}
