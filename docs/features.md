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
| Status mails, overview figures | `shop/orders.go` |
| Studio pages | `admin/templates/`, `admin/static/` |

## Rules

- The shop has no database tables. Everything is an object of a `shop_*` class.
- Prices, discounts, shipping, tax and stock are calculated on the server for every
  step. Nothing the browser sends is trusted except the choice of product and quantity.
- Stock, order numbers and redemptions are counted under a lock in one place.
- Order pages open only with a signed link. The link of the mail can confirm, the one
  after the checkout only shows the order.
- The setup needs an administrator. It adds what is missing and changes nothing else.
- Objects and classes belong to the operator. The shop does not delete them.

## Not included

Online payment (card, TWINT, wallet), customer accounts, reviews, wish lists, a returns
portal, gift vouchers, the Swiss QR bill and invoices as an attached PDF.
