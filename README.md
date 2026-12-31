# TonkaGoShop

Shop bundle for [TonkaGo](https://github.com/TonkaGo/TonkaGoCore): catalog, cart,
orders and rental. Products and orders are normal data objects; the shop has no
database of its own.

> In development. Payment works by invoice, prepayment, instalments and gift
> voucher. Card, TWINT, PayPal, iDEAL and other online methods need a payment service that you
> [connect](docs/payment-gateway.md); none is included.

## Features

| Area | Content |
|---|---|
| **Catalog** | categories, variants, related products, visibility by country and customer group |
| **Cart and order** | signed cart, delivery and billing address, confirmation by mail, order page, mails for paid, shipped, cancelled and refunded orders |
| **Invoice** | web page and PDF attached to the order mail, with the Swiss QR payment part |
| **Customer account** | sign-in by a link in a mail, no password; orders, details and wish list |
| **Gift vouchers** | sold as a product or issued by you, for one or several orders |
| **Returns and reviews** | customers request a return on the order page and rate what they bought; you decide |
| **Locations** | branches with their own stock, delivery area, pickup and company; each order goes to the one that can deliver it |
| **Stock** | reserved with the order, returned when it is cancelled or refunded, never sold below zero |
| **Tax** | rates by country, standard and reduced rate, shown in cart, order, mail and invoice |
| **Prices** | several currencies with exchange rates, discounts by quantity, period or code, limited number of redemptions per code |
| **Shipping** | weight steps, destination countries, prices per country, pickup |
| **Rental** | daily and weekly prices, availability, reservation requests that you confirm |
| **Administration** | its own menu entry **Shop** with products, orders, reservations, returns, reviews, customers, discounts, gift vouchers, shipping, payments, taxes, currencies, company, locations and features |

![The shop overview in Studio with open orders, sales and stock.](docs/images/overview.png)

## Guides

| Guide | Content |
|---|---|
| [What you can build](docs/what-you-can-build.md) | examples from variants to trade prices, and what is not included |
| [Features on and off](docs/features.md) | fit the shop to your size |
| [What customers see](docs/storefront.md) | every shop page |
| [Products](docs/products.md), [orders](docs/orders.md), [reservations](docs/reservations.md), [customers](docs/customers.md) | daily work in Studio |
| [Shipping](docs/shipping.md), [several locations](docs/locations.md), [payments and currencies](docs/payments.md), [discounts](docs/discounts.md), [gift vouchers](docs/vouchers.md) | settings of the shop |
| [Build your own layout](docs/custom-layout.md) | bricks, colours and templates |
| [Build the whole shop yourself](docs/build-your-shop.md) | own templates and template controllers |
| [Connect a payment service](docs/payment-gateway.md), [template contracts](docs/contracts.md), [code and rules](docs/architecture.md) | for developers |

## Install

### 1. Add the bundle

In a project that started from the [Skeleton](https://github.com/TonkaGo/skeleton):

```bash
tonkago require shop
bash scripts/update.sh
```

The [project tool](https://github.com/TonkaGo/TonkaGoCore/blob/main/docs/project-tool.md) adds the matching version, registers the bundle and prepares
its database. Templates, styles, scripts, page controllers and
bricks are part of the bundle. Nothing is copied into your project.

Without this tool, register `shop.Bundle()` from
`github.com/TonkaGo/TonkaGoShop` with `tonkago.WithBundle` and run `tonkago translations install`.

### 2. Set up

Open **Shop > Setup** in Studio as an administrator and choose **Install**. It creates

- the object classes and folders,
- standard payment and shipping methods and tax rates,
- the pages and mail documents below each language page of the website.

Existing content stays as it is, so run it again after an update or when you add a
language. Then add products under `/shop` and publish them. Prices are in minor
units: `2450` is 24.50. Variants are child objects that inherit from the product.

The catalog appears in the navigation of the website; the other pages are hidden
there. Rename or move the pages as you like, the shop finds them by template.

Enter your address under **Shop > Company**. Invoices are available as PDF from then
on. With a Swiss IBAN they carry the QR payment part in CHF and EUR. A QR-IBAN is
not supported; use the normal IBAN of the account.

### 3. Adapt the look

The pages use the colours of the website when it defines `--ink` and `--line`.
Set these properties on `:root` to change them:

`--shop-ink`, `--shop-paper`, `--shop-line`, `--shop-soft`, `--shop-muted`,
`--shop-accent`, `--shop-on-accent`, `--shop-radius`

To change the markup, put a file with the same path into your project, for example
`templates/site/documents/shop-product.html`. It takes precedence over the one of
the bundle. See [Build your own layout](docs/custom-layout.md).

### 4. Settings

| Variable | Meaning |
|---|---|
| `TONKAGO_SHOP_CART_SECRET` | key for cart and order links; set it in production: `openssl rand -hex 32`. Without it, the shop uses `TONKAGO_SESSION_SECRET` |
| `TONKAGO_SHOP_SITE_URL` | address of the website for links in mails |
| `TONKAGO_SHOP_SITE_KEY` | key of the website the shop belongs to, see [Website roles](#website-roles) |
| `TONKAGO_SHOP_THUMBNAIL` | thumbnail configuration for product pictures; without it, visitors load the original files |
| `TONKAGO_SHOP_CURRENCY` | default currency, otherwise `CHF` |
| `TONKAGO_SHOP_COUNTRY` | country for tax and shipping until the visitor chooses one, otherwise `CH`. Set it and the currency before the setup: tax and shipping are then created for this country |
| `TONKAGO_SHOP_PAYMENT_HOURS` | hours until an unpaid online order is cancelled, `1` to `720`, otherwise `24` |
| `TONKAGO_SHOP_TIMEZONE` | time zone in which a discount period starts and ends, otherwise `Europe/Zurich` |
| `TONKAGO_SHOP_RETURN_DAYS` | days in which customers can request a return, otherwise `30`; `0` turns returns off |
| `TONKAGO_SHOP_BCC` | copy of every order mail and return request to the operator |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID`, `…_<LANGUAGE>` | another mail document for the confirmation; normally the one from the setup is used |

## Uninstall

1. Choose **Remove pages** under **Shop > Setup**. It deletes only the shop pages and
   mail documents. If you put a page of your own below them, move it first.
2. Run `tonkago remove shop` and `bash scripts/update.sh`.

Products, orders, customers, classes and folders stay, and so do shop bricks on your
pages. The shop never deletes them. Delete them yourself in Studio if you no longer
need them, and check first how long you have to keep the orders. The texts of the
domain `shop` stay in **Translations** as well.

People who manage the shop need the right `shop.manage`.

## Test purchase

1. Confirm the site and store with the administrator. Use a test store with external payments and mail delivery disabled.
2. [Check products](docs/products.md) and confirm the published price on the storefront.
3. [Configure shipping](docs/shipping.md) and [review payment options](docs/payments.md) for the test destination.
4. [Check discounts](docs/discounts.md) and compare the cart total before and after applying a code.
5. Use a fictional [customer](docs/customers.md). Review the resulting [order](docs/orders.md) and any [reservation](docs/reservations.md).

## Development

```bash
gofmt -l . && go vet ./... && go test ./...
```

| Folder | Content |
|---|---|
| `shop/` | logic and public pages |
| `admin/` | administration in the studio |
| `templates/`, `bricks/` | pages, mails, styles and bricks |
| `classes/` | object classes of the setup |
| `translations/` | texts in five languages |

The bundle only uses the public bundle interface of the core. See
[code and rules](docs/architecture.md).

## License

**PolyForm Shield 1.0.0**, see [LICENSE](LICENSE). Commercial use is allowed, competing products are not. The name "TonkaGo" is a trademark, see [TRADEMARK.md](TRADEMARK.md).

## Website roles

This deployment serves one shared shop catalog. To allow roles scoped to its website, set `TONKAGO_SHOP_SITE_KEY` to that site's configured key in the server environment. With no binding, shop administration requires unrestricted `shop.manage`. A binding gates the admin page. The underlying CMS object API uses object workspaces, so restrict product, order and customer paths separately. A binding cannot split one catalog into several independent stores.

## Texts and Studio controls

The texts are delivered in five languages and appear in Studio under **Translations** as **Bundle · shop**.
[Bundle translations](https://docs.tonkago.com/Core/bundles/#bundle-translations) explains how to install and edit them.
Update Studio together with this bundle, because the pages use its
[controls](https://docs.tonkago.com/Studio/sdk-ui/#controls-in-bundle-pages).
