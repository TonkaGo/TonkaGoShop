package tonkagoshop

import (
	"bytes"
	"cmp"
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	shopadmin "github.com/TonkaGo/TonkaGoShop/admin"
	"github.com/TonkaGo/TonkaGoShop/shop"
)

type shopAdminPageData struct {
	Version string
	Section section
	Tabs    []section
	// Texts is the JSON dictionary of the admin script.
	Texts template.JS
	// Currency is the default currency of the shop.
	Currency string
}

// scriptTextPattern matches the t("...") literals of the admin script.
var scriptTextPattern = regexp.MustCompile(`\bt\(("(?:[^"\\]|\\.)*")`)

// adminScriptTexts lists the English texts used in admin.js.
var adminScriptTexts = sync.OnceValue(func() []string {
	script, err := fs.ReadFile(shopadmin.Files, "static/admin.js")
	if err != nil {
		panic(err)
	}
	var texts []string
	for _, match := range scriptTextPattern.FindAllSubmatch(script, -1) {
		var text string
		if err := json.Unmarshal(match[1], &text); err != nil {
			panic(err)
		}
		texts = append(texts, text)
	}
	return texts
})

// scriptDictionary translates the admin script texts for one user.
func scriptDictionary(t func(string) string) (template.JS, error) {
	dictionary := map[string]string{}
	for _, text := range adminScriptTexts() {
		dictionary[text] = t(text)
	}
	// json.Marshal escapes <, > and &, so no text can close the script tag.
	data, err := json.Marshal(dictionary)
	return template.JS(data), err
}

func serveAdmin(w http.ResponseWriter, r *http.Request) {
	t := bundle.Translator(r)
	// One shop installation owns a single shared catalog. Bind it to a
	// trusted deployment setting, never a client-selected site.
	caller, ok := bundle.RequestAccess(r)
	if ok && !caller.HasSiteKey(permissionManage, os.Getenv(shop.SiteKeyEnv)) {
		http.Error(w, t("Access denied."), http.StatusForbidden)
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, adminRoute), "/")
	switch {
	case path == "static/shop.css":
		serveStatic(w, "shop.css", "text/css; charset=utf-8")
		return
	case path == "static/admin.js":
		serveStatic(w, "admin.js", "text/javascript; charset=utf-8")
		return
	case strings.HasPrefix(path, "api/"):
		serveAPI(w, r, caller, ok, strings.TrimPrefix(path, "api/"))
		return
	}
	// One order opens in the list.
	if id, found := strings.CutPrefix(path, "orders/"); found {
		if _, err := strconv.ParseInt(id, 10, 64); err == nil {
			path = "orders"
		}
	}
	index := slices.IndexFunc(sections, func(entry section) bool { return entry.Key == path })
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	current := sections[index]
	// A saved tab or link of a feature that is off leads to the switches.
	if !shop.SectionEnabled(current.Key) {
		http.Redirect(w, r, adminRoute+"/features", http.StatusFound)
		return
	}
	tabs := slices.DeleteFunc(slices.Clone(sections), func(entry section) bool { return !shop.SectionEnabled(entry.Key) })
	lang := func() string { return cmp.Or(r.Header.Get("X-Tonkago-Language"), "en") }
	w.Header().Set("Cache-Control", "private, no-store")
	tmpl, err := template.New("layout.html").Funcs(template.FuncMap{"t": t, "lang": lang, "feature": shop.FeatureEnabled}).ParseFS(shopadmin.Files,
		"templates/layout.html", "templates/dialog.html", "templates/"+current.template(),
	)
	if err != nil {
		http.Error(w, t("Could not load template."), http.StatusInternalServerError)
		return
	}
	texts, err := scriptDictionary(t)
	if err != nil {
		http.Error(w, t("Could not render template."), http.StatusInternalServerError)
		return
	}
	var output bytes.Buffer
	data := shopAdminPageData{Version: BundleManifest.Version, Texts: texts, Currency: shop.Currency(), Section: current, Tabs: tabs}
	if err := tmpl.ExecuteTemplate(&output, "layout.html", data); err != nil {
		http.Error(w, t("Could not render template."), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(output.Bytes())
}

func serveStatic(w http.ResponseWriter, name, contentType string) {
	data, err := fs.ReadFile(shopadmin.Files, "static/"+name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data)
}
