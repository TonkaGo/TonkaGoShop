# Where to find what

[README](../README.md) explains installation and use, [contracts](contracts.md) the
values of the templates, [roadmap](roadmap.md) the plans.

| Part | File |
|---|---|
| Registration, menu, rights | `bundle.go`, `manifest.go` |
| Setup and its classes | `shop/setup.go`, `classes/schema.json` |
| Pages and forms | `shop/shop.go`, `shop/rental.go`, `shop/view.go` |
| Addresses of the shop pages | `shop/links.go` |
| Catalog, prices, currencies, tax | `shop/catalog.go`, `shop/pricing.go`, `shop/currency.go`, `shop/tax.go` |
| Signed cart and order links | `shop/cart.go` |
| Stock, order numbers | `shop/stock.go` |
| Locations: stock rows, choice for an order, seller | `shop/locations.go` |
| Features to switch on and off | `shop/features.go`, page `admin/templates/features.html` |
| Status mails, overview figures | `shop/orders.go` |
| Changes to an order under its lock | `shop/order_change.go` |
| Payment service interface | `shop/gateway.go`, [guide](payment.md) |
| Invoice as PDF, QR payment part | `shop/invoice.go`, `shop/pdf.go`, `shop/qrcode.go`, `shop/company.go` |
| Sign-in by mail, details, wish list | `shop/account.go` |
| Gift vouchers, returns, reviews | `shop/voucher.go`, `shop/returns.go`, `shop/reviews.go` |
| Studio pages | `admin/templates/`, `admin/static/` |

## Rules

- The shop has no database tables. Everything is an object of a `shop_*` class.
- Prices, discounts, shipping, tax and stock are calculated on the server for every
  step. Nothing the browser sends is trusted except the choice of product and quantity.
- Stock, order numbers and redemptions are counted under a lock in one place.
- Order pages open only with a signed link. The link of the mail can confirm, the one
  after the checkout only shows the order.
- Voucher codes, returns and terms of one customer need the link of the mail or a
  signed-in account.
- A sign-in link works once and for 20 minutes. The answer is the same for known and
  unknown addresses.
- One instance holds one shop lock at a time. Do not nest locks, and do not call a
  payment service or send mail under one. Hooks use `runAfterUnlock`.
- A feature that is off is closed on the server, not only hidden: use `FeatureEnabled`
  where data is read, and `withFeatures` or `onlyWith` for a page or form. A new admin
  page of a feature goes into its `Sections`, the navigation follows.
- Stock rows are named after the product, and `product@location` for every location except
  the main one. The mark **Main location** never moves by itself. Use `rowNames` and
  `stockLevels.at` or `best`, never a row directly.
- `reserveStock` chooses the location and books in one step under the lock. A check before
  it is only for a clear message.
- Studio shows the admin pages in a frame without browser dialogs. Use `confirmDialog` and
  `openSettingsDialog`, not `window.confirm` or `window.prompt`.
- An order remembers its booked stock rows in `stock_rows`. Only these are returned.
- The setup needs an administrator. It adds what is missing and changes nothing else.
- **Shop > Setup** shows the class status and total number of stored shop objects above the page list. On narrow screens, scroll the table sideways to see more languages.
- Objects and classes belong to the operator. The shop does not delete them.

## Size

Measured on a developer machine: product page and checkout take about 0.03 seconds with 5,000
products. The catalog reads all products for its filters and sorting, which takes about 0.1
seconds with 500 and 1 second with 5,000 products.

## Not included

Splitting one order between locations, moving an order to another location, order numbers or
rights per location, rentals per location.

A payment service for card, TWINT and other online methods (only the [interface](payment.md)), passwords for
customers, return labels, credit notes, and QR-IBAN with QR reference.
