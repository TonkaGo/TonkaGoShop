package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoShop/translations"
)

// createdFake is one recorded Create call.
type createdFake struct {
	ClassKey, Folder, Key string
	Data                  map[string]any
	Published             bool
}

func newCreatedFake(classKey, path string, data map[string]any, options []site.CreateOption) createdFake {
	slash := strings.LastIndex(path, "/")
	return createdFake{ClassKey: classKey, Folder: path[:slash], Key: path[slash+1:], Data: data, Published: site.CollectCreateOptions(options...).Published}
}

// objectsFake implements site.Objects for the shop tests.
type updatedFake struct {
	ID   int64
	Data map[string]any
}

type objectsFake struct {
	products map[string]*site.Object
	Folders  []string
	Created  []createdFake
	Updated  []updatedFake
	Err      error
	NextID   int64
}

func (f *objectsFake) List(_ context.Context, filter site.ObjectFilter) (site.ObjectPage, error) {
	page := site.ObjectPage{}
	for _, object := range f.products {
		if filter.ClassKey != object.ClassKey {
			continue
		}
		match := true
		for _, cond := range filter.Fields {
			value, ok := object.Data[cond.Field]
			text, isText := value.(string)
			if !ok || !isText || text != cond.Value {
				match = false
				break
			}
		}
		if match {
			page.Items = append(page.Items, *object)
		}
	}
	page.Total = int64(len(page.Items))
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

func (f *objectsFake) Create(_ context.Context, classKey, path string, data map[string]any, options ...site.CreateOption) (site.CreatedObject, error) {
	input := newCreatedFake(classKey, path, data, options)
	f.Created = append(f.Created, input)
	f.Folders = append(f.Folders, input.Folder)
	if f.Err != nil {
		return site.CreatedObject{}, f.Err
	}
	f.NextID++
	return site.CreatedObject{ID: f.NextID, Key: input.Key, Path: path}, nil
}

func (f *objectsFake) Publish(context.Context, int64) error   { return f.Err }
func (f *objectsFake) Unpublish(context.Context, int64) error { return f.Err }

func (f *objectsFake) Update(ctx context.Context, id int64, data map[string]any) error {
	merged := map[string]any{}
	if object, ok := f.byID(id); ok {
		maps.Copy(merged, object.Data)
	}
	maps.Copy(merged, data)
	return f.Replace(ctx, id, merged)
}

func (f *objectsFake) Replace(_ context.Context, id int64, data map[string]any) error {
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

func TestCatalogAndProductPages(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}
	data, err := catalogPage(context.Background(), site.DocumentRequest{Objects: objects})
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
	data, err = productPage(context.Background(), site.DocumentRequest{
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
	data, err = productPage(context.Background(), site.DocumentRequest{Objects: objects})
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
	request := site.DocumentFormRequest{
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
	if len(objects.Created) < 1 || objects.Created[0].ClassKey != classOrder {
		t.Fatalf("created = %+v", objects.Created)
	}
	order := objects.Created[0]
	// The checkout also upserts the guest customer record.
	orders := 0
	customers := 0
	for _, created := range objects.Created {
		if created.ClassKey == classOrder {
			orders++
		}
		if created.ClassKey == "shop_customer" {
			customers++
		}
	}
	if orders != 1 || customers != 1 {
		t.Fatalf("created by class: orders=%d customers=%d (%+v)", orders, customers, objects.Created)
	}
	if !strings.HasPrefix(order.Key, "bestellung") {
		t.Fatalf("key = %q", order.Key)
	}
	foundOrdersFolder := false
	for _, folder := range objects.Folders {
		if folder == ordersFolder {
			foundOrdersFolder = true
		}
	}
	if !foundOrdersFolder {
		t.Fatalf("folders = %v, want orders folder %q among them", objects.Folders, ordersFolder)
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
	request := site.DocumentFormRequest{Objects: objects, Values: url.Values{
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
	good := site.DocumentFormRequest{Objects: objects, Values: url.Values{
		"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
		"email": {"m@example.test"}, "address": {"Zürich"},
	}}
	if _, err := checkoutForm(context.Background(), good); !errors.Is(err, objects.Err) {
		t.Fatalf("storage error = %v", err)
	}
}

func TestTemplatesParse(t *testing.T) {
	for _, name := range []string{"site/documents/shop-catalog.html", "site/documents/shop-product.html", "site/documents/shop-checkout.html", "site/documents/shop-cart.html", "site/documents/shop-confirm.html", "site/documents/shop-rental.html"} {
		source, err := os.ReadFile("../templates/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := template.New("document").Funcs(tonkago.TemplateFuncs()).Parse(string(source)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	source, err := os.ReadFile("../templates/site/emails/shop-order-confirm.html")
	if err != nil {
		t.Fatal(err)
	}
	view, err := template.New("email").Funcs(tonkago.TemplateFuncs()).Parse(string(source))
	if err != nil {
		t.Fatal(err)
	}
	// Core before v0.2.0-beta.7 sends mails without .Document.
	for lang, document := range map[string]any{"de": map[string]any{"Language": "de"}, "en": nil} {
		data := map[string]any{
			"Doc":  templateDoc{language: "de"},
			"Data": map[string]any{"Name": "Maria", "Product": "bohne-250g", "Quantity": "2", "Price": "24.50", "OrderID": "9"},
		}
		if document != nil {
			data["Document"] = document
		}
		var output bytes.Buffer
		if err := view.Execute(&output, data); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`lang="` + lang + `"`, "Hallo Maria,", "bohne-250g", "Bestellnummer: 9"} {
			if !strings.Contains(output.String(), want) {
				t.Fatalf("email missing %q: %s", want, output.String())
			}
		}
	}
}

// templateDoc stands in for the document view with the shipped texts.
type templateDoc struct{ language string }

func (d templateDoc) Translation() templateDoc { return d }

func (d templateDoc) Translate(key, domain string, values ...map[string]any) (string, error) {
	catalogs, err := translations.Catalogs()
	if err != nil {
		return "", err
	}
	for _, catalog := range catalogs {
		for _, row := range catalog.Rows {
			if catalog.Domain != domain || row.Key != key || row.Language != d.language {
				continue
			}
			text := row.Text
			for _, set := range values {
				for name, value := range set {
					text = strings.ReplaceAll(text, "{"+name+"}", fmt.Sprint(value))
				}
			}
			return text, nil
		}
	}
	return "", fmt.Errorf("no %s text for %q", d.language, key)
}

// Every text of the templates and bricks has a row in all languages with
// the same placeholders, and every row is used.
func TestTemplateTextsAreTranslated(t *testing.T) {
	used := map[string]bool{}
	call := regexp.MustCompile(`Translation\.Translate "([^"]+)"( "shop")?`)
	for _, pattern := range []string{"../templates/site/*/*.html", "../bricks/*/*.html"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v %v", pattern, files, err)
		}
		for _, file := range files {
			source, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, match := range call.FindAllStringSubmatch(string(source), -1) {
				if match[2] == "" {
					t.Errorf("%s: %q without the shop domain", file, match[1])
				}
				used[match[1]] = true
			}
		}
	}
	catalogs, err := translations.Catalogs()
	if err != nil {
		t.Fatal(err)
	}
	placeholder := regexp.MustCompile(`\{[a-z]+\}`)
	languages := map[string]map[string]bool{}
	for _, row := range catalogs[len(catalogs)-1].Rows {
		if languages[row.Key] == nil {
			languages[row.Key] = map[string]bool{}
		}
		languages[row.Key][row.Language] = true
		if row.Text == "" || !slices.Equal(placeholder.FindAllString(row.Text, -1), placeholder.FindAllString(row.Key, -1)) {
			t.Errorf("%s %q = %q", row.Language, row.Key, row.Text)
		}
		if !used[row.Key] {
			t.Errorf("unused text %q", row.Key)
		}
	}
	for key := range used {
		if len(languages[key]) != 5 {
			t.Errorf("%q has the languages %v", key, languages[key])
		}
	}
}

func TestOrderDocumentPerLanguage(t *testing.T) {
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "10")
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID_FR", "11")
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID_DE_CH", "12")
	for language, want := range map[string]int64{"fr": 11, "fr-CH": 11, "de-CH": 12, "de": 10, "": 10} {
		if got := orderDocumentID(language); got != want {
			t.Errorf("%q = %d, want %d", language, got, want)
		}
	}
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "")
	if got := orderDocumentID("it"); got != 0 {
		t.Errorf("without a document = %d", got)
	}
}

func TestRegistrationsShape(t *testing.T) {
	registrations := Registrations()
	forms := map[string]bool{}
	for _, registration := range registrations {
		forms[registration.Template] = registration.Form != nil
	}
	want := map[string]bool{
		templateCatalog: false, templateProduct: true, templateCheckout: true, templateCart: true,
		templateConfirm: true, templateInvoice: false, templateRental: true, templateAccount: true,
	}
	if !maps.Equal(forms, want) {
		t.Fatalf("forms = %v, want %v", forms, want)
	}
}

func TestBrickCartPathStaysOnTheWebsite(t *testing.T) {
	for path, want := range map[string]bool{
		"../warenkorb": true, "/en/shop/cart": true, "": false, "//evil.test": false, "https://evil.test": false,
		"javascript:alert(1)": false, `/\evil.test`: false, "/\t/evil.test": false,
	} {
		if got := localPath(path); got != want {
			t.Errorf("%q = %v, want %v", path, got, want)
		}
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
	order := func(quantity string) createdFake {
		request := site.DocumentFormRequest{
			Objects: objects, Email: mails, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {quantity}, "name": {"Maria"},
				"email": {"maria@example.test"}, "address": {"Musterstrasse 1, 8000 Zürich"},
			},
		}
		if _, err := checkoutForm(context.Background(), request); err != nil {
			t.Fatal(err)
		}
		for i := len(objects.Created) - 1; i >= 0; i-- {
			if objects.Created[i].ClassKey == classOrder {
				return objects.Created[i]
			}
		}
		t.Fatal("no order created")
		return createdFake{}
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
	order := func(code string) (createdFake, map[string]string) {
		request := site.DocumentFormRequest{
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
		for i := len(objects.Created) - 1; i >= 0; i-- {
			if objects.Created[i].ClassKey == classOrder {
				return objects.Created[i], result.Errors
			}
		}
		return createdFake{}, result.Errors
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

func TestCheckoutTargetedDiscountAndPayment(t *testing.T) {
	// Group discount (stammkunden) + payment availability:
	// prepay for everyone, invoice only for the known customer,
	// installment only for the stammkunden group.
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": testProduct(),
		"/rabatt-stamm": {ID: 11, Key: "rabatt-stamm", Path: "/rabatt-stamm", ClassKey: "shop_discount",
			Data: map[string]any{"kind": "quantity", "percent": 10, "min_quantity": 1, "target": "group", "group": "stammkunden", "active": true}},
		"/zahl-voraus": {ID: 12, Key: "zahl-voraus", Path: "/zahl-voraus", ClassKey: "shop_payment",
			Data: map[string]any{"provider": "prepay", "target": "all", "active": true}},
		"/zahl-rechnung": {ID: 13, Key: "zahl-rechnung", Path: "/zahl-rechnung", ClassKey: "shop_payment",
			Data: map[string]any{"provider": "invoice", "target": "customer", "customer_email": "stamm@kunde.ch", "active": true}},
		"/zahl-rate": {ID: 14, Key: "zahl-rate", Path: "/zahl-rate", ClassKey: "shop_payment",
			Data: map[string]any{"provider": "installment", "target": "group", "group": "stammkunden", "active": true}},
		"/kunde-stamm": {ID: 15, Key: "kunde-stamm", Path: "/kunde-stamm", ClassKey: "shop_customer",
			Data: map[string]any{"name": "Stamm Kunde", "email": "stamm@kunde.ch", "address": "Weg 1", "group": "stammkunden"}},
	}}
	order := func(email, payment string) (createdFake, map[string]string) {
		request := site.DocumentFormRequest{
			Objects: objects, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
				"email": {email}, "address": {"Musterstrasse 1, 8000 Zürich"},
				"payment": {payment},
			},
		}
		result, err := checkoutForm(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		for i := len(objects.Created) - 1; i >= 0; i-- {
			if objects.Created[i].ClassKey == classOrder {
				return objects.Created[i], result.Errors
			}
		}
		return createdFake{}, result.Errors
	}
	// Known group customer: group discount applies (2450 -10% = 2205),
	// invoice is available and installment too.
	created, errs := order("stamm@kunde.ch", "invoice")
	if len(errs) > 0 {
		t.Fatalf("stammkunde invoice errors: %v", errs)
	}
	if got := created.Data["price"]; got != "2205" {
		t.Fatalf("group discount price = %v, want 2205", got)
	}
	if got := created.Data["payment"]; got != "invoice" {
		t.Fatalf("payment = %v, want invoice", got)
	}
	if got := created.Data["payment_note"]; got == nil || !strings.Contains(got.(string), "Invoice") {
		t.Fatalf("payment_note = %v", got)
	}
	// Same customer may pick the group installment method.
	created, errs = order("stamm@kunde.ch", "installment")
	if len(errs) > 0 {
		t.Fatalf("stammkunde installment errors: %v", errs)
	}
	if got := created.Data["payment"]; got != "installment" {
		t.Fatalf("payment = %v, want installment", got)
	}
	// Unknown shopper: no group discount, invoice restricted away;
	// submitting it is a field error and creates no order.
	before := len(objects.Created)
	_, errs = order("fremd@example.test", "invoice")
	if errs["payment"] == "" {
		t.Fatalf("missing payment error for restricted invoice: %v", errs)
	}
	if len(objects.Created) != before {
		t.Fatal("order created despite payment error")
	}
	// Unknown shopper with prepay (for all): full price, no discount.
	created, errs = order("fremd@example.test", "prepay")
	if len(errs) > 0 {
		t.Fatalf("fremd prepay errors: %v", errs)
	}
	if got := created.Data["price"]; got != "2450" {
		t.Fatalf("unrestricted price = %v, want 2450", got)
	}
	if got := created.Data["payment"]; got != "prepay" {
		t.Fatalf("payment = %v, want prepay", got)
	}
	if got := created.Data["payment_note"]; got == nil || !strings.Contains(got.(string), "Prepayment") {
		t.Fatalf("payment_note = %v", got)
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
	view, missing := repriceCartCurrency(objects, decoded, "", "", "", "")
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
	view, missing = repriceCartCurrency(objects, []CartLine{{Product: "nope", Quantity: 1}}, "", "", "", "")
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
	request := site.DocumentFormRequest{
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
	if len(objects.Created) < 1 || objects.Created[0].ClassKey != classOrder {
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
	data, err := confirmPage(context.Background(), site.DocumentRequest{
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
	data, err = confirmPage(context.Background(), site.DocumentRequest{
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
	result, err := confirmForm(context.Background(), site.DocumentFormRequest{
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
	if _, err := confirmForm(context.Background(), site.DocumentFormRequest{
		Objects: objects, RequestPath: "/shop/bestaetigung",
		Values: url.Values{"order": {"59"}, "token": {token}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(objects.Updated) != 0 {
		t.Fatalf("second confirm wrote: %+v", objects.Updated)
	}
}

func testRentalProduct() *site.Object {
	return &site.Object{
		ID: 5, Key: "bohrer", Path: "/shop/bohrer", ClassKey: classProduct,
		Data: map[string]any{
			"title": "Bohrmaschine", "price_day": "12.00", "price_week": "60.00",
			"product_type": "vermietung", "stock": 3,
		},
	}
}

func TestRentalPricing(t *testing.T) {
	rates := rentalRates{Day: 1200, Week: 6000, HasDay: true, HasWeek: true, Currency: "CHF"}
	cases := []struct {
		days int
		want int64
	}{
		{1, 1200},
		{3, 3600},
		{7, 6000},
		{8, 7200},
		{14, 12000},
		{15, 13200},
	}
	for _, c := range cases {
		if got := rentalPrice(rates, c.days).Amount; got != c.want {
			t.Fatalf("rentalPrice(%d Tage) = %d, want %d", c.days, got, c.want)
		}
	}
	// Only day rate.
	onlyDay := rentalRates{Day: 1000, HasDay: true, Currency: "CHF"}
	if got := rentalPrice(onlyDay, 9).Amount; got != 9000 {
		t.Fatalf("day-only 9 Tage = %d, want 9000", got)
	}
	// Only week rate: started weeks bill full.
	onlyWeek := rentalRates{Week: 7000, HasWeek: true, Currency: "CHF"}
	if got := rentalPrice(onlyWeek, 3).Amount; got != 7000 {
		t.Fatalf("week-only 3 Tage = %d, want 7000", got)
	}
	if got := rentalPrice(onlyWeek, 10).Amount; got != 14000 {
		t.Fatalf("week-only 10 Tage = %d, want 14000", got)
	}
	if rentalDays("2026-01-10", "2026-01-12") != 3 {
		t.Fatal("rentalDays inclusive wrong")
	}
	if rentalDays("2026-01-12", "2026-01-10") != -1 {
		t.Fatal("rentalDays reversed must be -1")
	}
	if rentalDays("x", "2026-01-10") != -1 {
		t.Fatal("rentalDays invalid must be -1")
	}
	if !overlaps("2026-01-10", "2026-01-12", "2026-01-12", "2026-01-15") {
		t.Fatal("boundary day must overlap")
	}
	if overlaps("2026-01-10", "2026-01-12", "2026-01-13", "2026-01-15") {
		t.Fatal("adjacent without shared day must not overlap")
	}
}

func TestReservationFormCollision(t *testing.T) {
	existing := &site.Object{
		ID: 21, Key: "reservierung", Path: "/shop-reservierungen/reservierung", ClassKey: classReservation,
		Data: map[string]any{
			"product": "bohrer", "from_date": "2026-02-01", "to_date": "2026-02-03",
			"price": "3600", "currency": "CHF", "status": "confirmed",
			"name": "Paul", "email": "paul@example.test",
		},
	}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohrer":                      testRentalProduct(),
		"/shop-reservierungen/reservierung": existing,
	}}
	mails := &mailsFake{}
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "77")
	reserve := func(from, to string) (site.FormResult, error) {
		return reservationForm(context.Background(), site.DocumentFormRequest{
			Objects: objects, Email: mails, RequestPath: "/shop/vermietung",
			Values: url.Values{
				"product": {"bohrer"}, "from_date": {from}, "to_date": {to},
				"name": {"Maria"}, "email": {"maria@example.test"},
				"address": {"Musterstrasse 1, 8000 Zürich"},
			},
		})
	}
	// Free window: 4 days at day rate (4 x 1200 = 4800), published.
	result, err := reserve("2026-02-10", "2026-02-13")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("free reservation errors = %v", result.Errors)
	}
	// Two objects: the published window reservation and the
	// unpublished contact record with the customer PII.
	if len(objects.Created) != 2 || objects.Created[0].ClassKey != classReservation || objects.Created[1].ClassKey != classReservationContact {
		t.Fatalf("created = %+v", objects.Created)
	}
	if objects.Created[0].Data["name"] != nil || objects.Created[0].Data["email"] != nil || objects.Created[0].Data["address"] != nil {
		t.Fatalf("published reservation carries PII: %+v", objects.Created[0].Data)
	}
	if objects.Created[1].Published {
		t.Fatal("reservation contact must be unpublished")
	}
	if objects.Created[1].Data["email"] != "maria@example.test" {
		t.Fatalf("contact email = %v", objects.Created[1].Data["email"])
	}
	if objects.Created[1].Data["reservation"] == nil || objects.Created[1].Data["reservation"] == "" {
		t.Fatalf("contact reservation link missing: %v", objects.Created[1].Data)
	}
	if !objects.Created[0].Published {
		t.Fatal("reservation must be published for availability checks")
	}
	if got := objects.Created[0].Data["price"]; got != "4800" {
		t.Fatalf("reservation price = %v, want 4800", got)
	}
	if got := objects.Created[0].Data["days"]; got != "4" {
		t.Fatalf("reservation days = %v, want 4", got)
	}
	if got := objects.Created[0].Data["status"]; got != "requested" {
		t.Fatalf("reservation status = %v", got)
	}
	// Colliding window (shares 2026-02-03): field error, no new object.
	before := len(objects.Created)
	result, err = reserve("2026-02-03", "2026-02-05")
	if err != nil {
		t.Fatal(err)
	}
	if result.Errors["from_date"] == "" {
		t.Fatalf("missing collision error: %v", result.Errors)
	}
	if len(objects.Created) != before {
		t.Fatal("collision created an object despite error")
	}
	// Week pricing through the form: 8 days = week + 1 day = 7200.
	result, err = reserve("2026-03-01", "2026-03-08")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("week reservation errors = %v", result.Errors)
	}
	// Last created is the contact record; the reservation is the one
	// before it.
	reservation := objects.Created[len(objects.Created)-2]
	if reservation.ClassKey != classReservation {
		t.Fatalf("week reservation class = %v", reservation.ClassKey)
	}
	if got := reservation.Data["price"]; got != "7200" {
		t.Fatalf("week reservation price = %v, want 7200", got)
	}
	// A purchase product cannot be reserved.
	objects.products["/shop/bohne-250g"] = testProduct()
	result, err = reservationForm(context.Background(), site.DocumentFormRequest{
		Objects: objects, RequestPath: "/shop/vermietung",
		Values: url.Values{
			"product": {"bohne-250g"}, "from_date": {"2026-04-01"}, "to_date": {"2026-04-02"},
			"name": {"Maria"}, "email": {"maria@example.test"}, "address": {"Zürich"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Errors["product"] == "" {
		t.Fatalf("purchase product must not be reservable: %v", result.Errors)
	}
}

func TestRentalExcludedFromCart(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohrer":     testRentalProduct(),
		"/shop/bohne-250g": testProduct(),
	}}
	view, missing := repriceCartCurrency(objects, []CartLine{
		{Product: "bohrer", Quantity: 1},
		{Product: "bohne-250g", Quantity: 1},
	}, "", "", "", "")
	if len(missing) != 1 || missing[0] != "bohrer" {
		t.Fatalf("missing = %v, want [bohrer]", missing)
	}
	if len(view.Positions) != 1 || view.Positions[0].Product != "bohne-250g" {
		t.Fatalf("positions = %+v", view.Positions)
	}
}

func TestShippingPricing(t *testing.T) {
	method := ShippingMethod{
		Key: "post", Title: "Post", BasePrice: 900, Currency: "CHF", Active: true,
		Grid: []WeightStep{
			{MaxWeight: 2, Price: 900},
			{MaxWeight: 5, Price: 1400},
			{MaxWeight: 10, Price: 1900},
		},
	}
	cases := []struct {
		weight float64
		want   int64
	}{
		{0, 900},
		{1.5, 900},
		{2, 900},
		{2.1, 1400},
		{5, 1400},
		{9.9, 1900},
		{30, 1900},
	}
	for _, c := range cases {
		if got := method.PriceFor(c.weight); got != c.want {
			t.Fatalf("PriceFor(%v kg) = %d, want %d", c.weight, got, c.want)
		}
	}
	pickup := ShippingMethod{Key: "abholung", Pickup: true, Grid: method.Grid, BasePrice: 900}
	if got := pickup.PriceFor(3); got != 0 {
		t.Fatalf("pickup must be free, got %d", got)
	}
	note, err := InvoiceProvider.Charge(Price{Amount: 4410, Currency: "CHF"})
	if err != nil || note != "Invoice for CHF 44.10" {
		t.Fatalf("invoice note = %q err=%v", note, err)
	}
	if InvoiceProvider.Key() != "invoice" {
		t.Fatalf("provider key = %q", InvoiceProvider.Key())
	}
}

func TestCheckoutWithShipping(t *testing.T) {
	bohne := testProduct()
	bohne.Data["weight"] = 0.5
	shipping := &site.Object{
		ID: 31, Key: "post", Path: "/post", ClassKey: "shop_shipping",
		Data: map[string]any{
			"title": "Post", "price": 900, "currency": "CHF", "active": true,
			"weight_grid": `[{"max_weight_kg":2,"price":900},{"max_weight_kg":5,"price":1400}]`,
		},
	}
	pickup := &site.Object{
		ID: 32, Key: "abholung", Path: "/abholung", ClassKey: "shop_shipping",
		Data: map[string]any{"title": "Abholung", "pickup": true, "active": true},
	}
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/bohne-250g": bohne, "/post": shipping, "/abholung": pickup,
	}}
	mails := &mailsFake{}
	t.Setenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID", "77")
	order := func(ship string) createdFake {
		request := site.DocumentFormRequest{
			Objects: objects, Email: mails, RequestPath: "/shop/bestellung",
			Values: url.Values{
				"product": {"bohne-250g"}, "quantity": {"2"}, "name": {"Maria"},
				"email": {"maria@example.test"}, "address": {"Musterstrasse 1, 8000 Zürich"},
				"billing_address": {"Büro, Bahnhofstrasse 2, 8001 Zürich"},
				"shipping":        {ship},
			},
		}
		result, err := checkoutForm(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Errors) > 0 {
			t.Fatalf("shipping %q errors = %v", ship, result.Errors)
		}
		for i := len(objects.Created) - 1; i >= 0; i-- {
			if objects.Created[i].ClassKey == classOrder {
				return objects.Created[i]
			}
		}
		t.Fatal("no order created")
		return createdFake{}
	}
	// 2 x 0.5 kg = 1 kg -> grid step 900; total 4900 + 900 = 5800.
	created := order("post")
	if got := created.Data["shipping_method"]; got != "post" {
		t.Fatalf("shipping_method = %v", got)
	}
	if got := created.Data["shipping_price"]; got != "900" {
		t.Fatalf("shipping_price = %v, want 900", got)
	}
	if got := created.Data["price"]; got != "5800" {
		t.Fatalf("total with shipping = %v, want 5800", got)
	}
	if got := created.Data["billing_address"]; got != "Büro, Bahnhofstrasse 2, 8001 Zürich" {
		t.Fatalf("billing_address = %v", got)
	}
	if got := created.Data["payment"]; got != "invoice" {
		t.Fatalf("payment = %v", got)
	}
	if got := created.Data["payment_note"]; got != "Invoice for CHF 58.00" {
		t.Fatalf("payment_note = %v", got)
	}
	// Pickup is free.
	created = order("abholung")
	if got := created.Data["shipping_price"]; got != "0" {
		t.Fatalf("pickup shipping_price = %v, want 0", got)
	}
	if got := created.Data["price"]; got != "4900" {
		t.Fatalf("pickup total = %v, want 4900", got)
	}
	// Unknown method is a field error, no order.
	before := len(objects.Created)
	request := site.DocumentFormRequest{
		Objects: objects, RequestPath: "/shop/bestellung",
		Values: url.Values{
			"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"},
			"email": {"maria@example.test"}, "address": {"Zürich"}, "shipping": {"nope"},
		},
	}
	result, err := checkoutForm(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Errors["shipping"] == "" {
		t.Fatalf("missing shipping error: %v", result.Errors)
	}
	if len(objects.Created) != before {
		t.Fatal("unknown shipping method created an order")
	}
}

func TestRelatedProducts(t *testing.T) {
	mkProduct := func(id int64, key string) *site.Object {
		return &site.Object{
			ID: id, Key: key, Path: "/shop/" + key, ClassKey: classProduct,
			Data: map[string]any{"title": key, "price": "10.00"},
		}
	}
	order := func(id int64, products ...string) *site.Object {
		items := []any{}
		for _, p := range products {
			items = append(items, map[string]any{
				"type": "position",
				"data": map[string]any{"product": p, "quantity": "1", "unit_price": "1000", "price": "1000"},
			})
		}
		return &site.Object{
			ID: id, Key: "bestellung", Path: "/shop-bestellungen/bestellung", ClassKey: classOrder,
			Data: map[string]any{"status": "confirmed", "cart_items": items},
		}
	}
	a, b, cObj, d := mkProduct(1, "a"), mkProduct(2, "b"), mkProduct(3, "c"), mkProduct(4, "d")
	objects := &objectsFake{products: map[string]*site.Object{
		"/shop/a": a, "/shop/b": b, "/shop/c": cObj, "/shop/d": d,
		"/o1": order(11, "a", "b", "c"),
		"/o2": order(12, "a", "b"),
		"/o3": order(13, "a", "d"),
	}}
	related := relatedProducts(context.Background(), objects, "a")
	if len(related) != 3 {
		t.Fatalf("related = %+v, want 3", related)
	}
	if related[0].Object.Key != "b" {
		t.Fatalf("top related = %q, want b (count 2)", related[0].Object.Key)
	}
	if related[0].Price.Format != "CHF 10.00" {
		t.Fatalf("related price format = %q", related[0].Price.Format)
	}
	// Editorial related wins over statistics.
	a.Data["related"] = "d"
	related = relatedProducts(context.Background(), objects, "a")
	if len(related) != 1 || related[0].Object.Key != "d" {
		t.Fatalf("editorial related = %+v, want [d]", related)
	}
}

func TestCategoryIncludesTheCategoriesBelow(t *testing.T) {
	tree := []CategoryView{{ID: 4, Key: "gear", Children: []CategoryView{{ID: 5, Key: "packs"}}}, {ID: 6, Key: "trips"}}
	product := func(categories any) site.Object {
		return site.Object{Data: map[string]any{"categories": categories}}
	}
	relation := func(id any) []any { return []any{map[string]any{"type": "object", "id": id}} }
	for name, item := range map[string]struct {
		value       any
		gear, packs bool
	}{
		"relation": {relation(float64(5)), true, true}, "number": {relation(json.Number("4")), true, false},
		"other": {relation(int64(6)), false, false}, "key": {[]any{"packs"}, true, true},
		"text": {"trips, packs", true, true}, "empty": {nil, false, false}, "broken": {relation(nil), false, false},
	} {
		if got := objectHasCategory(product(item.value), categoryRefs(tree, "gear", false)); got != item.gear {
			t.Errorf("%s in gear = %v", name, got)
		}
		if got := objectHasCategory(product(item.value), categoryRefs(tree, "packs", false)); got != item.packs {
			t.Errorf("%s in packs = %v", name, got)
		}
	}
}

// The order button needs the address of the product, also of a variant.
func TestProductPageNamesTheProductForTheForm(t *testing.T) {
	objects := &objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}
	data, err := productPage(context.Background(), site.DocumentRequest{Objects: objects, Query: url.Values{"product": {" bohne-250g/ "}}})
	if err != nil || data["Slug"] != "bohne-250g" {
		t.Fatalf("slug = %v, %v", data["Slug"], err)
	}
}

func TestBillingAddressMustBeComplete(t *testing.T) {
	order := func(extra url.Values) map[string]string {
		values := url.Values{
			"product": {"bohne-250g"}, "quantity": {"1"}, "name": {"Maria"}, "email": {"maria@example.test"},
			"address_street": {"Musterweg"}, "address_zip": {"3011"}, "address_city": {"Bern"},
		}
		maps.Copy(values, extra)
		_, problems, err := parseCheckout(&objectsFake{products: map[string]*site.Object{"/shop/bohne-250g": testProduct()}}, values, nil)
		if err != nil {
			t.Fatal(err)
		}
		return problems
	}
	if problems := order(nil); len(problems) != 0 {
		t.Fatalf("without a billing address = %v", problems)
	}
	if problems := order(url.Values{"billing_street": {"Postgasse"}, "billing_zip": {"3000"}}); problems["billing_city"] == "" {
		t.Fatalf("without a city = %v", problems)
	}
	if problems := order(url.Values{"billing_name": {"Example Ltd"}}); problems["billing_street"] == "" {
		t.Fatalf("only a name = %v", problems)
	}
	if problems := order(url.Values{"billing_address": {"Postgasse 1, 3000 Bern"}}); len(problems) != 0 {
		t.Fatalf("one line = %v", problems)
	}
}
