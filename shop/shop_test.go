package shop

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/tonkago/tonkago"
	"github.com/tonkago/tonkago/site"
)

// objectsFake implements site.FormObjects for the shop tests.
type updatedFake struct {
	ID   int64
	Data map[string]any
}

type objectsFake struct {
	products map[string]*site.Object
	Folders  []string
	Keys     []string
	Created  []site.NewObject
	Updated  []updatedFake
	Err      error
	NextID   int64
}

func (f *objectsFake) List(_ context.Context, filter site.ObjectFilter) (site.ObjectPage, error) {
	page := site.ObjectPage{}
	for _, object := range f.products {
		if filter.ClassKey == object.ClassKey {
			page.Items = append(page.Items, *object)
		}
	}
	return page, f.Err
}

func (f *objectsFake) ByID(_ context.Context, id int64) (*site.Object, error) {
	for _, object := range f.products {
		if object.ID == id {
			return object, nil
		}
	}
	return nil, nil
}

func (f *objectsFake) ByPath(_ context.Context, path string) (*site.Object, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	if object, ok := f.products[path]; ok {
		return object, nil
	}
	return nil, nil
}

func (f *objectsFake) EnsureFolder(_ context.Context, path string) (int64, error) {
	f.Folders = append(f.Folders, path)
	f.NextID++
	return f.NextID, f.Err
}

func (f *objectsFake) UniqueKey(_ context.Context, _ *int64, base string) (string, error) {
	f.Keys = append(f.Keys, base)
	if f.Err != nil {
		return "", f.Err
	}
	return base + "-1", nil
}

func (f *objectsFake) Create(_ context.Context, input site.NewObject) (site.CreatedObject, error) {
	f.Created = append(f.Created, input)
	if f.Err != nil {
		return site.CreatedObject{}, f.Err
	}
	f.NextID++
	return site.CreatedObject{ID: f.NextID, Key: input.Key, Path: "/" + input.Key}, nil
}

func (f *objectsFake) Publish(context.Context, int64) error   { return f.Err }
func (f *objectsFake) Unpublish(context.Context, int64) error { return f.Err }

func (f *objectsFake) Update(_ context.Context, id int64, data map[string]any) error {
	if f.Err != nil {
		return f.Err
	}
	f.Updated = append(f.Updated, updatedFake{ID: id, Data: data})
	if object, ok := f.byID(id); ok {
		object.Data = data
	}
	return nil
}

func (f *objectsFake) byID(id int64) (*site.Object, bool) {
	for _, object := range f.products {
		if object.ID == id {
			return object, true
		}
	}
	return nil, false
}

func (f *objectsFake) Delete(context.Context, int64) error { return f.Err }

type mailsFake struct {
	messages []site.EmailMessage
	err      error
}

func (m *mailsFake) Send(_ context.Context, message site.EmailMessage) (site.EmailReceipt, error) {
	m.messages = append(m.messages, message)
	return site.EmailReceipt{LogID: 1}, m.err
}

func testProduct() *site.Object {
	return &site.Object{
		ID: 3, Key: "bohne-250g", Path: "/shop/bohne-250g", ClassKey: classProduct,
		Data: map[string]any{"title": "Tonka-Bohne 250g", "price": "24.50"},
	}
}

func testProductNewFields() *site.Object {
	return &site.Object{
		ID: 3, Key: "bohne-250g", Path: "/shop/bohne-250g", ClassKey: classProduct,
		Data: map[string]any{"title": "Tonka-Bohne 250g", "prices": map[string]any{"CHF": "24.50"}},
	}
}

func TestCatalogAndProductPages(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}
	data, err := catalogPage(context.Background(), site.PageRequest{Objects: objects})
	if err != nil {
		t.Fatal(err)
	}
	views, ok := data["Products"].([]ProductView)
	if !ok || len(views) != 1 || views[0].Price.Price.Amount != 2450 {
		t.Fatalf("products = %#v", data["Products"])
	}
	if data["Currency"] != "CHF" {
		t.Fatalf("currency = %v", data["Currency"])
	}
	data, err = productPage(context.Background(), site.PageRequest{
		Objects: objects, Query: url.Values{"product": {"bohne-250g"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := data["Product"].(*site.Object); !ok {
		t.Fatalf("product = %#v", data["Product"])
	}
	price, ok := data["Price"].(PriceView)
	if !ok || price.Price.Amount != 2450 || price.Price.Currency != "CHF" {
		t.Fatalf("price = %#v", data["Price"])
	}
	// Without a slug the template renders the not-found branch.
	data, err = productPage(context.Background(), site.PageRequest{Objects: objects})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := data["Product"]; ok {
		t.Fatalf("unexpected product %#v", data["Product"])
	}
}

func TestCheckoutCreatesOrderWithFolderAndKey(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}
	mails := &mailsFake{}
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "77")
	t.Setenv("TONKAGO_SHOP_BCC", "shop@example.test")
	request := site.FormRequest{
		Objects: objects, Email: mails, RequestPath: "/shop/bestellung",
		Values: url.Values{
			"product": {"bohne-250g"}, "quantity": {"2"}, "name": {"Maria"},
			"email": {"maria@example.test"}, "address": {"Musterstrasse 1, 8000 Zürich"},
		},
	}
	result, err := checkoutForm(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(objects.Created) != 1 || objects.Created[0].ClassKey != classOrder {
		t.Fatalf("created = %+v", objects.Created)
	}
	order := objects.Created[0]
	if !strings.HasPrefix(order.Key, "bestellung") {
		t.Fatalf("key = %q", order.Key)
	}
	if len(objects.Folders) != 1 || objects.Folders[0] != ordersFolder {
		t.Fatalf("folders = %v", objects.Folders)
	}
	if order.Data["quantity"] != "2" || order.Data["price"] != "4900" || order.Data["unit_price"] != "2450" || order.Data["discounts"] != "" || order.Data["code"] != "" || order.Data["currency"] != "CHF" || order.Data["status"] != "open" {
		t.Fatalf("data = %v", order.Data)
	}
	items, ok := order.Data["cart_items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("cart_items = %v", order.Data["cart_items"])
	}
	if entry, ok := items[0].(map[string]any); !ok || entry["type"] != "position" {
		t.Fatalf("cart item entry = %v", items[0])
	}
	if result.Flash == "" || !strings.Contains(result.Redirect, "ordered=1") {
		t.Fatalf("result = %+v", result)
	}
	if len(mails.messages) != 1 || mails.messages[0].DocumentID != 77 {
		t.Fatalf("messages = %+v", mails.messages)
	}
	message := mails.messages[0]
	if len(message.Recipients) != 1 || message.Recipients[0] != "maria@example.test" {
		t.Fatalf("recipients = %v", message.Recipients)
	}
	if len(message.Bcc) != 1 || message.Bcc[0] != "shop@example.test" {
		t.Fatalf("bcc = %v", message.Bcc)
	}
	if message.Data["Price"] != "CHF 49.00" || message.Data["UnitPrice"] != "CHF 24.50" {
		t.Fatalf("mail prices = %v", message.Data)
	}
}

func TestCheckoutValidation(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}
	request := site.FormRequest{Objects: objects, Values: url.Values{
		"product": {"fehlt"}, "quantity": {"0"}, "name": {""},
		"email": {"nope"}, "address": {""},
	}}
	result, err := checkoutForm(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"quantity", "name", "email", "address", "product"} {
		if result.Errors[field] == "" {
			t.Fatalf("missing error for %s: %v", field, result.Errors)
		}
	}
	if len(objects.Created) != 0 {
		t.Fatalf("created despite errors: %v", objects.Created)
	}
	// Storage failure surfaces as an error.
	objects.Err = errors.New("storage down")
	good := site.FormRequest{Objects: objects, Values: url.Values{
		"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
		"email": {"m@example.test"}, "address": {"Zürich"},
	}}
	if _, err := checkoutForm(context.Background(), good); !errors.Is(err, objects.Err) {
		t.Fatalf("storage error = %v", err)
	}
}

func TestTemplatesParse(t *testing.T) {
	for _, name := range []string{"site/pages/shop-catalog.html", "site/pages/shop-product.html", "site/pages/shop-checkout.html", "site/pages/shop-cart.html", "site/pages/shop-confirm.html"} {
		source, err := os.ReadFile("../templates/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := template.New("page").Funcs(tonkago.TemplateFuncs()).Parse(string(source)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	source, err := os.ReadFile("../templates/site/emails/shop-order-confirm.html")
	if err != nil {
		t.Fatal(err)
	}
	view, err := template.New("email").Parse(string(source))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := view.Execute(&output, map[string]any{"Data": map[string]any{
		"Name": "Maria", "Product": "bohne-250g", "Quantity": "2", "Price": "24.50", "OrderID": "9",
	}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Maria", "bohne-250g", "Bestellnummer"} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("email missing %q: %s", want, output.String())
		}
	}
}

func TestRegistrationsShape(t *testing.T) {
	registrations := Registrations()
	if len(registrations) != 5 {
		t.Fatalf("registrations = %d", len(registrations))
	}
	if registrations[2].Form == nil {
		t.Fatalf("checkout registration carries no form")
	}
	if registrations[3].Form == nil || registrations[4].Form == nil {
		t.Fatalf("cart/confirm registrations carry no form")
	}
}

func TestCheckoutAppliesQuantityDiscount(t *testing.T) {
	discount := &site.Object{
		ID: 9, Key: "rabatt", Path: "/rabatt", ClassKey: "shop_discount",
		Data: map[string]any{"kind": "quantity", "percent": 10, "min_quantity": 2, "active": true},
	}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(), "/rabatt": discount,
	}}
	mails := &mailsFake{}
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "77")
	order := func(quantity string) site.NewObject {
		request := site.FormRequest{
			Objects: objects, Email: mails, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {quantity}, "name": {"Maria"},
				"email": {"maria@example.test"}, "address": {"Musterstrasse 1, 8000 Zürich"},
			},
		}
		if _, err := checkoutForm(context.Background(), request); err != nil {
			t.Fatal(err)
		}
		return objects.Created[len(objects.Created)-1]
	}
	// 2 pieces reach the quantity threshold: 2450 -10% = 2205 per piece,
	// 4410 in total.
	created := order("2")
	if got := created.Data["unit_price"]; got != "2205" {
		t.Fatalf("unit_price = %v, want 2205", got)
	}
	if got := created.Data["price"]; got != "4410" {
		t.Fatalf("price total = %v, want 4410", got)
	}
	if got := created.Data["discounts"]; got != "quantity -10%" {
		t.Fatalf("discounts = %v", got)
	}
	if got := mails.messages[len(mails.messages)-1].Data["Price"]; got != "CHF 44.10" {
		t.Fatalf("mail total = %v, want CHF 44.10", got)
	}
	// Below the threshold there is no discount.
	created = order("1")
	if got := created.Data["price"]; got != "2450" {
		t.Fatalf("single price = %v, want 2450", got)
	}
	if got := created.Data["discounts"]; got != "" {
		t.Fatalf("discounts below threshold = %v", got)
	}
}

func TestCheckoutAppliesCodeDiscount(t *testing.T) {
	discount := &site.Object{
		ID: 10, Key: "code-rabatt", Path: "/code-rabatt", ClassKey: "shop_discount",
		Data: map[string]any{"kind": "code", "percent": 20, "code": "TONKA20", "active": true},
	}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(), "/code-rabatt": discount,
	}}
	order := func(code string) (site.NewObject, map[string]string) {
		request := site.FormRequest{
			Objects: objects, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
				"email": {"maria@example.test"}, "address": {"Musterstrasse 1, 8000 Zürich"},
				"code": {code},
			},
		}
		result, err := checkoutForm(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if len(objects.Created) == 0 {
			return site.NewObject{}, result.Errors
		}
		return objects.Created[len(objects.Created)-1], result.Errors
	}
	// Codes match case-insensitively; the submitted code is stored.
	created, errs := order("tonka20")
	if len(errs) > 0 {
		t.Fatalf("errors = %v", errs)
	}
	if got := created.Data["unit_price"]; got != "1960" {
		t.Fatalf("unit_price = %v, want 1960", got)
	}
	if got := created.Data["price"]; got != "1960" {
		t.Fatalf("price = %v, want 1960", got)
	}
	if got := created.Data["discounts"]; got != "code -20%" {
		t.Fatalf("discounts = %v", got)
	}
	if got := created.Data["code"]; got != "tonka20" {
		t.Fatalf("stored code = %v", got)
	}
	// An unknown code simply does not discount.
	created, _ = order("NOPE")
	if got := created.Data["price"]; got != "2450" {
		t.Fatalf("price with unknown code = %v, want 2450", got)
	}
	if got := created.Data["discounts"]; got != "" {
		t.Fatalf("discounts with unknown code = %v", got)
	}
	// An overlong code is a validation error and creates no order.
	before := len(objects.Created)
	_, errs = order(strings.Repeat("x", 51))
	if errs["code"] == "" {
		t.Fatalf("missing code error: %v", errs)
	}
	if len(objects.Created) != before {
		t.Fatalf("order created despite code error")
	}
}

func TestCartTokenAndRepricing(t *testing.T) {
	t.Setenv("TONKAGO_SHOP_CART_SECRET", "test-cart-secret-for-unit-tests-only-0123456789")
	bohne := testProduct()
	espresso := &site.Object{
		ID: 4, Key: "espresso-1kg", Path: "/shop/espresso-1kg", ClassKey: classProduct,
		Data: map[string]any{"title": "Espresso 1kg", "price": "62.00"},
	}
	discount := &site.Object{
		ID: 9, Key: "rabatt", Path: "/rabatt", ClassKey: "shop_discount",
		Data: map[string]any{"kind": "quantity", "percent": 10, "min_quantity": 2, "active": true},
	}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": bohne, "/shop/espresso-1kg": espresso, "/rabatt": discount,
	}}
	lines := []CartLine{{Product: "bohne-250g", Quantity: 2}, {Product: "espresso-1kg", Quantity: 1}}
	token := EncodeCart(lines)
	if token == "" {
		t.Fatal("empty cart token")
	}
	decoded := DecodeCart(token)
	if len(decoded) != 2 || decoded[0].Product != "bohne-250g" || decoded[1].Quantity != 1 {
		t.Fatalf("decoded = %+v", decoded)
	}
	// Tampered token decodes to an empty cart.
	if got := DecodeCart(token + "x"); len(got) != 0 {
		t.Fatalf("tampered token decoded = %+v", got)
	}
	// Repricing recomputes: 2x2450 -10% = 4410, plus 6200 = 10610.
	view, missing := repriceCart(objects, decoded, "")
	if len(missing) != 0 || len(view.Positions) != 2 {
		t.Fatalf("positions = %+v missing = %v", view.Positions, missing)
	}
	if view.Positions[0].UnitPrice != 2205 || view.Positions[0].LineTotal != 4410 {
		t.Fatalf("first position = %+v", view.Positions[0])
	}
	if view.Total != 10610 || view.TotalFormat != "CHF 106.10" {
		t.Fatalf("total = %d (%s)", view.Total, view.TotalFormat)
	}
	if view.Discounts != "quantity -10%" {
		t.Fatalf("discounts = %q", view.Discounts)
	}
	// Unknown products drop out but stay reported.
	view, missing = repriceCart(objects, []CartLine{{Product: "nope", Quantity: 1}}, "")
	if !view.Empty || len(missing) != 1 {
		t.Fatalf("missing view = %+v missing = %v", view, missing)
	}
}

func TestCheckoutWithCartToken(t *testing.T) {
	t.Setenv("TONKAGO_SHOP_CART_SECRET", "test-cart-secret-for-unit-tests-only-0123456789")
	bohne := testProduct()
	espresso := &site.Object{
		ID: 4, Key: "espresso-1kg", Path: "/shop/espresso-1kg", ClassKey: classProduct,
		Data: map[string]any{"title": "Espresso 1kg", "price": "62.00"},
	}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": bohne, "/shop/espresso-1kg": espresso,
	}}
	mails := &mailsFake{}
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "77")
	token := EncodeCart([]CartLine{{Product: "bohne-250g", Quantity: 2}, {Product: "espresso-1kg", Quantity: 1}})
	// The client also submits forged single-product fields; the cart
	// token and the server repricing decide the frozen total.
	request := site.FormRequest{
		Objects: objects, Email: mails, RequestPath: "/shop/bestellung",
		Values: url.Values{
			"cart": {token}, "product": {"espresso-1kg"}, "quantity": {"1"},
			"name": {"Maria"}, "email": {"maria@example.test"},
			"address": {"Musterstrasse 1, 8000 Zürich"},
		},
	}
	result, err := checkoutForm(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("errors = %v", result.Errors)
	}
	if len(objects.Created) != 1 {
		t.Fatalf("created = %+v", objects.Created)
	}
	order := objects.Created[0]
	if got := order.Data["price"]; got != "11100" {
		t.Fatalf("cart total = %v, want 11100 (2x2450 + 6200)", got)
	}
	items, ok := order.Data["cart_items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("cart_items = %v", order.Data["cart_items"])
	}
	// The mail carries the positions and a signed confirm link.
	if len(mails.messages) != 1 {
		t.Fatalf("messages = %+v", mails.messages)
	}
	data := mails.messages[0].Data
	if data["CartItems"] == "" || data["ConfirmLink"] == "" {
		t.Fatalf("mail data = %v", data)
	}
	orderID := objects.Created[0].Key
	_ = orderID
}

func TestConfirmFlow(t *testing.T) {
	t.Setenv("TONKAGO_SHOP_CART_SECRET", "test-cart-secret-for-unit-tests-only-0123456789")
	order := &site.Object{
		ID: 59, Key: "bestellung", Path: "/shop-bestellungen/bestellung", ClassKey: classOrder,
		Data: map[string]any{
			"product": "bohne-250g", "quantity": "2", "price": "4410",
			"unit_price": "2205", "discounts": "quantity -10%", "code": "",
			"currency": "CHF", "name": "Maria", "email": "maria@example.test",
			"address": "Musterstrasse 1", "status": "open",
		},
	}
	objects := &objectsFake{products: map[string]*site.Object{"/shop-bestellungen/bestellung": order}}
	token := confirmToken(59)
	if !verifyConfirmToken(59, token) || verifyConfirmToken(59, token+"x") || verifyConfirmToken(60, token) {
		t.Fatal("confirm token verification broken")
	}
	// Page controller: valid token shows the order.
	data, err := confirmPage(context.Background(), site.PageRequest{
		Objects: objects,
		Query:   url.Values{"order": {"59"}, "token": {token}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if data["Valid"] != true || data["Already"] != false {
		t.Fatalf("confirm data = %v", data)
	}
	// Bad token: invalid page data, no write.
	data, err = confirmPage(context.Background(), site.PageRequest{
		Objects: objects,
		Query:   url.Values{"order": {"59"}, "token": {"bogus"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if data["Valid"] != false {
		t.Fatalf("bogus confirm data = %v", data)
	}
	// POST with the valid token patches the status to confirmed.
	result, err := confirmForm(context.Background(), site.FormRequest{
		Objects: objects, RequestPath: "/shop/bestaetigung",
		Values: url.Values{"order": {"59"}, "token": {token}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("confirm errors = %v", result.Errors)
	}
	if len(objects.Updated) != 1 || objects.Updated[0].ID != 59 {
		t.Fatalf("updated = %+v", objects.Updated)
	}
	if got := objects.Updated[0].Data["status"]; got != "confirmed" {
		t.Fatalf("status after confirm = %v", got)
	}
	// Confirming again is a no-op (already confirmed).
	objects.Updated = nil
	if _, err := confirmForm(context.Background(), site.FormRequest{
		Objects: objects, RequestPath: "/shop/bestaetigung",
		Values: url.Values{"order": {"59"}, "token": {token}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(objects.Updated) != 0 {
		t.Fatalf("second confirm wrote: %+v", objects.Updated)
	}
}
