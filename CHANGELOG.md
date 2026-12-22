## v0.2.0-beta.3

- The page, mail and brick templates are available in English, German, French, Italian and Spanish. The texts are installed in the translation domain `shop`. Copy the templates into your project again to use them.
- `TONKAGO_SHOP_ORDER_DOCUMENT_ID_<LANGUAGE>` selects an email document per page language.

## v0.2.0-beta.2

- Form messages, payment notes and default payment labels are English in the code. Visitors read them in the page language (German, French, Italian, Spanish), see `translations/messages.json`.
- `payment_note` of a new order uses the language of the order page. Held orders with the earlier German note can still be confirmed.

## v0.2.0-beta.1

Uses the published TonkaGoCore Go module without local path replacements.
Update Core and installed bundles together and test with `GOWORK=off`.
