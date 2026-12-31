## 2026.12.2-beta

- **Overview**, **Setup** and **Features**: messages appear as a popup of the Studio.

## 2026.12.1

- The selects for orders and reservations and in all dialogs of the shop use the component of the Studio.

## 2026.12.0

First stable version, together with Core and Studio 2026.12.0, which it needs.

- [Versions](https://github.com/TonkaGo/TonkaGoCore/blob/main/docs/versions.md) now name the year and the month of a release. In `go.mod` this version is `v1.202612.0`.
- The title of a rental comes from the texts of the shop and can be translated.

## v1.0.0-rc.2

- Built and tested with Core v1.0.0-rc.9 and Studio v1.0.0-rc.2.
- The manifest declares the lowest core and studio version the bundle needs (`min_core`, `min_studio`); the core warns when the installed version is older.

## v1.0.0-rc.1

Release candidate for 1.0, built and tested with Core v1.0.0-rc.1. A price such as "-0.50" was read as 0.50. Negative prices and prices above 10 billion are now refused, also in text fields. Signed carts with extreme quantities stay within the limits.

## v0.3.0-beta.1

Built and tested with Core v0.3.0-beta.1. Core, Skeleton and all bundles share this version number. No changes to the behaviour since the previous version.

## v0.2.0-beta.17

The pages use the slim tab bar of the Studio editors. Tab names appear on hover, and every tab has its own link. Needs the Studio of Skeleton v0.2.0-beta.30 or later.

## v0.2.0-beta.16

- **Several locations.** Switch the feature on under **Shop > Features** and add your branches under **Shop > Locations**. Each location has its own stock, delivery area, pickup, opening hours and, if it is its own company, its own name, VAT number and IBAN on the invoice. A shop without locations works as before.
- An order goes to the first location that delivers to the country and has all items. The choice and the booking happen under one lock, so two orders never get the same last piece. A cancelled order returns its pieces to its location.
- Customers choose the location for a pickup. Only locations that have the goods are offered, and the tax of that country applies.
- **Shop > Orders** shows the location and filters by it. A location can get a copy of its order mails.
- An order to a country that no shipping method reaches is now refused. Before, a form sent without a shipping method went through with free delivery.
- Changing the stock and deleting entries work again inside Studio. Its frame blocks the dialogs of the browser, so nothing happened before. The stock dialog lists all locations of a product.
- The product page and the checkout read only the stock they need. With 5,000 products they answer in about 0.03 instead of 1 second.

## v0.2.0-beta.15

- New page **Shop > Features**: switch off what your shop does not need. A feature that is off disappears from the navigation, the tabs of the shop and the website. Its data stays and is back when you switch it on again. **Small shop**, **Standard** and **Everything** select a set at once.
- Features: stock, shipping and pickup, taxes, discounts, gift vouchers, customer accounts, reviews, returns, rental and several currencies. All are on after the update, so an existing shop does not change.
- The website enforces the choice on the server. Pages of a feature that is off answer with 404, and forms, codes and vouchers of it are refused.
- Own templates read the choice from `.Controller.Features`, for example `{{if .Controller.Features.reviews}}`.
- A cancelled order returns only pieces that it had booked. Before, an order of a product without a stock limit could lower the number of sold pieces when the limit was added later.
- Requires Core v0.2.0-beta.25. Update both together.

## v0.2.0-beta.14

- A payment gateway can bring its own methods, such as PayPal, iDEAL or a bank debit, with a name for the checkout. They appear under **Shop > Payments** and can be limited to countries.
- **Prices** follow `TONKAGO_SHOP_CURRENCY`. Before, the field **Price** was always read as CHF, so a shop with another default currency could not sell a product without its own price field. The shop pages in Studio suggest the same currency. A filled field such as `price_eur` still applies first.
- `PaymentRequest` contains the delivery country.
- `TONKAGO_SHOP_PAYMENT_HOURS` sets when an unpaid online order is cancelled.
- The setup creates tax and shipping for `TONKAGO_SHOP_COUNTRY` and `TONKAGO_SHOP_CURRENCY`. Before, they were always Swiss. Existing shops stay as they are.
- `shop.GatewayMethods` returns a list with key and label instead of a map.

## v0.2.0-beta.13

- When the order mail cannot be sent, the visitor now sees the order page with a note. Before, an error page appeared although the order was stored, so visitors could order twice. An order paid in full with a gift voucher is marked as paid in this case as well.
- The order page no longer announces a mail that was not sent, for example without a mail document or above the limit per recipient.
- When the sign-in mail cannot be sent, the account page shows a message instead of an error page.
- Own templates for `shop-confirm.html` can show `.Controller.MailFailed`.

## v0.2.0-beta.12

- Update the Go networking and cryptography dependencies. No data migration is required.

## v0.2.0-beta.11

- Brick **Shop product list**: the maximum counts the products shown. Before, variants counted as well, so the list was too short or empty. A category includes the categories below it, and shops with more than 100 products and variants show all of them.

## v0.2.0-beta.10

- New vouchers, discounts, shipping methods, payment methods, currencies and taxes go into their folder from the setup. Before, they appeared at the top of the object tree.

## v0.2.0-beta.9

- Weight bands of a shipping method use `max_weight_kg`. The dialog suggested `max_weight`, which the checkout ignored, so orders could get the wrong shipping fee. Existing entries with either name now work, and the dialog refuses invalid bands.
- Editing a shipping method keeps its title in the other languages. Before, saving left only one German title.
- Saving in the shop area starts from the newest draft of an object, not from its published state.
- Titles appear in the Studio language. The hints of the shop pages are complete sentences in all five languages.

## v0.2.0-beta.8

Requires TonkaGoCore v0.2.0-beta.19.

- The stock list shows the stock that a variant takes from its product and lets you correct it. Before, such a variant was shown as always available.
- Orders, products and vouchers are read by class instead of from all objects.

## v0.2.0-beta.7

- Use the shared Studio tab strip for shop sections. Swipe horizontally on small screens.

## v0.2.0-beta.6

- Group the class installation status and object count above the setup table. Wide tables scroll within the card.

## v0.2.0-beta.5

Needs TonkaGoCore v0.2.0-beta.11 or later. To update an existing shop:

1. Run `tonkago translations install`. New classes, fields and options are added at the start.
2. Open **Shop > Setup** and choose **Install** for the account page and the sign-in mail.
3. Enter your address under **Shop > Company** to get invoices as PDF.
4. Compare shop templates in your project with the new ones.

- Customer account with sign-in by mail: orders, details and wish list.
- Gift vouchers as a product or issued in Studio.
- Returns on the order page, reviews by buyers. Both wait for your decision.
- Invoice as PDF in the order mail, with the Swiss QR payment part.
- Interface for payment services with the methods card and TWINT, see [payment](docs/payment-gateway.md). No service is included. Unpaid online orders are cancelled after 24 hours.
- Orders can be set to **Refunded** in **Shop > Orders**.
- Fixed two orders at the same moment: one of them could fail.
- Fixed new shipping methods, discounts, payment methods, exchange rates and tax rates: they looked active but did not apply until they were published separately.
- Fixed stock and status mails when the status was changed in the object grid.
- Fixed customer groups, which only worked for published customers, and the choice of the tax category.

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
