## v0.2.0-beta.4

Needs TonkaGoCore v0.2.0-beta.9 or later. Before you update an existing shop:

1. Remove `tonkago.WithControllers(shop.Registrations())`. The bundle registers its pages itself.
2. Compare the shop templates in your project with the new ones. Files in the project still take precedence; delete them to use the ones of the bundle.
3. Check the stock of your products. **Stock is now enforced:** a product with `stock` 0 is sold out.
4. Open **Shop > Setup** and choose **Install**. It adds missing classes, fields and pages. Existing content stays.
5. Run `tonkago translations install`.

- Setup in Studio creates classes, folders, pages, mails, payment and shipping methods and tax rates. **Remove pages** deletes only the pages. Objects, classes and bricks are never deleted by the shop.
- Pages, mails, styles, scripts and controllers are part of the bundle. Pages are found by their template, so they can have any address and language.
- The shop has its own menu in Studio, with overview, tax rates and setup.
- Stock per product and variant, tax rates per country, order numbers, printable invoice, mails for paid, shipped, cancelled and refunded orders.
- Search, sorting, pager, pictures and variants in the catalog.
- Categories are relations to `shop_category`. Products with category keys still work.
- A separate billing address must be complete. Delivery is preselected before pickup.
- Fixed the order confirmation, which failed for orders with number fields.

## v0.2.0-beta.3

- The page, mail and brick templates are available in English, German, French, Italian and Spanish. The texts are installed in the translation domain `shop`. Copy the templates into your project again to use them.
- `TONKAGO_SHOP_ORDER_DOCUMENT_ID_<LANGUAGE>` selects an email document per page language.

## v0.2.0-beta.2

- Form messages, payment notes and default payment labels are English in the code. Visitors read them in the page language (German, French, Italian, Spanish), see `translations/messages.json`.
- `payment_note` of a new order uses the language of the order page. Held orders with the earlier German note can still be confirmed.

## v0.2.0-beta.1

Uses the published TonkaGoCore Go module without local path replacements.
Update Core and installed bundles together and test with `GOWORK=off`.
