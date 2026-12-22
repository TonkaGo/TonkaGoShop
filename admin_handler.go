package tonkagoshop

import (
	"bytes"
	"github.com/TonkaGo/TonkaGoCore/bundle"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"

	shopadmin "github.com/TonkaGo/TonkaGoShop/admin"
)

type shopAdminPageData struct {
	Version string
	// OrderDocumentID exposes TONKAGO_SHOP_ORDER_DOCUMENT_ID to the
	// admin pages (tracking mail recipient document).
	OrderDocumentID int64
}

func orderDocumentID() int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("TONKAGO_SHOP_ORDER_DOCUMENT_ID")), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

func serveAdmin(w http.ResponseWriter, r *http.Request) {
	// One shop installation owns a single shared catalog. Bind it to a
	// trusted deployment setting, never a client-selected site.
	if caller, ok := bundle.RequestAccess(r); ok && !caller.HasSiteKey("shop.manage", os.Getenv("TONKAGO_SHOP_SITE_KEY")) {
		http.Error(w, bundle.Translator(r)("Access denied."), http.StatusForbidden)
		return
	}
	path := r.URL.Path
	if path == "/admin/plugins/shop/studio-module.js" {
		data, err := fs.ReadFile(shopadmin.Files, "static/studio-module.js")
		if err != nil {
			http.Error(w, bundle.Translator(r)("Could not load module."), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(data)
		return
	}
	if strings.HasSuffix(path, "/static/shop.css") {
		data, err := fs.ReadFile(shopadmin.Files, "static/shop.css")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(data)
		return
	}
	if strings.HasSuffix(path, "/static/admin.js") {
		data, err := fs.ReadFile(shopadmin.Files, "static/admin.js")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(data)
		return
	}

	templateName := "overview.html"
	switch {
	case strings.HasSuffix(path, "/products"):
		templateName = "products.html"
	case strings.HasSuffix(path, "/orders") || strings.Contains(path, "/orders/"):
		templateName = "orders.html"
	case strings.HasSuffix(path, "/reservations"):
		templateName = "reservations.html"
	case strings.HasSuffix(path, "/shipping"):
		templateName = "shipping.html"
	case strings.HasSuffix(path, "/discounts"):
		templateName = "discounts.html"
	case strings.HasSuffix(path, "/customers"):
		templateName = "customers.html"
	case strings.HasSuffix(path, "/payments"):
		templateName = "payments.html"
	case strings.HasSuffix(path, "/currencies"):
		templateName = "currencies.html"
	case strings.HasSuffix(path, "/redemptions"):
		templateName = "redemptions.html"
	}

	t := bundle.Translator(r)
	lang := func() string {
		if lang := r.Header.Get("X-Tonkago-Language"); lang != "" {
			return lang
		}
		return "en"
	}
	w.Header().Set("Cache-Control", "private, no-store")
	tmpl, err := template.New("layout.html").Funcs(template.FuncMap{"t": t, "lang": lang}).ParseFS(shopadmin.Files,
		"templates/layout.html",
		"templates/"+templateName,
	)
	if err != nil {
		http.Error(w, bundle.Translator(r)("Could not load template."), http.StatusInternalServerError)
		return
	}

	var output bytes.Buffer
	data := shopAdminPageData{Version: BundleManifest.Version, OrderDocumentID: orderDocumentID()}
	if err := tmpl.ExecuteTemplate(&output, "layout.html", data); err != nil {
		http.Error(w, bundle.Translator(r)("Could not render template."), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(output.Bytes())
}
