package tonkagoshop

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoShop/shop"
	"github.com/TonkaGo/TonkaGoShop/translations"
)

// Manifest describes the bundle without depending on TonkaGoCore internals.
type Manifest struct {
	Key         string           `json:"key"`
	Name        string           `json:"name"`
	Version     string           `json:"version"`
	Description string           `json:"description"`
	Navigation  []NavigationItem `json:"navigation"`
	Routes      []Route          `json:"routes"`
	ClassKeys   []string         `json:"class_keys"`
	BrickKeys   []string         `json:"brick_keys"`
}

type NavigationItem struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Icon   string `json:"icon,omitempty"`
	Parent string `json:"parent,omitempty"`
	Route  string `json:"route"`
}

type Route struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// BundleManifest is the immutable public description of the initial shop bundle.
var BundleManifest = tonkago.BundleManifest{
	Key:               "shop",
	Name:              "TonkaGoShop",
	Version:           "0.2.0-beta.1",
	Description:       "E-commerce bundle for TonkaGo",
	StudioModule:      "/studio-module.js",
	Permissions:       []string{"shop.manage"},
	PermissionCatalog: []tonkago.BundlePermission{{Key: "shop.manage", Label: "Manage shop"}},
	Navigation: []tonkago.BundleNavigationItem{
		{Key: "shop", Label: "Shop", Icon: "shopping_cart", Route: "/admin/plugins/shop", Sidebar: true},
		{Key: "shop-products", Label: "Products", Parent: "shop", Route: "/admin/plugins/shop/products"},
		{Key: "shop-orders", Label: "Orders", Parent: "shop", Route: "/admin/plugins/shop/orders"},
		{Key: "shop-reservations", Label: "Reservations", Parent: "shop", Route: "/admin/plugins/shop/reservations"},
	},
	Routes: []tonkago.BundleRoute{
		{Method: "GET", Path: "/admin/plugins/shop"},
		{Method: "GET", Path: "/admin/plugins/shop/products"},
		{Method: "GET", Path: "/admin/plugins/shop/orders"},
		{Method: "GET", Path: "/admin/plugins/shop/orders/{id}"},
		{Method: "GET", Path: "/admin/plugins/shop/reservations"},
		{Method: "GET", Path: "/admin/plugins/shop/shipping"},
		{Method: "GET", Path: "/admin/plugins/shop/discounts"},
		{Method: "GET", Path: "/admin/plugins/shop/customers"},
		{Method: "GET", Path: "/admin/plugins/shop/payments"},
		{Method: "GET", Path: "/admin/plugins/shop/currencies"},
		{Method: "GET", Path: "/admin/plugins/shop/redemptions"},
	},
	ClassKeys: []string{"Product", "CartItem", "Cart", "Order"},
	// The three shop bricks ship inside this bundle (bricks/); a
	// project bricks folder with the same key overrides them.
	BrickKeys: []string{"shop-product-list", "shop-cart", "shop-add-to-cart"},
}

// Bundle implements the public TonkaGo bundle contract.
var (
	_ tonkago.Bundle   = shopBundle{}
	_ bundle.HostAware = shopBundle{}
)

type shopBundle struct{}

func (shopBundle) Manifest() tonkago.BundleManifest {
	return BundleManifest
}

// BindHost connects the public forms of the shop to the host.
func (shopBundle) BindHost(host bundle.Host) { shop.BindHost(host) }

func (shopBundle) AdminHandler() http.Handler {
	return http.HandlerFunc(serveAdmin)
}

// Bundle returns the TonkaGoShop bundle for registration with tonkago.WithBundle.
func Bundle() tonkago.Bundle {
	return shopBundle{}
}

// Translations exposes the shop UI catalogs (domain "shop"); the core
// installs missing keys at startup without overwriting existing ones.
func (shopBundle) Translations() []bundle.TranslationCatalog {
	catalogs, err := translations.Catalogs()
	if err != nil {
		panic(err)
	}
	return catalogs
}
