# TonkaGoShop

Shop bundle for [TonkaGo](https://github.com/TonkaGo/TonkaGoCore): catalog, cart,
orders and rental. Products and orders are normal data objects; the shop has no
database of its own.

> **Version 0.1.0, in development.** You still have to create the classes
> yourself, see [Create the classes](#2-create-the-classes). There is no online
> payment, only invoice, prepayment and installments.

## Features

| Area | Content |
|---|---|
| **Catalog** | categories, variants, related products, visibility by country and customer group |
| **Cart and order** | signed cart, form protection, confirmation mail |
| **Prices** | several currencies with exchange rates, discounts by quantity, period or code, limited number of redemptions per code |
| **Shipping** | weight steps, destination countries, prices per country, pickup |
| **Rental** | daily and weekly prices, availability, reservation requests that you confirm |
| **Administration** | its own menu entry **Shop** with products, orders, reservations, customers, shipping, discounts, payments, currencies and redemptions |

All details: [docs/features.md](docs/features.md).

## Install

### 1. Register

```go
import (
	shopbundle "github.com/TonkaGo/TonkaGoShop"
	"github.com/TonkaGo/TonkaGoShop/shop"
)

tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithBundle(shopbundle.Bundle()),          // administration and bricks
	tonkago.WithControllers(shop.Registrations()),    // public pages
)
```

You need both lines. Without the bundle, the public forms cannot read
unpublished objects, so order confirmations and redemption limits do not work.

Then rebuild the image.

### 2. Create the classes

The shop reads data objects with fixed keys. Create the classes you need in the
studio:

| Key | Content |
|---|---|
| `shop_product` | products |
| `shop_category` | categories |
| `shop_order` | orders |
| `shop_customer` | customers |
| `shop_shipping`, `shop_payment` | shipping and payment methods |
| `shop_discount`, `shopredemption` | discounts and their redemptions |
| `shop_currency` | exchange rates |
| `shop_reservation`, `shop_reservation_contact` | rental |

To start, `shop_product` with these fields is enough:

| Field | Type | Note |
|---|---|---|
| `title` | input, localized, required | |
| `description` | textarea | |
| `price` | number, required | in minor units (Rappen or cents): `2450` = 24.50 |
| `stock` | number, required | stock on hand |
| `images` | assets | |
| `product_type` | select, required | `kauf` (sale) or `vermietung` (rental) |

Create the products in the object folder `/shop`. The product page and the
checkout look for a product at `/shop/<key>`. Only published products appear in
the catalog.

The fields of the order and of the other classes are in the test script
[scripts/e2e-shop.sh](scripts/e2e-shop.sh). The order class also needs the fields
of the structured address, see [docs/contracts.md](docs/contracts.md#checkout).

### 3. Take over the templates

```bash
cp -r templates/site/* <project>/templates/site/
```

Then create one page per template in the studio. The links in the templates
expect these paths:

| Path | Template |
|---|---|
| `/shop` | `shop-catalog.html` |
| `/shop/produkt` | `shop-product.html` |
| `/warenkorb` | `shop-cart.html` |
| `/bestellung` | `shop-checkout.html` |
| `/bestaetigung` | `shop-confirm.html` |
| `/vermietung` | `shop-rental.html`, only for rental |

The confirmation page must have the key `bestaetigung` and lie next to the
checkout page, because the link in the mail is built that way. If you use other
paths elsewhere, change the links in your templates. Which values each template
receives is described in [docs/contracts.md](docs/contracts.md).

### 4. Settings

| Variable | Meaning |
|---|---|
| `TONKAGO_SHOP_CART_SECRET` | key for cart and confirmation link; set it in production: `openssl rand -hex 32`. Without it, the shop uses `TONKAGO_SESSION_SECRET` |
| `TONKAGO_SHOP_SITE_URL` | address of the website for links in mails, otherwise `http://localhost:8080` |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID` | ID of the e-mail document for the confirmation; without it, no mail is sent |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID_<LANGUAGE>` | Optional e-mail document for one page language, e.g. `_FR` |
| `TONKAGO_SHOP_BCC` | copy of every order mail to the operator |
| `TONKAGO_SHOP_CURRENCY` | default currency, otherwise `CHF` |
| `TONKAGO_SHOP_TIMEZONE` | time zone in which a discount period starts and ends, otherwise `Europe/Zurich` |

For the confirmation, create and publish an
[e-mail document](https://github.com/TonkaGo/TonkaGoCore/blob/main/docs/emails.md)
with the template `site/emails/shop-order-confirm.html`.

People who manage the shop need the right `shop.manage`.

## What to know when you process orders

- **Customer terms wait for confirmation.** Anyone can type an e-mail address. An
  order with a price, payment method or product that is meant for one customer
  or group only therefore carries a warning in the payment note
  (`ACHTUNG, Kundenkonditionen …`, "caution, customer terms"). Carry it out only
  after the customer used the link in the mail; the warning then disappears.
- **Reservation requests do not block the period.** Only the status
  **Bestätigt** (confirmed) does. Check the requests in the administration.
- **At most five mails per recipient and hour.** The order or reservation is still
  stored when a mail is skipped.

## Bricks

| Brick | Shows |
|---|---|
| `shop-product-list` | published products |
| `shop-add-to-cart` | form that adds to the cart |
| `shop-cart` | link to the cart |

They are included in the bundle. To adapt one, copy its folder from `bricks/` into
the project: a project brick with the same key takes precedence.

## Verify a local installation

Start with the [template contracts](docs/contracts.md). Check the catalog, product detail, cart and checkout pages using a test product. Confirm the currency, shipping destination and order total before submitting. Use a test payment provider and local SMTP capture. Compare the saved order with the confirmation email and check the order status in Studio.

The standard TonkaGo demo includes AI, Newsletter and SEO. To run Shop, use a project that registers both the bundle and the storefront controllers described above.

## Development

```bash
gofmt -l . && go vet ./... && go test ./...
```

| Folder | Content |
|---|---|
| `shop/` | logic and public pages |
| `admin/` | administration in the studio |
| `templates/`, `bricks/` | templates to take over |
| `translations/` | texts, German and English |

The bundle only uses the public bundle interface of the core. The planned
extensions are in the [roadmap](docs/roadmap.md).

## License

**PolyForm Shield 1.0.0**, see [LICENSE](LICENSE). Commercial use is allowed, competing products are not. The name "TonkaGo" is a trademark, see [TRADEMARK.md](TRADEMARK.md).

## Bundle translations

Run `tonkago translations install` after installing or updating bundles. This adds missing entries and keeps saved edits. In Studio, open **Translations**, select `studio`, then choose **Bundle · shop**. Edit a cell, save and reload the affected view. The explicit `--overwrite` option resets existing catalog entries across bundles and Core.

The bundle embeds `translations/studio.json`. Each English key maps to German, French, Italian and Spanish, in that order. Rebuild the application after changing the files. Studio labels follow the user profile language across sites. Site content and access rights are managed independently.

## Website roles

This deployment serves one shared shop catalog. To allow roles scoped to its website, set `TONKAGO_SHOP_SITE_KEY` to that site's configured key in the server environment. With no binding, shop administration requires unrestricted `shop.manage`. A binding gates the admin page. The underlying CMS object API uses object workspaces, so restrict product, order and customer paths separately. A binding cannot split one catalog into several independent stores.

## Shared Studio controls

All nine lists use Studio search fields. Products, orders and reservations also use Studio filters. Products, customers, reservations, shipping, discounts, redemptions, payments and currencies use sortable Studio grids. Orders retain expandable details. Selection and sorting leave object IDs and server permissions unchanged.

The [Studio iframe controls](https://github.com/TonkaGo/TonkaGoStudio/blob/main/docs/sdk-ui.md#controls-in-bundle-pages) load from the installed Studio build. Update Studio alongside this bundle to enable them. Older installations keep the HTML controls. No new permission or database migration is required.

## Studio error messages

The bundle ships Studio messages in `translations/studio.json`. Each English
label maps to German, French, Italian and Spanish, in that order. Rebuild the
host and run `tonkago translations install` to add missing entries. Existing
Studio edits survive this command. Edit the bundle’s entries in Studio under
Translations. Keep any named placeholders unchanged. The signed-in user’s
language determines the message language. Technical diagnostics and external
service responses can retain their original language.
