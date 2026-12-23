---
sidebar_position: 11
title: Template contracts
---

# Template contracts

The controllers of the bundle expose storefront data under `.Controller`. The core form pipeline supplies tokens, values, errors and flash messages through `.Form`. Preserve these contracts when replacing a template.

The manual has a complete example from the product to the order, with a checkout in steps: [Build the whole shop yourself](build-your-shop.md).

Write `type="submit"` on the order button of the checkout. `shop.js` looks for it while it loads new amounts.

To add your own values or checks, take the entry from `shop.Registrations()`, wrap its `Controller` or `Form` and register it with `tonkago.WithControllers`. The registration of the project replaces the one of the bundle. Always call the original function for the cart, the checkout and the order page.

Prices combine an `int64` amount in minor units (for example, cents) with a currency. Use `Price.String()` for formatted output such as `CHF 24.50`.

## All pages: features

`.Controller.Features` holds the switches of **Shop > Features** as `map[string]bool` with the keys
`stock`, `shipping`, `taxes`, `discounts`, `vouchers`, `customers`, `reviews`, `returns`, `rental`,
`currencies` and `locations`. `.Controller.Off` is true on a page whose feature is off; the page then answers with 404
and has no other values. `.Links` leaves out the addresses of pages that are off.

```html
{{if .Controller.Features.reviews}} … {{end}}
```

## Catalogue (`site/documents/shop-catalog.html`)

| Field | Type | Description |
|---|---|---|
| `.Controller.Products` | `[]ProductView` | Published products with price view |
| `.Controller.Categories` | `[]CategoryView` | Category tree (`Key`, `Title`, `Children` recursive) |
| `.Controller.Category` | `string` | Active category filter (`?category=`), includes subcategories |
| `.Controller.Search` / `.Sort` / `.Total` / `.Pages` | | Search (`?q=`), order, number of hits, pager |
| `.Controller.Links` | `Links` | Addresses of the shop pages in this language: `Catalog`, `Product`, `Cart`, `Checkout`, `Confirm`, `Invoice`, `Rental`, `Account`. On all pages. |
| `.Controller.Currency` | `string` | Display currency (ENV `TONKAGO_SHOP_CURRENCY`, Default CHF) |

`ProductView`: `Object` (`site.Object` with `Key`/`Path`/`Data`), `Price` (`PriceView`), `Variants` (`[]site.Object`, child objects), `Image` (address), `Limited` and `Available` (stock), `From` (sold through variants), `Type`.

`PriceView`: `Price`/`Original` (`Price{Amount, Currency}`), `Applied` ([]string discount steps), `Format` (finished rendered string).

## Product detail (`site/documents/shop-product.html`)

| Field | Type | Description |
|---|---|---|
| `.Controller.Product` | `*site.Object` (nil = not found) | The product (`Data.title` localized dissolved, `Data.description`, `Data.product_type` `kauf`/`vermietung`) |
| `.Controller.Price` | `PriceView` | Price including catalogue discounts (quantity 1) |
| `.Controller.Variants` / `.Choices` | | Child objects and the variants to choose with price and stock |
| `.Controller.Images` | | Addresses of the pictures |
| `.Controller.Limited` / `.Available` / `.SoldOut` | | Stock |
| `.Controller.Rental` / `.Service` | `bool` | Kind of product |
| `.Controller.Volume` / `.TaxLines` | | Volume discounts and included tax |
| `.Controller.Related` | `[]ProductView` | “Appropriate” (max. 3; Editorial `related` first, otherwise co-ocurrence from confirmed orders) |
| `.Controller.Voucher` | `bool` | The product is a gift voucher |
| `.Controller.Reviews` / `.Rating` | | Published reviews (`Rating`, `Stars`, `Title`, `Text`, `Name`, `Date`) and their average (`Count`, `Average`, `Stars`) |
| `.Controller.CanReview` / `.Wished` | `bool` | The signed-in customer may rate the product, has it on the wish list |
| `.Controller.Currency` | `string` | Indicating currency |

Form actions besides the cart: `wish` (add or remove) and `review` (`rating` 1 to 5, `title`, `text`).

Rental products (`vermietung`) do not show a shopping cart button, but the link to the availability page (`../vermietung?product=<key>`).

## Shopping cart (`site/documents/shop-cart.html`)

`.Controller.CheckoutURL` is the complete address of the checkout with the cart. `.State`, `.Code` and `.TaxLines` hold the token, the discount code and the tax.

Form (POST, `action` = `add`/`remove`/`clear`, fields `cart` (signed), `product`, `quantity`, `code`) against `cartForm`; redirect back to the page with `?cart=<token>`.

| Field | Type | Description |
|---|---|---|
| `.Controller.Cart` | `CartView` | Recalculated positions + total |
| `.Controller.Currency` | `string` | Currency |
| `.Controller.Missing` | `[]string` | No longer (available) product keys |

`CartView`: `Positions` (`[]CartPosition`), `Total` (minor units), `Currency`, `TotalFormat`, `Discounts` (combined discount steps), `Token` (signed cart token for hidden fields), `Empty` (bool).

`CartPosition`: `Product`, `Title`, `Quantity`, `UnitPrice` (after discount), `LineTotal`, `Original` (before discount), `Discounts`, `PriceFormat`, `LineFormat`.

Prices in the token are **never** trusted — `repriceCart` recalculates each position on the server side from the catalog. Rental products are not available and end up in `Missing`.

## Checkout

Template: `site/documents/shop-checkout.html`

Form POST against `checkoutForm` (CSRF of the pipeline. `product`, `quantity`, `code` (optional), `name`, `email`, `address` (delivery address), `billing_address` (optional, different billing address), `shipping` (shipping key, optional), `cart` (signed, optional — individual purchase without token possible).

| Field | Type | Description |
|---|---|---|
| `.Controller.Cart` | `CartView` | As above (empty = single product) |
| `.Controller.Product` / `.Controller.Price` | Like product detail | Only in the single product case |
| `.Controller.ShippingMethods` | `[]ShippingMethod` | Selection with already weighted `BasePrice` |
| `.Controller.Countries` / `.PaymentMethods` / `.TotalAmount` / `.TaxLines` | | Destinations, payment methods, total with shipping, tax |
| `.Controller.PaymentLabel` / `.Controller.PaymentKey` | `string` | Active provider (default: invoice/`invoice`) |
| `.Controller.Currency` | `string` | Currency |

In a shop with several locations, each pickup in `.Controller.ShippingMethods` stands for one
location: `.Key` ends with `@` and its id, `.Location` is the id and `.Address` the address.
`.Controller.Unavailable` is a sentence when no location has all items for the chosen method.
Show it, because the order would be refused. `.Controller.View.Location` on the order page is
the name of the location.

`.Controller.Account` is the signed-in customer and `.Fill` the stored details for the fields. The field `voucher` takes a gift voucher; the action `voucher` only checks it.

Frozen on order (`shop_order`): `product`, `quantity`, `price` (total incl. shipping), `unit_price`, `discounts`, `code`, `currency`, `name`, `email`, `address`, `billing_address`, `shipping_method`, `shipping_price`, `payment`, `payment_note`, `cart_items` (field collection `position`: product/title/quantity/unit_price/price/discounts), `status` (`open` → ...).

## Confirmation page (`site/documents/shop-confirm.html`)

GET shows the order (signature token from the mail), POST confirmed. No write action by GET (newsletter pattern).

| Field | Type | Description |
|---|---|---|
| `.Controller.Valid` | `bool` | Tokens are valid |
| `.Controller.Already` | `bool` | Already confirmed |
| `.Controller.OrderID` / `.Controller.Token` | | Further in the form |
| `.Controller.View` | `OrderView` | Order as texts in the language of the page: `Number`, `Date`, `Status`, `Items`, `Total`, `Taxes`, addresses, payment, tracking |
| `.Controller.CanConfirm` | `bool` | The link comes from the mail and the order is open |
| `.Controller.InvoiceURL` / `.PDF` | `string` | Invoice as page and as PDF, empty for cancelled orders; the PDF needs a company |
| `.Controller.Ordered` / `.MailFailed` | `bool` | The visitor has just ordered; the order is stored, but no mail was sent |
| `.Controller.PayURL` / `.PaymentError` | | Address of **Pay now**, the last payment failed |
| `.Controller.Vouchers` | `[]IssuedVoucher` | Bought gift vouchers (`Code`, `Amount`, `ValidTo`), only with the link of the mail |
| `.Controller.Returnable` / `.Return` | | Items that can be returned, status of the return |

The action `return` takes `return_<index>` (pieces) and `reason`.

The POST changes only the status to `confirmed`. The invoice (`site/documents/shop-invoice.html`) shows the same `OrderView` with the fields `seller` and `payment_info` of the page.

## Account (`site/documents/shop-account.html`)

| Field | Description |
|---|---|
| `.Controller.Account` | The signed-in customer, nil before |
| `.Controller.Login` / `.LoginExpired` | The page was opened with a sign-in link, the link is too old |
| `.Controller.Orders` / `.Wishes` | Orders with `URL`, products of the wish list |
| `.Controller.Fill` / `.Countries` | Stored details, countries to choose |

Form actions: `link` (sends the sign-in link), `login`, `profile`, `logout`. A sign-in link never signs in by GET, because mail scanners open links.

## Rental (`site/documents/shop-rental.html`)

GET (`?product=&from=&to=`) checks availability without write access; POST (`reservationForm`) makes the reservation.

| Field | Type | Description |
|---|---|---|
| `.Controller.ProductSlug` / `.From` / `.To` | `string` | Current query |
| `.Controller.Product` | `*site.Object` | Rental product (nil = not found) |
| `.Controller.DayFormat` / `.Controller.WeekFormat` | `string` | Tariff indicator |
| `.Controller.Reservations` | `[]reservationView` | Existing product reservations (without cancelled/expired) |
| `.Controller.Free` / `.Controller.Collision` | bool / `*reservationView` | Test result |
| `.Controller.Days` / `.Controller.PriceFormat` | `int` / `string` | Duration + Price of selection |
| `.Controller.InvalidWindow` | `bool` | From > Until / Invalid date |

`reservationView`: `Product`, `Title`, `From`, `To`, `Days`, `Price`, `Currency`, `PriceFormat`, `Status`, `Name`, `Email`.

Reservations are published `shop_reservation` objects (`product`, `title`, `from_date`, `to_date`, `days`, `price`, `currency`, `name`, `email`, `address`, `status`) so that the collision check reads consistently.

## Emails (`site/emails/shop-order-confirm.html`)

The template is a **Full HTML document** (the core runs email templates directly, without layout wrappers). `.Data`-Contract:

| Field | Description |
|---|---|
| `Name`, `Product`, `Quantity` | Buyer + product (single purchase) or number of pieces |
| `Price` | Total price formatted (incl. shipping) |
| `UnitPrice` | Unit price formatted |
| `Discounts`, `Code` | Applied discounts / redeemed code |
| `CartItems` | Position lines (`Titel ×Menge = Betrag`, line by line) |
| `ShippingMethod`, `ShippingPrice` | Shipping mode title + cost formatted |
| `Payment` | Payment note (e.g. “invoice over CHF 53.10”) |
| `BillingAddress` | Different billing address (optional) |
| `OrderID` | Order number |
| `ConfirmLink` | **Absolute** confirmation link (signed; email URLs must be absolute — `TONKAGO_SHOP_SITE_URL` or `http://localhost:8080`) |

The mail document of the setup is used, in the language of the order. `TONKAGO_SHOP_ORDER_DOCUMENT_ID` or `TONKAGO_SHOP_ORDER_DOCUMENT_ID_FR` select another one. The operator gets a copy with `TONKAGO_SHOP_BCC`.

It also receives `OrderLink`, `PayNow`, `Voucher` and `Due`. The PDF invoice is attached when a company is set. The sign-in mail (`site/emails/shop-login.html`) receives `LoginLink` and `Minutes`.

The status mail (`site/emails/shop-order-status.html`) receives `Name`, `Number`, `Status` (`paid`, `shipped`, `cancelled`, `refunded`), `StatusText`, `TrackingCode`, `Tracking`, `Total`, `Items`, `OrderLink` and `Vouchers`. For a return, `StatusText` is its status, `Lines` the items and `Message` your answer.

## Bricks

Shop bricks (in the bundle under `bricks/`, key `shop-*`; a project folder `bricks/<key>` in `TONKAGO_BRICKS_DIR` overwrites them) use the existing core brick mechanisms:

- `shop-product-list`: `.Doc.Object.List "shop_product"` (published), fields as object `Data`; title via `.Localized "title"`, price field `price` (minor units) is formatted in the template.
- `shop-add-to-cart`: Form that sends a product to the cart page of the same language.
- `shop-cart`: Link to the cart page of the same language.

Bricks are **purely representing**: No new writing path, no price acceptance from the client. Product data comes exclusively via the core object API of the published objects.

## Translations

Visible shop texts in bundles templates run via `.Doc.Translation.Translate "<englisch>"` or `.T "<key>"`; English (`en`) is fallback. Key scheme `shop.<bereich>.<name>` (e.g. `shop.cart.title`). The English texts and their translations are rows in `translations/templates.json`, technical keys are in `translations/shop-<lang>.csv`. Both are installed via the core catalogue mechanism (`merge` import, no overwrite).

[Shop overview](../README.md)
