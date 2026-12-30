package shop

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// hostFake keeps objects in memory and, like the host, calls the hooks
// inside every change. Methods the shop does not use are missing.
type hostFake struct {
	bundle.Host
	mu        sync.Mutex
	objects   []*bundle.Object
	published map[int64]bool
	drafts    map[int64]map[string]any // changes of published settings
	mails     []site.EmailMessage
}

type txFake struct{ pgx.Tx }

func (txFake) Rollback(context.Context) error { return nil }
func (txFake) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

type dbFake struct{ bundle.DB }

func (dbFake) Begin(context.Context) (pgx.Tx, error) { return txFake{}, nil }

func (h *hostFake) DB() bundle.DB { return dbFake{} }

func (h *hostFake) GetObject(_ context.Context, _ bundle.Access, id int64) (*bundle.Object, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, object := range h.objects {
		if object.ID == id {
			found := *object
			found.Data = maps.Clone(object.Data)
			return &found, nil
		}
	}
	return nil, bundle.ErrNotFound
}

func (h *hostFake) UpdateObject(ctx context.Context, _ bundle.Access, id int64, data map[string]any) error {
	h.mu.Lock()
	var changes []string
	path := ""
	for _, object := range h.objects {
		if object.ID == id {
			for key, value := range data {
				if key != "cart_items" && !reflect.DeepEqual(object.Data[key], value) {
					changes = append(changes, key)
				}
			}
			path = object.Path
			if object.ClassKey == classSettings && h.published[id] {
				h.drafts = map[int64]map[string]any{id: maps.Clone(data)}
				continue
			}
			object.Data = maps.Clone(data)
		}
	}
	h.mu.Unlock()
	return afterChange(ctx, tonkago.HookEvent{Kind: "object", Action: "update", ID: id, Path: path, Data: map[string]any{"changes": changes}})
}

func (h *hostFake) CreateObject(_ context.Context, _ bundle.Access, object bundle.NewObject) (bundle.CreatedObject, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	folder := map[int64]string{1: ordersFolder, 2: customersFolder, 3: voucherFolder, 4: returnsFolder, 5: reviewsFolder, 6: productsFolder, 7: ledgerFolder, 8: settingsFolder, 9: locationsFolder}[*object.ParentID]
	created := &bundle.Object{ID: int64(100 + len(h.objects)), Key: object.Key, Path: folder + "/" + object.Key, ClassKey: object.ClassKey, Data: maps.Clone(object.Data)}
	h.objects = append(h.objects, created)
	h.published[created.ID] = object.Published
	return bundle.CreatedObject{ID: created.ID}, nil
}

func (h *hostFake) PublishObject(ctx context.Context, _ bundle.Access, id int64) error {
	h.mu.Lock()
	path := ""
	for _, object := range h.objects {
		if object.ID == id {
			path = object.Path
			if draft := h.drafts[id]; draft != nil {
				object.Data = draft
			}
		}
	}
	h.published[id] = true
	h.mu.Unlock()
	return afterChange(ctx, tonkago.HookEvent{Kind: "object", Action: "publish", ID: id, Path: path})
}

func (h *hostFake) EnsureFolder(_ context.Context, _ bundle.Access, path string) (int64, error) {
	return map[string]int64{ordersFolder: 1, customersFolder: 2, voucherFolder: 3, returnsFolder: 4, reviewsFolder: 5, productsFolder: 6, ledgerFolder: 7, settingsFolder: 8, locationsFolder: 9}[path], nil
}

func (h *hostFake) SendMail(_ context.Context, message site.EmailMessage) (site.EmailReceipt, error) {
	h.mails = append(h.mails, message)
	return site.EmailReceipt{}, nil
}

func (h *hostFake) ClassDetail(context.Context, bundle.Access, int64) (*bundle.ClassDetail, error) {
	return nil, nil
}

// fakeClasses are numbered by their place in the list.
var fakeClasses = []string{classOrder, classProduct, classLedger, classVoucher, "shop_customer", "shop_return", "shop_review", "shop_settings"}

func (h *hostFake) Classes(context.Context) ([]bundle.ClassInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	keys := slices.Clone(fakeClasses)
	for _, object := range h.objects {
		if !slices.Contains(keys, object.ClassKey) {
			keys = append(keys, object.ClassKey)
		}
	}
	list := []bundle.ClassInfo{}
	for i, key := range keys {
		list = append(list, bundle.ClassInfo{ID: int64(i + 1), Key: key})
	}
	return list, nil
}

func (h *hostFake) EachObject(ctx context.Context, _ bundle.Access, query bundle.ObjectQuery, visit func(bundle.Object) bool) error {
	want := map[string]any{}
	_ = json.Unmarshal(query.Data, &want)
	classKey := ""
	if classes, _ := h.Classes(ctx); query.ClassID > 0 {
		classKey = classes[query.ClassID-1].Key
	}
	h.mu.Lock()
	objects := slices.Clone(h.objects)
	h.mu.Unlock()
	for _, object := range objects {
		match := query.Published == nil || h.published[object.ID] == *query.Published
		match = match && (classKey == "" || object.ClassKey == classKey) && (len(query.IDs) == 0 || slices.Contains(query.IDs, object.ID))
		for key, value := range want {
			match = match && object.Data[key] == value
		}
		if match {
			found := *object
			found.Data = maps.Clone(object.Data)
			// Like the core: a variant stores only its own values.
			for _, parent := range objects {
				if query.Inherited && object.ClassKey == classProduct && parent.Path == parentPath(object.Path) {
					found.Data = maps.Clone(parent.Data)
					maps.Copy(found.Data, object.Data)
				}
			}
			visit(found)
		}
	}
	return nil
}

// formHost gives the forms the same objects as the host.
type formHost struct{ h *hostFake }

func (f formHost) List(ctx context.Context, filter site.ObjectFilter) (site.ObjectPage, error) {
	want := map[string]string{}
	for _, field := range filter.Fields {
		want[field.Field] = field.Value
	}
	data, _ := json.Marshal(want)
	page, yes := site.ObjectPage{}, true
	err := f.h.EachObject(ctx, bundle.Access{}, bundle.ObjectQuery{Data: data, Published: &yes}, func(object bundle.Object) bool {
		if object.ClassKey == filter.ClassKey {
			page.Items = append(page.Items, site.Object{ID: object.ID, Key: object.Key, Path: object.Path, ClassKey: object.ClassKey, Data: object.Data})
		}
		return true
	})
	page.Total = int64(len(page.Items))
	return page, err
}
func (f formHost) ByID(ctx context.Context, id int64) (*site.Object, error) {
	object, err := f.h.GetObject(ctx, bundle.Access{}, id)
	if err != nil {
		return nil, nil
	}
	return &site.Object{ID: object.ID, Path: object.Path, Key: object.Key, ClassKey: object.ClassKey, Data: object.Data}, nil
}
func (f formHost) ByPath(ctx context.Context, path string) (*site.Object, error) {
	for _, object := range f.h.objects {
		if object.Path == path && f.h.published[object.ID] {
			return f.ByID(ctx, object.ID)
		}
	}
	return nil, nil
}
func (f formHost) Create(ctx context.Context, classKey, path string, data map[string]any, options ...site.CreateOption) (site.CreatedObject, error) {
	object := newCreatedFake(classKey, path, data, options)
	parent, err := f.EnsureFolder(ctx, object.Folder)
	if err != nil {
		return site.CreatedObject{}, err
	}
	created, err := f.h.CreateObject(ctx, bundle.Access{}, bundle.NewObject{ParentID: &parent, Key: object.Key, ClassKey: classKey, Data: data})
	return site.CreatedObject{ID: created.ID}, err
}
func (f formHost) EnsureFolder(ctx context.Context, path string) (int64, error) {
	return f.h.EnsureFolder(ctx, bundle.Access{}, path)
}
func (f formHost) Publish(context.Context, int64) error   { return nil }
func (f formHost) Unpublish(context.Context, int64) error { return nil }
func (f formHost) Update(ctx context.Context, id int64, data map[string]any) error {
	object, err := f.h.GetObject(ctx, bundle.Access{}, id)
	if err != nil {
		return err
	}
	merged := maps.Clone(object.Data)
	maps.Copy(merged, data)
	return f.Replace(ctx, id, merged)
}
func (f formHost) Replace(ctx context.Context, id int64, data map[string]any) error {
	return f.h.UpdateObject(ctx, bundle.Access{}, id, data)
}
func (f formHost) Delete(context.Context, int64) error { return nil }

type mailFake struct {
	sent []site.EmailMessage
	err  error
}

func (m *mailFake) Send(_ context.Context, message site.EmailMessage) (site.EmailReceipt, error) {
	m.sent = append(m.sent, message)
	return site.EmailReceipt{}, m.err
}

func newHost(t *testing.T) (*hostFake, *hostStore) {
	t.Helper()
	t.Setenv(cartEnv, "0123456789abcdef0123456789abcdef")
	t.Setenv(siteURLEnv, "https://shop.example.test")
	host := &hostFake{published: map[int64]bool{}}
	store := &hostStore{host: host, turn: make(chan struct{}, 1)}
	pages := []shopPage{}
	for i, template := range shopTemplates {
		pages = append(pages, shopPage{ID: int64(i + 1), Path: "/en/" + strconv.Itoa(i+1), Site: "", Language: "en", Template: template})
	}
	store.pages.pages, store.pages.until = pages, time.Now().Add(time.Hour)
	t.Cleanup(BindStore(store))
	recipients = recipientCounter{sent: map[string][]time.Time{}}
	return host, store
}

func (h *hostFake) add(folder, class string, published bool, data map[string]any) int64 {
	parent, _ := h.EnsureFolder(context.Background(), bundle.Access{}, folder)
	key, _ := data["key"].(string)
	delete(data, "key")
	if key == "" {
		key = "o" + strconv.Itoa(len(h.objects))
	}
	object, _ := h.CreateObject(context.Background(), bundle.Access{}, bundle.NewObject{ParentID: &parent, Key: key, ClassKey: class, Data: data})
	h.published[object.ID] = published
	return object.ID
}

func (h *hostFake) data(id int64) map[string]any {
	object, _ := h.GetObject(context.Background(), bundle.Access{}, id)
	return object.Data
}

func onlineOrder(h *hostFake, changes map[string]any) int64 {
	data := map[string]any{
		"price": "5000", "currency": "CHF", "status": "open", "payment": MethodTWINT, "payment_state": "pending", "email": "anna@example.test",
		"name": "Anna Beispiel", "language": "en", "number": "2026-00001", "stock_booked": true, "ordered_at": strconv.FormatInt(time.Now().Unix(), 10),
		"order_date": currentDay(),
		"cart_items": []any{map[string]any{"type": "position", "data": map[string]any{"product": "tasse", "title": "Tasse", "quantity": "2", "unit_price": "2500", "price": "5000"}}},
	}
	maps.Copy(data, changes)
	return h.add(ordersFolder, classOrder, false, data)
}

// gatewayFake is a payment service in memory.
type gatewayFake struct {
	mu       sync.Mutex
	payments map[string]*Payment
	started  []PaymentRequest
	fail     error
}

func (g *gatewayFake) Key() string       { return "fake" }
func (g *gatewayFake) Methods() []string { return []string{MethodTWINT} }
func (g *gatewayFake) Start(_ context.Context, request PaymentRequest) (Payment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.started = append(g.started, request)
	if g.fail != nil {
		return Payment{}, g.fail
	}
	id := "pay-" + request.IdempotencyID
	if g.payments[id] == nil {
		g.payments[id] = &Payment{ID: id, URL: "https://pay.example.test/" + id, State: PaymentPending, Amount: request.Amount, Currency: request.Currency}
	}
	return *g.payments[id], nil
}
func (g *gatewayFake) Payment(_ context.Context, id string) (Payment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if payment := g.payments[id]; payment != nil {
		return *payment, nil
	}
	return Payment{}, errors.New("unknown payment")
}
func (g *gatewayFake) Notification(r *http.Request) (string, error) {
	if r.Header.Get("Signature") != "good" {
		return "", errors.New("bad signature")
	}
	return r.URL.Query().Get("id"), nil
}

func useGateway(t *testing.T) *gatewayFake {
	t.Helper()
	gateway := &gatewayFake{payments: map[string]*Payment{}}
	previous := gateways.list
	gateways.list = nil
	t.Cleanup(func() { gateways.list = previous })
	if err := RegisterGateway(gateway); err != nil {
		t.Fatal(err)
	}
	if RegisterGateway(gateway) == nil {
		t.Fatal("a gateway was registered twice")
	}
	return gateway
}

func notify(id, signature string) int {
	request := httptest.NewRequest(http.MethodPost, "/b/shop/payments/fake?id="+url.QueryEscape(id), strings.NewReader("{}"))
	request.SetPathValue("gateway", "fake")
	request.Header.Set("Signature", signature)
	answer := httptest.NewRecorder()
	ServeNotification(answer, request)
	return answer.Code
}

func pay(id int64, token string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	ServePayment(answer, httptest.NewRequest(http.MethodGet, "/b/shop/pay"+orderQuery(id, token), nil))
	return answer
}

func TestOnlinePayment(t *testing.T) {
	host, _ := newHost(t)
	gateway := useGateway(t)
	id := onlineOrder(host, nil)
	token := orderToken(linkView, id, time.Now())

	if code := pay(id, orderToken(linkView, id+1, time.Now())).Code; code != http.StatusNotFound {
		t.Fatal("a foreign token opened a payment", code)
	}
	first := pay(id, token)
	if first.Code != http.StatusSeeOther || !strings.HasPrefix(first.Header().Get("Location"), "https://pay.example.test/") {
		t.Fatal(first.Code, first.Header())
	}
	if again := pay(id, token); again.Header().Get("Location") != first.Header().Get("Location") || len(gateway.started) != 1 {
		t.Fatal("a second click started another payment", gateway.started)
	}
	if request := gateway.started[0]; request.Amount != 5000 || request.Currency != "CHF" || !strings.HasPrefix(request.ReturnURL, "https://shop.example.test/en/") || request.NotifyURL != "https://shop.example.test/b/shop/payments/fake" {
		t.Fatalf("%+v", request)
	}
	ref := host.data(id)["payment_ref"].(string)
	if code := notify(ref, "bad"); code != http.StatusBadRequest {
		t.Fatal("an unsigned notification was accepted", code)
	}
	// A signed notification alone does not make an order paid.
	if code := notify(ref, "good"); code != http.StatusNoContent || host.data(id)["status"] != "open" {
		t.Fatal(code, host.data(id))
	}
	gateway.payments[ref].State = PaymentPaid
	if code := notify(ref, "good"); code != http.StatusNoContent || host.data(id)["status"] != "paid" || host.data(id)["payment_state"] != "paid" {
		t.Fatal(code, host.data(id))
	}
	if len(host.mails) != 1 || host.mails[0].Data["Status"] != "paid" {
		t.Fatalf("%+v", host.mails)
	}
	if target := pay(id, token).Header().Get("Location"); strings.HasPrefix(target, "https:") {
		t.Fatal("a paid order can be paid again", target)
	}
}

func TestPaymentThatDoesNotMatch(t *testing.T) {
	for name, test := range map[string]struct {
		order   map[string]any
		payment Payment
	}{
		"amount":    {nil, Payment{Amount: 1, Currency: "CHF"}},
		"currency":  {nil, Payment{Amount: 5000, Currency: "EUR"}},
		"cancelled": {map[string]any{"status": "cancelled"}, Payment{Amount: 5000, Currency: "CHF"}},
		"voucher":   {map[string]any{"voucher_amount": "1000"}, Payment{Amount: 5000, Currency: "CHF"}},
	} {
		t.Run(name, func(t *testing.T) {
			host, store := newHost(t)
			gateway := useGateway(t)
			order := map[string]any{"payment_gateway": "fake", "payment_ref": "p1", "payment_attempt": "1"}
			maps.Copy(order, test.order)
			id := onlineOrder(host, order)
			before := host.data(id)["status"]
			test.payment.ID, test.payment.State = "p1", PaymentPaid
			gateway.payments["p1"] = &test.payment
			if err := store.syncPayment(context.Background(), id); err != nil {
				t.Fatal(err)
			}
			if data := host.data(id); data["status"] != before || data["payment_state"] != "check" {
				t.Fatal(data)
			}
		})
	}
}

func TestPaymentFailsAndStartsAgain(t *testing.T) {
	host, _ := newHost(t)
	gateway := useGateway(t)
	id := onlineOrder(host, nil)
	token := orderToken(linkView, id, time.Now())
	gateway.fail = errors.New("down")
	if target := pay(id, token).Header().Get("Location"); !strings.HasSuffix(target, "&payment=error") || host.data(id)["payment_state"] != "failed" {
		t.Fatal(target, host.data(id))
	}
	gateway.fail = nil
	if target := pay(id, token).Header().Get("Location"); !strings.HasPrefix(target, "https://pay.") || host.data(id)["payment_attempt"] != "2" {
		t.Fatal(target, host.data(id))
	}
	// Many clicks at once still lead to one payment.
	other := onlineOrder(host, map[string]any{"number": "2026-00002"})
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() { pay(other, orderToken(linkView, other, time.Now())) })
	}
	group.Wait()
	if len(gateway.payments) != 2 {
		t.Fatal(gateway.payments)
	}
}

func TestHeldOrderNeedsConfirmationBeforePayment(t *testing.T) {
	host, _ := newHost(t)
	useGateway(t)
	id := onlineOrder(host, map[string]any{"payment_note": heldTermsNote + "x"})
	if target := pay(id, orderToken(linkView, id, time.Now())).Header().Get("Location"); strings.HasPrefix(target, "https:") {
		t.Fatal(target)
	}
	if target := pay(id, orderToken(linkConfirm, id, time.Now())).Header().Get("Location"); !strings.HasPrefix(target, "https:") {
		t.Fatal(target)
	}
}

func TestUnpaidOrdersAreCancelled(t *testing.T) {
	host, _ := newHost(t)
	gateway := useGateway(t)
	old := map[string]any{"ordered_at": strconv.FormatInt(time.Now().Add(-25*time.Hour).Unix(), 10)}
	voucher := host.add(voucherFolder, classVoucher, false, map[string]any{"code": "ABCD-EFGH", "balance": "0", "amount": "1000", "currency": "CHF", "active": true})
	unpaid := onlineOrder(host, map[string]any{"ordered_at": old["ordered_at"], "voucher_code": "ABCD-EFGH", "voucher_amount": "1000"})
	fresh := onlineOrder(host, nil)
	invoice := onlineOrder(host, map[string]any{"ordered_at": old["ordered_at"], "payment": "invoice", "payment_state": ""})
	paid := onlineOrder(host, map[string]any{"ordered_at": old["ordered_at"], "payment_gateway": "fake", "payment_ref": "p9"})
	gateway.payments["p9"] = &Payment{ID: "p9", State: PaymentPaid, Amount: 5000, Currency: "CHF"}
	for range 2 {
		if err := CancelUnpaid(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	got := []any{host.data(unpaid)["status"], host.data(fresh)["status"], host.data(invoice)["status"], host.data(paid)["status"], host.data(voucher)["balance"]}
	if !slices.Equal(got, []any{"cancelled", "open", "open", "paid", "1000"}) {
		t.Fatal(got)
	}
}

func TestVoucherPaysOnlyItsBalance(t *testing.T) {
	host, _ := newHost(t)
	id := host.add(voucherFolder, classVoucher, false, map[string]any{"code": "ABCD-EFGH", "balance": "3000", "amount": "3000", "currency": "CHF", "active": true})
	objects, ctx := formHost{host}, context.Background()
	var mu sync.Mutex
	var group sync.WaitGroup
	total := int64(0)
	for range 10 {
		group.Go(func() {
			_, amount, _, err := spendVoucher(ctx, objects, "abcd efgh", "CHF", 2000)
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			total += amount
			mu.Unlock()
		})
	}
	group.Wait()
	if total != 3000 || host.data(id)["balance"] != "0" {
		t.Fatal(total, host.data(id))
	}
	for _, change := range []map[string]any{{"active": false}, {"currency": "EUR"}, {"valid_to": "2020-01-01"}, {"balance": "-5"}} {
		data := map[string]any{"code": "WXYZ", "balance": "3000", "currency": "CHF", "active": true}
		maps.Copy(data, change)
		host.add(voucherFolder, classVoucher, false, data)
	}
	if voucher, _, _ := usableVoucher(ctx, objects, "WXYZ", "CHF"); voucher != nil {
		t.Fatal(voucher)
	}
	if voucher, _, _ := usableVoucher(ctx, objects, " -- ", "CHF"); voucher != nil {
		t.Fatal(voucher)
	}
}

func TestBoughtVouchers(t *testing.T) {
	host, _ := newHost(t)
	id := onlineOrder(host, map[string]any{"cart_items": []any{map[string]any{"data": map[string]any{"product": "gutschein", "title": "Gutschein", "quantity": "2", "unit_price": "2500", "price": "5000", "product_type": typeVoucher}}}})
	set := func(status string) {
		data := host.data(id)
		data["status"] = status
		if err := host.UpdateObject(context.Background(), bundle.Access{}, id, data); err != nil {
			t.Fatal(err)
		}
	}
	vouchers := func() (all, active int) {
		for _, object := range host.objects {
			if object.ClassKey == classVoucher {
				all++
				if object.Data["active"] == true {
					active++
				}
				if object.Data["balance"] != "2500" || len(object.Data["code"].(string)) != 19 || strings.Contains(object.Key, object.Data["code"].(string)) {
					t.Fatal(object)
				}
			}
		}
		return all, active
	}
	set("confirmed")
	if all, _ := vouchers(); all != 0 {
		t.Fatal("vouchers before the payment", all)
	}
	set("paid")
	set("shipped")
	if all, active := vouchers(); all != 2 || active != 2 {
		t.Fatal(all, active)
	}
	if codes := host.mails[0].Data["Vouchers"].([]IssuedVoucher); len(codes) != 2 {
		t.Fatal(codes)
	}
	set("refunded")
	if all, active := vouchers(); all != 2 || active != 0 {
		t.Fatal(all, active)
	}
}

func accountRequest(host *hostFake, mails site.EmailSender, flows map[string]site.FlowObject, values url.Values) site.DocumentFormRequest {
	return site.DocumentFormRequest{Objects: formHost{host}, Email: mails, Flows: flows, Values: values, RequestPath: "/en/account", Language: "en"}
}

func TestSignInByMail(t *testing.T) {
	host, _ := newHost(t)
	mails, ctx := &mailFake{}, context.Background()
	known := host.add(customersFolder, classCustomer, false, map[string]any{"email": "anna@example.test", "name": "Anna"})
	answers := map[string]bool{}
	for _, email := range []string{"anna@example.test", "nobody@example.test"} {
		result, err := accountForm(ctx, accountRequest(host, mails, nil, url.Values{"action": {"link"}, "email": {email}}))
		if err != nil || len(result.Errors) > 0 {
			t.Fatal(result, err)
		}
		answers[result.Flash+result.Redirect] = true
	}
	if len(answers) != 1 || len(mails.sent) != 2 {
		t.Fatal("the answer tells who is a customer", answers)
	}
	login := func(i int, change func(url.Values)) site.FormResult {
		link, err := url.Parse(mails.sent[i].Data["LoginLink"].(string))
		if err != nil {
			t.Fatal(err)
		}
		values := link.Query()
		values.Set("action", "login")
		if change != nil {
			change(values)
		}
		result, err := accountForm(ctx, accountRequest(host, mails, nil, values))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	other, _ := url.Parse(mails.sent[1].Data["LoginLink"].(string))
	for name, change := range map[string]func(url.Values){
		"other address": func(v url.Values) { v.Set("login", other.Query().Get("login")) },
		"other time":    func(v url.Values) { v.Set("issued", strconv.FormatInt(time.Now().Unix()+5, 10)) },
		"no token":      func(v url.Values) { v.Del("token") },
	} {
		if result := login(0, change); len(result.Flows) > 0 {
			t.Fatal(name, result)
		}
	}
	if result := login(0, nil); result.Flows[accountFlow] != known {
		t.Fatal(result)
	}
	if result := login(0, nil); len(result.Flows) > 0 {
		t.Fatal("the link worked twice")
	}
	if result := login(1, nil); result.Flows[accountFlow] == 0 || result.Flows[accountFlow] == known {
		t.Fatal(result)
	}
	old := time.Now().Add(-loginLifetime - time.Minute).Unix()
	if _, ok := parseLogin(url.Values{"login": {"YUBiLmNo"}, "issued": {strconv.FormatInt(old, 10)}, "token": {loginToken("a@b.ch", old)}}); ok {
		t.Fatal("an old link works")
	}
	// Only a customer record can be an account.
	for path, data := range map[string]map[string]any{
		"/shop-bestellungen/x": {"email": "a@b.ch"}, customersFolder + "/x": {"email": "a@b.ch", "login_blocked": true},
	} {
		if accountOf(map[string]site.FlowObject{accountFlow: {ID: 1, Path: path, Data: data}}) != nil {
			t.Fatal(path)
		}
	}
}

func TestReturns(t *testing.T) {
	host, _ := newHost(t)
	ctx := context.Background()
	id := onlineOrder(host, map[string]any{"status": "shipped", "payment": "invoice", "payment_state": ""})
	ask := func(token, quantity string) site.FormResult {
		values := url.Values{"action": {"return"}, "order": {strconv.FormatInt(id, 10)}, "token": {token}, "return_0": {quantity}, "reason": {"too big"}}
		result, err := confirmForm(ctx, accountRequest(host, nil, nil, values))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if result := ask(orderToken(linkView, id, time.Now()), "1"); len(result.Errors) == 0 {
		t.Fatal("the link of the browser asked for a return")
	}
	token := orderToken(linkConfirm, id, time.Now())
	if result := ask(token, "0"); len(result.Errors) == 0 {
		t.Fatal("an empty return")
	}
	if result := ask(token, "99"); len(result.Errors) > 0 || result.Redirect == "" {
		t.Fatal(result)
	}
	if result := ask(token, "1"); len(result.Errors) == 0 {
		t.Fatal("a second return")
	}
	back := host.objects[len(host.objects)-1]
	if back.ClassKey != classReturn || back.Data["items"] != "2 × Tasse" || len(host.mails) != 1 {
		t.Fatal(back, host.mails)
	}
	data := maps.Clone(back.Data)
	data["status"], data["message"] = "approved", "Send it to us."
	if err := host.UpdateObject(ctx, bundle.Access{}, back.ID, data); err != nil {
		t.Fatal(err)
	}
	if len(host.mails) != 2 || host.mails[1].Data["Message"] != "Send it to us." || host.mails[1].Recipients[0] != "anna@example.test" {
		t.Fatal(host.mails)
	}
	old := onlineOrder(host, map[string]any{"status": "shipped", "order_date": "2020-01-01"})
	if len(returnItems(host.data(old))) > 0 || len(returnItems(map[string]any{"status": "open"})) > 0 {
		t.Fatal("a return after the period")
	}
}

func TestReviews(t *testing.T) {
	host, _ := newHost(t)
	host.add(productsFolder, classProduct, true, map[string]any{"key": "tasse", "title": "Tasse"})
	customer := host.add(customersFolder, classCustomer, false, map[string]any{"email": "anna@example.test", "name": "Anna Beispiel"})
	flows := map[string]site.FlowObject{accountFlow: {ID: customer, Path: customersFolder + "/x", Data: host.data(customer)}}
	write := func(flows map[string]site.FlowObject, rating string) site.FormResult {
		result, err := addForm(context.Background(), accountRequest(host, nil, flows, url.Values{"action": {"review"}, "product": {"tasse"}, "rating": {rating}, "text": {"Nice"}}))
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	reviews := func() (count int, last *bundle.Object) {
		for _, object := range host.objects {
			if object.ClassKey == classReview {
				count, last = count+1, object
			}
		}
		return count, last
	}
	write(nil, "5")
	if result := write(flows, "5"); len(result.Errors) == 0 {
		t.Fatal("a review without an order")
	}
	order := onlineOrder(host, map[string]any{"status": "paid"})
	if result := write(flows, "6"); len(result.Errors) == 0 {
		t.Fatal("six stars")
	}
	write(flows, "4")
	write(flows, "1")
	count, review := reviews()
	if count != 1 || review.Data["name"] != "Anna B." || review.Data["rating"] != "4" || order == 0 {
		t.Fatal(count, review)
	}
	if list, _ := productReviews(context.Background(), formHost{host}, "tasse"); len(list) > 0 {
		t.Fatal("a review appears before the check")
	}
	host.published[review.ID] = true
	if list, rating := productReviews(context.Background(), formHost{host}, "tasse"); len(list) != 1 || rating.Average != "4.0" {
		t.Fatal(list, rating)
	}
}

func TestCheckoutWithVoucherAndAccount(t *testing.T) {
	host, _ := newHost(t)
	ctx, mails := context.Background(), &mailFake{}
	host.add(productsFolder, classProduct, true, map[string]any{"key": "tasse", "title": "Tasse", "price": "2500", "currency": "CHF"})
	voucher := host.add(voucherFolder, classVoucher, false, map[string]any{"code": "ABCD-EFGH", "balance": "4000", "amount": "4000", "currency": "CHF", "active": true})
	customer := host.add(customersFolder, classCustomer, false, map[string]any{"email": "anna@example.test", "name": "Anna", "group": "club"})
	host.add("/x", "shop_discount", true, map[string]any{"kind": "period", "percent": int64(20), "active": true, "target": "group", "group": "club"})
	flows := map[string]site.FlowObject{accountFlow: {ID: customer, Path: customersFolder + "/x", Data: host.data(customer)}}
	order := func(flows map[string]site.FlowObject, values url.Values) (site.FormResult, map[string]any) {
		form := url.Values{"product": {"tasse"}, "quantity": {"1"}, "name": {"Anna"}, "email": {"anna@example.test"}, "address": {"Weg 1, 8000 Zürich"}}
		maps.Copy(form, values)
		before := len(host.objects)
		result, err := checkoutForm(ctx, accountRequest(host, mails, flows, form))
		if err != nil {
			t.Fatal(err)
		}
		for _, object := range host.objects[before:] {
			if object.ClassKey == classOrder {
				return result, host.data(object.ID)
			}
		}
		return result, nil
	}
	if result, stored := order(nil, url.Values{"voucher": {"NOPE"}}); stored != nil || result.Errors["voucher"] == "" {
		t.Fatal(result)
	}
	// A guest who types the address of a customer has to confirm.
	_, stored := order(nil, nil)
	if stored["status"] != "open" || !strings.HasPrefix(stored["payment_note"].(string), heldTermsNote) {
		t.Fatal(stored)
	}
	_, stored = order(flows, url.Values{"voucher": {"abcdefgh"}})
	if stored["price"] != "2000" || stored["status"] != "paid" || stored["voucher_amount"] != "2000" || host.data(voucher)["balance"] != "2000" {
		t.Fatal(stored, host.data(voucher))
	}
	if mail := mails.sent[len(mails.sent)-1].Data; mail["ConfirmLink"] != "" || mail["OrderLink"] == "" {
		t.Fatal(mail)
	}
	// An account does not cover another address.
	if _, stored = order(flows, url.Values{"email": {"other@example.test"}}); stored["price"] != "2500" || stored["status"] != "open" {
		t.Fatal(stored)
	}
}

// The order is stored before its mail goes out. A visitor who saw an error
// page would order again.
func TestCheckoutWithoutMail(t *testing.T) {
	for name, mails := range map[string]site.EmailSender{"server down": &mailFake{err: errors.New("no connection")}, "no mail": nil} {
		t.Run(name, func(t *testing.T) {
			host, _ := newHost(t)
			ctx := context.Background()
			host.add(productsFolder, classProduct, true, map[string]any{"key": "tasse", "title": "Tasse", "price": "2500", "currency": "CHF"})
			host.add(voucherFolder, classVoucher, false, map[string]any{"code": "ABCD-EFGH", "balance": "4000", "amount": "4000", "currency": "CHF", "active": true})
			before := len(host.objects)
			result, err := checkoutForm(ctx, accountRequest(host, mails, nil, url.Values{
				"product": {"tasse"}, "quantity": {"1"}, "name": {"Anna"}, "email": {"anna@example.test"}, "address": {"Weg 1, 8000 Zürich"}, "voucher": {"abcdefgh"},
			}))
			if err != nil || len(result.Errors) > 0 {
				t.Fatal(result, err)
			}
			orders := 0
			for _, object := range host.objects[before:] {
				if object.ClassKey == classOrder {
					orders++
					if host.data(object.ID)["status"] != "paid" {
						t.Error("the voucher did not pay the order", host.data(object.ID))
					}
				}
			}
			target, err := url.Parse(result.Redirect)
			if err != nil || orders != 1 || target.Query().Get("mail") != "failed" || strings.Contains(result.Flash, "on its way") {
				t.Fatal(orders, result)
			}
			page, err := confirmPage(ctx, site.DocumentRequest{Objects: formHost{host}, Query: target.Query(), Language: "en"})
			if err != nil || page["Valid"] != true || page["MailFailed"] != true || page["CanConfirm"] != false {
				t.Fatal(page, err)
			}
		})
	}
}

func TestSignInWithoutMail(t *testing.T) {
	host, _ := newHost(t)
	result, err := sendLogin(context.Background(), accountRequest(host, &mailFake{err: errors.New("no connection")}, nil, url.Values{"email": {"anna@example.test"}}))
	if err != nil || result.Errors["email"] == "" || result.Redirect != "" {
		t.Fatal(result, err)
	}
}
