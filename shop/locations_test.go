package shop

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type branches struct {
	*hostFake
	zurich, berlin int64
	mails          *mailFake
}

// newBranches is a shop with Zürich (main, CH), Berlin (its own company, DE)
// and 3 bikes and 1 helmet in Zürich, 2 bikes and 5 helmets in Berlin.
func newBranches(t *testing.T) branches {
	t.Helper()
	host, _ := newHost(t)
	host.add(productsFolder, classProduct, true, map[string]any{"key": "bike", "title": "Bike", "price": "50000", "currency": "CHF", "stock": "3"})
	host.add(productsFolder, classProduct, true, map[string]any{"key": "helmet", "title": "Helmet", "price": "5000", "currency": "CHF", "stock": "1"})
	host.add("/x", classShipping, true, map[string]any{"key": "post", "title": "Post", "price": "900", "currency": "CHF"})
	host.add("/x", classShipping, true, map[string]any{"key": "abholung", "title": "Pickup", "pickup": true, "currency": "CHF"})
	host.add("/x", classTax, true, map[string]any{"rate": 8.1, "countries": []any{"CH"}})
	host.add("/x", classTax, true, map[string]any{"rate": 19.0, "countries": []any{"DE"}})
	host.add("/x", classCompany, true, map[string]any{"name": "Velo AG"})
	shop := branches{hostFake: host, mails: &mailFake{}}
	shop.zurich = host.add(locationsFolder, classLocation, true, map[string]any{"title": "Zürich", "main": true, "pickup": true, "countries": []any{"CH"}, "address_country": "CH"})
	shop.berlin = host.add(locationsFolder, classLocation, true, map[string]any{
		"title": "Berlin", "pickup": true, "countries": []any{"DE"}, "company": "Velo GmbH", "vat_number": "DE1", "order_email": "berlin@example.test",
		"address_street": "Weg", "address_house_number": "1", "address_zip": "10115", "address_city": "Berlin", "address_country": "DE",
	})
	switchFeatures(t, map[string]bool{FeatureLocations: true})
	for slug, pieces := range map[string]int64{"bike": 2, "helmet": 5} {
		if err := SetAvailableAt(context.Background(), slug, shop.berlin, pieces); err != nil {
			t.Fatal(err)
		}
	}
	return shop
}

// order sends the checkout form and returns the stored order.
func (b branches) order(t *testing.T, country string, lines []CartLine, values url.Values) (site.FormResult, *site.Object) {
	t.Helper()
	form := url.Values{
		"cart": {EncodeCart(lines)}, "name": {"Anna"}, "email": {newKey("anna") + "@example.test"}, "country": {country},
		"address_street": {"Weg"}, "address_house_number": {"2"}, "address_zip": {"1000"}, "address_city": {"Ort"},
	}
	maps.Copy(form, values)
	before := len(b.objects)
	result, err := checkoutForm(context.Background(), accountRequest(b.hostFake, b.mails, nil, form))
	if err != nil {
		t.Fatal(err)
	}
	for _, object := range b.objects[before:] {
		if object.ClassKey == classOrder {
			return result, &site.Object{ID: object.ID, Path: object.Path, ClassKey: classOrder, Data: b.data(object.ID)}
		}
	}
	return result, nil
}

func (b branches) stock(t *testing.T, slug string) map[string]int64 {
	t.Helper()
	levels, err := StockLevels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]int64{}
	for _, level := range levels {
		if level.Product == slug {
			found["all"] = level.Available
			for _, place := range level.Locations {
				found[place.Title] = place.Available
			}
		}
	}
	return found
}

func TestOrderGoesToTheLocationOfTheCountry(t *testing.T) {
	shop := newBranches(t)
	result, order := shop.order(t, "DE", []CartLine{{"bike", 2}}, nil)
	if order == nil || order.Data["location"] != strconv.FormatInt(shop.berlin, 10) || order.Data["location_title"] != "Berlin" {
		t.Fatal(result, order)
	}
	if left := shop.stock(t, "bike"); left["Berlin"] != 0 || left["Zürich"] != 3 || left["all"] != 3 {
		t.Fatal(left)
	}
	if bcc := shop.mails.sent[0].Bcc; len(shop.mails.sent) != 1 || !slices.Equal(bcc, []string{"berlin@example.test"}) {
		t.Fatal("the location gets its order", bcc)
	}
	if company, ok := sellerOf(context.Background(), formHost{shop.hostFake}, order); !ok || company.Name != "Velo GmbH" || company.VAT != "DE1" {
		t.Fatal(company)
	}
	// Berlin is empty, and Zürich does not deliver to Germany.
	if result, order = shop.order(t, "DE", []CartLine{{"bike", 1}}, nil); order != nil || result.Errors["product"] == "" {
		t.Fatal(result)
	}
	// Nobody delivers to France; a visitor from there can only collect.
	if result, order = shop.order(t, "FR", []CartLine{{"bike", 1}}, url.Values{"shipping": {"post"}}); order != nil || result.Errors["shipping"] == "" {
		t.Fatal(result)
	}
	_, order = shop.order(t, "CH", []CartLine{{"bike", 1}}, nil)
	if order == nil || order.Data["location_title"] != "Zürich" {
		t.Fatal(order)
	}
	if company, _ := sellerOf(context.Background(), formHost{shop.hostFake}, order); company.Name != "Velo AG" {
		t.Fatal("a location without a company uses the one of the shop", company)
	}
}

func TestPickupAtALocation(t *testing.T) {
	shop := newBranches(t)
	key := "abholung@" + strconv.FormatInt(shop.berlin, 10)
	// A Swiss customer collects in Berlin: German stock and German tax.
	result, order := shop.order(t, "CH", []CartLine{{"helmet", 3}}, url.Values{"shipping": {key}})
	if order == nil || order.Data["location_title"] != "Berlin" || order.Data["shipping_title"] != "Pickup, Berlin · Weg 1, 10115 Berlin, DE" || order.Data["pickup"] != true {
		t.Fatal(result, order)
	}
	if lines := parseTaxField(order.Data, "CHF"); len(lines) != 1 || lines[0].Rate != "19" {
		t.Fatal(lines)
	}
	if left := shop.stock(t, "helmet"); left["Berlin"] != 2 || left["Zürich"] != 1 {
		t.Fatal(left)
	}
	// A place without the goods is no choice, neither on the page nor by hand.
	page, err := checkoutPage(context.Background(), site.DocumentRequest{Objects: formHost{shop.hostFake}, Language: "en", Query: url.Values{"cart": {EncodeCart([]CartLine{{"helmet", 2}})}, "country": {"CH"}}})
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, method := range page["ShippingMethods"].([]ShippingMethod) {
		keys = append(keys, method.Key)
	}
	if !slices.Equal(keys, []string{"post", key}) || page["Unavailable"] == nil {
		t.Fatal(keys, page["Unavailable"])
	}
	if !slices.Equal(page["Countries"].([]string), []string{"CH", "DE"}) {
		t.Fatal(page["Countries"])
	}
	for _, method := range []string{"abholung@" + strconv.FormatInt(shop.zurich, 10), "abholung@999", "abholung"} {
		if result, order = shop.order(t, "CH", []CartLine{{"helmet", 2}}, url.Values{"shipping": {method}}); order != nil || result.Errors["shipping"] == "" {
			t.Fatal(method, result)
		}
	}
}

func TestOrderIsNotSplit(t *testing.T) {
	shop := newBranches(t)
	for _, id := range []int64{shop.zurich, shop.berlin} {
		data := shop.data(id)
		delete(data, "countries")
		_ = shop.UpdateObject(context.Background(), bundle.Access{}, id, data)
	}
	// 3 bikes are in Zürich, 5 helmets in Berlin.
	result, order := shop.order(t, "FR", []CartLine{{"bike", 3}, {"helmet", 4}}, nil)
	if order != nil || result.Errors["product"] != errNoLocationHasAll.Error() {
		t.Fatal(result)
	}
	if _, order = shop.order(t, "FR", []CartLine{{"bike", 2}, {"helmet", 4}}, nil); order == nil || order.Data["location_title"] != "Berlin" {
		t.Fatal(order)
	}
}

func TestCancelledOrderReturnsToItsLocation(t *testing.T) {
	shop := newBranches(t)
	_, order := shop.order(t, "DE", []CartLine{{"bike", 2}}, nil)
	order.Data["status"] = "cancelled"
	// The status counts when the location is closed or the feature is off.
	switchFeatures(t, map[string]bool{FeatureLocations: false})
	if left := shop.stock(t, "bike"); left["all"] != 3 || len(left) != 1 {
		t.Fatal("without the feature the stock of the product applies", left)
	}
	if err := shop.UpdateObject(context.Background(), bundle.Access{}, order.ID, order.Data); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	switchFeatures(t, map[string]bool{FeatureLocations: true})
	if left := shop.stock(t, "bike"); left["Berlin"] != 2 || left["Zürich"] != 3 {
		t.Fatal(left)
	}
}

func TestLocationsNeverSellTwice(t *testing.T) {
	shop := newBranches(t)
	objects := formHost{shop.hostFake}
	places := loadLocations(context.Background(), objects)
	product, _ := objects.ByPath(context.Background(), productsFolder+"/bike")
	position := CartPosition{Product: "bike", Title: "Bike", Quantity: 1, Limited: true, data: product.Data}
	var wait sync.WaitGroup
	var mu sync.Mutex
	sold, refused := map[string]int{}, 0
	for range 20 {
		wait.Go(func() {
			place, _, _, err := reserveStock(context.Background(), objects, []CartPosition{position}, places)
			mu.Lock()
			defer mu.Unlock()
			var short *shortageError
			switch {
			case err == nil:
				sold[place.Title]++
			case errors.As(err, &short):
				refused++
			default:
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if sold["Zürich"] != 3 || sold["Berlin"] != 2 || refused != 15 {
		t.Fatal(sold, refused)
	}
}

func TestCountryWithoutLocation(t *testing.T) {
	shop := newBranches(t)
	for _, id := range []int64{shop.zurich, shop.berlin} {
		data := shop.data(id)
		data["pickup"] = false
		_ = shop.UpdateObject(context.Background(), bundle.Access{}, id, data)
	}
	if result, order := shop.order(t, "FR", []CartLine{{"bike", 1}}, nil); order != nil || result.Errors["country"] != errNoDelivery.Error() {
		t.Fatal(result)
	}
	// The catalog shows what a visitor from the country can get.
	for country, want := range map[string]int64{"CH": 3, "DE": 2, "FR": 0, "": 3} {
		data, err := catalogDataVisible(formHost{shop.hostFake}, "", "CHF", country, "", "")
		if err != nil {
			t.Fatal(err)
		}
		for _, view := range data["Products"].([]ProductView) {
			if view.Object.Key == "bike" && view.Available != want {
				t.Errorf("%q: %d bikes, want %d", country, view.Available, want)
			}
		}
	}
}

func TestLocationSettings(t *testing.T) {
	shop := newBranches(t)
	ctx := context.Background()
	shop.add(locationsFolder, classLocation, true, map[string]any{"title": "Closed", "active": false})
	shop.add(locationsFolder, classLocation, true, map[string]any{"title": "Second main", "main": true, "order_email": "not an address"})
	locations := loadLocations(ctx, formHost{shop.hostFake})
	if len(locations) != 3 || !locations[0].Main || locations[2].Main || locations[2].OrderEmail != "" {
		t.Fatal("one main location sells the stock of the products", locations)
	}
	if err := SetAvailableAt(ctx, "bike", 999, 1); !errors.Is(err, bundle.ErrNotFound) {
		t.Fatal(err)
	}
	// A new number in the product is a count of the main location only.
	if err := SetAvailableAt(ctx, "bike", shop.zurich, 7); err != nil {
		t.Fatal(err)
	}
	if left := shop.stock(t, "bike"); left["Zürich"] != 7 || left["Berlin"] != 2 {
		t.Fatal(left)
	}
}

// A country that no shipping method reaches must not become a free delivery.
func TestNoDeliveryWithoutShippingMethod(t *testing.T) {
	host, _ := newHost(t)
	host.add(productsFolder, classProduct, true, map[string]any{"key": "bike", "title": "Bike", "price": "50000", "currency": "CHF"})
	host.add("/x", classShipping, true, map[string]any{"key": "post", "title": "Post", "price": "900", "currency": "CHF", "countries": []any{"CH"}})
	shop := branches{hostFake: host, mails: &mailFake{}}
	if result, order := shop.order(t, "FR", []CartLine{{"bike", 1}}, nil); order != nil || result.Errors["country"] == "" {
		t.Fatal(result)
	}
	if _, order := shop.order(t, "CH", []CartLine{{"bike", 1}}, nil); order == nil || order.Data["price"] != "50900" {
		t.Fatal(order)
	}
}
