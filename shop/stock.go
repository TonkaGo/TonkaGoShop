package shop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// The journal holds what the shop counts itself: sold pieces, the order
// number and cancelled orders whose pieces are back. A product stays as
// the editor saved it, because writing its stock would also publish an
// open draft.
const (
	classLedger  = "shop_ledger"
	ledgerFolder = "/shop-journal"

	ledgerStock    = "stock"    // name: product, base: stock of the product, value: sold
	ledgerCounter  = "counter"  // name: counter, value: last number
	ledgerReleased = "released" // name: order id
)

// ledgerWriter stores journal rows, for a visitor's form or the host.
type ledgerWriter interface {
	createRow(ctx context.Context, data map[string]any) error
	updateRow(ctx context.Context, id int64, data map[string]any) error
}

type formLedger struct{ objects site.FormObjects }

func (l formLedger) createRow(ctx context.Context, data map[string]any) error {
	_, err := storeNew(ctx, l.objects, ledgerFolder, "eintrag", classLedger, data)
	return err
}

func (l formLedger) updateRow(ctx context.Context, id int64, data map[string]any) error {
	return l.objects.Update(ctx, id, data)
}

func (s *hostStore) createRow(ctx context.Context, data map[string]any) error {
	folder, err := s.host.EnsureFolder(ctx, s.access, ledgerFolder)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(fmt.Sprint(data["kind"], ":", data["name"])))
	key := "eintrag-" + hex.EncodeToString(digest[:10])
	_, err = s.host.CreateObject(ctx, s.access, bundle.NewObject{ParentID: &folder, Key: key, ClassKey: classLedger, Data: data})
	return err
}

func (s *hostStore) updateRow(ctx context.Context, id int64, data map[string]any) error {
	return s.host.UpdateObject(ctx, s.access, id, data)
}

func ledgerData(kind, name string, base, value int64) map[string]any {
	return map[string]any{"kind": kind, "name": name, "base": strconv.FormatInt(base, 10), "value": strconv.FormatInt(value, 10)}
}

// wholeField reads a whole number that is stored as number or text.
func wholeField(data map[string]any, key string) (int64, bool) {
	switch value := data[key].(type) {
	case float64:
		return int64(value), true
	case int64:
		return value, true
	case int:
		return int64(value), true
	case json.Number:
		return wholeText(value.String())
	case string:
		return wholeText(value)
	}
	return 0, false
}

func wholeText(text string) (int64, bool) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return int64(value), err == nil
}

type stockRow struct {
	id         int64
	base, sold int64
}

// maxNamedRows is where one query for all rows gets cheaper than one each.
const maxNamedRows = 100

// stockLevels are the sold pieces by product.
type stockLevels map[string]stockRow

// loadStock reads the named rows, or all without a name. A shop has one row
// per product and location, so a page for a few products names them.
func loadStock(ctx context.Context, objects site.ObjectReader, names ...string) (stockLevels, error) {
	field, values := "name", names
	if len(names) == 0 || len(names) > maxNamedRows {
		field, values = "kind", []string{ledgerStock}
	}
	rows := []site.Object{}
	for _, value := range values {
		found, err := storedObjects(ctx, objects, classLedger, field, value)
		if err != nil {
			return nil, fmt.Errorf("read shop stock: %w", err)
		}
		rows = append(rows, found...)
	}
	levels := stockLevels{}
	for _, row := range rows {
		if stringField(row.Data, "kind", "") != ledgerStock {
			continue // a counter or order can have the same name
		}
		base, _ := wholeField(row.Data, "base")
		sold, _ := wholeField(row.Data, "value")
		levels[stringField(row.Data, "name", "")] = stockRow{id: row.ID, base: base, sold: sold}
	}
	return levels, nil
}

// productStock is the stock the editor entered; limited is false for
// products without a stock, with the option "always available" and in shops
// that do not count.
func productStock(data map[string]any) (stock int64, limited bool) {
	if boolField(data, "stock_unlimited", false) || !FeatureEnabled(FeatureStock) {
		return 0, false
	}
	return wholeField(data, "stock")
}

// available is what can still be sold. A new number in the product starts
// the count again: the operator has counted the shelf.
func (levels stockLevels) available(slug string, data map[string]any) (left int64, limited bool) {
	stock, limited := productStock(data)
	if !limited {
		return 0, false
	}
	if row, ok := levels[slug]; ok && row.base == stock {
		stock -= row.sold
	}
	return max(stock, 0), true
}

// shortageError names a position that the stock does not cover.
type shortageError struct {
	title string
	left  int64
}

func (e *shortageError) Error() string {
	if e.left == 0 {
		return fmt.Sprintf("%s is sold out.", e.title)
	}
	return fmt.Sprintf("%s: only %d left.", e.title, e.left)
}

const stockLock = "stock"

// reserveStock books the positions of an order. Checking and booking
// happen under one lock, so two orders cannot get the same last piece.
// With several places, the first one that has everything gets the order.
// booked names the changed rows with their pieces; undo returns them when
// the order cannot be stored.
func reserveStock(ctx context.Context, objects site.FormObjects, positions []CartPosition, places []Location) (place *Location, booked map[string]int64, undo func(), err error) {
	undo = func() {}
	limited := slices.DeleteFunc(slices.Clone(positions), func(position CartPosition) bool { return !position.Limited })
	if len(limited) == 0 {
		if len(places) > 0 {
			place = &places[0]
		}
		return place, nil, undo, nil
	}
	unlock, err := lockStore(ctx, stockLock)
	if err != nil {
		return nil, nil, undo, err
	}
	defer unlock()
	names := []string{}
	for _, position := range limited {
		names = append(names, rowNames(places, position.Product)...)
	}
	levels, err := loadStock(ctx, objects, names...)
	if err != nil {
		return nil, nil, undo, err
	}
	stock := Location{Main: true} // a shop without locations
	if len(places) > 0 {
		if place, err = levels.choose(places, limited); err != nil {
			return nil, nil, undo, err
		}
		stock = *place
	} else if _, err = levels.choose([]Location{stock}, limited); err != nil {
		return nil, nil, undo, err
	}
	booked = map[string]int64{}
	undo = func() {
		if err := returnStock(context.WithoutCancel(ctx), objects, formLedger{objects}, booked); err != nil {
			slog.ErrorContext(ctx, "shop stock was not returned", "error", err)
		}
	}
	for _, position := range limited {
		name := stock.row(position.Product)
		row, exists := levels[name]
		// A new number in the product starts the count of its stock again.
		if entered, _ := productStock(position.data); stock.Main && row.base != entered {
			row.base, row.sold = entered, 0
		}
		data := ledgerData(ledgerStock, name, row.base, row.sold+int64(position.Quantity))
		writer := formLedger{objects}
		if exists {
			err = writer.updateRow(ctx, row.id, data)
		} else {
			err = writer.createRow(ctx, data)
		}
		if err != nil {
			if undoErr := returnLocked(context.WithoutCancel(ctx), objects, writer, booked); undoErr != nil {
				slog.ErrorContext(ctx, "shop stock was not returned", "error", undoErr)
			}
			return nil, nil, func() {}, fmt.Errorf("book shop stock: %w", err)
		}
		booked[name] = int64(position.Quantity)
	}
	return place, booked, undo, nil
}

// returnStock gives sold pieces back.
func returnStock(ctx context.Context, objects site.ObjectReader, writer ledgerWriter, pieces map[string]int64) error {
	if len(pieces) == 0 {
		return nil
	}
	unlock, err := lockStore(ctx, stockLock)
	if err != nil {
		return err
	}
	defer unlock()
	return returnLocked(ctx, objects, writer, pieces)
}

func returnLocked(ctx context.Context, objects site.ObjectReader, writer ledgerWriter, pieces map[string]int64) error {
	if len(pieces) == 0 {
		return nil
	}
	levels, err := loadStock(ctx, objects, slices.Collect(maps.Keys(pieces))...)
	if err != nil {
		return err
	}
	var failed error
	for _, slug := range slices.Sorted(maps.Keys(pieces)) {
		row, ok := levels[slug]
		if !ok {
			continue
		}
		// Not below zero: after a recount the pieces are in the new number.
		data := ledgerData(ledgerStock, slug, row.base, max(row.sold-pieces[slug], min(row.sold, 0)))
		failed = errors.Join(failed, writer.updateRow(ctx, row.id, data))
	}
	return failed
}

// releaseOrder returns the pieces of a cancelled order, once; first is
// false when that has happened before.
func (s *hostStore) releaseOrder(ctx context.Context, order *site.Object) (first bool, err error) {
	pieces := bookedPieces(order.Data)
	unlock, err := s.Lock(ctx, stockLock)
	if err != nil {
		return false, err
	}
	defer unlock()
	name := strconv.FormatInt(order.ID, 10)
	done, err := s.Find(ctx, classLedger, "name", name)
	if err != nil {
		return false, err
	}
	for _, row := range done {
		if stringField(row.Data, "kind", "") == ledgerReleased {
			return false, nil
		}
	}
	if err := s.createRow(ctx, ledgerData(ledgerReleased, name, 0, 0)); err != nil {
		return false, err
	}
	return true, returnLocked(ctx, nil, s, pieces)
}

// stockRows writes the booked rows for the order. Without a booked piece it
// is an empty object, so a cancellation returns nothing.
func stockRows(booked map[string]int64) string {
	if len(booked) == 0 {
		return "{}"
	}
	rows, _ := json.Marshal(booked) // a map of numbers cannot fail
	return string(rows)
}

// bookedPieces are the stock rows of an order with their pieces. An order
// without the list is older than the list and booked every position.
func bookedPieces(order map[string]any) map[string]int64 {
	pieces := map[string]int64{}
	if rows := stringField(order, "stock_rows", ""); rows != "" {
		if err := json.Unmarshal([]byte(rows), &pieces); err != nil {
			slog.Error("shop: the stock rows of an order are not readable", "number", order["number"], "error", err)
			return nil
		}
		return pieces
	}
	for _, item := range orderItems(order) {
		pieces[item.Product] += int64(item.Quantity)
	}
	return pieces
}

// SetAvailable sets what can be sold of a product, without a new version
// of the product itself.
func SetAvailable(ctx context.Context, slug string, available int64) error {
	return SetAvailableAt(ctx, slug, 0, available)
}

// SetAvailableAt sets the stock of a product at one location; 0 is the stock
// of a shop without locations.
func SetAvailableAt(ctx context.Context, slug string, locationID, available int64) error {
	store, ok := currentStore().(*hostStore)
	if !ok || available < 0 {
		return errors.New("shop: stock is not available")
	}
	product, err := store.productBySlug(ctx, slug)
	if err != nil {
		return err
	}
	if product == nil {
		return bundle.ErrNotFound
	}
	stock, limited := productStock(product.Data)
	if !limited {
		return bundle.ErrInvalid
	}
	location := Location{Main: true}
	if locationID != 0 {
		locations := loadLocations(ctx, companyReader{store})
		index := slices.IndexFunc(locations, func(location Location) bool { return location.ID == locationID })
		if index < 0 {
			return bundle.ErrNotFound
		}
		location = locations[index]
	}
	unlock, err := store.Lock(ctx, stockLock)
	if err != nil {
		return err
	}
	defer unlock()
	levels, err := loadStock(ctx, nil, location.row(slug))
	if err != nil {
		return err
	}
	data := ledgerData(ledgerStock, slug, stock, stock-available)
	if !location.Main {
		data = ledgerData(ledgerStock, location.row(slug), available, 0)
	}
	if row, ok := levels[location.row(slug)]; ok {
		return store.updateRow(ctx, row.id, data)
	}
	return store.createRow(ctx, data)
}

// StockLevels lists the stock of all published products and variants.
func StockLevels(ctx context.Context) ([]StockLevel, error) {
	store, ok := currentStore().(*hostStore)
	if !ok {
		return nil, errors.New("shop: the bundle is not registered")
	}
	levels, err := loadStock(ctx, nil)
	if err != nil {
		return nil, err
	}
	list, titles, locations := []StockLevel{}, map[string]string{}, loadLocations(ctx, companyReader{store})
	err = store.eachObject(ctx, classProduct, true, func(object site.Object) {
		slug := strings.TrimPrefix(object.Path, productsFolder+"/")
		entry := StockLevel{Product: slug, Title: anyTitle(object)}
		entry.Stock, entry.Limited = productStock(object.Data)
		if len(locations) == 0 {
			entry.Available, _ = levels.available(slug, object.Data)
		}
		for _, location := range locations {
			left, _ := levels.at(location, slug, object.Data)
			entry.Available += left
			entry.Locations = append(entry.Locations, LocationStock{ID: location.ID, Title: location.Title, Available: left})
		}
		titles[slug] = entry.Title
		list = append(list, entry)
	})
	// "Size 41" says little: a variant carries the name of its product.
	for i := range list {
		if parent, key, found := strings.Cut(list[i].Product, "/"); found && titles[parent] != "" {
			// With the title of the product only the key tells them apart.
			if list[i].Title == titles[parent] {
				list[i].Title = key
			}
			list[i].Title = titles[parent] + ", " + list[i].Title
		}
	}
	return list, err
}

// StockLevel is the stock of one product for the admin pages.
type StockLevel struct {
	Product   string `json:"product"`
	Title     string `json:"title"`
	Limited   bool   `json:"limited"`
	Stock     int64  `json:"stock"`
	Available int64  `json:"available"`
	// Locations splits Available in a shop with several locations.
	Locations []LocationStock `json:"locations,omitempty"`
}

// LocationStock is what one location has of a product.
type LocationStock struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Available int64  `json:"available"`
}

// nextNumber counts a counter up under a lock.
func nextNumber(ctx context.Context, objects site.FormObjects, name string) (int64, error) {
	unlock, err := lockStore(ctx, "counter:"+name)
	if err != nil {
		return 0, err
	}
	defer unlock()
	rows, err := storedObjects(ctx, objects, classLedger, "name", name)
	if err != nil {
		return 0, err
	}
	writer := formLedger{objects}
	for _, row := range rows {
		if stringField(row.Data, "kind", "") == ledgerCounter {
			last, _ := wholeField(row.Data, "value")
			return last + 1, writer.updateRow(ctx, row.ID, ledgerData(ledgerCounter, name, 0, last+1))
		}
	}
	return 1, writer.createRow(ctx, ledgerData(ledgerCounter, name, 0, 1))
}

// orderNumber is the next number, counted per year: 2026-00042.
func orderNumber(ctx context.Context, objects site.FormObjects) (string, error) {
	year := currentDay()[:4]
	number, err := nextNumber(ctx, objects, "order-"+year)
	if err != nil {
		return "", fmt.Errorf("order number: %w", err)
	}
	return fmt.Sprintf("%s-%05d", year, number), nil
}
