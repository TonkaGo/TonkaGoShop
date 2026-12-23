package shop

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

const (
	classCategory = "shop_category"
	// CurrencyEnv selects the display currency (TONKAGO_SHOP_CURRENCY).
	currencyEnv = "TONKAGO_SHOP_CURRENCY"
)

// CategoryView is one catalog category with its children.
type CategoryView struct {
	ID       int64
	Key      string // object key (slug)
	Title    string
	Children []CategoryView
}

// PriceView carries the resolved price and the applied discount steps
// for one catalog entry.
type PriceView struct {
	Price    Price
	Original Price    // before discounts, when a discount applied
	Applied  []string // documented steps, empty without discounts
	Format   string   // ready-to-render string of Price
	Before   string   // Original as text when a discount applied
}

// ProductView is one catalog/product entry with a resolved price.
type ProductView struct {
	Object   site.Object
	Price    PriceView
	Variants []site.Object // published variants, the products below it
	Image    string
	// Limited products have a stock; Available is what is left of it.
	Limited   bool
	Available int64
	// From marks a product that is sold through variants.
	From bool
	Type string
}

const (
	typeRental  = "vermietung"
	typeService = "leistung"
)

// loadProducts reads the whole catalog; sorting and searching need all of
// it because prices depend on discounts and currencies.
func loadProducts(objects site.ObjectReader) ([]site.Object, error) {
	const perPage = 200
	products := []site.Object{}
	for number := 1; ; number++ {
		page, err := objects.List(context.Background(), site.ObjectFilter{
			ClassKey: classProduct, Order: "title asc", Page: number, PerPage: perPage,
		})
		if err != nil {
			return nil, fmt.Errorf("list shop products: %w", err)
		}
		products = append(products, page.Items...)
		if len(page.Items) < perPage {
			return products, nil
		}
	}
}

// collectCategories lists the category objects and nests them by path
// depth (the object tree under the categories folder is the tree).
func collectCategories(objects site.ObjectReader, folder string) []CategoryView {
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classCategory, PerPage: 200,
	})
	if err != nil {
		return nil
	}
	byParent := map[string][]site.Object{}
	for _, object := range page.Items {
		parent := parentPath(object.Path)
		byParent[parent] = append(byParent[parent], object)
	}
	var nest func(parent string) []CategoryView
	nest = func(parent string) []CategoryView {
		children := byParent[parent]
		views := make([]CategoryView, 0, len(children))
		for _, child := range children {
			view := CategoryView{
				ID: child.ID, Key: child.Key,
				Title: displayTitle(child),
			}
			view.Children = nest(child.Path)
			views = append(views, view)
		}
		return views
	}
	return nest(folder)
}

// parentPath returns the path of the parent ("/shop/kategorien/a/b" ->
// "/shop/kategorien/a"); the root parent is the folder itself.
func parentPath(path string) string {
	index := strings.LastIndex(path, "/")
	if index <= 0 {
		return path
	}
	return path[:index]
}

// displayTitle picks the object title (localized data arrives already
// resolved by the core) or falls back to the key.
func displayTitle(object site.Object) string {
	if raw, ok := object.Data["title"]; ok {
		if text, ok := raw.(string); ok && text != "" {
			return text
		}
	}
	return object.Key
}

// priceView resolves the price view for one object (products and
// variants share the same fields) in the shop default currency.
func priceView(data map[string]any) PriceView {
	return priceViewIn(data, defaultShopCurrency(), nil)
}

// priceViewIn resolves the price view in an explicit currency with
// the conversion fallback (nil rates = no conversion).
func priceViewIn(data map[string]any, currency string, rates map[string]map[string]float64) PriceView {
	price, err := productPriceIn(data, currency, rates)
	view := PriceView{Price: price}
	view.Format = price.String()
	if err != nil {
		// Unpriced objects render without a price instead of failing
		// the whole page; the format stays empty.
		view.Format = ""
		return view
	}
	view.Original = price
	return view
}

// applyCatalogDiscounts folds the applicable discounts into the price
// view (quantity discounts apply per order; the catalog shows the
// single-item price, so quantity is 1 here).
func applyCatalogDiscounts(view PriceView, discounts []Discount) PriceView {
	return applyDiscountsFor(view, discounts, "", "")
}

// catalogPrice is the price of a product for a shopper. A gift voucher
// costs what it is worth.
func catalogPrice(data map[string]any, currency string, rates map[string]map[string]float64, discounts []Discount, email, group string) PriceView {
	view := priceViewIn(data, currency, rates)
	if stringField(data, "product_type", "") == typeVoucher {
		return view
	}
	return applyDiscountsFor(view, discounts, email, group)
}

func applyDiscountsFor(view PriceView, discounts []Discount, email, group string) PriceView {
	if len(discounts) == 0 || view.Format == "" {
		return view
	}
	resolved, applied := resolvePriceFor(view.Original, 1, "", email, group, discounts)
	if len(applied) == 0 {
		return view
	}
	view.Price = resolved
	view.Applied = applied
	view.Before = view.Original.String()
	view.Format = resolved.String()
	return view
}

// catalogDataVisible builds the view data for the catalog page: category
// tree and product views, priced in an explicit currency (conversion via
// stored rates when a product lacks the price_<ccy> field). Products that
// are hidden for the shopper (productVisibleFor) never reach the catalog.
func catalogDataVisible(objects site.ObjectReader, activeCategory, currency, country, email, group string) (map[string]any, error) {
	if currency == "" {
		currency = defaultShopCurrency()
	}
	rates := exchangeRates(objects)
	products, err := loadProducts(objects)
	if err != nil {
		return nil, err
	}
	levels, err := loadStock(context.Background(), objects)
	if err != nil {
		slog.Warn("shop stock is not readable", "error", err)
	}
	locations := loadLocations(context.Background(), objects)
	discounts := loadDiscounts(objects)
	views := make([]ProductView, 0, len(products))
	byPath := map[string]int{}
	variants := []site.Object{}
	for _, object := range products {
		// Inherited children are the product's variants; they belong to
		// the product detail page, not the catalog.
		if parent := parentPath(object.Path); object.InheritParent || parent != productsFolder && strings.HasPrefix(parent, productsFolder+"/") {
			variants = append(variants, object)
			continue
		}
		// Visibility (Stufe 4): country/target-restricted products
		// stay out of the catalog for shoppers they do not apply to.
		if !productVisibleFor(object.Data, country, email, group) {
			continue
		}
		view := ProductView{
			Object: object, Price: catalogPrice(object.Data, currency, rates, discounts, email, group),
			Type: stringField(object.Data, "product_type", ""),
		}
		view.Available, view.Limited = levels.best(locations, country, strings.TrimPrefix(object.Path, productsFolder+"/"), object.Data)
		if view.Type == typeRental {
			view.Limited = false // the calendar decides
			view.Price = rentalPriceView(object.Data, currency, rates)
		}
		byPath[object.Path] = len(views)
		views = append(views, view)
	}
	// A product with variants shows the lowest price and the sum of them.
	for _, object := range variants {
		index, ok := byPath[parentPath(object.Path)]
		if !ok || !productVisibleFor(object.Data, country, email, group) {
			continue
		}
		view := &views[index]
		price := catalogPrice(object.Data, currency, rates, discounts, email, group)
		left, limited := levels.best(locations, country, strings.TrimPrefix(object.Path, productsFolder+"/"), object.Data)
		if len(view.Variants) == 0 {
			view.Price, view.Available, view.Limited = price, left, limited
		} else {
			view.From = view.From || price.Price.Amount != view.Price.Price.Amount
			if price.Format != "" && (view.Price.Format == "" || price.Price.Amount < view.Price.Price.Amount) {
				view.Price = price
			}
			view.Available += left
			view.Limited = view.Limited && limited
		}
		view.Variants = append(view.Variants, object)
	}
	categories := collectCategories(objects, categoriesFolder)
	// A category also shows the products of the categories below it.
	if activeCategory != "" {
		wanted := categoryRefs(categories, activeCategory, false)
		views = slices.DeleteFunc(views, func(view ProductView) bool { return !objectHasCategory(view.Object, wanted) })
	}
	return map[string]any{
		"Products":   views,
		"Categories": categories,
		"Category":   activeCategory,
		"Currency":   currency,
	}, nil
}

const catalogPageSize = 12

// searchProducts keeps the products whose title, text, number or category
// contains every word.
func searchProducts(views []ProductView, query string) []ProductView {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return views
	}
	found := make([]ProductView, 0, len(views))
	for _, view := range views {
		text := displayTitle(view.Object)
		for _, field := range []string{"description", "teaser", "sku", "ean"} {
			text += " " + stringField(view.Object.Data, field, "")
		}
		text = strings.ToLower(text + " " + strings.Join(countryListField(view.Object.Data, "categories"), " "))
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			found = append(found, view)
		}
	}
	return found
}

// sortProducts orders by "price", "-price" or "new"; otherwise the order
// of the titles stays.
func sortProducts(views []ProductView, order string) string {
	switch order {
	case "price":
		slices.SortStableFunc(views, func(a, b ProductView) int { return cmp.Compare(a.Price.Price.Amount, b.Price.Price.Amount) })
	case "-price":
		slices.SortStableFunc(views, func(a, b ProductView) int { return cmp.Compare(b.Price.Price.Amount, a.Price.Price.Amount) })
	case "new":
		slices.SortStableFunc(views, func(a, b ProductView) int { return cmp.Compare(b.Object.ID, a.Object.ID) })
	default:
		return ""
	}
	return order
}

// categoryRefs collects the keys and ids of a category and of everything
// below it.
func categoryRefs(categories []CategoryView, key string, inside bool) map[string]bool {
	refs := map[string]bool{}
	for _, category := range categories {
		match := inside || category.Key == key
		if match {
			refs[category.Key] = true
			refs[strconv.FormatInt(category.ID, 10)] = true
		}
		maps.Copy(refs, categoryRefs(category.Children, key, match))
	}
	return refs
}

// objectHasCategory checks the categories of a product: relations to
// shop_category objects, or the keys that older shops store in a
// multiselect or text field.
func objectHasCategory(object site.Object, wanted map[string]bool) bool {
	switch value := object.Data["categories"].(type) {
	case string:
		return slices.ContainsFunc(strings.Split(value, ","), func(key string) bool { return wanted[strings.TrimSpace(key)] })
	case []any:
		return slices.ContainsFunc(value, func(item any) bool {
			if reference, ok := item.(map[string]any); ok {
				item = reference["id"]
			}
			if number, ok := item.(float64); ok {
				item = int64(number)
			}
			return wanted[fmt.Sprint(item)]
		})
	}
	return false
}

// loadDiscounts reads the active shop_discount objects (active flag,
// normalized percent range). The optional target field restricts a
// discount to one customer e-mail or customer group; a missing/invalid
// target means "all" so existing discounts keep working unchanged.
func loadDiscounts(objects site.ObjectReader) []Discount {
	if !FeatureEnabled(FeatureDiscounts) {
		return nil
	}
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: "shop_discount", PerPage: 100,
	})
	if err != nil {
		return nil
	}
	discounts := make([]Discount, 0, len(page.Items))
	for _, object := range page.Items {
		data := object.Data
		discount := Discount{
			Type:      DiscountType(stringField(data, "kind", string(DiscountQuantity))),
			ValidFrom: stringField(data, "valid_from", ""),
			ValidTo:   stringField(data, "valid_to", ""),
			Code:      stringField(data, "code", ""),
		}
		discount.Percent = int64Field(data, "percent", 0)
		discount.MinQty = int64Field(data, "min_quantity", 1)
		discount.MaxRedemptions = int64Field(data, "max_redemptions", 0)
		discount.Target = DiscountTarget(stringField(data, "target", string(DiscountTargetAll)))
		discount.CustomerEmail = stringField(data, "customer_email", "")
		discount.Group = stringField(data, "group", "")
		discount.ID = object.Key
		discount.Active = boolField(data, "active", true)
		if discount.Percent > 0 && discount.Percent <= 100 {
			discounts = append(discounts, discount)
		}
	}
	return discounts
}

// customerForEmail resolves the stored shop_customer record for a
// checkout e-mail (published records only: the public reader cannot
// see unpublished ones, and checkout pricing must not leak them).
// Returns the group field ("" when unknown); an empty e-mail or an
// error yields "" so targeted discounts simply do not apply.
func customerForEmail(objects site.ObjectReader, email string) string {
	email = strings.TrimSpace(email)
	if email == "" || !FeatureEnabled(FeatureCustomers) {
		return ""
	}
	// The shop stores customers unpublished.
	found, err := storedObjects(context.Background(), objects, classCustomer, "email", email)
	if err != nil {
		slog.Warn("shop: the customer group is not readable", "error", err)
		return ""
	}
	for _, object := range found {
		if group := stringField(object.Data, "group", ""); group != "" {
			return group
		}
	}
	return ""
}

func stringField(data map[string]any, key, fallback string) string {
	if raw, ok := data[key]; ok {
		if text, ok := raw.(string); ok && text != "" {
			return text
		}
	}
	return fallback
}

func int64Field(data map[string]any, key string, fallback int64) int64 {
	if raw, ok := data[key]; ok {
		if value, err := parseMinorUnits(raw); err == nil {
			return value
		}
	}
	return fallback
}

func boolField(data map[string]any, key string, fallback bool) bool {
	if raw, ok := data[key]; ok {
		if value, ok := raw.(bool); ok {
			return value
		}
	}
	return fallback
}
