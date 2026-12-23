package shop

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

// Page and mail templates of the bundle.
const (
	templateCatalog  = "site/documents/shop-catalog.html"
	templateProduct  = "site/documents/shop-product.html"
	templateCart     = "site/documents/shop-cart.html"
	templateCheckout = "site/documents/shop-checkout.html"
	templateConfirm  = "site/documents/shop-confirm.html"
	templateInvoice  = "site/documents/shop-invoice.html"
	templateRental   = "site/documents/shop-rental.html"
	templateAccount  = "site/documents/shop-account.html"
	mailOrder        = "site/emails/shop-order-confirm.html"
	mailStatus       = "site/emails/shop-order-status.html"
	mailLogin        = "site/emails/shop-login.html"
)

// Links are the addresses of the shop pages in one language. A page that
// does not exist or whose feature is off has no address.
type Links struct {
	Catalog, Product, Cart, Checkout, Confirm, Invoice, Rental, Account string
}

// legacyLinks are the fixed addresses of shops that were set up before the
// bundle looked its pages up, or that run without the registered bundle.
var legacyLinks = Links{
	Catalog: "/shop", Product: "/shop/produkt", Cart: "/shop/warenkorb",
	Checkout: "/shop/bestellung", Confirm: "/shop/bestaetigung", Rental: "/shop/vermietung",
}

// shopPage is one published page or mail document with a shop template.
type shopPage struct {
	ID                             int64
	Path, Site, Language, Template string
}

// pageStore is implemented by a Store that can look pages up.
type pageStore interface {
	shopPages(ctx context.Context) ([]shopPage, error)
	pageURL(ctx context.Context, id int64) (string, error)
}

func publishedPages(ctx context.Context) []shopPage {
	store, ok := currentStore().(pageStore)
	if !ok {
		return nil
	}
	pages, err := store.shopPages(ctx)
	if err != nil {
		slog.WarnContext(ctx, "shop pages are not readable", "error", err)
	}
	return pages
}

// findPage returns the page with a template for a site and language. Mail
// documents may lie outside the site and fall back to another language.
func findPage(pages []shopPage, template, site, language string) (shopPage, bool) {
	mail := strings.HasPrefix(template, "site/emails/")
	best, score := shopPage{}, 0
	for _, page := range pages {
		if page.Template != template || (site != "" && page.Site != "" && page.Site != site) {
			continue
		}
		points := 1
		switch {
		case strings.EqualFold(page.Language, language):
			points += 4
		case !mail && language != "" && page.Language != "":
			continue
		case page.Language == "en":
			points++
		}
		if page.Site == site {
			points += 2
		}
		if points > score {
			best, score = page, points
		}
	}
	return best, score > 0
}

func linksFor(ctx context.Context, site, language string) Links {
	pages := publishedPages(ctx)
	path := func(template string) string {
		page, _ := findPage(pages, template, site, language)
		return page.Path
	}
	links := Links{
		Catalog: path(templateCatalog), Product: path(templateProduct), Cart: path(templateCart),
		Checkout: path(templateCheckout), Confirm: path(templateConfirm), Invoice: path(templateInvoice),
		Rental: path(templateRental), Account: path(templateAccount),
	}
	if links == (Links{}) {
		return legacyLinks
	}
	if !FeatureEnabled(FeatureCustomers) {
		links.Account = ""
	}
	if !FeatureEnabled(FeatureRental) {
		links.Rental = ""
	}
	return links
}

// siteURLEnv overrides the address of the website in mail links.
const siteURLEnv = "TONKAGO_SHOP_SITE_URL"

// absoluteLink is the full address of a shop page for a mail.
func absoluteLink(ctx context.Context, template, site, language, fallback string) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(siteURLEnv)), "/")
	path := fallback
	if page, ok := findPage(publishedPages(ctx), template, site, language); ok {
		path = page.Path
		if base == "" {
			if address, err := currentStore().(pageStore).pageURL(ctx, page.ID); err == nil && strings.Contains(address, "://") {
				return address
			}
		}
	}
	if path == "" {
		return ""
	}
	if base == "" {
		slog.WarnContext(ctx, "shop: the site has no domain, mail links point to localhost", "set", siteURLEnv)
		base = "http://localhost:8080"
	}
	return base + path
}

// pageCache keeps the shop pages for a moment; a change of any document
// empties it on this instance.
type pageCache struct {
	mu    sync.Mutex
	until time.Time
	pages []shopPage
}

const pageCacheTime = 30 * time.Second

func (c *pageCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.until = time.Time{}
}

func (s *hostStore) shopPages(ctx context.Context) ([]shopPage, error) {
	s.pages.mu.Lock()
	defer s.pages.mu.Unlock()
	if time.Now().Before(s.pages.until) {
		return s.pages.pages, nil
	}
	published := true
	pages := []shopPage{}
	err := bundle.EachDocument(ctx, s.host, s.access, bundle.DocumentFilter{IncludeSite: true, Published: &published}, func(document bundle.Document) bool {
		if slices.Contains(shopTemplates, document.Template) {
			pages = append(pages, shopPage{
				ID: document.ID, Path: document.Path, Site: document.SiteKey,
				Language: document.Language, Template: document.Template,
			})
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	s.pages.pages, s.pages.until = pages, time.Now().Add(pageCacheTime)
	return pages, nil
}

func (s *hostStore) pageURL(ctx context.Context, id int64) (string, error) {
	host, ok := s.host.(bundle.DocumentURLHost)
	if !ok {
		return "", nil
	}
	return host.DocumentURL(ctx, s.access, id, true)
}

var shopTemplates = []string{
	templateCatalog, templateProduct, templateCart, templateCheckout, templateConfirm,
	templateInvoice, templateRental, templateAccount, mailOrder, mailStatus, mailLogin,
}
