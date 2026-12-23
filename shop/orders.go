package shop

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// Hooks follow changes that the operator makes in the studio: a cancelled
// order returns its pieces, a new status goes to the customer.
func Hooks() []tonkago.HookRegistration {
	return []tonkago.HookRegistration{{Name: "shop.changes", Hook: afterChange, Observe: true}}
}

func afterChange(ctx context.Context, event tonkago.HookEvent) error {
	store, ok := currentStore().(*hostStore)
	if !ok {
		return nil
	}
	if event.Kind == "document" {
		store.pages.clear()
		return nil
	}
	if event.Kind == "object" && parentPath(event.Path) == settingsFolder {
		store.settings.clear()
		return nil
	}
	if event.Kind != "object" || !slices.Contains(changedFields(event.Data), "status") {
		return nil
	}
	follow := map[string]func(context.Context, int64) error{
		ordersFolder: store.orderChanged, returnsFolder: store.returnChanged,
	}[parentPath(event.Path)]
	if follow == nil {
		return nil
	}
	runAfterUnlock(ctx, func() {
		if err := follow(ctx, event.ID); err != nil {
			slog.ErrorContext(ctx, "shop: a new status was not carried out", "path", event.Path, "error", err)
		}
	})
	return nil
}

// orderChanged carries out what a new status means.
func (s *hostStore) orderChanged(ctx context.Context, id int64) error {
	order, err := s.Object(ctx, id)
	if err != nil || order == nil || order.ClassKey != classOrder {
		return err
	}
	var vouchers []IssuedVoucher
	status := stringField(order.Data, "status", "")
	switch status {
	case "cancelled", "refunded":
		first := false
		if boolField(order.Data, "stock_booked", false) {
			first, err = s.releaseOrder(ctx, order)
		}
		if amount, _ := wholeField(order.Data, "voucher_amount"); first && amount > 0 {
			err = errors.Join(err, s.refundVoucher(ctx, stringField(order.Data, "voucher_code", ""), amount))
		}
		err = errors.Join(err, s.blockVouchers(ctx, order.ID))
	case "paid", "shipped":
		vouchers, err = s.issueVouchers(ctx, order)
	}
	return errors.Join(err, s.sendStatus(ctx, order, status, vouchers))
}

// changedFields reads the names of the changed fields from a hook event.
func changedFields(data map[string]any) []string {
	switch changes := data["changes"].(type) {
	case []string:
		return changes
	case []any:
		names := make([]string, 0, len(changes))
		for _, change := range changes {
			if name, ok := change.(string); ok {
				names = append(names, name)
			}
		}
		return names
	}
	return nil
}

// sendStatus mails a new status when the shop has a status mail. The
// confirmation comes from the customer, so it needs no mail.
func (s *hostStore) sendStatus(ctx context.Context, order *site.Object, status string, vouchers []IssuedVoucher) error {
	if !slices.Contains([]string{"paid", "shipped", "cancelled", "refunded"}, status) {
		return nil
	}
	language, siteKey := stringField(order.Data, "language", "en"), stringField(order.Data, "site_key", "")
	document, ok := findPage(publishedPages(ctx), mailStatus, siteKey, language)
	recipient := stringField(order.Data, "email", "")
	if !ok || recipient == "" {
		return nil
	}
	view := viewOrder(order, language)
	data := map[string]any{
		"Name": mailText(view.Name), "Number": view.Number, "Status": status, "StatusText": view.Status,
		"TrackingCode": view.TrackingCode, "Tracking": view.Tracking, "Total": view.Total, "Items": view.Items,
		"OrderLink": "", "Vouchers": vouchers,
	}
	if view.Held {
		view = view.withoutTerms()
		data["Total"], data["Items"] = "", view.Items
	}
	if link := absoluteLink(ctx, templateConfirm, siteKey, language, ""); link != "" {
		data["OrderLink"] = link + orderQuery(order.ID, orderToken(linkConfirm, order.ID, time.Now()))
	}
	_, err := s.host.SendMail(ctx, site.EmailMessage{DocumentID: document.ID, Recipients: []string{recipient}, Data: data})
	return err
}

// mailDocumentID is the order mail for a language: the setting of the
// server, otherwise the published mail document of the bundle.
func mailDocumentID(ctx context.Context, siteKey, language string) int64 {
	if id := orderDocumentID(language); id > 0 {
		return id
	}
	document, _ := findPage(publishedPages(ctx), mailOrder, siteKey, language)
	return document.ID
}

// Summary holds the figures of the overview page.
type Summary struct {
	OpenOrders   int           `json:"open_orders"`
	Orders30     int           `json:"orders_30"`
	Revenue30    []string      `json:"revenue_30"`
	LowStock     []StockLevel  `json:"low_stock"`
	LatestOrders []SummaryItem `json:"latest"`
}

// SummaryItem is one of the latest orders.
type SummaryItem struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
	Name   string `json:"name"`
	Total  string `json:"total"`
	Status string `json:"status"`
	Date   string `json:"date"`
}

const lowStock = 3

// ReadSummary counts the orders and lists products that run out.
func ReadSummary(ctx context.Context) (Summary, error) {
	summary := Summary{Revenue30: []string{}, LowStock: []StockLevel{}, LatestOrders: []SummaryItem{}}
	store, ok := currentStore().(*hostStore)
	if !ok {
		return summary, nil
	}
	since := time.Now().AddDate(0, 0, -30).Format(time.DateOnly)
	revenue := map[string]int64{}
	err := store.eachObject(ctx, classOrder, false, func(order site.Object) {
		status := stringField(order.Data, "status", "open")
		date := dayOf(stringField(order.Data, "order_date", ""))
		if status == "open" || status == "requested" || status == "confirmed" || status == "paid" {
			summary.OpenOrders++
		}
		view := viewOrder(&order, "en")
		if date >= since && !view.Cancelled {
			summary.Orders30++
			total, _ := wholeField(order.Data, "price")
			revenue[view.Currency] += total
		}
		summary.LatestOrders = append(summary.LatestOrders, SummaryItem{
			ID: order.ID, Number: view.Number, Name: view.Name, Total: view.Total, Status: status, Date: date,
		})
	})
	if err != nil {
		return summary, err
	}
	slices.Reverse(summary.LatestOrders)
	summary.LatestOrders = summary.LatestOrders[:min(len(summary.LatestOrders), 8)]
	for _, currency := range sortedKeys(revenue) {
		summary.Revenue30 = append(summary.Revenue30, Price{Amount: revenue[currency], Currency: currency}.String())
	}
	levels, err := StockLevels(ctx)
	for _, level := range levels {
		if level.Limited && level.Available <= lowStock {
			summary.LowStock = append(summary.LowStock, level)
		}
	}
	return summary, err
}
