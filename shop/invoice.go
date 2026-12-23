package shop

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// invoiceFile renders the invoice of an order as PDF. Orders on invoice
// get the Swiss QR bill when the seller has a Swiss account.
func invoiceFile(company Company, order *site.Object, language string) []byte {
	view, data := viewOrder(order, language), order.Data
	say := func(text string) string { return localize(language, text) }
	pdf := &pdfDocument{title: say("Invoice") + " " + view.Number}
	pdf.addPage()
	const left, right = 20.0, 190.0

	pdf.text(left, 24, 13, true, company.Name)
	y := 30.0
	for _, line := range []string{
		strings.TrimSpace(company.Address.Street + " " + company.Address.HouseNumber), company.Address.PostalBox,
		strings.TrimSpace(company.Address.Zip + " " + company.Address.City), company.Phone, company.Email, company.VAT,
	} {
		if line != "" {
			pdf.text(left, y, 9, false, line)
			y += 4.4
		}
	}
	name, company2, address := view.Name, view.Company, addressFromData(data, "address")
	if billing := addressFromData(data, "billing"); !billing.Empty() {
		address = billing
		if view.BillingName != "" {
			name, company2 = view.BillingName, ""
		}
	}
	y = 58
	for _, line := range []string{
		company2, name, strings.TrimSpace(address.Street + " " + address.HouseNumber), address.PostalBox,
		strings.TrimSpace(address.Zip + " " + address.City), address.Country,
	} {
		if line != "" {
			pdf.text(120, y, 10.5, false, line)
			y += 5
		}
	}

	pdf.text(left, 96, 16, true, say("Invoice")+" "+view.Number)
	pdf.text(left, 103, 9.5, false, say("Date")+": "+view.Date)
	y = 114
	head := func() {
		pdf.text(left, y, 9, true, say("Product"))
		pdf.textRight(128, y, 9, true, say("Quantity"))
		pdf.textRight(159, y, 9, true, say("Unit price"))
		pdf.textRight(right, y, 9, true, say("Amount"))
		pdf.line(left, y+2, right, y+2, .6, false)
		y += 7.5
	}
	room := func(need float64) bool {
		if y+need <= 280 {
			return false
		}
		pdf.addPage()
		y = 24
		return true
	}
	head()
	for _, item := range view.Items {
		title := wrapText(item.Title, 9.5, false, 88)
		if room(float64(len(title))*4.5 + 6) {
			head()
		}
		pdf.textRight(128, y, 9.5, false, strconv.Itoa(item.Quantity))
		pdf.textRight(159, y, 9.5, false, item.UnitFormat)
		pdf.textRight(right, y, 9.5, false, item.TotalFormat)
		for _, line := range title {
			pdf.text(left, y, 9.5, false, line)
			y += 4.5
		}
		if item.Discounts != "" {
			pdf.text(left, y, 8, false, item.Discounts)
			y += 4
		}
		pdf.line(left, y-1.5, right, y-1.5, .2, false)
		y += 3.5
	}
	room(50)
	total := func(label, amount string, bold bool) {
		pdf.textRight(159, y, 9.5, bold, label)
		pdf.textRight(right, y, 9.5, bold, amount)
		y += 5.4
	}
	if view.Goods != "" {
		total(say("Subtotal"), view.Goods, false)
	}
	if view.ShippingTitle != "" {
		total(say("Shipping")+": "+view.ShippingTitle, view.Shipping, false)
	}
	due, currency := amountDue(data)
	total(say("Total"), view.Total, true)
	for _, tax := range view.Taxes {
		total(say("VAT included")+" "+tax.Rate+" %", tax.Format, false)
	}
	if voucher, _ := wholeField(data, "voucher_amount"); voucher > 0 {
		total(say("Gift voucher"), Price{Amount: -voucher, Currency: currency}.String(), false)
		total(say("Amount due"), Price{Amount: due, Currency: currency}.String(), true)
	}
	y += 5
	status := stringField(data, "status", "open")
	settled := due == 0 || status == "paid" || paymentState(data) == PaymentPaid
	note := say("Payment") + ": " + view.Payment
	if settled {
		note += ". " + say("Paid with thanks.")
	} else if view.PaymentNote != "" {
		note += ". " + view.PaymentNote
	}
	if company.Terms != "" && !settled {
		note += "\n" + company.Terms
	}
	for _, line := range wrapText(note, 9.5, false, right-left) {
		room(6)
		pdf.text(left, y, 9.5, false, line)
		y += 4.8
	}

	if !settled && stringField(data, "payment", "") == "invoice" {
		bill, ok := newSwissBill(company, newBillParty(name, address), due, currency, view.Number)
		if ok {
			if y > pdfTall-105-4 {
				pdf.addPage()
			}
			if err := drawSwissBill(pdf, bill, language); err != nil {
				slog.Warn("shop: the QR bill could not be drawn", "order", order.ID, "error", err)
			}
		}
	}
	return pdf.bytes()
}

// drawSwissBill draws the receipt and the payment part at the bottom of
// the page (Swiss Implementation Guidelines QR-bill, A4).
func drawSwissBill(pdf *pdfDocument, bill swissBill, language string) error {
	code, err := encodeQR(bill.payload())
	if err != nil {
		return err
	}
	// The standard knows no Spanish.
	if languageColumn(language) > 3 {
		language = "en"
	}
	say := func(text string) string { return localize(language, text) }
	const top = pdfTall - 105
	pdf.textCenter(pdfWidth/2, top-1.5, 7, false, say("Separate before paying in"))
	pdf.line(0, top, pdfWidth, top, .5, true)
	pdf.line(62, top, 62, pdfTall, .5, true)

	block := func(x float64, y *float64, headSize, size float64, heading string, lines ...string) {
		pdf.text(x, *y, headSize, true, heading)
		*y += size * .42
		for _, line := range lines {
			pdf.text(x, *y, size, false, line)
			*y += size * .4
		}
		*y += size * .32
	}
	party := func(p billParty, size, width float64) []string {
		lines := wrapText(p.name, size, false, width)
		if street := strings.TrimSpace(p.street + " " + p.number); street != "" {
			lines = append(lines, wrapText(street, size, false, width)...)
		}
		return append(lines, wrapText(p.zip+" "+p.city, size, false, width)...)
	}
	// Corner marks of an empty field.
	field := func(x, y, width, height float64) {
		const mark = 3.0
		for _, corner := range [][4]float64{{x, y, 1, 1}, {x + width, y, -1, 1}, {x, y + height, 1, -1}, {x + width, y + height, -1, -1}} {
			pdf.line(corner[0], corner[1], corner[0]+corner[2]*mark, corner[1], .75, false)
			pdf.line(corner[0], corner[1], corner[0], corner[1]+corner[3]*mark, .75, false)
		}
	}
	reference := spaced(bill.reference, 5, true)
	if bill.kind == "SCOR" {
		reference = spaced(bill.reference, 4, false)
	}
	account := append([]string{spaced(bill.iban, 4, false)}, party(bill.creditor, 8, 52)...)
	amount := billAmount(bill.amount, ".")
	if whole := len(amount) - 3; whole > 3 {
		amount = spaced(amount[:whole], 3, true) + amount[whole:]
	}

	pdf.text(5, top+9, 11, true, say("Receipt"))
	y := top + 15
	block(5, &y, 6, 8, say("Account / Payable to"), account...)
	block(5, &y, 6, 8, say("Reference"), reference)
	if bill.debtor == (billParty{}) {
		block(5, &y, 6, 8, say("Payable by (name/address)"))
		field(5, y-2, 52, 20)
	} else {
		block(5, &y, 6, 8, say("Payable by"), party(bill.debtor, 8, 52)...)
	}
	pdf.text(5, top+71, 6, true, say("Currency"))
	pdf.text(5, top+75, 8, false, bill.currency)
	pdf.text(18, top+71, 6, true, say("Amount"))
	pdf.text(18, top+75, 8, false, amount)
	pdf.textRight(57, top+85, 6, true, say("Acceptance point"))

	pdf.text(67, top+9, 11, true, say("Payment part"))
	const side = 46.0
	module := side / float64(len(code))
	for row := range code {
		// One rectangle per run, slightly wider, so no gaps show.
		for start := 0; start < len(code); start++ {
			if !code[row][start] {
				continue
			}
			end := start
			for end < len(code) && code[row][end] {
				end++
			}
			pdf.box(67+float64(start)*module, top+17+float64(row)*module, float64(end-start)*module+.01, module+.01, 0)
			start = end
		}
	}
	// The Swiss cross in the middle.
	centreX, centreY := 67+side/2, top+17+side/2
	pdf.box(centreX-3.5, centreY-3.5, 7, 7, 1)
	pdf.box(centreX-3, centreY-3, 6, 6, 0)
	pdf.box(centreX-.6, centreY-2, 1.2, 4, 1)
	pdf.box(centreX-2, centreY-.6, 4, 1.2, 1)
	pdf.text(67, top+71, 8, true, say("Currency"))
	pdf.text(67, top+76, 10, false, bill.currency)
	pdf.text(85, top+71, 8, true, say("Amount"))
	pdf.text(85, top+76, 10, false, amount)

	account = append(account[:1:1], party(bill.creditor, 10, 85)...)
	y = top + 9
	block(118, &y, 8, 10, say("Account / Payable to"), account...)
	block(118, &y, 8, 10, say("Reference"), reference)
	block(118, &y, 8, 10, say("Additional information"), bill.message)
	if bill.debtor == (billParty{}) {
		block(118, &y, 8, 10, say("Payable by (name/address)"))
		field(118, y-2, 65, 25)
	} else {
		block(118, &y, 8, 10, say("Payable by"), party(bill.debtor, 10, 85)...)
	}
	return nil
}

// invoiceURL is the address of the PDF for a signed order link.
func invoiceURL(orderID int64, token string) string {
	return "/b/shop/invoice.pdf" + orderQuery(orderID, token)
}

// mailOrderData is the order for a mail to an address nobody has confirmed:
// free text with a link is left out (see mailText).
func mailOrderData(data map[string]any) map[string]any {
	clean := maps.Clone(data)
	for _, field := range []string{
		"name", "company", "phone", "billing_name", "address_street", "address_house_number", "address_postal_box", "address_zip", "address_city",
		"billing_street", "billing_house_number", "billing_postal_box", "billing_zip", "billing_city",
	} {
		if text, ok := clean[field].(string); ok {
			clean[field] = mailText(text)
		}
	}
	return clean
}

// invoiceAttachment is the invoice for the order mail, when the customer
// pays on invoice and the seller is known.
func invoiceAttachment(ctx context.Context, objects site.ObjectReader, order *site.Object, language string) []site.EmailAttachment {
	company, ok := sellerOf(ctx, objects, order)
	if !ok || stringField(order.Data, "payment", "") != "invoice" {
		return nil
	}
	clean := *order
	clean.Data = mailOrderData(order.Data)
	number := stringField(order.Data, "number", strconv.FormatInt(order.ID, 10))
	return []site.EmailAttachment{{
		Filename: "invoice-" + number + ".pdf", ContentType: "application/pdf", Data: invoiceFile(company, &clean, language),
	}}
}

// ServeInvoice handles GET /b/shop/invoice.pdf?order=…&token=…
func ServeInvoice(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Cache-Control", "private, no-store")
	header.Set("X-Robots-Tag", "noindex")
	header.Set("X-Content-Type-Options", "nosniff")
	store, ok := currentStore().(*hostStore)
	if !ok {
		http.NotFound(w, r)
		return
	}
	order, _, confirm, err := orderForLink(r.Context(), nil, r.URL.Query())
	if err != nil || order == nil {
		http.NotFound(w, r)
		return
	}
	view := viewOrder(order, "en")
	company, known := sellerOf(r.Context(), companyReader{store}, order)
	if view.Cancelled || view.Held && !confirm || !known {
		http.NotFound(w, r)
		return
	}
	file := invoiceFile(company, order, stringField(order.Data, "language", "en"))
	header.Set("Content-Type", "application/pdf")
	header.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape("invoice-"+view.Number+".pdf"))
	header.Set("Content-Length", strconv.Itoa(len(file)))
	_, _ = w.Write(file)
}

// companyReader reads published objects for a public route.
type companyReader struct{ store *hostStore }

func (c companyReader) List(ctx context.Context, filter site.ObjectFilter) (site.ObjectPage, error) {
	page := site.ObjectPage{}
	err := c.store.eachObject(ctx, filter.ClassKey, true, func(object site.Object) { page.Items = append(page.Items, object) })
	return page, err
}

func (c companyReader) ByID(ctx context.Context, id int64) (*site.Object, error) {
	return c.store.Object(ctx, id)
}

func (c companyReader) ByPath(context.Context, string) (*site.Object, error) { return nil, nil }
