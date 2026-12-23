package shop

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// A return is a request of the customer for a delivered order. The
// operator decides in Shop > Returns; every new status goes to the
// customer. Money and stock follow when the order itself is refunded.
const (
	classReturn   = "shop_return"
	returnsFolder = "/shop-retouren"

	returnDaysEnv     = "TONKAGO_SHOP_RETURN_DAYS"
	defaultReturnDays = 30
)

var returnStatusTexts = map[string]string{
	"requested": "Return requested", "approved": "Return approved", "declined": "Return declined",
	"received": "Return received", "refunded": "Return refunded",
}

// returnDays is how long after the order a return is possible; 0 is never.
func returnDays() int {
	if days, err := strconv.Atoi(strings.TrimSpace(os.Getenv(returnDaysEnv))); err == nil && days >= 0 {
		return days
	}
	return defaultReturnDays
}

// ReturnItem is one line of the return form.
type ReturnItem struct {
	Index, Quantity int
	Title           string
}

// returnItems are the goods of an order that can go back now.
func returnItems(data map[string]any) []ReturnItem {
	status := stringField(data, "status", "")
	if !FeatureEnabled(FeatureReturns) {
		return nil
	}
	if status != "shipped" && (status != "paid" || !boolField(data, "pickup", false)) {
		return nil
	}
	day, err := time.Parse(time.DateOnly, dayOf(stringField(data, "order_date", "")))
	if err != nil || time.Since(day) > time.Duration(returnDays()+1)*24*time.Hour || returnDays() == 0 {
		return nil
	}
	items := []ReturnItem{}
	for index, item := range orderItems(data) {
		if item.Type != typeVoucher && item.Type != typeService {
			items = append(items, ReturnItem{Index: index, Quantity: item.Quantity, Title: item.Title})
		}
	}
	return items
}

// returnOf is the latest return of an order, nil without one.
func returnOf(ctx context.Context, objects site.ObjectReader, orderID int64) (*site.Object, error) {
	found, err := storedObjects(ctx, objects, classReturn, "order", strconv.FormatInt(orderID, 10))
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[len(found)-1], nil
}

// requestReturn files a return. The caller holds the lock of the order.
func requestReturn(ctx context.Context, request site.DocumentFormRequest, order *site.Object) (site.FormResult, error) {
	possible := returnItems(order.Data)
	existing, err := returnOf(ctx, request.Objects, order.ID)
	if err != nil {
		return site.FormResult{}, err
	}
	if len(possible) == 0 || existing != nil && stringField(existing.Data, "status", "") != "declined" {
		return site.FormResult{Errors: map[string]string{"return": "A return is not possible for this order."}}, nil
	}
	lines := []string{}
	for _, item := range possible {
		quantity, err := strconv.Atoi(strings.TrimSpace(request.Values.Get("return_" + strconv.Itoa(item.Index))))
		if err == nil && quantity > 0 {
			lines = append(lines, fmt.Sprintf("%d × %s", min(quantity, item.Quantity), item.Title))
		}
	}
	reason := strings.TrimSpace(request.Values.Get("reason"))
	if len(lines) == 0 {
		return site.FormResult{Errors: map[string]string{"return": "Please choose at least one item."}}, nil
	}
	if utf8.RuneCountInString(reason) > 1000 {
		return site.FormResult{Errors: map[string]string{"return": "Please enter at most 1000 characters."}}, nil
	}
	data := map[string]any{
		"order": strconv.FormatInt(order.ID, 10), "number": stringField(order.Data, "number", ""),
		"name": stringField(order.Data, "name", ""), "email": stringField(order.Data, "email", ""),
		"items": strings.Join(lines, "\n"), "reason": reason, "status": "requested", "date": currentDay(),
	}
	if _, err := storeNew(ctx, request.Objects, returnsFolder, "retoure", classReturn, data); err != nil {
		return site.FormResult{}, fmt.Errorf("create return: %w", err)
	}
	if store, ok := currentStore().(*hostStore); ok {
		runAfterUnlock(ctx, func() {
			if err := store.sendReturn(ctx, &site.Object{ClassKey: classReturn, Data: data}, order); err != nil {
				slog.WarnContext(ctx, "shop: the return mail was not sent", "order", order.ID, "error", err)
			}
		})
	}
	return site.FormResult{Flash: "Thank you. We will check your return and send you an email."}, nil
}

// sendReturn mails the status of a return with the status mail.
func (s *hostStore) sendReturn(ctx context.Context, back, order *site.Object) error {
	status := stringField(back.Data, "status", "")
	text, known := returnStatusTexts[status]
	recipient := stringField(order.Data, "email", "")
	language, siteKey := stringField(order.Data, "language", "en"), stringField(order.Data, "site_key", "")
	document, ok := findPage(publishedPages(ctx), mailStatus, siteKey, language)
	if !known || !ok || recipient == "" {
		return nil
	}
	data := map[string]any{
		"Name": mailText(stringField(order.Data, "name", "")), "Number": stringField(order.Data, "number", strconv.FormatInt(order.ID, 10)),
		"Status": "return-" + status, "StatusText": localize(language, text), "Lines": strings.Split(stringField(back.Data, "items", ""), "\n"),
		"Message": stringField(back.Data, "message", ""), "OrderLink": "",
	}
	if link := absoluteLink(ctx, templateConfirm, siteKey, language, ""); link != "" {
		data["OrderLink"] = link + orderQuery(order.ID, orderToken(linkConfirm, order.ID, time.Now()))
	}
	message := site.EmailMessage{DocumentID: document.ID, Recipients: []string{recipient}, Data: data}
	if operator := os.Getenv("TONKAGO_SHOP_BCC"); operator != "" && status == "requested" {
		message.Bcc = []string{operator}
	}
	if status == "requested" {
		id, _ := wholeField(order.Data, "location")
		for _, location := range loadLocations(ctx, companyReader{s}) {
			if location.ID == id && location.OrderEmail != "" && !slices.Contains(message.Bcc, location.OrderEmail) {
				message.Bcc = append(message.Bcc, location.OrderEmail)
			}
		}
	}
	_, err := s.host.SendMail(ctx, message)
	return err
}

// returnChanged follows a new status that the operator set.
func (s *hostStore) returnChanged(ctx context.Context, id int64) error {
	back, err := s.Object(ctx, id)
	if err != nil || back == nil || back.ClassKey != classReturn || !slices.Contains([]string{"approved", "declined", "received", "refunded"}, stringField(back.Data, "status", "")) {
		return err
	}
	orderID, _ := wholeField(back.Data, "order")
	order, err := s.Object(ctx, orderID)
	if err != nil || order == nil || order.ClassKey != classOrder {
		return err
	}
	return s.sendReturn(ctx, back, order)
}
