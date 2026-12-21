# TonkaGoShop — Features, configuration and open requests

This file is the **work/agent overview** of the shop bundle: which functions exist, where they are maintained and what is open. Related document: `docs/contracts.md` (interfaces), `docs/roadmap.md` (phase plan).

## Architectural Overview

- **Storage:** exclusively via core object classes (JSONB `objects.data`) — no own schema, no direct DB access. Classes: `shop_product`, `shop_category`, `shop_customer`, `shop_discount`, `shop_order`, `shop_payment`, `shopredemption`, `shop_reservation`, `shop_reservation_contact`, `shop_shipping`.
- **Public pages:** Page/Form controller via the core’s `site` pipeline (CSRF, rate limit, flash, email documents).
- **Admin:** Server rendered pages (`admin/templates/`) + a `admin.js` (without build step), embedded via `embed.FS`; native Studio module (`admin/static/studio-module.js`) with sabots in the Studio shell.
- **Currency:** Internal amounts are **Minor Units** (Rappen/Cents), `Price` in `shop/pricing.go`.

## Admin interface (`/admin/module/shop-admin`)

The native Studio module renders the pages in a sandbox iframe. The tab list is in `admin/static/studio-module.js` (`sections`), the pages in `admin/templates/*.html`, the logic in `admin/static/admin.js` (an IIFE, bootstrap at the end dispatches depending on the DOM element/path).

| Tabs | Side | Function | Status |
|---|---|---|---|
| Summary | `overview.html` | Start/direct left | Finished |
| Products | `products.html` | Grid, status, references | Finished |
| Orders | `orders.html` | Folding cart groups (head: customer/status/total; open: position table from `cart_items`), status change, tracking + order mail | Finished |
| Reservations | `reservations.html` | Rental window, contact details (PII split) | Finished |
| **Dispatch** | `shipping.html` | CRUD `shop_shipping` (title localized, price, season JSON, destination countries, prices per country, pickup, active) | **New** |
| **Discounts** | `discounts.html` | CRUD `shop_discount` (Type, Percentage, Quantity, Period, Code, Target, Active) | **New** |
| **Customers*** | `customers.html` | Processing of `shop_customer` (name, e-mail, addresses, customer group) | **New** |
| **Payments** | `payments.html` | CRUD `shop_payment` (provider, label, target, active) | **New** |
| **Currencies** | `currencies.html` | CRUD `shop_currency` (From/after/rate; only published courses are effective) | **New** |
| **Repurchases** | `redemptions.html` | Ledger `shopredemption` (reading) | **New** |

Notes for the new pages:

- All write operations run over the core object API (`/admin/api/v1/objects/...`) with CSRF from `/auth/me`.
- **Localized fields:** `shop_shipping.title` is localized — core validation expects a voice map (`{"de": "…"}`). `admin.js` wraps plain string titles over `localizeShipping()` when creating/editing. Treat new localized fields the same way.
- Creating uses `createRootObject()` (Core puts parent-less objects on the tree root; no folder required).
- The common settings dialog (`settings-dialog` in `shipping.html`/`discounts.html`/`customers.html`/`payments.html`) stores the reload callback in `dlgEditing.load`; `bindSettingsDialog()` calls it after saving.
- **Studio modal:** All dialogs (Settings + Order / Reservation) are replicated as studio modal (Backdrop, Header with Close button, scrollable Body, Footer bar; ESC / Backdrop click closes).`shop.css` (`.studio-modal*`), logic in `openSettingsDialog()`/ `closeSettingsDialog()` FIG. `closeDialog()` in `admin.js`.
- **Open Object:** Each line of all lists has a `↗` icon (`openObjectBtn()`) that opens the object directly in the studio editor (`/admin/objects/<id>`, new tab) — link instead of button because the shop pages run in the studio iframe.

### Targeted discounts and payment methods

Discounts (`shop_discount`) and payment methods (`shop_payment`) share the same target model (`target`/`customer_email`/`group`):

- `target=all` (Default): for each buyer.
- `target=customer`: only for the customer with this e-mail (e.g. invoice only for a known regular customer).
- `target=group`: only for customers whose `shop_customer.group` fits.

Identification in the checkout: The shop has no login — the **email** entered in the checkout form is the identity, the group comes from the stored `shop_customer` object to this e-mail (`customerForEmail`). In the shopping cart (anonymous) only `all` rules apply; the complete check runs when ordering. Unknown destinations (`vip`) or a `target` without matching `customer_email`/`group` never apply.

Payment methods: Built-in providers `invoice` (bill), `prepay` (advance payment, note with bank transfer notice) and `installment` (installment payment, note with monthly installment from `installmentMonths`, default 3). `loadPaymentMethods()` reads active `shop_payment` objects; **without objects, the fallback invoice applies to all** (old behavior). The checkout shows a (`payment`) selection menu; an unavailable choice is a field error (`payment`). The catalogue/shopping cart preview shows only `all` methods. Backend tests: `TestCheckoutTargetedDiscountAndPayment`, `TestLoadPaymentMethodsFallbackAndTargets`, `TestDiscountTargetCustomerAndGroup`.

**Select Options (central selection lists):** The providers are no longer hard in the field, but in the central list `shop_providers` (Studio: Structure → Select lists; values `invoice`/`prepay`/`installment` with labels). The field `shop_payment.provider` references them by `options_provider` — Labels are maintained at one point, the validation resolves the values when saving (unknown list = every value is rejected).


### Countries, shipping prices per country (core field types `country`/`countries`)

The core has the field types **`country`** (an ISO-3166-1-alpha-2 code, stored large) and **`countries`** (List of such codes, JSON array) — Descriptors in `/fieldtypes`Validation against the registry `internal/core/fields/countries.go`In the studio, they both render **CountryPicker** (`studio/src/studio/ui/CountryPicker.tsx`): Button with flag chips (address) Switzerland (CH) opens a modal with search field (name or code) and searchable list of all countries; names come from `Intl.DisplayNames` in the studio language (fallback English). As a form element also independently usable (`<CountryPicker value onChange multiple>`).

In the shop: `shop_shipping.countries` (countries field in the studio object editor; blank = all countries) and `shop_shipping.country_prices` (JSON lines `[{"country":"DE","price":2490}]`, editable in the shop admin as country + price lines). The country prize wins against base price/weight relay (`PriceForCountry`). The checkout has a target country field (`country`, selection from `Controller.Countries`); methods that do not deliver to the target country do not exist for this order (field error `shipping`). The order freezes `country` (field on `shop_order`). Tests: `TestShippingCountryPricesAndRestrictions`, `TestCheckoutCountryShipping`.

### Structured addresses + global pickers (studio & shop admin)

Addresses are stored in a structured manner: `<prefix>_street`, `<prefix>_house_number`, `<prefix>_postal_box`, `<prefix>_zip`, `<prefix>_city`, `<prefix>_country` (Prefixed) `address` and `billing`) — an `shop_order` and `shop_customer` (Migrated live; Legacy free text) `address`/`billing_address` remains as a formatted one-liner version for mails/templates.`shop-checkout.html` in the skeleton) interrogates the parts individually; the backend validates (`shop/address.go`: Length caps; structured transmitted addresses require PLZ+place; pure free text addresses remain valid), leads `country` from the delivery address and freezes the parts on the order (also signed in the confirmation payload).`AddressFields.tsx`, field type editors) show the same group: street + house number, post office box, post office + place + country.

**A global country/language selector everywhere:** Studio `CountryPicker`/`LanguagePicker` (Combobox: search in the field, flag crests as real SVGs from `lipis/flag-icons`, 278 assets, `scripts/fetch-flags.sh`; `en` without region shows GB; lists open up when there is no space below — `PickerPopover`). The shop admin mirrors the combobox in `admin.js` (`buildCountryPicker`, same flip geometry) and uses it in the address group and in the country price lines. The (`/admin/languages/new`) language system offers all 190 ISO-639-1 languages plus regional variants with flags; the language sidebar shows the flag instead of the globe.

**Admin dialogs:** All Shop Settings dialogs follow the Studio modal + `modal-form` field layout (`.field` classes, Studio tokens in `shop.css`): header with closings, scrollable body, footer action bar — uniform in all tabs.
- `admin.js` is without a bundle; syntax testing e.g. with `bun build admin.js --target=browser --outfile=/tmp/x.js`.

## Shop domain logic (`shop/`)

| Area | File | Core |
|---|---|---|
| Pages/controller | `shop.go` | Catalogue, product, checkout, shopping cart, confirmation; `Registrations()` |
| Shopping cart | `cart.go` | Signed cart token (`TONKAGO_SHOP_CART_SECRET`), repricing, confirmation token (30 days TTL) |
| Price/discount | `pricing.go` | `Price` (minor units), discount types `quantity`/`period`/`code`, destination (all/customer/group), redemption ledger with cap |
| Rental | `rental.go` | Rental prices, availability/collision, reservation form + mail |
| Dispatch | `shipping.go` | `ShippingMethod` + weight relay + target countries/prices per country, customer upsert |
| Currencies | `currency.go` | `shop_currency` courses, `convertAmount`, `productPriceIn` (Field → Conversion → Error), `shopCurrencies` |
| Payments | `payments.go` | Provider registry (`invoice`/`prepay`/`installment`), `loadPaymentMethods` (target all/customer/group, fallback invoice) |
| Catalogue | `catalog.go` | Product/category views, discount stores, `customerForEmail` |
| Visibility | `visibility.go` | `productVisibleFor` (Countries + Target), `countryInList` |
| Order Positions (Admin) | `admin.js` `orderPositions`/`positionsTableHtml` | Normalizes the `cart_items` snapshot (fallback single product), renders positions + shipping + total |

## Configuration (Env)

| Variables | Purpose |
|---|---|
| `TONKAGO_SHOP_CART_SECRET` | HMAC secret for shopping cart/confirmation tokens (production: set strong entropy) |
| `TONKAGO_SHOP_SITE_URL` | Absolute basis for links in order mails |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID` | Email document for confirmation/tracking mails |
| `TONKAGO_SHOP_CURRENCY` | Shop default currency (standard CHF; more about `price_<ccy>`/courses) |

## Open requests / Next steps

### Extension stages (small → large, everything optional)

The shop remains small to use with each counter; the steps build on each other. None of this is mandatory — a one-product shop only uses Level 1, an international B2B shop all.

1. **Countries/shipping***(built)*: destination countries + prices per country on shipping methods, country selector as core field types `country`/`countries` with studio picker (search + flags).
2. **Currencies** *(built)*: shop default currency (`TONKAGO_SHOP_CURRENCY`, Default CHF) + prices per product and currency (`price`, `price_eur`, …) **and** Auto conversion with stored courses (`shop_currency`: Price per pair, no live call; fallback chain product price → conversion → error/“not offered”).`currency`, frozen on the order); catalogue / product / shopping cart / checkout prices in the chosen currency. **Only published courses are effective** (site reader only sees published) — create in the shop admin (tab *currencies*) and publish in the studio.
3. **Value added tax**: net/gross per product + rate per country (CH 8.1 %, DE 19 % ...); company/group exempted (B2B, reverse charge as 0% rate). Checkout shows net + tax share, order freezes both. switch per customer/group, not global hard.
4. **Visibility/Filter***(built)*: Products carry `countries` (destination countries, blank = everywhere) and `visible_target` (`all`/`customer`/`group` + `customer_email`/`group`, same target model as discounts/payments) to `shop_product`. `productVisibleFor` (`shop/visibility.go`) filters catalogue, product detail (`?country=`), related (editorial + from orders), rental page and the checkout-repricing (destination country from `country`-Select/delivery address) – a hidden product is also not orderable via slug. Payment methods additionally carry `countries` (`availableForCountry`): e.g. only take into account CH – the anonymous preview shows only unlimited methods, the checkout checks against the destination country. Admin: Country field in the payment methods dialog, visibility column in the product list (editing of the product fields in the studio).
5. **Shipment categories**: Product field `shipping_category` (letter/post/package/shipping/pick-up); shipping methods carry the same category; checkout shows only matching combinations (mixing basket: strictest category wins, e.g. freight forwarding dominates post).
6. **Feature desk**: Settings object `shop_settings` (flags: discounts, rental, installment payment, VAT, currency conversion, tracking mail ...). From = tab/option disappears in the shop admin, backend still validates on the server side. Keeps the interface small for end customers.

**Recommendation Order:** 2 (currencies, built) → 4 (visibility/filters, including payment-country-destination) → 5 (shipping categories) → 3 (VAT) → 6 (feature counter). Justification: Currency+Filter unlock most real shops; VAT is accounting sensitive and only belongs with a clean net/gross model.

1. **Real payment gateways:** Provider registry is here (`invoice`/`prepay`/`installment`); one gateway (Paylink/Stripe/Mollie) registers as another `PaymentProvider` in `payments.go` — `Charge` is then the real call, checkout and order data remain unchanged.
2. **Order actions:** Status transitions as buttons with workflow history; cancellation/refund with trigger note; create voucher codes.
3. **Shipping:** Shipping mode relay in dialogue as table editor instead of raw JSON; shipping class weighting of products.
4. **Discounts:** coupon code creation with cap and validity window in the dialogue; redemptions ledger extended by cancellation.
5. **Customers:** Duplicate verification via e-mail; GDPR deletion path (paper basket instead of hard delete).
6. **Reservations:** TOCTOU of the rental collision hardened by DB serialization (open point from the security audit).
7. **Product management in bundle admin:** Creating/editing `shop_product` directly (previously only via the Studio object grid).
8. **Tests:** Browser/E2E coverage of the new settings pages (extend `scripts/e2e-shop.sh` with shipping/discount CRUD).

## Verification (status of this meeting)

- `go test ./...` in bundle and skeleton: green (incl. `TestCheckoutTargetedDiscountAndPayment`, `TestLoadPaymentMethodsFallbackAndTargets`, `TestDiscountTargetCustomerAndGroup`, `TestCurrencyConversionAndFallback`, `TestCheckoutCurrencySelection`, `TestShopCurrenciesDiscovery`).
- `bun build` Syntax testing of `admin.js`: green.
- Live check against the instance on 8080: currencies (class) `shop_currency` + course CHF→EUR 1.10 published; catalogue/checkout converted into EUR, e.g. *EUR 26.95* instead of CHF 24.50; only published courses are effective), country shipping (objects with `countries`/`country_prices` Creating → `countries: option`-Validation → Delete 204), Checkout (`demo.com/bestellung` with target country select), field types `country`/`countries` in `/fieldtypes`Previous exams: all sides deliver 200 and the studio modal markup (no `<dialog>` more); Object API round trip with targeted discounts/payment methods and customer group (creation → validation (`target: option`) → Delete
  204) confirmed; classes `shop_discount`/`shop_customer` extended by the target/group fields, new class `shop_payment` created; `shop_shipping`/`shop_order` by country fields.
