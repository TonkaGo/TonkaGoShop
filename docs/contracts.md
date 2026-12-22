# TonkaGoShop — Template contracts

Controllers registered through `shop.Registrations` expose storefront data under `.Controller`. The core form pipeline supplies tokens, values, errors and flash messages through `.Form`. Preserve these contracts when replacing a template.

Prices combine an `int64` amount in minor units (for example, cents) with a currency. Use `Price.String()` for formatted output such as `CHF 24.50`.

## Catalogue (`site/documents/shop-catalog.html`)

| Field | Type | Description |
|---|---|---|
| `.Controller.Products` | `[]ProductView` | Published products with price view |
| `.Controller.Categories` | `[]CategoryView` | Category tree (`Key`, `Title`, `Children` recursive) |
| `.Controller.Category` | `string` | Active category filter (`?category=`) |
| `.Controller.Currency` | `string` | Display currency (ENV `TONKAGO_SHOP_CURRENCY`, Default CHF) |

`ProductView`: `Object` (`site.Object` with `Key`/`Path`/`Data`), `Price` (`PriceView`), `Variants` (`[]site.Object`, child objects).

`PriceView`: `Price`/`Original` (`Price{Amount, Currency}`), `Applied` ([]string discount steps), `Format` (finished rendered string).

## Product detail (`site/documents/shop-product.html`)

| Field | Type | Description |
|---|---|---|
| `.Controller.Product` | `*site.Object` (nil = not found) | The product (`Data.title` localized dissolved, `Data.description`, `Data.product_type` `kauf`/`vermietung`) |
| `.Controller.Price` | `PriceView` | Price including catalogue discounts (quantity 1) |
| `.Controller.Variants` | `[]site.Object` | Child objects under the product path |
| `.Controller.Related` | `[]ProductView` | “Appropriate” (max. 3; Editorial `related` first, otherwise co-ocurrence from confirmed orders) |
| `.Controller.Currency` | `string` | Indicating currency |

Rental products (`vermietung`) do not show a shopping cart button, but the link to the availability page (`../vermietung?product=<key>`).

## Shopping cart (`site/documents/shop-cart.html`)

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
| `.Controller.PaymentLabel` / `.Controller.PaymentKey` | `string` | Active provider (default: invoice/`invoice`) |
| `.Controller.Currency` | `string` | Currency |

Frozen on order (`shop_order`): `product`, `quantity`, `price` (total incl. shipping), `unit_price`, `discounts`, `code`, `currency`, `name`, `email`, `address`, `billing_address`, `shipping_method`, `shipping_price`, `payment`, `payment_note`, `cart_items` (field collection `position`: product/title/quantity/unit_price/price/discounts), `status` (`open` → ...).

## Confirmation page (`site/documents/shop-confirm.html`)

GET shows the order (signature token from the mail), POST confirmed. No write action by GET (newsletter pattern).

| Field | Type | Description |
|---|---|---|
| `.Controller.Valid` | `bool` | Tokens are valid |
| `.Controller.Already` | `bool` | Already confirmed |
| `.Controller.OrderID` / `.Controller.Token` | | Further in the form |
| `.Controller.Payload` | `confirmPayload` | Frozen snapshot (signed): product/quantity/price/unit_price/discounts/code/currency/name/email/address/billing_address/shipping_method/shipping_price/payment/payment_note |
| `.Controller.Order` | `*site.Object` | Only for published orders (fallback) |

The POST patches on `status=confirmed`; the payload wins against form fields (manipulation-proof).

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

Document ID via ENV `TONKAGO_SHOP_ORDER_DOCUMENT_ID`. A language can have its own document: `TONKAGO_SHOP_ORDER_DOCUMENT_ID_FR` applies to orders from French pages. The texts of the template follow the language of the email document. Set the subject in each document, operator copy via `TONKAGO_SHOP_BCC`.

## Bricks

Shop bricks (in the bundle under `bricks/`, key `shop-*`; a project folder `bricks/<key>` in `TONKAGO_BRICKS_DIR` overwrites them) use the existing core brick mechanisms:

- `shop-product-list`: `.Doc.Object.List "shop_product"` (published), fields as object `Data`; title via `.Localized "title"`, price field `price` (minor units) is formatted in the template.
- `shop-add-to-cart`: Form POST to `../warenkorb` (cart form of the shop page) with hidden fields — needs a shop page in the same directory as the cart page.
- `shop-cart`: Link to the shopping cart with number of pieces from `.Doc.Object` is not possible (token is signed) — the brick shows the entry point and is purely creative.

Bricks are **purely representing**: No new writing path, no price acceptance from the client. Product data comes exclusively via the core object API of the published objects.

## Translations

Visible shop texts in bundles templates run via `.Doc.Translation.Translate "<englisch>"` or `.T "<key>"`; English (`en`) is fallback. Key scheme `shop.<bereich>.<name>` (e.g. `shop.cart.title`). The English texts and their translations are rows in `translations/templates.json`, technical keys are in `translations/shop-<lang>.csv`. Both are installed via the core catalogue mechanism (`merge` import, no overwrite).
