# TonkaGoShop

Shop bundle for [TonkaGo](https://github.com/TonkaGo/TonkaGoCore): catalog, cart,
orders and rental. Products and orders are normal data objects; the shop has no
database of its own.

> In development. Payment works by invoice, prepayment, instalments and gift
> voucher. Card, TWINT, PayPal, iDEAL and other online methods need a payment service that you
> [connect](docs/payment.md); none is included.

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

All details: [docs/features.md](docs/features.md).

### Several locations

Switch on **Several locations** under **Shop > Features** and add each branch under
**Shop > Locations**.

| Field | Meaning |
|---|---|
| Delivery area | countries this location delivers to, empty for all. A location that names the country comes first |
| Main location | sells the stock entered in the products. Choose one and keep it; the others have their own numbers under **Shop > Products** |
| Pickup | customers can collect here. This needs an active shipping method for pickup |
| Company, VAT number, IBAN | only for a branch that is its own company; its invoices show these details |
| Email for orders | copy of each order mail of this location |

One order goes to one location and is never split. If no location has all items, the
customer is asked to order them separately. All locations share one series of order
numbers, and everyone with `shop.manage` sees all of them. Rentals have no location.

### Small and large shops

**Shop > Features** switches parts of the shop on and off. Choose **Small shop** for
stock, shipping and taxes only, or select each feature yourself. What is off is
missing in the navigation, in the tabs and on the website. The data stays.
This needs the right `shop.manage`.

## Install

### 1. Register

```go
import shop "github.com/TonkaGo/TonkaGoShop"

tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithBundle(shop.Bundle()),
)
```

Rebuild the application and run `tonkago translations install`. Templates, styles,
scripts, page controllers and bricks are part of the bundle. Nothing is copied
into your project.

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
the bundle. See [docs/contracts.md](docs/contracts.md) for the values and
[Build the whole shop yourself](https://tonkago.github.io/TonkaGoDocs/Shop/build-your-shop) for a complete example.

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
2. Remove `WithBundle(shop.Bundle())` and the module, then rebuild.

Products, orders, customers, classes and folders stay, and so do shop bricks on your
pages. The shop never deletes them. Delete them yourself in Studio if you no longer
need them, and check first how long you have to keep the orders. The texts of the
domain `shop` stay in **Translations** as well.

People who manage the shop need the right `shop.manage`.

## What to know when you process orders

- **Customer terms wait for confirmation.** Anyone can type an e-mail address. An
  order with a price, payment method or product that is meant for one customer
  or group only therefore carries a warning in the payment note
  (`ATTENTION, customer terms …`, in the language of the order). Carry it out only
  after the customer used the link in the mail; the warning then disappears.
- **A status change sends a mail.** Paid, shipped, cancelled and refunded orders
  inform the customer. Unpublish the status mail to stop that.
- **Reservation requests do not block the period.** Only the status
  **Confirmed** does. Check the requests in the administration.
- **A return does not refund anything.** Set the order to **Refunded** when you pay the
  money back. The pieces and a used gift voucher are then booked back.
- **Gift vouchers are like cash.** The codes are sent as soon as the order is paid. If
  you cancel that order, its codes stop working, even if part of the balance is used.
- **Unpaid online orders are cancelled after 24 hours.** `TONKAGO_SHOP_PAYMENT_HOURS` changes the time. This needs `serve` to run its
  scheduled jobs.
- **Reviews wait for you.** They appear when you publish them.
- **At most five mails per recipient and hour.** The order or reservation is still
  stored when a mail is skipped.

## Bricks

| Brick | Shows |
|---|---|
| `shop-product-list` | published products |
| `shop-add-to-cart` | form that adds to the cart |
| `shop-cart` | link to the cart |

They are included in the bundle and find the shop pages themselves. To adapt one,
copy its folder from `bricks/` into the project: a project brick with the same key
takes precedence.

## Verify a local installation

Start with the [template contracts](docs/contracts.md). Check the catalog, product detail, cart and checkout pages using a test product. Confirm the currency, shipping destination and order total before submitting. Use a test payment provider and local SMTP capture. Compare the saved order with the confirmation email and check the order status in Studio.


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

The lists use Studio search fields. Products, orders and reservations also use Studio filters. Products, customers, reservations, shipping, discounts, redemptions, payments and currencies use sortable Studio grids. Orders retain expandable details. Selection and sorting leave object IDs and server permissions unchanged.

The [Studio iframe controls](https://github.com/TonkaGo/TonkaGoStudio/blob/main/docs/sdk-ui.md#controls-in-bundle-pages) load from the installed Studio build. Update Studio alongside this bundle to enable them. Older installations keep the HTML controls. No new permission or database migration is required.

## Studio error messages

The bundle ships Studio messages in `translations/studio.json`. Each English
label maps to German, French, Italian and Spanish, in that order. Rebuild the
host and run `tonkago translations install` to add missing entries. Existing
Studio edits survive this command. Edit the bundle’s entries in Studio under
Translations. Keep any named placeholders unchanged. The signed-in user’s
language determines the message language. Technical diagnostics and external
service responses can retain their original language.
