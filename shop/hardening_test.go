package shop

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// storeFake is the bundle store: unlike objectsFake it also knows the
// unpublished objects.
type storeFake struct {
	objects []*site.Object
	locks   []string
}

func (s *storeFake) Object(_ context.Context, id int64) (*site.Object, error) {
	for _, object := range s.objects {
		if object.ID == id {
			return object, nil
		}
	}
	return nil, nil
}

func (s *storeFake) Find(_ context.Context, classKey, field, value string) ([]site.Object, error) {
	found := []site.Object{}
	for _, object := range s.objects {
		if object.ClassKey == classKey && object.Data[field] == value {
			found = append(found, *object)
		}
	}
	return found, nil
}

func (s *storeFake) Lock(_ context.Context, name string) (func(), error) {
	s.locks = append(s.locks, name)
	return func() {}, nil
}

func checkoutRequest(objects *objectsFake, values url.Values) site.DocumentFormRequest {
	form := url.Values{
		"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
		"email": {"maria@example.test"}, "address": {"Musterstrasse 1, 8000 Zürich"},
	}
	for key, value := range values {
		form[key] = value
	}
	return site.DocumentFormRequest{Objects: objects, RequestPath: "/shop/bestellung", Values: form}
}

func createdOf(objects *objectsFake, classKey string) []site.NewObject {
	var found []site.NewObject
	for _, created := range objects.Created {
		if created.ClassKey == classKey {
			found = append(found, created)
		}
	}
	return found
}

// The ledger rows are unpublished: the cap must count them anyway, and
// the checkout must reserve the use under a lock.
func TestRedemptionCapCountsUnpublishedRows(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(),
		"/rabatt": {ID: 8, Key: "rabatt", ClassKey: "shop_discount", Data: map[string]any{
			"kind": "code", "percent": int64(10), "code": "EINMAL", "max_redemptions": int64(1), "active": true,
		}},
	}}
	store := &storeFake{}
	defer BindStore(store)()

	result, err := checkoutForm(context.Background(), checkoutRequest(objects, url.Values{"code": {"einmal"}}))
	if err != nil || len(result.Errors) > 0 {
		t.Fatalf("first use refused: %v %v", err, result.Errors)
	}
	rows := createdOf(objects, classRedemption)
	if len(rows) != 1 || rows[0].Published {
		t.Fatalf("ledger rows = %+v", rows)
	}
	if len(store.locks) == 0 {
		t.Fatal("capped code redeemed without a lock")
	}
	store.objects = append(store.objects, &site.Object{ID: 90, ClassKey: classRedemption, Data: rows[0].Data})

	result, err = checkoutForm(context.Background(), checkoutRequest(objects, url.Values{"code": {"EINMAL"}}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Errors["code"] == "" {
		t.Fatal("exhausted code accepted")
	}
	if got := len(createdOf(objects, classOrder)); got != 1 {
		t.Fatalf("orders = %d, want 1", got)
	}
}

// Confirming changes the status only. Submitted fields and the state of
// an order the shop already worked on stay out of it.
func TestConfirmKeepsStoredOrder(t *testing.T) {
	for name, prefix := range map[string]string{"current": heldTermsNote, "stored before v0.2.0-beta.2": heldTermsNoteGerman} {
		t.Run(name, func(t *testing.T) { testConfirmKeepsStoredOrder(t, prefix) })
	}
}

func testConfirmKeepsStoredOrder(t *testing.T, heldPrefix string) {
	t.Setenv("TONKAGO_SHOP_CART_SECRET", "test-cart-secret-for-unit-tests-only-0123456789")
	order := &site.Object{ID: 59, ClassKey: classOrder, Data: map[string]any{
		"product": "bohne-250g", "price": "4410", "email": "maria@example.test", "name": "Maria Neu",
		"address": "Neuweg 2", "address_city": "Bern", "status": "open", "country": "CH",
		"payment_note": heldPrefix + "Invoice",
	}}
	customer := &site.Object{ID: 15, ClassKey: classCustomer, Data: map[string]any{
		"name": "Maria Alt", "email": "maria@example.test", "address": "Altweg 1", "group": "stammkunden",
	}}
	defer BindStore(&storeFake{objects: []*site.Object{order, customer}})()
	objects := &objectsFake{products: map[string]*site.Object{"order": order, "customer": customer}}
	confirm := func() site.FormResult {
		result, err := confirmForm(context.Background(), site.DocumentFormRequest{
			Objects: objects, RequestPath: "/shop/bestaetigung",
			Values: url.Values{"order": {"59"}, "token": {confirmToken(59)}, "price": {"1"}, "name": {"Mallory"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	confirm()
	if order.Data["status"] != "confirmed" || order.Data["price"] != "4410" || order.Data["name"] != "Maria Neu" || order.Data["country"] != "CH" {
		t.Fatalf("order after confirm = %v", order.Data)
	}
	if order.Data["payment_note"] != "Invoice" {
		t.Fatalf("hold note still set: %v", order.Data["payment_note"])
	}
	if customer.Data["name"] != "Maria Neu" || customer.Data["address_city"] != "Bern" || customer.Data["group"] != "stammkunden" {
		t.Fatalf("customer after confirm = %v", customer.Data)
	}

	order.Data["status"] = "cancelled"
	objects.Updated = nil
	if result := confirm(); !strings.Contains(result.Flash, "no longer") {
		t.Fatalf("flash = %q", result.Flash)
	}
	if len(objects.Updated) != 0 || order.Data["status"] != "cancelled" {
		t.Fatalf("cancelled order changed: %+v", objects.Updated)
	}
}

// Whoever types the address of a customer gets an order on hold and
// cannot change the record of that customer.
func TestCheckoutWithForeignEmail(t *testing.T) {
	customer := &site.Object{ID: 15, ClassKey: classCustomer, Data: map[string]any{
		"name": "Stamm Kunde", "email": "stamm@kunde.ch", "address": "Weg 1", "group": "stammkunden",
	}}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(),
		"/rabatt": {ID: 11, ClassKey: "shop_discount", Data: map[string]any{
			"kind": "quantity", "percent": 10, "min_quantity": 1, "target": "group", "group": "stammkunden", "active": true,
		}},
		"/kunde": customer,
	}}
	defer BindStore(&storeFake{objects: []*site.Object{customer}})()

	for email, held := range map[string]bool{"stamm@kunde.ch": true, "neu@example.test": false} {
		objects.Created = nil
		result, err := checkoutForm(context.Background(), checkoutRequest(objects, url.Values{"email": {email}}))
		if err != nil || len(result.Errors) > 0 {
			t.Fatalf("%s: %v %v", email, err, result.Errors)
		}
		note, _ := createdOf(objects, classOrder)[0].Data["payment_note"].(string)
		if strings.HasPrefix(note, heldTermsNote) != held {
			t.Fatalf("%s: payment_note = %q, held = %v", email, note, held)
		}
		if created := len(createdOf(objects, classCustomer)); (created == 1) == held {
			t.Fatalf("%s: created customers = %d", email, created)
		}
	}
	if len(objects.Updated) != 0 || customer.Data["address"] != "Weg 1" {
		t.Fatalf("customer changed before confirmation: %v", customer.Data)
	}
}

func TestCheckoutCountryMatchesAddress(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}
	values := structuredCheckoutValues()
	values.Set("address_country", "DE")
	values.Set("country", "CH")
	result, err := checkoutForm(context.Background(), checkoutRequest(objects, values))
	if err != nil {
		t.Fatal(err)
	}
	if result.Errors["country"] == "" || len(createdOf(objects, classOrder)) != 0 {
		t.Fatalf("order to another country accepted: %v", result.Errors)
	}
}

func TestCheckoutPageHidesRestrictedProducts(t *testing.T) {
	restricted := testProduct()
	restricted.Data["visible_target"] = "group"
	restricted.Data["group"] = "stammkunden"
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": restricted,
		"/shop/notiz":      {ID: 4, Key: "notiz", ClassKey: "note", Data: map[string]any{"title": "Intern"}},
	}}
	for _, slug := range []string{"bohne-250g", "notiz"} {
		data, err := checkoutPage(context.Background(), site.DocumentRequest{Objects: objects, Query: url.Values{"product": {slug}}})
		if err != nil {
			t.Fatal(err)
		}
		if data["Product"] != nil || data["Price"] != nil {
			t.Fatalf("%s is visible: %v", slug, data["Product"])
		}
	}
}

// A request must not block the product, and a product for one country is
// only reservable with that country.
func TestReservationRequestDoesNotBlock(t *testing.T) {
	product := testRentalProduct()
	request := &site.Object{ID: 21, ClassKey: classReservation, Data: map[string]any{
		"product": "bohrer", "from_date": "2026-02-01", "to_date": "2026-02-03", "status": "requested",
	}}
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohrer": product, "/reservierung": request}}
	reserve := func(country string) map[string]string {
		result, err := reservationForm(context.Background(), site.DocumentFormRequest{
			Objects: objects, RequestPath: "/shop/vermietung",
			Values: url.Values{
				"product": {"bohrer"}, "from_date": {"2026-02-02"}, "to_date": {"2026-02-04"}, "country": {country},
				"name": {"Maria"}, "email": {"maria@example.test"}, "address": {"Zürich"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return result.Errors
	}
	if errs := reserve(""); len(errs) > 0 {
		t.Fatalf("a request blocks the window: %v", errs)
	}
	page, err := rentalPage(context.Background(), site.DocumentRequest{Objects: objects, Query: url.Values{
		"product": {"bohrer"}, "from": {"2026-02-02"}, "to": {"2026-02-04"}, "country": {"ch"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if page["Free"] != true || page["Requested"] != true || page["Country"] != "CH" {
		t.Fatalf("page = %v", page)
	}
	product.Data["countries"] = []any{"CH"}
	if errs := reserve("DE"); errs["product"] == "" {
		t.Fatal("product of another country reserved")
	}
	if errs := reserve("CH"); len(errs) > 0 {
		t.Fatalf("product of this country refused: %v", errs)
	}
}

func TestMailRules(t *testing.T) {
	counter := recipientCounter{sent: map[string][]time.Time{}}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := range recipientLimit {
		if !counter.allow("Maria@example.test", now) {
			t.Fatalf("mail %d refused", i+1)
		}
	}
	if counter.allow(" maria@example.test", now) {
		t.Fatal("limit not applied")
	}
	if !counter.allow("paul@example.test", now) || !counter.allow("maria@example.test", now.Add(recipientWindow+time.Minute)) {
		t.Fatal("limit hits other recipients or never ends")
	}
	for text, want := range map[string]string{
		"Maria  Muster-Meier": "Maria Muster-Meier", "Dr. A. Muster": "Dr. A. Muster",
		"Gewinn auf evil.example": "", "https://evil.example": "", "www.evil": "",
	} {
		if got := mailText(text); got != want {
			t.Errorf("mailText(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestDiscountDaysUseTheCalendar(t *testing.T) {
	if _, err := time.Parse(time.DateOnly, currentDay()); err != nil {
		t.Fatalf("currentDay = %q", currentDay())
	}
	period := Discount{Type: DiscountPeriod, Percent: 10, Active: true, ValidFrom: "2026-01-01T00:00:00Z", ValidTo: "2026-01-31T00:00:00Z"}
	for day, want := range map[string]bool{"2025-12-31": false, "2026-01-01": true, "2026-01-31": true, "2026-02-01": false} {
		restore := SetTodayForTests(day)
		if _, applies := period.applyKind(1000, 1, ""); applies != want {
			t.Errorf("%s: applies = %v, want %v", day, applies, want)
		}
		restore()
	}
}

// Page views have no rate limit, so the cart page only previews a code
// that went through the cart form.
func TestCartPreviewNeedsSubmittedCode(t *testing.T) {
	t.Setenv("TONKAGO_SHOP_CART_SECRET", "test-cart-secret-for-unit-tests-only-0123456789")
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(),
		"/rabatt": {ID: 8, ClassKey: "shop_discount", Data: map[string]any{
			"kind": "code", "percent": int64(10), "code": "SOMMER", "active": true,
		}},
	}}
	total := func(query url.Values) int64 {
		data, err := cartPage(context.Background(), site.DocumentRequest{Objects: objects, Query: query})
		if err != nil {
			t.Fatal(err)
		}
		return data["Cart"].(CartView).Total
	}
	result, err := cartForm(context.Background(), site.DocumentFormRequest{
		Objects: objects, RequestPath: "/warenkorb", Values: url.Values{"product": {"bohne-250g"}, "code": {"Sommer"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(result.Redirect)
	if err != nil {
		t.Fatal(err)
	}
	query := target.Query()
	if got := total(query); got != 2205 {
		t.Fatalf("submitted code: total = %d, want 2205", got)
	}
	query.Set("code_sig", signCode("other"))
	if got := total(query); got != 2450 {
		t.Fatalf("foreign signature: total = %d, want 2450", got)
	}
	query.Del("code_sig")
	if got := total(query); got != 2450 {
		t.Fatalf("guessed code: total = %d, want 2450", got)
	}
}
