package tonkagoshop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore"
	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoShop/shop"
	"github.com/TonkaGo/TonkaGoShop/templates"
	"github.com/TonkaGo/TonkaGoShop/translations"
)

// Version of the bundle, shown in the Studio.
const Version = "2026.12.2-beta"

const (
	adminRoute       = "/admin/plugins/shop"
	permissionManage = "shop.manage"
)

// section is one admin page: an entry of the shop navigation and a tab.
type section struct{ Key, Label, Icon string }

// Route of the page. The overview has the key "".
func (s section) Route() string {
	if s.Key == "" {
		return adminRoute
	}
	return adminRoute + "/" + s.Key
}

func (s section) template() string {
	if s.Key == "" {
		return "overview.html"
	}
	return s.Key + ".html"
}

var sections = []section{
	{"", "Overview", "storefront"},
	{"orders", "Orders", "receipt_long"},
	{"products", "Products", "category"},
	{"reservations", "Reservations", "event"},
	{"returns", "Returns", "assignment_return"},
	{"reviews", "Reviews", "reviews"},
	{"customers", "Customers", "group"},
	{"discounts", "Discounts", "percent"},
	{"redemptions", "Redemptions", "confirmation_number"},
	{"vouchers", "Gift vouchers", "redeem"},
	{"shipping", "Shipping", "local_shipping"},
	{"payments", "Payments", "payments"},
	{"taxes", "Taxes", "account_balance"},
	{"currencies", "Currencies", "currency_exchange"},
	{"company", "Company", "business"},
	{"locations", "Locations", "location_on"},
	{"features", "Features", "tune"},
	{"setup", "Setup", "settings"},
}

// BundleManifest is the immutable public description of the shop bundle.
var BundleManifest = tonkago.BundleManifest{
	Key:               "shop",
	Name:              "TonkaGoShop",
	Version:           Version,
	MinCore:           "2026.12.0",
	MinStudio:         "2026.12.0",
	Description:       "E-commerce bundle for TonkaGo",
	Permissions:       []string{permissionManage},
	PermissionCatalog: []tonkago.BundlePermission{{Key: permissionManage, Label: "Manage shop"}},
	Navigation:        navigation(),
	Routes:            routes(),
	ClassKeys: []string{
		"shop_product", "shop_category", "shop_order", "shop_customer", "shop_reservation", "shop_reservation_contact",
		"shop_shipping", "shop_payment", "shop_discount", "shopredemption", "shop_currency", "shop_tax", "shop_ledger",
		"shop_company", "shop_voucher", "shop_return", "shop_review", "shop_settings", "shop_location",
	},
	// The three shop bricks ship inside this bundle (bricks/); a
	// project bricks folder with the same key overrides them.
	BrickKeys: []string{"shop-product-list", "shop-cart", "shop-add-to-cart"},
}

func navigation() []tonkago.BundleNavigationItem {
	items := []tonkago.BundleNavigationItem{
		{Key: "shop", Label: "Shop", PageLabel: "Overview", Icon: "storefront", Route: adminRoute, Sidebar: true, Permission: permissionManage},
	}
	for _, entry := range sections[1:] {
		items = append(items, tonkago.BundleNavigationItem{
			Key: "shop-" + entry.Key, Label: entry.Label, Icon: entry.Icon, Parent: "shop", Route: entry.Route(), Permission: permissionManage,
		})
	}
	return items
}

func routes() []tonkago.BundleRoute {
	list := []tonkago.BundleRoute{
		{Method: "GET", Path: adminRoute + "/orders/{id}"},
		{Method: "GET", Path: adminRoute + "/api/summary"},
		{Method: "GET", Path: adminRoute + "/api/stock"},
		{Method: "POST", Path: adminRoute + "/api/stock"},
		{Method: "GET", Path: adminRoute + "/api/gateways"},
		{Method: "GET", Path: adminRoute + "/api/voucher-code"},
		{Method: "GET", Path: adminRoute + "/api/features"},
		{Method: "POST", Path: adminRoute + "/api/features"},
		{Method: "GET", Path: adminRoute + "/api/setup"},
		{Method: "POST", Path: adminRoute + "/api/setup"},
	}
	for _, entry := range sections {
		list = append(list, tonkago.BundleRoute{Method: "GET", Path: entry.Route()})
	}
	return list
}

// Bundle implements the public TonkaGo bundle contract.
var (
	_ tonkago.Bundle   = shopBundle{}
	_ bundle.HostAware = shopBundle{}

	_ bundle.TemplateProvider       = shopBundle{}
	_ bundle.PageControllerProvider = shopBundle{}
	_ bundle.PublicRouteProvider    = shopBundle{}
	_ bundle.NavigationFilter       = shopBundle{}
	_ tonkago.HookProvider          = shopBundle{}
	_ bundle.CronJobProvider        = shopBundle{}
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

// NavigationVisible hides the Studio entries of features that are off.
func (shopBundle) NavigationVisible(_ context.Context, key string) bool {
	return shop.SectionEnabled(strings.TrimPrefix(key, "shop-"))
}

// Templates are the page and mail templates of the shop. A project
// template with the same name wins.
func (shopBundle) Templates() fs.FS { return templates.Files }

// PageControllers fill the page templates.
func (shopBundle) PageControllers() []site.Registration { return shop.Registrations() }

// Hooks keep stock and status mails in step with changed orders.
func (shopBundle) Hooks() []tonkago.HookRegistration { return shop.Hooks() }

// CronJobs cancel orders that nobody paid online.
func (shopBundle) CronJobs() []bundle.CronJob {
	return []bundle.CronJob{{Name: "cancel-unpaid", Every: time.Hour, Run: shop.CancelUnpaid}}
}

// PublicRoutes serves the style sheet and script of the shop pages, the
// invoice file and the way to a payment service.
func (shopBundle) PublicRoutes() []bundle.PublicRoute {
	return []bundle.PublicRoute{
		{Method: http.MethodGet, Path: "/shop.css", Handler: publicFile("shop.css", "text/css; charset=utf-8")},
		{Method: http.MethodGet, Path: "/shop.js", Handler: publicFile("shop.js", "text/javascript; charset=utf-8")},
		{Method: http.MethodGet, Path: "/invoice.pdf", Handler: http.HandlerFunc(shop.ServeInvoice)},
		{Method: http.MethodGet, Path: "/pay", Handler: http.HandlerFunc(shop.ServePayment)},
		{Method: http.MethodPost, Path: "/payments/{gateway}", Handler: http.HandlerFunc(shop.ServeNotification)},
	}
}

func publicFile(name, contentType string) http.Handler {
	data, err := fs.ReadFile(templates.Public, "public/"+name)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("ETag", etag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	})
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
