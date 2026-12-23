---
sidebar_position: 1.3
title: Build your own layout
---

# Build your own layout

There are five ways to change how the shop looks. Start with the first one that does
what you need, because each following step gives you more code to maintain.

| You want to | Do this | Needs |
|---|---|---|
| Put products into your own pages | [Place shop bricks](#compose-a-page-with-bricks) | Studio only |
| Match colours and corners | [Set CSS properties](#change-the-colours) | A few lines of CSS |
| Show products your own way in a page | [Write a brick](#write-your-own-brick) | Template |
| Rebuild a shop page | [Replace its template](#replace-a-shop-page) | Template |
| Design everything from the product to the order, with your own steps, fields and logic | [Build the whole shop yourself](build-your-shop.md) | Template and, if needed, Go |

The examples were tested with the demo shop. Prices, stock and tax are always
calculated on the server, whatever your layout looks like.

## Compose a page with bricks

Editors can build a landing page without a developer. Open a page, choose **Add areas** and
place the bricks from the group **Shop** between texts and pictures.

![A page in Studio with the shop bricks on the right.](images/custom-studio.png)

| Brick | Settings |
|---|---|
| **Shop product list** | heading, text, category key and the maximum number of products |
| **Shop add to cart** | product key and button text |
| **Shop cart** | text of the link |

The product key is the last part of the object path. For `/shop/rucksack-grat-28` it is
`rucksack-grat-28`. A category also shows the products of the categories below it.

This page consists only of bricks. **Shop teaser** is the brick from the
[example below](#write-your-own-brick).

![A landing page with a product teaser, a button for the cart and a product list.](images/custom-page.png)

## Change the colours

Set the properties in the stylesheet of your website. All shop pages and shop bricks follow.

```css
:root {
  --shop-ink: #17382c;
  --shop-line: #c5d3cb;
  --shop-soft: #e9f0ec;
  --shop-accent: #1f6b4f;
  --shop-on-accent: #fff;
  --shop-radius: 4px;
}
```

![The product page with green buttons and square corners.](images/custom-colours.png)

| Property | Used for |
|---|---|
| `--shop-ink`, `--shop-muted` | text and secondary text |
| `--shop-paper`, `--shop-soft` | background of cards and of notes |
| `--shop-line` | borders |
| `--shop-accent`, `--shop-on-accent` | buttons and the text on them |
| `--shop-radius` | corners |

## Replace a shop page

Put a file with the same path into your project. It takes precedence over the page of the
bundle. This catalog shows wide rows instead of cards:

`templates/site/documents/shop-catalog.html`

```html
{{ define "content" }}
<style>
  .trail { display: grid; gap: 1rem; padding: 0; list-style: none; }
  .trail a { display: grid; grid-template-columns: 14rem 1fr auto; gap: 2rem; align-items: center;
    padding: 1rem; border-radius: 1rem; background: #e9f0ec; color: #17382c; text-decoration: none; }
  .trail img { width: 100%; aspect-ratio: 3 / 2; object-fit: cover; border-radius: .6rem; }
</style>
<section class="shop-section">
  <h1>{{ .Document.Title }}</h1>
  {{ .Doc.Editable.Wysiwyg "intro" }}
  <nav>
    <a href="{{ .Controller.Links.Catalog }}">{{ .Doc.Translation.Translate "All" "shop" }}</a>
    {{ range .Controller.Categories }} · <a href="{{ $.Controller.Links.Catalog }}?category={{ .Key }}">{{ .Title }}</a>{{ end }}
  </nav>
  <ul class="trail">
    {{ range .Controller.Products }}
    <li><a href="{{ $.Controller.Links.Product }}?product={{ .Object.Key }}">
      {{ if .Image }}<img src="{{ .Image }}" alt="">{{ else }}<span></span>{{ end }}
      <span><strong>{{ .Object.Data.title }}</strong><br>{{ .Object.Data.teaser }}</span>
      <strong>{{ .Price.Format }}</strong>
    </a></li>
    {{ end }}
  </ul>
  {{ range .Controller.Pages }}<a href="{{ .URL }}"{{ if .Current }} aria-current="page"{{ end }}>{{ .Number }}</a> {{ end }}
</section>
{{ end }}
```

![The same catalog with wide rows.](images/custom-catalog.png)

The search and the sorting are missing in this short example. Copy them from the
[template of the bundle](../templates/site/documents/shop-catalog.html)
if you want to keep them.

You can replace these pages in the same way:

| Template | Page |
|---|---|
| `shop-catalog.html` | catalog |
| `shop-product.html` | product |
| `shop-cart.html` | cart |
| `shop-checkout.html` | checkout |
| `shop-confirm.html` | order page with the return |
| `shop-account.html` | customer account |
| `shop-rental.html` | rental |
| `shop-invoice.html` | invoice as a web page |

The mails lie in `templates/site/emails/`. The layout of the PDF invoice is fixed.

[Build the whole shop yourself](build-your-shop.md) has complete templates for the product, the cart,
a checkout in steps and the order page, and shows how to extend the template controllers.

For pages with a form, copy the template of the bundle and change the markup around the form.
Keep every hidden field, the field names and the `action` values. Without `_csrf` and `cart` the
server refuses the request or shows an empty cart. The
[template contracts](contracts.md) list all values.

## Write your own brick

This brick shows one product with a large picture and a text by the editor. Put two files into the
bricks folder of your project (`TONKAGO_BRICKS_DIR`).

`shop-teaser/brick.json`

```json
{
  "key": "shop-teaser",
  "label": "Shop teaser",
  "icon": "storefront",
  "category": "commerce",
  "description": "One product with a large picture.",
  "fields": [
    { "name": "product", "type": "input", "label": "Product key" },
    { "name": "text", "type": "wysiwyg", "label": "Text" }
  ]
}
```

`shop-teaser/render.html`

```html
{{ if .editmode }}<p>{{ .Doc.Editable.Input "product" (dict "placeholder" "Product key, e.g. rucksack-grat-28") }}</p>{{ end }}
{{ $page := .Doc.Object.ByPath (print "/shop/" .product) }}
{{ with $page }}
<article style="display:grid;grid-template-columns:repeat(auto-fit,minmax(16rem,1fr));gap:2rem;align-items:center">
  {{ with .Data.images }}{{ $picture := $.Doc.Asset.Thumbnail (index . 0) "teaser" }}<img src="{{ $picture.URL }}" alt="" style="width:100%;border-radius:1rem">{{ end }}
  <div>
    <h2>{{ .Localized "title" }}</h2>
    {{ $.Doc.Editable.Wysiwyg "text" }}
    <p><a href="{{ $.Action.Links.Product }}?product={{ .Key }}">{{ $.Doc.Translation.Translate "View product" "shop" }}</a></p>
  </div>
</article>
{{ end }}
```

`teaser` is the name of a thumbnail configuration. Use one of your own website.

`.Action.Links` holds the addresses of the shop pages in the language of the page. To get them,
register the controller of a shop brick for your key in `cmd/tonkago/main.go`:

```go
import (
	shopbundle "github.com/TonkaGo/TonkaGoShop"
	"github.com/TonkaGo/TonkaGoShop/shop"
)

// in tonkago.Run
tonkago.WithBundle(shopbundle.Bundle()),
tonkago.WithBrickController("shop-teaser", shop.BrickControllers()["shop-cart"]),
```

Rebuild and restart the application. The brick then appears under **Add areas**.

Link to the product page instead of printing a price in a brick. The brick reads the stored
price only and knows nothing about discounts, currencies or customer groups.

## Change a brick of the bundle

Copy its folder, for example `bricks/shop-product-list`, from the
[Shop repository](../bricks) into the bricks folder of
your project and keep the name. Your version takes precedence.

## Before you publish

1. Order a product with your layout, as a guest and as a signed-in customer.
2. Check a product with variants, one that is sold out and one for rental.
3. Open every page on a phone and use it with the keyboard only.
4. After an update of the bundle, compare your copies with the new templates.

[Shop overview](../README.md)
