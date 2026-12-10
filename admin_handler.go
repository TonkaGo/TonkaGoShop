package tonkagoshop

import (
	"bytes"
	"html/template"
	"io/fs"
	"net/http"
	"strings"

	shopadmin "github.com/TonkaGo/TonkaGoShop/admin"
)

type shopAdminPageData struct {
	Version string
}

func serveAdmin(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/admin/plugins/shop/studio-module.js" {
		data, err := fs.ReadFile(shopadmin.Files, "static/studio-module.js")
		if err != nil {
			http.Error(w, "failed to load shop studio module", http.StatusInternalServerError)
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
	}

	tmpl, err := template.ParseFS(shopadmin.Files,
		"templates/layout.html",
		"templates/"+templateName,
	)
	if err != nil {
		http.Error(w, "failed to load shop template", http.StatusInternalServerError)
		return
	}

	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, "layout.html", shopAdminPageData{Version: BundleManifest.Version}); err != nil {
		http.Error(w, "failed to render shop template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(output.Bytes())
}
