package shop

import (
	"cmp"
	"context"
	"net/mail"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// A shop can sell from several places. Each one has its own stock, delivery
// area and, if it is its own company, its own invoice details. One order is
// always carried out by one location. Without an active location, or with
// the feature off, the shop has a single stock.
const (
	classLocation   = "shop_location"
	locationsFolder = "/shop-standorte"
)

// visitorError is a sentence that the visitor reads in the form.
type visitorError string

func (e visitorError) Error() string { return string(e) }

const (
	errNoLocationHasAll = visitorError("No location has all items in stock. Please order them separately.")
	errNoDelivery       = visitorError("We do not deliver to this country.")
)

// Location is one place that sells.
type Location struct {
	ID        int64
	Title     string
	Countries []string // delivery area, empty = all countries
	// Main sells the stock that is entered in the products. The operator
	// sets the mark; it never moves by itself, or the stock of one place
	// would become the stock of another.
	Main       bool
	Pickup     bool
	Info       string // opening hours, shown beside the pickup
	OrderEmail string // gets a copy of each order mail
	// Company is the seller. Its name is empty when the company of the shop
	// applies; the address is always the one of the location.
	Company Company
	sort    int64
}

// loadLocations lists the active locations in the order of the operator.
func loadLocations(ctx context.Context, objects site.ObjectReader) []Location {
	if !FeatureEnabled(FeatureLocations) {
		return nil
	}
	page, err := objects.List(ctx, site.ObjectFilter{ClassKey: classLocation, PerPage: 200})
	if err != nil {
		return nil
	}
	locations := []Location{}
	for _, object := range page.Items {
		data := object.Data
		if !boolField(data, "active", true) {
			continue
		}
		location := Location{
			ID: object.ID, Title: displayTitle(object), Countries: countryListField(data, "countries"),
			Main: boolField(data, "main", false), Pickup: boolField(data, "pickup", false),
			Info: strings.TrimSpace(stringField(data, "info", "")), Company: companyFromData(data, "company"),
			sort: int64Field(data, "sort", 0),
		}
		if address, err := mail.ParseAddress(stringField(data, "order_email", "")); err == nil {
			location.OrderEmail = address.Address
		}
		locations = append(locations, location)
	}
	slices.SortStableFunc(locations, func(a, b Location) int { return cmp.Or(cmp.Compare(a.sort, b.sort), cmp.Compare(a.ID, b.ID)) })
	main := false
	for i := range locations {
		locations[i].Main = locations[i].Main && !main // one stock is sold once
		main = main || locations[i].Main
	}
	return locations
}

// row names the stock row of a product at this location.
func (l Location) row(slug string) string {
	if l.Main {
		return slug
	}
	return slug + "@" + strconv.FormatInt(l.ID, 10)
}

// rowNames are the stock rows of a product at some locations, or its only
// row in a shop without them.
func rowNames(locations []Location, slug string) []string {
	if len(locations) == 0 {
		return []string{slug}
	}
	names := make([]string, 0, len(locations))
	for _, location := range locations {
		names = append(names, location.row(slug))
	}
	return names
}

// serving are the locations that deliver to a country, those that name it
// first. An unknown country can become any.
func serving(locations []Location, country string) []Location {
	if country == "" {
		return locations
	}
	named, general := []Location{}, []Location{}
	for _, location := range locations {
		switch {
		case len(location.Countries) == 0:
			general = append(general, location)
		case slices.Contains(location.Countries, country):
			named = append(named, location)
		}
	}
	return append(named, general...)
}

// at is what one location can still sell. A location without a number has
// nothing; only the main location reads the stock of the product.
func (levels stockLevels) at(location Location, slug string, data map[string]any) (left int64, limited bool) {
	if location.Main {
		return levels.available(slug, data)
	}
	if _, limited := productStock(data); !limited {
		return 0, false
	}
	row := levels[location.row(slug)]
	return max(row.base-row.sold, 0), true
}

// best is what a visitor from a country can get in one order: the most that
// one location has which delivers there or hands out.
func (levels stockLevels) best(locations []Location, country, slug string, data map[string]any) (left int64, limited bool) {
	if len(locations) == 0 {
		return levels.available(slug, data)
	}
	if _, limited := productStock(data); !limited {
		return 0, false
	}
	places := serving(locations, country)
	for _, location := range locations {
		if location.Pickup {
			places = append(slices.Clip(places), location)
		}
	}
	for _, location := range places {
		there, _ := levels.at(location, slug, data)
		left = max(left, there)
	}
	return left, true
}

// reaches reports whether a visitor from a country can get the cart at all,
// by delivery or pickup. Otherwise "sold out" would be the wrong answer.
func (v CartView) reaches(country string) bool {
	return len(v.locations) == 0 || !v.NeedsShipping || len(serving(v.locations, country)) > 0 ||
		slices.ContainsFunc(v.locations, func(location Location) bool { return location.Pickup })
}

func (levels stockLevels) covers(location Location, positions []CartPosition) bool {
	return !slices.ContainsFunc(positions, func(position CartPosition) bool {
		left, limited := levels.at(location, position.Product, position.data)
		return limited && left < int64(position.Quantity)
	})
}

// choose finds the first place that has every position.
func (levels stockLevels) choose(places []Location, positions []CartPosition) (*Location, error) {
	for i := range places {
		if levels.covers(places[i], positions) {
			return &places[i], nil
		}
	}
	for _, position := range positions {
		most, limited := int64(0), false
		for _, location := range places {
			left, counted := levels.at(location, position.Product, position.data)
			most, limited = max(most, left), limited || counted
		}
		if limited && most < int64(position.Quantity) {
			return nil, &shortageError{title: position.Title, left: most}
		}
	}
	return nil, errNoLocationHasAll
}

// places are the locations that can carry out a cart, best first; none when
// the shop has a single stock.
func (v CartView) places(country string, method ShippingMethod) ([]Location, error) {
	if len(v.locations) == 0 {
		return nil, nil
	}
	if index := slices.IndexFunc(v.locations, func(location Location) bool { return location.ID == method.Location }); index >= 0 {
		return v.locations[index : index+1], nil
	}
	places := serving(v.locations, country)
	if len(places) == 0 {
		if v.NeedsShipping {
			return nil, errNoDelivery
		}
		places = v.locations // a service or voucher has no delivery area
	}
	return places, nil
}

// atLocations fits the shipping methods to the locations: delivery needs a
// location for the country, pickup becomes one choice per location that has
// the goods.
func atLocations(methods []ShippingMethod, cart CartView, country string) []ShippingMethod {
	if len(cart.locations) == 0 {
		return methods
	}
	fitting := []ShippingMethod{}
	for _, method := range methods {
		if !method.Pickup {
			if len(serving(cart.locations, country)) > 0 {
				fitting = append(fitting, method)
			}
			continue
		}
		for _, location := range cart.locations {
			if !location.Pickup || !cart.levels.covers(location, cart.Positions) {
				continue
			}
			choice := method
			choice.Key += "@" + strconv.FormatInt(location.ID, 10)
			choice.Location, choice.Title = location.ID, method.Title+", "+location.Title
			choice.Address = location.Company.Address.String()
			choice.taxCountry = location.Company.Address.Country
			choice.Delivery = joinTexts(choice.Address, location.Info, method.Delivery)
			fitting = append(fitting, choice)
		}
	}
	return fitting
}

func joinTexts(texts ...string) string {
	return strings.Join(slices.DeleteFunc(texts, func(text string) bool { return text == "" }), " · ")
}

// deliveryCountries are the destinations a visitor can choose: those of the
// shipping methods, as far as a location delivers or hands out there.
func deliveryCountries(ctx context.Context, objects site.ObjectReader) []string {
	countries, locations := methodCountries(objects), loadLocations(ctx, objects)
	if len(locations) == 0 {
		return countries
	}
	reached := slices.DeleteFunc(slices.Clone(countries), func(code string) bool {
		return len(serving(locations, code)) == 0 && !slices.ContainsFunc(locations, func(location Location) bool {
			return location.Pickup && location.Company.Address.Country == code
		})
	})
	if len(reached) == 0 {
		return countries
	}
	return reached
}

// sellerOf is the company on the invoice of an order: the one of its
// location, also when that is closed by now, otherwise the one of the shop.
func sellerOf(ctx context.Context, objects site.ObjectReader, order *site.Object) (Company, bool) {
	if id, _ := wholeField(order.Data, "location"); id > 0 {
		object, err := storedObject(ctx, objects, id)
		if err == nil && object != nil && object.ClassKey == classLocation {
			if company := companyFromData(object.Data, "company"); company.Name != "" {
				return company, true
			}
		}
	}
	return loadCompany(ctx, objects)
}
