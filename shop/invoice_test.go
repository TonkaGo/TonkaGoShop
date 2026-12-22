package shop

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// References and accounts from the Swiss Implementation Guidelines.
func TestBillReferences(t *testing.T) {
	if got := qrReference("21000000000313947143000901"); got != "210000000003139471430009017" {
		t.Error(got)
	}
	if got := creditorReference("539007547034"); got != "RF18539007547034" {
		t.Error(got)
	}
	for iban, want := range map[string][2]bool{
		"CH4431999123000889012": {true, true}, "CH5800791123000889012": {true, false}, "CH5800791123000889013": {false, false}, "DE89370400440532013000": {false, false}, "": {false, false},
	} {
		if got := [2]bool{swissIBAN(iban), swissIBAN(iban) && qrIBAN(iban)}; got != want {
			t.Error(iban, got)
		}
	}
}

func testCompany() Company {
	return Company{Name: "Beispiel AG", IBAN: "CH5800791123000889012", Terms: "Payable within 30 days.", VAT: "CHE-123.456.789",
		Address: AddressParts{Street: "Bahnhofstrasse", HouseNumber: "1", Zip: "8001", City: "Zürich", Country: "CH"}}
}

func testInvoiceOrder() *site.Object {
	return &site.Object{ID: 7, ClassKey: classOrder, Data: map[string]any{
		"number": "2026-00042", "order_date": "2026-12-22", "name": "Zoë Müller", "email": "zoe@example.test", "address": "Weg 3, 3000 Bern",
		"address_street": "Weg", "address_house_number": "3", "address_zip": "3000", "address_city": "Bern", "address_country": "CH",
		"price": "123450", "goods_price": "122550", "shipping_price": "900", "shipping_title": "Post", "currency": "CHF", "payment": "invoice", "payment_label": "Invoice", "status": "open",
		"tax_lines": `[{"Rate":"8.1","Net":114200,"Tax":9250}]`,
		"cart_items": []any{
			map[string]any{"data": map[string]any{"product": "zelt", "title": "Zelt „Föhn“ (2 Personen)", "quantity": "1", "unit_price": "100000", "price": "100000"}},
			map[string]any{"data": map[string]any{"product": "sack", "title": "Schlafsack", "quantity": "2", "unit_price": "11275", "price": "22550", "discounts": "quantity -10%"}},
		},
	}}
}

func TestSwissBillPayload(t *testing.T) {
	bill, ok := newSwissBill(testCompany(), newBillParty("Zoë\r\nEPD Müller", AddressParts{Street: "Weg", HouseNumber: "3", Zip: "3000", City: "Bern", Country: "CH"}), 123450, "CHF", "2026-00042")
	lines := strings.Split(bill.payload(), "\n")
	if !ok || len(lines) != 31 || lines[18] != "1234.50" || lines[19] != "CHF" || lines[21] != "Zoë EPD Müller" || lines[27] != "SCOR" || lines[30] != "EPD" {
		t.Fatal(ok, len(lines), lines)
	}
	if mod97(lines[28][4:]+lines[28][:4]) != 1 {
		t.Fatal(lines[28])
	}
	for _, currency := range []string{"USD", ""} {
		if _, ok := newSwissBill(testCompany(), billParty{}, 100, currency, "1"); ok {
			t.Fatal(currency)
		}
	}
}

func TestInvoiceFile(t *testing.T) {
	for _, language := range []string{"de", "es"} {
		file := invoiceFile(testCompany(), testInvoiceOrder(), language)
		if !bytes.HasPrefix(file, []byte("%PDF-1.")) || !bytes.HasSuffix(bytes.TrimSpace(file), []byte("%%EOF")) {
			t.Fatal("not a PDF")
		}
		if folder := os.Getenv("SHOP_TEST_OUTPUT"); folder != "" {
			if err := os.WriteFile(folder+"/invoice-"+language+".pdf", file, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestInvoiceNeedsTheLink(t *testing.T) {
	host, _ := newHost(t)
	order := testInvoiceOrder()
	id := host.add(ordersFolder, classOrder, false, order.Data)
	get := func(token string) int {
		answer := httptest.NewRecorder()
		ServeInvoice(answer, httptest.NewRequest(http.MethodGet, invoiceURL(id, token), nil))
		return answer.Code
	}
	if code := get(orderToken(linkView, id, time.Now())); code != http.StatusNotFound {
		t.Fatal("an invoice without a seller", code)
	}
	host.add("/x", classCompany, true, map[string]any{"name": "Beispiel AG"})
	if code := get(orderToken(linkView, id, time.Now())); code != http.StatusOK {
		t.Fatal(code)
	}
	if code := get(orderToken(linkView, id+1, time.Now())); code != http.StatusNotFound {
		t.Fatal("a foreign link opened the invoice", code)
	}
	data := host.data(id)
	data["payment_note"] = heldTermsNote
	if err := (formHost{host}).Update(t.Context(), id, data); err != nil {
		t.Fatal(err)
	}
	if get(orderToken(linkView, id, time.Now())) != http.StatusNotFound || get(orderToken(linkConfirm, id, time.Now())) != http.StatusOK {
		t.Fatal("terms of a customer are open")
	}
}
