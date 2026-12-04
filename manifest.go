package tonkagoshop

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
var BundleManifest = Manifest{
	Key:         "shop",
	Name:        "TonkaGoShop",
	Version:     "0.1.0",
	Description: "E-commerce bundle for TonkaGo",
	Navigation: []NavigationItem{
		{Key: "shop", Label: "Shop", Icon: "storefront", Route: "/admin/plugins/shop"},
		{Key: "shop-products", Label: "Products", Parent: "shop", Route: "/admin/plugins/shop/products"},
		{Key: "shop-orders", Label: "Orders", Parent: "shop", Route: "/admin/plugins/shop/orders"},
	},
	Routes: []Route{
		{Method: "GET", Path: "/admin/plugins/shop"},
		{Method: "GET", Path: "/admin/plugins/shop/products"},
		{Method: "GET", Path: "/admin/plugins/shop/orders"},
		{Method: "GET", Path: "/admin/plugins/shop/orders/{id}"},
	},
	ClassKeys: []string{"Product", "CartItem", "Cart", "Order"},
	BrickKeys: []string{"product-list", "cart", "checkout", "add-to-cart"},
}
