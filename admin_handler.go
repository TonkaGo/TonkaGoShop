package tonkagoshop

import (
	"bytes"
	"html/template"
	"io/fs"
	"net/http"
	"strings"

	shopadmin "github.com/TonkaGo/TonkaGoShop/admin"
)

func serveAdmin(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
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

	templateName := "overview.html"
	switch {
	case strings.HasSuffix(path, "/products"):
		templateName = "products.html"
	case strings.HasSuffix(path, "/orders") || strings.Contains(path, "/orders/"):
		templateName = "orders.html"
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
	if err := tmpl.ExecuteTemplate(&output, "layout.html", nil); err != nil {
		http.Error(w, "failed to render shop template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(output.Bytes())
}
