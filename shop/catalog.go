package shop

import (
	"context"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

const (
	classCategory = "shop_category"
	classVariant  = "shop_variant"
	// CurrencyEnv selects the display currency (TONKAGO_SHOP_CURRENCY).
	currencyEnv = "TONKAGO_SHOP_CURRENCY"
)

// CategoryView is one catalog category with its children.
type CategoryView struct {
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
}

// ProductView is one catalog/product entry with a resolved price.
type ProductView struct {
	Object   site.Object
	Price    PriceView
	Variants []site.Object // child variant objects (empty until inheritance ships)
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
				Key:   child.Key,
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
	if len(discounts) == 0 || view.Format == "" {
		return view
	}
	resolved, applied := resolvePrice(view.Original, 1, "", discounts)
	if len(applied) == 0 {
		return view
	}
	view.Price = resolved
	view.Applied = applied
	view.Format = resolved.String()
	return view
}

// catalogData builds the view data for the catalog page: categories
// tree, product views with prices, and the active category (if any).
func catalogData(objects site.ObjectReader, activeCategory string) (map[string]any, error) {
	return catalogDataIn(objects, activeCategory, defaultShopCurrency())
}

// catalogDataIn is catalogData priced in an explicit currency
// (shopper-selected; conversion via stored rates when a product
// lacks the price_<ccy> field). Products hidden for the anonymous
// shopper (country-restricted or customer/group-targeted, see
// productVisibleFor) never reach the catalog.
func catalogDataIn(objects site.ObjectReader, activeCategory, currency string) (map[string]any, error) {
	return catalogDataVisible(objects, activeCategory, currency, "", "", "")
}

// catalogDataVisible is catalogDataIn additionally filtered by
// product visibility for a known shopper (country/email/group).
func catalogDataVisible(objects site.ObjectReader, activeCategory, currency, country, email, group string) (map[string]any, error) {
	if currency == "" {
		currency = defaultShopCurrency()
	}
	rates := exchangeRates(objects)
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classProduct, Order: "title asc", PerPage: 100,
	})
	if err != nil {
		return nil, fmt.Errorf("list shop products: %w", err)
	}
	discounts := loadDiscounts(objects)
	views := make([]ProductView, 0, len(page.Items))
	for _, object := range page.Items {
		// Inherited children are the product's variants; they belong to
		// the product detail page, not the catalog.
		if object.InheritParent {
			continue
		}
		// Visibility (Stufe 4): country/target-restricted products
		// stay out of the catalog for shoppers they do not apply to.
		if !productVisibleFor(object.Data, country, email, group) {
			continue
		}
		views = append(views, ProductView{Object: object, Price: applyCatalogDiscounts(priceViewIn(object.Data, currency, rates), discounts)})
	}
	// Category filter: a product matches when its categories
	// multiselect contains the requested key.
	if activeCategory != "" {
		filtered := make([]ProductView, 0, len(views))
		for _, view := range views {
			if objectHasCategory(view.Object, activeCategory) {
				filtered = append(filtered, view)
			}
		}
		views = filtered
	}
	categories := collectCategories(objects, categoriesFolder)
	return map[string]any{
		"Products":   views,
		"Categories": categories,
		"Category":   activeCategory,
		"Currency":   currency,
	}, nil
}

// objectHasCategory checks the categories multiselect (string value or
// comma-separated list) against the requested key.
func objectHasCategory(object site.Object, key string) bool {
	raw, ok := object.Data["categories"]
	if !ok {
		return false
	}
	switch value := raw.(type) {
	case string:
		for _, part := range strings.Split(value, ",") {
			if strings.TrimSpace(part) == key {
				return true
			}
		}
	case []any:
		for _, item := range value {
			if text, ok := item.(string); ok && text == key {
				return true
			}
		}
	}
	return false
}

// loadDiscounts reads the active shop_discount objects (active flag,
// normalized percent range). The optional target field restricts a
// discount to one customer e-mail or customer group; a missing/invalid
// target means "all" so existing discounts keep working unchanged.
func loadDiscounts(objects site.ObjectReader) []Discount {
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
	if email == "" {
		return ""
	}
	page, err := objects.List(context.Background(), site.ObjectFilter{
		ClassKey: classCustomer, PerPage: 200,
		Fields: []site.ObjectCondition{{Field: "email", Value: email}},
	})
	if err != nil || len(page.Items) == 0 {
		return ""
	}
	// The condition match is exact on the stored value; a stored
	// mixed-case address must still resolve for a lower-case input.
	for _, object := range page.Items {
		if strings.EqualFold(stringField(object.Data, "email", ""), email) {
			return stringField(object.Data, "group", "")
		}
	}
	return stringField(page.Items[0].Data, "group", "")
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
