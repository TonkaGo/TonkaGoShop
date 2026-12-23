package shop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoShop/classes"
)

// Setup installs what the shop keeps in the CMS: object classes, pages, mail
// documents and default data. Templates, styles, scripts and controllers are
// part of the binary and leave no files behind. Objects, classes and bricks
// belong to the operator: the shop never deletes them, only its pages on
// request.
type Setup struct {
	host     bundle.Host
	access   bundle.Access
	schema   bundle.SchemaHost
	siteKey  string
	language []bundle.Language
}

// SetupError is a problem the operator can solve. Text is the English
// pattern, so the admin page can show it in the language of the user.
type SetupError struct {
	Text string
	Args []any
}

func (e *SetupError) Error() string { return "shop setup: " + fmt.Sprintf(e.Text, e.Args...) }

func setupError(text string, args ...any) error { return &SetupError{Text: text, Args: args} }

// SiteKeyEnv names the website of the shop.
const SiteKeyEnv = "TONKAGO_SHOP_SITE_KEY"

// NewSetup works with the rights of the caller.
func NewSetup(ctx context.Context, access bundle.Access) (*Setup, error) {
	store, ok := currentStore().(*hostStore)
	if !ok {
		return nil, setupError("The bundle is not registered.")
	}
	schema, ok := store.host.(bundle.SchemaHost)
	if !ok {
		return nil, setupError("The TonkaGo version is too old for this bundle.")
	}
	languages, err := store.host.Languages(ctx)
	if err != nil {
		return nil, err
	}
	return &Setup{
		host: store.host, access: access, schema: schema, language: languages,
		siteKey: cmp.Or(strings.TrimSpace(os.Getenv(SiteKeyEnv)), "default"),
	}, nil
}

// providerList is the select list of the payment methods.
const providerList = "shop_providers"

// Schema is the data model of the shop. The select list of the payment
// methods also holds the ones of the registered gateways.
func Schema() (bundle.Schema, error) {
	var schema bundle.Schema
	if err := json.Unmarshal(classes.Schema, &schema); err != nil {
		return schema, err
	}
	for i, list := range schema.SelectOptions {
		if list.Key != providerList {
			continue
		}
		options := []map[string]string{}
		if err := json.Unmarshal(list.Options, &options); err != nil {
			return schema, fmt.Errorf("select list %s: %w", list.Key, err)
		}
		for _, method := range GatewayMethods() {
			if !slices.ContainsFunc(options, func(option map[string]string) bool { return option["value"] == method.Key }) {
				options = append(options, map[string]string{"value": method.Key, "label": method.Label})
			}
		}
		data, err := json.Marshal(options)
		if err != nil {
			return schema, err
		}
		schema.SelectOptions[i].Options = data
	}
	return schema, nil
}

// upgradeSchema adds new fields to the classes of an installed shop at the
// start, before the forms write them.
func (s *hostStore) upgradeSchema() {
	schemaHost, ok := s.host.(bundle.SchemaHost)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	known, err := s.host.Classes(ctx)
	if err == nil && !slices.ContainsFunc(known, func(class bundle.ClassInfo) bool { return class.Key == classOrder }) {
		return
	}
	schema, schemaErr := Schema()
	if err = errors.Join(err, schemaErr); err == nil {
		err = schemaHost.InstallSchema(ctx, s.host.SystemAccess("shop schema upgrade"), schema)
	}
	if err != nil {
		slog.Error("shop: the classes could not be upgraded, use Shop > Setup", "error", err)
	}
}

// SetupPage is one page or mail document of the shop.
type SetupPage struct {
	ID        int64  `json:"id,omitempty"`
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"`
	Published bool   `json:"published"`
}

// SetupLanguage is the state of one content language.
type SetupLanguage struct {
	Code  string      `json:"code"`
	Name  string      `json:"name"`
	Root  string      `json:"root"`
	Pages []SetupPage `json:"pages"`

	rootID int64
	rootOK bool
}

// SetupStatus is what the setup page shows.
type SetupStatus struct {
	Site           string          `json:"site"`
	Installed      bool            `json:"installed"`
	MissingClasses []string        `json:"missing_classes"`
	Languages      []SetupLanguage `json:"languages"`
	Objects        map[string]int  `json:"objects"`
}

// PageNames are the English names of the pages and mails.
func PageNames() []string {
	names := make([]string, 0, len(pageSpecs))
	for _, spec := range pageSpecs {
		names = append(names, spec.name)
	}
	return names
}

type pageSpec struct {
	template string
	name     string // English, for the setup page
	keys     [5]string
	titles   [5]string
	hidden   bool
}

// Page keys and titles in English, German, French, Italian and Spanish.
var pageLanguages = []string{"en", "de", "fr", "it", "es"}

var pageSpecs = []pageSpec{
	{templateCatalog, "Catalog", [5]string{"shop", "shop", "boutique", "shop", "tienda"}, [5]string{"Shop", "Shop", "Boutique", "Shop", "Tienda"}, false},
	{templateProduct, "Product", [5]string{"product", "produkt", "produit", "prodotto", "producto"}, [5]string{"Product", "Produkt", "Produit", "Prodotto", "Producto"}, true},
	{templateCart, "Cart", [5]string{"cart", "warenkorb", "panier", "carrello", "carrito"}, [5]string{"Cart", "Warenkorb", "Panier", "Carrello", "Carrito"}, true},
	{templateCheckout, "Checkout", [5]string{"checkout", "bestellung", "commande", "cassa", "pedido"}, [5]string{"Checkout", "Kasse", "Commande", "Cassa", "Finalizar compra"}, true},
	{templateConfirm, "Order", [5]string{"order", "bestaetigung", "confirmation", "conferma", "confirmacion"}, [5]string{"Your order", "Deine Bestellung", "Votre commande", "Il tuo ordine", "Tu pedido"}, true},
	{templateInvoice, "Invoice", [5]string{"invoice", "rechnung", "facture", "fattura", "factura"}, [5]string{"Invoice", "Rechnung", "Facture", "Fattura", "Factura"}, true},
	{templateRental, "Rental", [5]string{"rental", "vermietung", "location", "noleggio", "alquiler"}, [5]string{"Rental", "Vermietung", "Location", "Noleggio", "Alquiler"}, true},
	{templateAccount, "Account", [5]string{"account", "konto", "compte", "account", "cuenta"}, [5]string{"My account", "Mein Konto", "Mon compte", "Il mio account", "Mi cuenta"}, true},
	{mailOrder, "Order mail", [5]string{"mail-order", "mail-bestellung", "mail-commande", "mail-ordine", "mail-pedido"}, [5]string{"Your order {{ Number }}", "Deine Bestellung {{ Number }}", "Votre commande {{ Number }}", "Il tuo ordine {{ Number }}", "Tu pedido {{ Number }}"}, true},
	{mailStatus, "Status mail", [5]string{"mail-status", "mail-status", "mail-statut", "mail-stato", "mail-estado"}, [5]string{"News about your order {{ Number }}", "Neuigkeiten zu deiner Bestellung {{ Number }}", "Du nouveau pour votre commande {{ Number }}", "Novità sul tuo ordine {{ Number }}", "Novedades de tu pedido {{ Number }}"}, true},
	{mailLogin, "Sign-in mail", [5]string{"mail-login", "mail-anmeldung", "mail-connexion", "mail-accesso", "mail-acceso"}, [5]string{"Your sign-in link", "Dein Anmeldelink", "Votre lien de connexion", "Il tuo link di accesso", "Tu enlace de acceso"}, true},
}

func isMail(template string) bool { return strings.HasPrefix(template, "site/emails/") }

func languageColumn(code string) int {
	base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(code, "_", "-")), "-")
	return max(slices.Index(pageLanguages, base), 0)
}

func (s *Setup) documents(ctx context.Context) ([]bundle.Document, error) {
	documents := []bundle.Document{}
	err := bundle.EachDocument(ctx, s.host, s.access, bundle.DocumentFilter{IncludeSite: true}, func(document bundle.Document) bool {
		if document.SiteKey == "" || document.SiteKey == s.siteKey {
			documents = append(documents, document)
		}
		return true
	})
	return documents, err
}

// Status reads what is installed.
func (s *Setup) Status(ctx context.Context) (SetupStatus, error) {
	status := SetupStatus{Site: s.siteKey, MissingClasses: []string{}, Languages: []SetupLanguage{}, Objects: map[string]int{}}
	schema, err := Schema()
	if err != nil {
		return status, err
	}
	known, err := s.host.Classes(ctx)
	if err != nil {
		return status, err
	}
	for _, class := range schema.Classes {
		if slices.ContainsFunc(known, func(info bundle.ClassInfo) bool { return info.Key == class.Key }) {
			status.Installed = true
		} else {
			status.MissingClasses = append(status.MissingClasses, class.Key)
		}
	}
	err = s.shopObjects(ctx, func(object bundle.Object) { status.Objects[object.ClassKey]++ })
	if err != nil {
		return status, err
	}
	documents, err := s.documents(ctx)
	if err != nil {
		return status, err
	}
	for _, language := range s.language {
		if !language.Active {
			continue
		}
		entry := SetupLanguage{Code: language.Code, Name: language.Name, Pages: []SetupPage{}}
		// The shop goes below the home page of the language: /en, or the
		// page of this language that lies highest.
		for _, document := range documents {
			if document.Language != language.Code || document.Type != "document" || slices.Contains(shopTemplates, document.Template) {
				continue
			}
			if !entry.rootOK || document.Path == "/"+language.Code || entry.Root != "/"+language.Code && pathDepth(document.Path) < pathDepth(entry.Root) {
				entry.Root, entry.rootID, entry.rootOK = document.Path, document.ID, true
			}
		}
		for _, spec := range pageSpecs {
			page := SetupPage{Name: spec.name}
			for _, document := range documents {
				if document.Template == spec.template && document.Language == language.Code {
					page.ID, page.Path, page.Published = document.ID, document.Path, document.Published
					break
				}
			}
			entry.Pages = append(entry.Pages, page)
		}
		status.Languages = append(status.Languages, entry)
	}
	return status, nil
}

func pathDepth(path string) int { return strings.Count(strings.TrimSuffix(path, "/"), "/") }

// Install creates what is missing and leaves the rest as it is, so it can
// run again after an update or a failure.
func (s *Setup) Install(ctx context.Context) error {
	schema, err := Schema()
	if err != nil {
		return err
	}
	if err := s.schema.InstallSchema(ctx, s.access, schema); err != nil {
		return err
	}
	for _, folder := range dataFolders {
		if _, err := s.host.EnsureFolder(ctx, s.access, folder); err != nil {
			return fmt.Errorf("folder %s: %w", folder, err)
		}
	}
	if err := s.installDefaults(ctx); err != nil {
		return err
	}
	return s.installPages(ctx)
}

type defaultEntry struct {
	folder, key, class string
	data               map[string]any
}

// standardRates are the standard VAT rates in percent of common countries.
// They are a start: the operator checks them and adds reduced rates.
var standardRates = map[string]float64{
	"AT": 20, "BE": 21, "DE": 19, "ES": 21, "FR": 20, "GB": 20, "IT": 22, "LU": 17, "NL": 21,
}

// defaults make the shop usable at once in the country of the shop; the
// operator changes them.
func defaults() []defaultEntry {
	country, currency := shopCountry(), defaultShopCurrency()
	countries := []any{country}
	if country == "CH" || country == "LI" {
		countries = []any{"CH", "LI"}
	}
	entries := []defaultEntry{
		{"/shop-zahlungsarten", "rechnung", classPayment, map[string]any{"provider": "invoice", "active": true}},
		{"/shop-zahlungsarten", "vorauszahlung", classPayment, map[string]any{"provider": "prepay", "active": true}},
		{"/shop-zahlungsarten", "abholung", classPayment, map[string]any{"provider": "pickup", "active": true}},
		{"/shop-versand", "standard", classShipping, map[string]any{"title": localizedText("Standard shipping", "Standardversand", "Envoi standard", "Spedizione standard", "Envío estándar"), "price": 900, "currency": currency, "countries": countries, "active": true}},
		{"/shop-versand", "abholung", classShipping, map[string]any{"title": localizedText("Pickup", "Abholung", "Retrait", "Ritiro", "Recogida"), "price": 0, "currency": currency, "pickup": true, "active": true}},
	}
	if len(countries) == 2 {
		return append(entries,
			defaultEntry{"/shop-steuern", "ch-standard", classTax, map[string]any{"title": "CH 8.1 %", "rate": 8.1, "category": "standard", "countries": countries, "active": true}},
			defaultEntry{"/shop-steuern", "ch-reduced", classTax, map[string]any{"title": "CH 2.6 %", "rate": 2.6, "category": "reduced", "countries": countries, "active": true}},
		)
	}
	if rate, ok := standardRates[country]; ok {
		entries = append(entries, defaultEntry{"/shop-steuern", strings.ToLower(country) + "-standard", classTax, map[string]any{
			"title": fmt.Sprintf("%s %g %%", country, rate), "rate": rate, "category": "standard", "countries": countries, "active": true,
		}})
	}
	return entries
}

type translated [5]string

func localizedText(texts ...string) translated { return translated(texts) }

func (s *Setup) installDefaults(ctx context.Context) error {
	existing := map[string]bool{}
	if err := s.shopObjects(ctx, func(object bundle.Object) { existing[object.ClassKey] = true }); err != nil {
		return err
	}
	for _, entry := range defaults() {
		if existing[entry.class] {
			continue
		}
		folder, err := s.host.EnsureFolder(ctx, s.access, entry.folder)
		if err != nil {
			return err
		}
		data := map[string]any{}
		for name, value := range entry.data {
			if texts, ok := value.(translated); ok {
				byLanguage := map[string]any{}
				for _, language := range s.language {
					byLanguage[language.Code] = texts[languageColumn(language.Code)]
				}
				value = byLanguage
			}
			data[name] = value
		}
		if _, err := s.host.CreateObject(ctx, s.access, bundle.NewObject{ParentID: &folder, Key: entry.key, ClassKey: entry.class, Data: data, Published: true}); err != nil {
			return fmt.Errorf("%s/%s: %w", entry.folder, entry.key, err)
		}
	}
	return nil
}

func (s *Setup) installPages(ctx context.Context) error {
	status, err := s.Status(ctx)
	if err != nil {
		return err
	}
	links, _ := s.host.(bundle.DocumentLinkHost)
	settings, _ := s.host.(bundle.DocumentSettingsHost)
	first := map[string]int64{}
	created := 0
	for _, language := range status.Languages {
		if !language.rootOK {
			continue
		}
		parent, column := language.rootID, languageColumn(language.Code)
		for index, spec := range pageSpecs {
			id := language.Pages[index].ID
			if id == 0 {
				page := bundle.NewDocument{
					ParentID: &parent, Key: spec.keys[column], Type: "document", Template: spec.template, Language: language.Code,
					SeoTitle: spec.titles[column], NavName: spec.titles[column], SortIndex: 100 + index,
				}
				if isMail(spec.template) {
					page.Type, page.NavName = "email", spec.keys[column]
				}
				document, err := s.host.CreateDocument(ctx, s.access, page)
				if errors.Is(err, bundle.ErrConflict) {
					return setupError("The page %q below %s already exists. Rename it and start the setup again.", page.Key, language.Root)
				}
				if err != nil {
					return fmt.Errorf("page %s: %w", page.Key, err)
				}
				id = document.ID
				if spec.hidden && settings != nil {
					hidden := true
					patch := bundle.DocumentSettingsPatch{NavHidden: &hidden}
					if isMail(spec.template) {
						patch.EmailSubject = &spec.titles[column]
					}
					if err := settings.PatchDocumentSettings(ctx, s.access, id, patch); err != nil {
						return fmt.Errorf("page %s: %w", page.Key, err)
					}
				}
				if err := s.host.PublishDocument(ctx, s.access, id, nil); err != nil {
					return fmt.Errorf("publish %s: %w", page.Key, err)
				}
				created++
				if source := first[spec.template]; source != 0 && links != nil {
					if err := links.LinkTranslation(ctx, s.access, source, id); err != nil {
						return fmt.Errorf("link %s: %w", page.Key, err)
					}
				}
			}
			if first[spec.template] == 0 {
				first[spec.template] = id
			}
			if spec.template == templateCatalog {
				parent = id
			}
		}
	}
	if created == 0 && !slices.ContainsFunc(status.Languages, func(language SetupLanguage) bool { return language.rootOK }) {
		return setupError("The website %q has no page yet. Create a home page first.", s.siteKey)
	}
	if store, ok := currentStore().(*hostStore); ok {
		store.pages.clear()
	}
	return nil
}

// dataFolders are the object folders of the shop, children of nothing else.
var dataFolders = []string{
	productsFolder, categoriesFolder, ordersFolder, customersFolder, "/shop-reservierungen", "/shop-rabatte",
	"/shop-rabatte-einloesung", "/shop-versand", "/shop-zahlungsarten", "/shop-steuern", "/shop-waehrungen", ledgerFolder,
	companyFolder, voucherFolder, returnsFolder, reviewsFolder, settingsFolder, locationsFolder,
}

// shopObjects visits all objects of the shop classes. Folders have no class
// and are not visited.
func (s *Setup) shopObjects(ctx context.Context, visit func(bundle.Object)) error {
	queries, ok := s.host.(bundle.ObjectQueryHost)
	if !ok {
		return setupError("The TonkaGo version is too old for this bundle.")
	}
	schema, err := Schema()
	if err != nil {
		return err
	}
	keys := map[string]bool{}
	for _, class := range schema.Classes {
		keys[class.Key] = true
	}
	return queries.EachObject(ctx, s.access, bundle.ObjectQuery{WithoutData: true}, func(object bundle.Object) bool {
		if keys[object.ClassKey] {
			visit(object)
		}
		return true
	})
}

// below returns the first path that lies below one of the parents.
func below(parents, paths []string) string {
	for _, path := range paths {
		if slices.ContainsFunc(parents, func(parent string) bool { return strings.HasPrefix(path, parent+"/") }) {
			return path
		}
	}
	return ""
}

// removablePages lists the pages and mails of the shop. The host deletes a
// page with everything below it, so a page of others there is a problem.
func (s *Setup) removablePages(ctx context.Context) ([]bundle.Document, error) {
	documents, err := s.documents(ctx)
	if err != nil {
		return nil, err
	}
	pages, own, foreign := []bundle.Document{}, []string{}, []string{}
	for _, document := range documents {
		if slices.Contains(shopTemplates, document.Template) {
			pages, own = append(pages, document), append(own, document.Path)
		} else {
			foreign = append(foreign, document.Path)
		}
	}
	if path := below(own, foreign); path != "" {
		return nil, setupError("%s is not part of the shop but lies below it. Move it first.", path)
	}
	return pages, nil
}

// RemovePages deletes the pages and mail documents of the shop. Objects,
// classes and folders stay; the operator deletes them in the Studio.
func (s *Setup) RemovePages(ctx context.Context) error {
	pages, err := s.removablePages(ctx)
	if err != nil {
		return err
	}
	// Children first.
	slices.SortStableFunc(pages, func(a, b bundle.Document) int { return pathDepth(b.Path) - pathDepth(a.Path) })
	for _, page := range pages {
		if err := s.host.DeleteDocument(ctx, s.access, page.ID); err != nil {
			if errors.Is(err, bundle.ErrConflict) {
				return setupError("The page %s has other pages below it or is still in use. Move or change them first.", page.Path)
			}
			return fmt.Errorf("delete %s: %w", page.Path, err)
		}
	}
	if store, ok := currentStore().(*hostStore); ok {
		store.pages.clear()
	}
	return nil
}
