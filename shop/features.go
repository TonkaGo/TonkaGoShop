package shop

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// The settings hold which functions the shop uses. The operator changes
// them under Shop > Features; without the object the defaults apply.
const (
	classSettings  = "shop_settings"
	settingsFolder = "/shop-einstellungen"
)

// Keys of the features.
const (
	FeatureStock      = "stock"
	FeatureShipping   = "shipping"
	FeatureTaxes      = "taxes"
	FeatureDiscounts  = "discounts"
	FeatureVouchers   = "vouchers"
	FeatureCustomers  = "customers"
	FeatureReviews    = "reviews"
	FeatureReturns    = "returns"
	FeatureRental     = "rental"
	FeatureCurrencies = "currencies"
	FeatureLocations  = "locations"
)

// Feature is a part of the shop that can be switched off. Its pages then
// disappear from the Studio and from the website; stored data stays.
type Feature struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	Icon  string `json:"icon"`
	// Small shops start with the features that have this mark.
	Small bool `json:"small"`
	// Standard is the state before the operator chooses.
	Standard bool `json:"standard"`
	Enabled  bool `json:"enabled"`
	// Sections are the admin pages of the feature.
	Sections []string `json:"-"`
}

var features = []Feature{
	{Key: FeatureStock, Label: "Stock", Icon: "inventory_2", Small: true, Standard: true,
		Hint: "Counts the pieces that are left. Without it, every product can always be ordered."},
	{Key: FeatureShipping, Label: "Shipping and pickup", Icon: "local_shipping", Small: true, Standard: true, Sections: []string{"shipping"},
		Hint: "Shipping methods with prices by weight and country. Switch it off if you sell only services or downloads."},
	{Key: FeatureTaxes, Label: "Taxes", Icon: "account_balance", Small: true, Standard: true, Sections: []string{"taxes"},
		Hint: "Shows the tax included in the price. Switch it off only if your business does not charge VAT."},
	{Key: FeatureDiscounts, Label: "Discounts", Icon: "percent", Standard: true, Sections: []string{"discounts", "redemptions"},
		Hint: "Volume discounts, promotions and discount codes. Without it, the regular prices apply."},
	{Key: FeatureVouchers, Label: "Gift vouchers", Icon: "redeem", Standard: true, Sections: []string{"vouchers"},
		Hint: "Sells and redeems gift vouchers. Without it, customers cannot redeem vouchers that were already sold."},
	{Key: FeatureCustomers, Label: "Customer accounts", Icon: "group", Standard: true, Sections: []string{"customers"},
		Hint: "Sign-in by email, order overview, wish list and customer groups. Without it, everyone orders as a guest."},
	{Key: FeatureReviews, Label: "Reviews", Icon: "reviews", Standard: true, Sections: []string{"reviews"},
		Hint: "Customers rate products they have bought. This needs customer accounts."},
	{Key: FeatureReturns, Label: "Returns", Icon: "assignment_return", Standard: true, Sections: []string{"returns"},
		Hint: "Customers request a return on their order page."},
	{Key: FeatureRental, Label: "Rental", Icon: "event", Standard: true, Sections: []string{"reservations"},
		Hint: "Products with a price per day and a calendar. Without it, rental products are hidden."},
	{Key: FeatureCurrencies, Label: "Several currencies", Icon: "currency_exchange", Standard: true, Sections: []string{"currencies"},
		Hint: "Visitors choose the currency. Without it, only the currency of the shop applies."},
	{Key: FeatureLocations, Label: "Several locations", Icon: "location_on", Sections: []string{"locations"},
		Hint: "Branches with their own stock, delivery area, pickup and company. Each order goes to one location."},
}

// settingsLifetime limits how long another instance shows an old state.
const settingsLifetime = 10 * time.Second

// settingsCache keeps the switches, because one page asks many times.
type settingsCache struct {
	mu     sync.Mutex
	values map[string]bool
	read   time.Time
}

func (c *settingsCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read = time.Time{}
}

// featureStore is implemented by a Store that knows the switches.
type featureStore interface {
	featureSwitches() map[string]bool
}

// FeatureEnabled reports whether the shop uses a feature.
func FeatureEnabled(key string) bool {
	index := slices.IndexFunc(features, func(feature Feature) bool { return feature.Key == key })
	if index < 0 {
		return false
	}
	if store, ok := currentStore().(featureStore); ok {
		if value, chosen := store.featureSwitches()[key]; chosen {
			return value
		}
	}
	return features[index].Standard
}

// SectionEnabled reports whether an admin page belongs to a used feature.
func SectionEnabled(section string) bool {
	for _, feature := range features {
		if slices.Contains(feature.Sections, section) {
			return FeatureEnabled(feature.Key)
		}
	}
	return true
}

// Features lists all features with their state.
func Features() []Feature {
	list := slices.Clone(features)
	for i := range list {
		list[i].Enabled = FeatureEnabled(list[i].Key)
	}
	return list
}

// featureMap is what the page templates read: .Controller.Features.reviews.
func featureMap() map[string]bool {
	states := make(map[string]bool, len(features))
	for _, feature := range features {
		states[feature.Key] = FeatureEnabled(feature.Key)
	}
	return states
}

// featureSwitches reads what the operator chose. When the database does not
// answer, the last known state stays.
func (s *hostStore) featureSwitches() map[string]bool {
	s.settings.mu.Lock()
	defer s.settings.mu.Unlock()
	if time.Since(s.settings.read) < settingsLifetime {
		return s.settings.values
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	object, err := s.settingsObject(ctx)
	if err != nil {
		slog.Warn("shop: the feature settings are not readable", "error", err)
		return s.settings.values
	}
	values := map[string]bool{}
	if object != nil {
		for _, feature := range features {
			if _, chosen := object.Data[feature.Key]; chosen {
				values[feature.Key] = boolField(object.Data, feature.Key, feature.Standard)
			}
		}
	}
	s.settings.values, s.settings.read = values, time.Now()
	return values
}

// settingsObject is the first object of the class, nil without one.
func (s *hostStore) settingsObject(ctx context.Context) (found *site.Object, err error) {
	err = s.query(ctx, classSettings, bundle.ObjectQuery{}, func(object site.Object) {
		if found == nil {
			found = &object
		}
	})
	return found, err
}

// SaveFeatures stores the switches. Features that are not named keep
// their state.
func SaveFeatures(ctx context.Context, states map[string]bool) error {
	store, ok := currentStore().(*hostStore)
	if !ok {
		return setupError("The bundle is not registered.")
	}
	for key := range states {
		if !slices.ContainsFunc(features, func(feature Feature) bool { return feature.Key == key }) {
			return bundle.ErrInvalid
		}
	}
	classes, err := store.host.Classes(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(classes, func(class bundle.ClassInfo) bool { return class.Key == classSettings }) {
		return setupError("Install the shop under Setup first.")
	}
	unlock, err := store.Lock(ctx, "settings")
	if err != nil {
		return err
	}
	defer unlock()
	defer store.settings.clear()
	object, err := store.settingsObject(ctx)
	if err != nil {
		return err
	}
	data := map[string]any{}
	for _, feature := range features {
		data[feature.Key] = feature.Standard
		if object != nil {
			data[feature.Key] = boolField(object.Data, feature.Key, feature.Standard)
		}
		if state, named := states[feature.Key]; named {
			data[feature.Key] = state
		}
	}
	if object != nil {
		// The object is published, so a change alone would stay a draft.
		if err = store.host.UpdateObject(ctx, store.access, object.ID, data); err == nil {
			err = store.host.PublishObject(ctx, store.access, object.ID)
		}
	} else {
		var folder int64
		if folder, err = store.host.EnsureFolder(ctx, store.access, settingsFolder); err == nil {
			_, err = store.host.CreateObject(ctx, store.access, bundle.NewObject{ParentID: &folder, Key: "funktionen", ClassKey: classSettings, Data: data, Published: true})
		}
	}
	if err != nil {
		return fmt.Errorf("save shop features: %w", err)
	}
	return nil
}

// withFeatures gives a page the switches. A page whose feature is off
// answers with status 404 and Off.
func withFeatures(feature string, page documentPage) documentPage {
	return func(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
		if feature != "" && !FeatureEnabled(feature) {
			privatePage(request)
			if request.Response != nil {
				request.Response.SetStatus(404)
			}
			return map[string]any{"Off": true, "Features": featureMap(), "Links": linksFor(ctx, request.SiteKey, request.Language)}, nil
		}
		data, err := page(ctx, request)
		if data != nil {
			data["Off"], data["Features"] = false, featureMap()
		}
		return data, err
	}
}

type documentPage = func(context.Context, site.DocumentRequest) (map[string]any, error)

const featureOff = "This function is not available in this shop."

// onlyWith refuses the form of a feature that is off.
func onlyWith(feature, field string, form documentForm) documentForm {
	return func(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
		if !FeatureEnabled(feature) {
			return site.FormResult{Errors: map[string]string{field: featureOff}}, nil
		}
		return form(ctx, request)
	}
}

// soldType reports whether the shop sells products of this type now.
func soldType(data map[string]any) bool {
	switch strings.TrimSpace(stringField(data, "product_type", "")) {
	case typeRental:
		return FeatureEnabled(FeatureRental)
	case typeVoucher:
		return FeatureEnabled(FeatureVouchers)
	}
	return true
}
