# TonkaGoShop roadmap

This file records the development phases. Check the [feature overview](features.md) and [template contracts](contracts.md) before implementing a new integration.

All phases below are implemented, as is most of stage 4. What is still open:

- a gateway for a real payment service, see [payment](payment.md)
- refunds through the payment service, credit notes and return labels
- QR-IBAN with QR reference

## Core/Studio functions that the shop (reuses)

| Shop needs | Existing core/studio feature |
|---|---|
| Product/order data model | Object classes + JSONB `objects.data`, no own scheme |
| Category tree | Object tree (parent folder), object tree in the studio, moving/sorting |
| Variants | **Child objects with `inherit_parent`** (Core, in implementation): Product = Parent object, variant overwrites individual field values |
| Pictures | `assets`/`asset` fields + thumbnail pipeline (`<picture>` preview in the studio) |
| Category allocation | `multiselect` field or `relation` on category object |
| Order status | `select` field; status display in the grid overview with row selection |
| Order history | Object versions (Recover in Studio) |
| Order notes | Element extras (notes) — no own log field required |
| Products belonging together | `relations` field `related` (editorial selects in the studio) |
| Confirmation/status mails | Email documents (`site/emails/…`) with Editables + Mail-Log |
| Forms (checkout, request) | `site` form pipeline: CSRF, rate limit, field error, flash |
| Order search | Studio Grid Overviews + Quick Search (Ctrl+K) |
| Rights | Roles with Workspace Grants + Class Whitelist (`allowed_classes`) |
| CSV export of orders | Grid export in the studio (already built) |
| Documenting status transitions | Workflow status (`config/workflows.json`), not self-construction |
| Inheritance of attributes (Phase 3) | Depending on the planned core feature "object inheritance" (AGENTS.md, Planned) |

**Rule:** Before the store builds a function, the phase checks the table above.

## As of today (v0.1.0)

- Classes `shop_product` (title, description, price, stock, images, active flag) and `shop_order` (product, quantity, price, status, contact, address) — created via `demo-setup.sh` idempotent.
- Public pages: catalogue, product detail, direct checkout via the protected form pipeline; orders as unpublished objects; confirmation email (ENV-controlled document) with BCC; status pages in the studio (iframe + native module).

## Phase 1 — Catalogue on core features

**Aim:** Structured catalogue without the shop building its own data management.

1. **Categories** as object class `shop_category` in the object tree (`/shop-kategorien/<name>/`): title, description, visibility. The catalog controller lists by `?category=` filter (ObjectFilter to Parent), bread crumbs from the path — both core basic functions.
2. **Product → Category** via a `multiselect` field `categories` (studio renders the multi-select box already generically); no own category allocation mechanism.
3. **Variants as child objects with object inheritance** (`inherit_parent`, core function in implementation): The product is the parent object and defines standard title/prices/stock/description; one variant inherits the parent values and overwrites exactly the fields it needs (SKU, form, price, stock, EAN).Variants are real objects: The object tree manages them, versions/publishment/rights act per variant, the shop reads effective values via the core resolution path — no own variant UI, no double storage. Fallback remains: missing override = parent value.
4. **Prices/Currencies**: Field `prices` (JSON-Map Currency → Integer Rappen). Standard currency as ENV `TONKAGO_SHOP_CURRENCY` (Default CHF); the currency list comes from the class field options set so that the studio edits it.
5. **Discounts** as object class `shop_discount` (type, value, from/to, code, active): Volume discount, promotion period, code discount. The shop service calculates the effective prices (integer arithmetic, documented order); the customer sees the composition in the shopping cart.

**Core orders from this phase:** no — field types are sufficient.

**Acceptance:**Catalogue filters by category; product detail shows variant selection; pricing deterministically (unit rounding/discount order testing); Studio shows all fields without their own widgets.Variants: A variant inherits all parent values and carries only its overrides (price, stock, SKU); a change in the parent value immediately changes the inherited display of the variant without changing its snapshot (no version noise).

## Phase 2 — Cart & Order Request

**Aim:** Order request as standard flow; shopping cart only from what is necessary.

1. **Shopping cart** as a signed cookie (same signature pattern as the core’s session/flash cookie) with positions (product/variant key, quantity, frozen single price, discount split).
2. **Order request**: Order arises from the shopping cart (a `shop_order`-object, positions as `fieldcollection`Entries with frozen prices. confirmation link via GET → POST (newsletter pattern, no catchable GET write access).
3. **Status flow** via the `select` field (record `requested`: requested → confirmed → paid → shipped → completed, cancelled) + workflow definition in the core (`workflows.json`) for transitions; transitions only with `shop.manage` in the studio.
4. **Order mails** as e-mail documents with position list (documented `.Data` contract); operator copy via BCC field.

**Core orders:** none (workflows exist; form pipeline exists).

**Acceptance:** Guest requests from the shopping cart, confirmed by link; order with frozen prices appears in the studio; unconfirmed requests run after expiration in `verfallen` (cleanup in bundle worker).

## Phase 3 — Rental and reservation

**Aim:** Period instead of quantity, without own calendar core.

1. **Product type** as `select` field (`kauf`/`vermietung`) plus rental fields (day/weekly price via the price map, options).
2. **Reservations** as object class `shop_reservation` (product relation, time period via `date`/`time` fields, status, contact). Collision check (overlapping confirmed reservations) is shop service logic on object read accesses.
3. **Availability widget** public: simple status query (`GET ?product=&from=&to=`), server renders free/occupies — not its own calendar framework.

**Core Dependency:** The Phase 1 variant objects require object inheritance (Migration 0043 `inherit_parent`, Service Resolution, Studio Connection) — Phase 1 of the product variants starts as soon as the inheritance is rolled out end-to-end. Until then, Phase 1 builds the parts that work without inheritance: categories, price/currency fields, discount class and pricing service.

## Stage 4 — Accounts, Shipping, Payment

**Aim:** The commercial part; invoice shipment first, payment provider as interface.

1. **Customer account**: registered customer objects (`shop_customer`: email, addresses as `fieldcollection` entries, invoice/delivery address separately) — login via the studio user infrastructure only if the core delivers a public customer login; until then guest flow with e-mail identification.
2. **Shipping** as object class `shop_shipping` (method, base price, weight/size squadrons as JSON rule, pickup): The shop counts from product/variant weight; pickup is price 0.
3. **Payment** as a `PaymentProvider` interface in the bundle: First provider is “bill” (PDF order confirmation by mail).External providers (Twint/Stripe) come as implementations behind the interface – no core change.
4. **Tracking** as fields `tracking_code`/`tracking_url` on the order; change of status "sent" triggers the mail via an e-mail document.
5. **Collectively purchased statistics**: reading aggregation via confirmed orders (shop service), display as a "fitting" list in the product controller. `relations`Field `related`.

## Phase 5 — Template Contracts & Bricks

**Aim:** All shop floors can be themed, without a bundle copy.

1. **Fixed `.Data` contracts** per page (catalogue, product, shopping cart, checkout, reservation): documented structure that uses themes – the shop provides the data, the theme decides on the optics.
2. **Shop bricks** (product list, shopping cart widget, add-to-cart) via the core’s brick registry — they appear in the studio in the block range and can be installed by drag&drop, without their own side syntax.
3. **Translations** via the language chain of the core (fallback chain from the system settings); e-mail documents multilingual.

## Architecture rules (valid for all phases)

- **No own DB in the bundle, no dual functions:** Check the Core/Studio function table before every home build.
- **Money is an integer** (rape/cent), never float; currency belongs to the price, rounding only in the shop service.
- **Prices freeze** when placing in shopping cart/order.
- **Order request is the default flow**; payment is a status change.
- **Rights:** Studio promotions need `shop.manage` (Manifesto Permission); public pages run via the form pipeline.
- **Mail** over email documents, never hardcode HTML.
- **Each phase ends with** class JSON, admin views, public templates, E2E script (isolated PostgreSQL + Mailpit), green tests and updated README/AGENTS.md.
