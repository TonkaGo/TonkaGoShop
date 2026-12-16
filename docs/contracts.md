# TonkaGoShop — Template-Verträge

Jede öffentliche Shop-Fläche wird von einem Page-Controller
(`shop.Registrations`) mit Daten unter `.Controller` versorgt; Formulare
laufen über die Core-Form-Pipeline (`.Form` mit Token/Values/Errors/
Flash). Dieses Dokument beschreibt die **stabilen Verträge**, damit
Themes die Flächen unabhängig vom Bundle-Theme umbauen können.

Alle Preise sind Minor Units (Rappen/Cent, `int64`) plus Währung.
Formatierte Anzeige über `Price.String()` (`CHF 24.50`).

## Katalog (`site/documents/shop-catalog.html`)

| Feld | Typ | Bedeutung |
|---|---|---|
| `.Controller.Products` | `[]ProductView` | Veröffentlichte Produkte mit Preisansicht |
| `.Controller.Categories` | `[]CategoryView` | Kategoriebaum (`Key`, `Title`, `Children` rekursiv) |
| `.Controller.Category` | `string` | Aktiver Kategorie-Filter (`?category=`) |
| `.Controller.Currency` | `string` | Anzeige-Währung (ENV `TONKAGO_SHOP_CURRENCY`, Default CHF) |

`ProductView`: `Object` (`site.Object` mit `Key`/`Path`/`Data`),
`Price` (`PriceView`), `Variants` (`[]site.Object`, Kind-Objekte).

`PriceView`: `Price`/`Original` (`Price{Amount, Currency}`), `Applied`
([]string Rabatt-Schritte), `Format` (fertig gerenderter String).

## Produktdetail (`site/documents/shop-product.html`)

| Feld | Typ | Bedeutung |
|---|---|---|
| `.Controller.Product` | `*site.Object` (nil = nicht gefunden) | Das Produkt (`Data.title` lokalisiert aufgelöst, `Data.description`, `Data.product_type` `kauf`/`vermietung`) |
| `.Controller.Price` | `PriceView` | Preis inkl. Katalog-Rabatte (Menge 1) |
| `.Controller.Variants` | `[]site.Object` | Kind-Objekte unter dem Produktpfad |
| `.Controller.Related` | `[]ProductView` | „Passend dazu“ (max. 3; Editorial `related` zuerst, sonst Co-Occurrence aus bestätigten Bestellungen) |
| `.Controller.Currency` | `string` | Anzeige-Währung |

Mietprodukte (`vermietung`) zeigen keinen Warenkorb-Button, sondern den
Link zur Verfügbarkeitsseite (`../vermietung?product=<key>`).

## Warenkorb (`site/documents/shop-cart.html`)

Formular (POST, `action` = `add`/`remove`/`clear`, Felder `cart`
(signiert), `product`, `quantity`, `code`) gegen `cartForm`;
Redirect zurück auf die Seite mit `?cart=<token>`.

| Feld | Typ | Bedeutung |
|---|---|---|
| `.Controller.Cart` | `CartView` | Neu berechnete Positionen + Gesamt |
| `.Controller.Currency` | `string` | Währung |
| `.Controller.Missing` | `[]string` | Nicht (mehr) verfügbare Produkt-Keys |

`CartView`: `Positions` (`[]CartPosition`), `Total` (Minor Units),
`Currency`, `TotalFormat`, `Discounts` (vereinigte Rabatt-Schritte),
`Token` (signiertes Cart-Token für Hidden-Felder), `Empty` (bool).

`CartPosition`: `Product`, `Title`, `Quantity`, `UnitPrice` (nach
Rabatt), `LineTotal`, `Original` (vor Rabatt), `Discounts`,
`PriceFormat`, `LineFormat`.

Preise im Token werden **nie** vertraut — `repriceCart` rechnet jede
Position serverseitig aus dem Katalog neu. Mietprodukte sind nicht
käuflich und landen in `Missing`.

## Checkout (`site/documents/shop-checkout.html`)

Formular-POST gegen `checkoutForm` (CSRF der Pipeline). Felder:
`product`, `quantity`, `code` (optional), `name`, `email`, `address`
(Lieferadresse), `billing_address` (optional, abweichende
Rechnungsadresse), `shipping` (Versandart-Key, optional), `cart`
(signiert, optional — Einzelkauf ohne Token möglich).

| Feld | Typ | Bedeutung |
|---|---|---|
| `.Controller.Cart` | `CartView` | Wie oben (leer = Einzelprodukt) |
| `.Controller.Product` / `.Controller.Price` | wie Produktdetail | Nur im Einzelprodukt-Fall |
| `.Controller.ShippingMethods` | `[]ShippingMethod` | Auswahl mit bereits gewichtsbuchtem `BasePrice` |
| `.Controller.PaymentLabel` / `.Controller.PaymentKey` | `string` | Aktiver Provider (Default: Rechnung/`invoice`) |
| `.Controller.Currency` | `string` | Währung |

Eingefroren auf der Bestellung (`shop_order`): `product`, `quantity`,
`price` (Gesamt inkl. Versand), `unit_price`, `discounts`, `code`,
`currency`, `name`, `email`, `address`, `billing_address`,
`shipping_method`, `shipping_price`, `payment`, `payment_note`,
`cart_items` (Feldsammlung `position`: product/title/quantity/
unit_price/price/discounts), `status` (`open` → …).

## Bestätigungsseite (`site/documents/shop-confirm.html`)

GET zeigt die Bestellung (Signatur-Token aus der Mail), POST bestätigt.
Keine Schreibaktion per GET (Newsletter-Muster).

| Feld | Typ | Bedeutung |
|---|---|---|
| `.Controller.Valid` | `bool` | Token gültig |
| `.Controller.Already` | `bool` | Bereits bestätigt |
| `.Controller.OrderID` / `.Controller.Token` | | Weiter im Formular |
| `.Controller.Payload` | `confirmPayload` | Eingefrorener Snapshot (signiert): product/quantity/price/unit_price/discounts/code/currency/name/email/address/billing_address/shipping_method/shipping_price/payment/payment_note |
| `.Controller.Order` | `*site.Object` | Nur bei veröffentlichten Orders (Fallback) |

Der POST patcht auf `status=confirmed`; der Payload gewinnt gegenüber
Formularfeldern (Manipulationssicher).

## Vermietung (`site/documents/shop-rental.html`)

GET (`?product=&from=&to=`) prüft die Verfügbarkeit ohne Schreibzugriff;
POST (`reservationForm`) legt die Reservierung an.

| Feld | Typ | Bedeutung |
|---|---|---|
| `.Controller.ProductSlug` / `.From` / `.To` | `string` | Aktuelle Abfrage |
| `.Controller.Product` | `*site.Object` | Mietprodukt (nil = nicht gefunden) |
| `.Controller.DayFormat` / `.Controller.WeekFormat` | `string` | Tarifanzeige |
| `.Controller.Reservations` | `[]reservationView` | Bestehende Reservierungen des Produkts (ohne cancelled/expired) |
| `.Controller.Free` / `.Controller.Collision` | bool / `*reservationView` | Ergebnis der Prüfung |
| `.Controller.Days` / `.Controller.PriceFormat` | `int` / `string` | Dauer + Preis der Auswahl |
| `.Controller.InvalidWindow` | `bool` | Von > Bis / ungültiges Datum |

`reservationView`: `Product`, `Title`, `From`, `To`, `Days`, `Price`,
`Currency`, `PriceFormat`, `Status`, `Name`, `Email`.

Reservierungen sind veröffentlichte `shop_reservation`-Objekte
(`product`, `title`, `from_date`, `to_date`, `days`, `price`,
`currency`, `name`, `email`, `address`, `status`), damit die
Kollisionsprüfung konsistent liest.

## E-Mails (`site/emails/shop-order-confirm.html`)

Das Template ist ein **vollständiges HTML-Dokument** (der Core führt
E-Mail-Templates direkt aus, ohne Layout-Wrapper). `.Data`-Vertrag:

| Feld | Bedeutung |
|---|---|
| `Name`, `Product`, `Quantity` | Käufer + Produkt (Einzelkauf) bzw. Stückzahl |
| `Price` | Gesamtpreis formatiert (inkl. Versand) |
| `UnitPrice` | Stückpreis formatiert |
| `Discounts`, `Code` | Angewandte Rabatte / eingelöster Code |
| `CartItems` | Positionszeilen (`Titel ×Menge = Betrag`, zeilenweise) |
| `ShippingMethod`, `ShippingPrice` | Versandart-Titel + Kosten formatiert |
| `Payment` | Zahlungsnotiz (z. B. „Rechnung über CHF 53.10“) |
| `BillingAddress` | Abweichende Rechnungsadresse (optional) |
| `OrderID` | Bestellnummer |
| `ConfirmLink` | **Absoluter** Bestätigungslink (signiert; E-Mail-URLs müssen absolut sein — `TONKAGO_SHOP_SITE_URL` oder `http://localhost:8080`) |

Dokument-ID per ENV `TONKAGO_SHOP_ORDER_DOCUMENT_ID`, Operator-Kopie
per `TONKAGO_SHOP_BCC`.

## Bricks

Shop-Bricks (im Bundle unter `bricks/`, Schlüssel `shop-*`; ein
Projekt-Ordner `bricks/<key>` in `TONKAGO_BRICKS_DIR` überschreibt
sie) nutzen die
bestehenden Core-Brick-Mechanismen:

- `shop-product-list`: `.Doc.Object.List "shop_product"` (veröffentlicht),
  Felder als Objekt-`Data`; Titel via `.Localized "title"`,
  Preis-Feld `price` (Minor Units) wird im Template formatiert.
- `shop-add-to-cart`: Formular-POST an `../warenkorb` (Cart-Form der
  Shop-Seite) mit Hidden-Feldern — braucht eine Shop-Seite im selben
  Verzeichnis wie die Cart-Seite.
- `shop-cart`: Link zum Warenkorb mit Stückzahl aus `.Doc.Object` ist
  nicht möglich (Token ist signiert) — der Brick zeigt den
  Einstiegspunkt und ist rein gestalterisch.

Bricks sind **rein darstellend**: Kein neuer Schreibpfad, keine
Preis-Annahme vom Client. Produktdaten kommen ausschließlich über die
Core-Object-API der veröffentlichten Objekte.

## Übersetzungen

Sichtbare Shop-Texte in Bundles-Templates laufen über
`.Doc.Translation.Translate "<englisch>"` bzw. `.T "<key>"`; Englisch
(`en`) ist Fallback. Schlüssel-Schema `shop.<bereich>.<name>`
(z. B. `shop.cart.title`). Katalogdateien liegen in den Bundles unter
`translations/shop-<lang>.csv` und werden über den Core-Katalog-
Mechanismus (`merge`-Import, keine Überschreibung) installiert.
