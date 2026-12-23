package shop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// Gateway connects a payment service for cards, TWINT and similar methods.
// A project registers it before the start:
//
//	shop.RegisterGateway(mygateway.New(os.Getenv("MY_API_KEY")))
//
// The visitor pays on a page of the service. The shop never sees card data
// and never trusts the browser or the content of a notification: it asks
// the service with Payment and compares amount and currency.
type Gateway interface {
	// Key names the gateway in orders and in the address of its
	// notifications: lower-case letters, digits and "-".
	Key() string
	// Methods are the keys of the payment methods it offers: MethodCard,
	// MethodTWINT or its own, such as "ideal" or "paypal".
	Methods() []string
	// Start creates a payment and returns its id and the address of the
	// payment page.
	Start(ctx context.Context, request PaymentRequest) (Payment, error)
	// Payment reads the current state from the service.
	Payment(ctx context.Context, id string) (Payment, error)
	// Notification checks the signature of a call to
	// /b/shop/payments/<key> and returns the id of the payment it is about.
	Notification(r *http.Request) (id string, err error)
}

// GatewayLabels is optional: it names the own methods of a gateway where the
// operator has not entered a label.
type GatewayLabels interface {
	MethodLabel(method string) string
}

// Payment methods the shop knows by name. They need a gateway as well.
const (
	MethodCard  = "card"
	MethodTWINT = "twint"
)

// PaymentRequest describes what the customer has to pay.
type PaymentRequest struct {
	OrderID       int64
	Number        string // order number for the statement of the customer
	Method        string
	Amount        int64 // minor units
	Currency      string
	Name, Email   string
	Country       string // delivery country (ISO alpha-2), empty when unknown
	Language      string
	ReturnURL     string // page of the order, after success and after a stop
	NotifyURL     string // address for notifications of the service
	Attempt       int    // counts the payments of one order, from 1
	IdempotencyID string // the same for every call of one attempt
}

// Payment is the state of a payment at the service.
type Payment struct {
	ID       string
	URL      string // payment page, https
	State    PaymentState
	Amount   int64 // minor units
	Currency string
}

// PaymentState of an order and at the service.
type PaymentState string

const (
	PaymentPending PaymentState = "pending"
	PaymentPaid    PaymentState = "paid"
	PaymentFailed  PaymentState = "failed"
	// paymentCheck marks a payment the operator has to look at: another
	// amount, or money for a cancelled order.
	paymentCheck PaymentState = "check"
)

const (
	gatewayTimeout = 10 * time.Second
	maxAttempts    = 20

	paymentHoursEnv     = "TONKAGO_SHOP_PAYMENT_HOURS"
	defaultPaymentHours = 24
	maxPaymentHours     = 30 * 24
)

// paymentDeadline is how long an unpaid order holds its pieces. Bank debits
// and transfers need days.
func paymentDeadline() time.Duration {
	hours, err := strconv.Atoi(strings.TrimSpace(os.Getenv(paymentHoursEnv)))
	if err != nil || hours < 1 || hours > maxPaymentHours {
		hours = defaultPaymentHours
	}
	return time.Duration(hours) * time.Hour
}

var gateways struct {
	sync.RWMutex
	list []Gateway
}

// RegisterGateway adds a payment service. The first gateway that offers a
// method handles it.
func RegisterGateway(gateway Gateway) error {
	key := gateway.Key()
	if !validKey(key) {
		return fmt.Errorf("shop: payment gateway key %q needs lower-case letters, digits or -", key)
	}
	for _, method := range gateway.Methods() {
		if !isOnline(method) {
			return fmt.Errorf("shop: payment gateway %q cannot offer the method %q", key, method)
		}
	}
	gateways.Lock()
	defer gateways.Unlock()
	if slices.ContainsFunc(gateways.list, func(known Gateway) bool { return known.Key() == key }) {
		return fmt.Errorf("shop: payment gateway %q is registered twice", key)
	}
	gateways.list = append(gateways.list, gateway)
	return nil
}

func validKey(key string) bool {
	return key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

func gatewayByKey(key string) Gateway {
	return findGateway(func(gateway Gateway) bool { return gateway.Key() == key })
}

func gatewayForMethod(method string) Gateway {
	return findGateway(func(gateway Gateway) bool { return slices.Contains(gateway.Methods(), method) })
}

func findGateway(match func(Gateway) bool) Gateway {
	gateways.RLock()
	defer gateways.RUnlock()
	for _, gateway := range gateways.list {
		if match(gateway) {
			return gateway
		}
	}
	return nil
}

// onlineProvider is a method that a gateway carries out.
type onlineProvider struct{ key, label string }

func (p onlineProvider) Key() string   { return p.key }
func (p onlineProvider) Label() string { return p.label }
func (p onlineProvider) Charge(amount Price) (string, error) {
	return fmt.Sprintf("Online payment of %s", amount.String()), nil
}

// isOnline is true for every method the shop does not carry out itself. It
// does not depend on the registered gateways: an order stays an online order
// when its service is removed.
func isOnline(method string) bool {
	provider, builtIn := paymentProviders[method]
	if !builtIn {
		return validKey(method)
	}
	_, online := provider.(onlineProvider)
	return online
}

func methodLabel(gateway Gateway, method string) string {
	if provider, ok := paymentProviders[method]; ok {
		return provider.Label()
	}
	if labels, ok := gateway.(GatewayLabels); ok {
		if label := strings.TrimSpace(labels.MethodLabel(method)); label != "" {
			return label
		}
	}
	return method
}

// GatewayMethod is an online method that a registered gateway carries out.
type GatewayMethod struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// GatewayMethods lists the online methods that work, for the admin page and
// the select list of the payment methods.
func GatewayMethods() []GatewayMethod {
	gateways.RLock()
	defer gateways.RUnlock()
	methods := []GatewayMethod{}
	for _, gateway := range gateways.list {
		for _, method := range gateway.Methods() {
			if !slices.ContainsFunc(methods, func(known GatewayMethod) bool { return known.Key == method }) {
				methods = append(methods, GatewayMethod{Key: method, Label: methodLabel(gateway, method)})
			}
		}
	}
	return methods
}

// amountDue is what an order still costs: its total without vouchers.
func amountDue(data map[string]any) (amount int64, currency string) {
	total, _ := wholeField(data, "price")
	voucher, _ := wholeField(data, "voucher_amount")
	return max(total-voucher, 0), stringField(data, "currency", defaultShopCurrency())
}

func paymentState(data map[string]any) PaymentState {
	return PaymentState(stringField(data, "payment_state", ""))
}

// payable reports whether the customer can start a payment now.
func payable(data map[string]any) bool {
	if !isOnline(stringField(data, "payment", "")) || !slices.Contains([]string{"open", "requested", "confirmed"}, stringField(data, "status", "open")) {
		return false
	}
	amount, _ := amountDue(data)
	return amount > 0 && slices.Contains([]PaymentState{"", PaymentPending, PaymentFailed}, paymentState(data))
}

var errNotPayable = errors.New("shop: the order cannot be paid online")

// startPayment returns the address of the payment page. An open payment is
// used again, so a reload never charges twice. The service is never called
// under a lock: a slow one must not hold up other orders.
func (s *hostStore) startPayment(ctx context.Context, orderID int64) (string, error) {
	order, err := s.Object(ctx, orderID)
	if err != nil {
		return "", err
	}
	if order == nil || order.ClassKey != classOrder || !payable(order.Data) {
		return "", errNotPayable
	}
	if stringField(order.Data, "payment_ref", "") != "" && paymentState(order.Data) == PaymentPending {
		payment, err := s.readPayment(ctx, order)
		switch {
		case err != nil:
			return "", err
		case payment.State == PaymentPending && httpsURL(payment.URL):
			return payment.URL, nil
		case payment.State == PaymentPending:
			// Two open payments could both be paid.
			return "", fmt.Errorf("shop: payment %q is still open but has no payment page", payment.ID)
		case payment.State != PaymentFailed:
			return "", errNotPayable
		}
	}
	method := stringField(order.Data, "payment", "")
	gateway := gatewayForMethod(method)
	if gateway == nil {
		return "", errNotPayable
	}
	language, siteKey := stringField(order.Data, "language", "en"), stringField(order.Data, "site_key", "")
	back := absoluteLink(ctx, templateConfirm, siteKey, language, "")
	if back == "" {
		return "", errors.New("shop: the order page is missing, use Shop > Setup")
	}
	attempt, err := s.nextAttempt(ctx, orderID, gateway.Key())
	if err != nil {
		return "", err
	}
	amount, currency := amountDue(order.Data)
	callCtx, cancel := context.WithTimeout(ctx, gatewayTimeout)
	defer cancel()
	payment, err := gateway.Start(callCtx, PaymentRequest{
		OrderID: order.ID, Number: stringField(order.Data, "number", strconv.FormatInt(order.ID, 10)),
		Method: method, Amount: amount, Currency: currency,
		Name: stringField(order.Data, "name", ""), Email: stringField(order.Data, "email", ""), Language: language,
		Country:   cmp.Or(stringField(order.Data, "address_country", ""), stringField(order.Data, "country", "")),
		ReturnURL: back + orderQuery(order.ID, orderToken(linkView, order.ID, time.Now())),
		NotifyURL: siteOrigin(back) + "/b/shop/payments/" + gateway.Key(),
		Attempt:   int(attempt), IdempotencyID: fmt.Sprintf("shop-%d-%d", order.ID, attempt),
	})
	if err == nil && (payment.ID == "" || !httpsURL(payment.URL)) {
		err = errors.New("no payment page")
	}
	if err != nil {
		err = fmt.Errorf("shop: start %s payment: %w", gateway.Key(), err)
	}
	return payment.URL, errors.Join(err, s.storeAttempt(context.WithoutCancel(ctx), orderID, attempt, payment.ID, err == nil))
}

// nextAttempt reserves the number of a new payment. Two clicks at once get
// the same number and so the same payment at the service.
func (s *hostStore) nextAttempt(ctx context.Context, orderID int64, gateway string) (attempt int64, err error) {
	err = withOrder(ctx, nil, orderID, func(ctx context.Context, order *site.Object) error {
		attempt, _ = wholeField(order.Data, "payment_attempt")
		pending := paymentState(order.Data) == PaymentPending
		if !payable(order.Data) || attempt >= maxAttempts || pending && stringField(order.Data, "payment_ref", "") != "" {
			return errNotPayable
		}
		if pending && attempt > 0 {
			return nil
		}
		attempt++
		return s.changeOrder(ctx, order, map[string]any{
			"payment_gateway": gateway, "payment_ref": "", "payment_state": string(PaymentPending), "payment_attempt": strconv.FormatInt(attempt, 10),
		})
	})
	return attempt, err
}

// storeAttempt keeps the id of the started payment. Without it the address
// of the payment page is not given out, so nobody can pay unseen.
func (s *hostStore) storeAttempt(ctx context.Context, orderID, attempt int64, id string, started bool) error {
	return withOrder(ctx, nil, orderID, func(ctx context.Context, order *site.Object) error {
		current, _ := wholeField(order.Data, "payment_attempt")
		known := stringField(order.Data, "payment_ref", "")
		switch {
		case started && current == attempt && known == id:
			return nil
		case started && (current != attempt || known != "" || paymentState(order.Data) != PaymentPending):
			return errNotPayable
		case started:
			return s.changeOrder(ctx, order, map[string]any{"payment_ref": id})
		case current == attempt && known == "":
			return s.changeOrder(ctx, order, map[string]any{"payment_state": string(PaymentFailed)})
		}
		return nil
	})
}

// syncPayment asks the service for the state of an order and stores it.
func (s *hostStore) syncPayment(ctx context.Context, orderID int64) error {
	order, err := s.Object(ctx, orderID)
	if err != nil || order == nil || order.ClassKey != classOrder {
		return err
	}
	_, err = s.readPayment(ctx, order)
	return err
}

func (s *hostStore) readPayment(ctx context.Context, order *site.Object) (Payment, error) {
	id, state := stringField(order.Data, "payment_ref", ""), paymentState(order.Data)
	if id == "" || state == PaymentPaid || state == paymentCheck {
		return Payment{ID: id, State: state}, nil
	}
	gateway := gatewayByKey(stringField(order.Data, "payment_gateway", ""))
	if gateway == nil {
		return Payment{}, errNotPayable
	}
	callCtx, cancel := context.WithTimeout(ctx, gatewayTimeout)
	defer cancel()
	payment, err := gateway.Payment(callCtx, id)
	if err != nil {
		return Payment{}, fmt.Errorf("shop: read %s payment: %w", gateway.Key(), err)
	}
	if payment.ID != id || !slices.Contains([]PaymentState{PaymentPending, PaymentPaid, PaymentFailed}, payment.State) {
		return Payment{}, fmt.Errorf("shop: gateway %s returned the payment %q with the state %q for %q", gateway.Key(), payment.ID, payment.State, id)
	}
	if payment.State == state {
		return payment, nil
	}
	return payment, withOrder(ctx, nil, order.ID, func(ctx context.Context, order *site.Object) error {
		if now := paymentState(order.Data); stringField(order.Data, "payment_ref", "") != id || now == PaymentPaid || now == paymentCheck {
			return nil
		}
		return s.changeOrder(ctx, order, paymentChanges(ctx, order, payment))
	})
}

// paymentChanges compares a payment with the stored order.
func paymentChanges(ctx context.Context, order *site.Object, payment Payment) map[string]any {
	changes := map[string]any{"payment_state": string(payment.State)}
	if payment.State != PaymentPaid {
		return changes
	}
	amount, currency := amountDue(order.Data)
	status := stringField(order.Data, "status", "open")
	switch {
	case payment.Amount != amount || !strings.EqualFold(payment.Currency, currency):
		changes["payment_state"] = string(paymentCheck)
		slog.ErrorContext(ctx, "shop: a payment does not match its order", "order", order.ID, "amount", payment.Amount, "currency", payment.Currency)
	case status == "open" || status == "requested" || status == "confirmed":
		changes["status"], changes["paid_date"] = "paid", currentDay()
	case status == "paid" || status == "shipped":
		changes["paid_date"] = currentDay()
	default:
		changes["payment_state"] = string(paymentCheck)
		slog.ErrorContext(ctx, "shop: a cancelled order was paid, refund it at the payment service", "order", order.ID)
	}
	return changes
}

// cancelUnpaid cancels orders whose online payment never came, so their
// pieces can be sold again.
func (s *hostStore) cancelUnpaid(ctx context.Context) error {
	var failed error
	for _, state := range []PaymentState{PaymentPending, PaymentFailed} {
		orders, err := s.Find(ctx, classOrder, "payment_state", string(state))
		failed = errors.Join(failed, err)
		for _, order := range orders {
			if payable(order.Data) && orderAge(order.Data) > paymentDeadline() {
				failed = errors.Join(failed, s.cancelOrder(ctx, &order))
			}
		}
	}
	return failed
}

func (s *hostStore) cancelOrder(ctx context.Context, order *site.Object) error {
	if stringField(order.Data, "payment_ref", "") != "" {
		// The service has the last word.
		if _, err := s.readPayment(ctx, order); err != nil {
			return err
		}
	}
	return withOrder(ctx, nil, order.ID, func(ctx context.Context, order *site.Object) error {
		if !payable(order.Data) {
			return nil
		}
		return s.changeOrder(ctx, order, map[string]any{"status": "cancelled"})
	})
}

// syncs keeps the order page from asking the service on every reload.
var syncs = struct {
	sync.Mutex
	last map[int64]time.Time
}{last: map[int64]time.Time{}}

func maySync(orderID int64) bool {
	syncs.Lock()
	defer syncs.Unlock()
	now := time.Now()
	for id, at := range syncs.last {
		if now.Sub(at) > 3*time.Second {
			delete(syncs.last, id)
		}
	}
	if _, recent := syncs.last[orderID]; recent {
		return false
	}
	syncs.last[orderID] = now
	return true
}

func orderAge(data map[string]any) time.Duration {
	seconds, ok := wholeField(data, "ordered_at")
	if !ok {
		return 0
	}
	return time.Since(time.Unix(seconds, 0))
}

// CancelUnpaid is the hourly job of the bundle.
func CancelUnpaid(ctx context.Context) error {
	if store, ok := currentStore().(*hostStore); ok {
		return store.cancelUnpaid(ctx)
	}
	return nil
}

func httpsURL(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

func siteOrigin(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

// mayPay accepts every link of an order, but an order with terms of a
// customer only after the customer has confirmed.
func mayPay(order *site.Object, confirm bool) bool {
	return payable(order.Data) && (confirm || !viewOrder(order, "en").Held)
}

// ServePayment sends the visitor of a signed order link to the payment
// page: GET /b/shop/pay?order=…&token=…
func ServePayment(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex")
	store, ok := currentStore().(*hostStore)
	if !ok {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	order, token, confirm, err := orderForLink(ctx, nil, r.URL.Query())
	if err != nil || order == nil {
		http.NotFound(w, r)
		return
	}
	back := linksFor(ctx, stringField(order.Data, "site_key", ""), stringField(order.Data, "language", "en")).Confirm + orderQuery(order.ID, token)
	if !mayPay(order, confirm) {
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	address, err := store.startPayment(ctx, order.ID)
	if err != nil {
		if !errors.Is(err, errNotPayable) {
			slog.ErrorContext(ctx, "shop: the payment did not start", "order", order.ID, "error", err)
		}
		http.Redirect(w, r, back+"&payment=error", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, address, http.StatusSeeOther)
}

// ServeNotification handles POST /b/shop/payments/{gateway}. An error makes
// the service call again.
func ServeNotification(w http.ResponseWriter, r *http.Request) {
	store, ok := currentStore().(*hostStore)
	gateway := gatewayByKey(r.PathValue("gateway"))
	if !ok || gateway == nil {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	id, err := gateway.Notification(r)
	if err != nil || id == "" {
		slog.WarnContext(r.Context(), "shop: a payment notification was refused", "gateway", gateway.Key(), "error", err)
		http.Error(w, "invalid notification", http.StatusBadRequest)
		return
	}
	orders, err := store.Find(r.Context(), classOrder, "payment_ref", id)
	for _, order := range orders {
		if stringField(order.Data, "payment_gateway", "") == gateway.Key() {
			err = errors.Join(err, store.syncPayment(r.Context(), order.ID))
		}
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "shop: a payment notification failed", "gateway", gateway.Key(), "error", err)
		http.Error(w, "try again", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
