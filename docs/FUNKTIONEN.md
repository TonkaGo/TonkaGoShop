# TonkaGoShop — Funktionen, Einstellungen und offene Wünsche

Diese Datei ist die **Arbeits-/Agent-Übersicht** des Shop-Bundles:
welche Funktionen existieren, wo sie gepflegt werden und was offen ist.
Verwandte Doku: `docs/contracts.md` (Schnittstellen), `docs/roadmap.md`
(Phasenplan). Bei jeder Funktionsänderung diese Datei mitpflegen.

## Architekturüberblick

- **Datenhaltung:** ausschließlich über Core-Objektklassen (JSONB
  `objects.data`) — kein eigenes Schema, keine direkten DB-Zugriffe.
  Klassen: `shop_product`, `shop_category`, `shop_customer`,
  `shop_discount`, `shop_order`, `shop_payment`, `shopredemption`,
  `shop_reservation`, `shop_reservation_contact`, `shop_shipping`.
- **Öffentliche Seiten:** Page-/Form-Controller über die `site`-
  Pipeline des Core (CSRF, Rate-Limit, Flash, E-Mail-Dokumente).
- **Admin:** Server-gerenderte Seiten (`admin/templates/`) + ein
  `admin.js` (ohne Build-Schritt), eingebettet per `embed.FS`;
  natives Studio-Modul (`admin/static/studio-module.js`) mit
  Untertabs in der Studio-Shell.
- **Währung:** interne Beträge sind **Minor Units** (Rappen/Cents),
  `Price` in `shop/pricing.go`.

## Admin-Oberfläche (`/admin/module/shop-admin`)

Das native Studio-Modul rendert die Seiten in einem Sandkasten-Iframe.
Die Tab-Liste liegt in `admin/static/studio-module.js` (`sections`),
die Seiten in `admin/templates/*.html`, die Logik in
`admin/static/admin.js` (ein IIFE, Bootstrap am Ende dispatcht je nach
DOM-Element/Pfad).

| Tab | Seite | Funktion | Status |
|---|---|---|---|
| Übersicht | `overview.html` | Start/direct links | fertig |
| Produkte | `products.html` | Grid, Status, Verweise | fertig |
| Bestellungen | `orders.html` | Aufklappbare Warenkorb-Gruppen (Kopf: Kunde/Status/Gesamt; offen: Positionen-Tabelle aus `cart_items`), Statuswechsel, Tracking + Bestellmail | fertig |
| Reservierungen | `reservations.html` | Mietfenster, Kontaktdaten (PII-Split) | fertig |
| **Versand** | `shipping.html` | CRUD `shop_shipping` (Titel lokalisiert, Preis, Staffel-JSON, Zielländer, Preise pro Land, Abholung, aktiv) | **neu** |
| **Rabatte** | `discounts.html` | CRUD `shop_discount` (Art, Prozent, Menge, Zeitraum, Code, Ziel, aktiv) | **neu** |
| **Kunden** | `customers.html` | Bearbeiten von `shop_customer` (Name, E-Mail, Adressen, Kundengruppe) | **neu** |
| **Zahlungen** | `payments.html` | CRUD `shop_payment` (Anbieter, Label, Ziel, aktiv) | **neu** |
| **Währungen** | `currencies.html` | CRUD `shop_currency` (Von/Nach/Rate; nur veröffentlichte Kurse wirken) | **neu** |
| **Einlösungen** | `redemptions.html` | Ledger `shopredemption` (lesend) | **neu** |

Hinweise für die neuen Seiten:

- Alle Schreibvorgänge laufen über die Core-Objekt-API
  (`/admin/api/v1/objects/...`) mit CSRF aus `/auth/me`.
- **Lokalisierte Felder:** `shop_shipping.title` ist lokalisiert —
  das Core-Validierung erwartet eine Sprach-Map (`{"de": "…"}`).
  `admin.js` wickelt Plain-String-Titel über `localizeShipping()`
  beim Anlegen/Bearbeiten. Neue lokalisierte Felder genauso behandeln.
- Anlegen nutzt `createRootObject()` (Core legt Eltern-lose Objekte
  an die Baumwurzel; kein Ordner nötig).
- Der gemeinsame Einstellungs-Dialog (`settings-dialog` in
  `shipping.html`/`discounts.html`/`customers.html`/`payments.html`)
  speichert den Reload-Callback in `dlgEditing.load`;
  `bindSettingsDialog()` ruft ihn nach dem Speichern auf.
- **Studio-Modal:** Alle Dialoge (Einstellungen + Bestellung/
  Reservierung) sind als Studio-Modal nachgebaut (Backdrop, Header
  mit Schließen-Button, scrollbar Body, Footer-Leiste; ESC/Backdrop-
  Klick schließt). Markup+CSS in den Templates/`shop.css`
  (`.studio-modal*`), Logik in `openSettingsDialog()`/
  `closeSettingsDialog()` bzw. `closeDialog()` in `admin.js`.
- **Objekt öffnen:** Jede Zeile aller Listen hat ein `↗`-Icon
  (`openObjectBtn()`), das das Objekt direkt im Studio-Editor
  (`/admin/objects/<id>`, neuer Tab) öffnet — Link statt Button,
  weil die Shop-Seiten im Studio-Iframe laufen.

### Zielgerichtete Rabatte & Zahlungsarten

Rabatte (`shop_discount`) und Zahlungsarten (`shop_payment`) teilen
sich dasselbe Ziel-Modell (`target`/`customer_email`/`group`):

- `target=all` (Default): für jeden Käufer.
- `target=customer`: nur für den Kunden mit dieser E-Mail
  (z. B. Rechnung nur für einen bekannten Stammkunden).
- `target=group`: nur für Kunden, deren `shop_customer.group` passt.

Identifikation im Checkout: Der Shop hat kein Login — die im
Checkout-Formular eingegebene **E-Mail** ist die Identität, die
Gruppe kommt aus dem gespeicherten `shop_customer`-Objekt zu dieser
E-Mail (`customerForEmail`). Im Warenkorb (anonym) greifen nur
`all`-Regeln; die vollständige Prüfung läuft beim Bestellen.
Unbekannte Ziele (`vip`) oder ein `target` ohne passendes
`customer_email`/`group` greifen nie.

Zahlungsarten: Eingebaute Anbieter `invoice` (Rechnung), `prepay`
(Vorauskasse, Notiz mit Überweisungshinweis) und `installment`
(Ratenzahlung, Notiz mit Monatsrate aus `installmentMonths`, Default
3). `loadPaymentMethods()` liest aktive `shop_payment`-Objekte;
**ohne Objekte gilt der Fallback Rechnung für alle** (Altverhalten).
Der Checkout zeigt ein Auswahlmenü (`payment`); eine nicht
verfügbare Wahl ist ein Feldfehler (`payment`). Die Katalog-/
Warenkorb-Vorschau zeigt nur `all`-Methoden. Backend-Tests:
`TestCheckoutTargetedDiscountAndPayment`,
`TestLoadPaymentMethodsFallbackAndTargets`,
`TestDiscountTargetCustomerAndGroup`.

**Select Options (zentrale Auswahllisten):** Die Anbieter stehen
nicht mehr hart im Feld, sondern in der zentralen Liste
`shop_providers` (Studio: Struktur → Auswahllisten; Werte
`invoice`/`prepay`/`installment` mit Beschriftungen). Das Feld
`shop_payment.provider` referenziert sie per `options_provider` —
Beschriftungen pflegt man an einer Stelle, die Validierung löst
die Werte beim Speichern auf (unbekannte Liste = jeder Wert wird
abgewiesen). Neue Feldwerte erscheinen automatisch im
Shop-Admin-Select, sobald ein gleichnamiger Provider im Bundle
registriert ist.


### Länder, Versandpreise pro Land (Core-Feldtypen `country`/`countries`)

Der Core hat die Feldtypen **`country`** (ein ISO-3166-1-alpha-2-
Code, gespeichert gross) und **`countries`** (Liste solcher Codes,
JSON-Array) — Deskriptoren bei `/fieldtypes`, Validierung gegen die
Registry `internal/core/fields/countries.go`. Im Studio rendert
beides der **CountryPicker** (`studio/src/studio/ui/CountryPicker.tsx`):
Button mit Flaggen-Chips (🇨🇭 Schweiz (CH)) öffnet ein Modal mit
Suchfeld (Name oder Code) und durchsuchbarer Liste aller Länder;
Namen kommen aus `Intl.DisplayNames` in der Studio-Sprache
(Fallback Englisch). Als Formularelement auch eigenständig
nutzbar (`<CountryPicker value onChange multiple>`).

Im Shop: `shop_shipping.countries` (countries-Feld im Studio-
Objekteditor; leer = alle Länder) und `shop_shipping.country_prices`
(JSON-Zeilen `[{"country":"DE","price":2490}]`, im Shop-Admin als
Land+Preis-Zeilen editierbar). Der Länderpreis gewinnt gegen
Grundpreis/Gewichte-Staffel (`PriceForCountry`). Der Checkout hat
ein Zielland-Feld (`country`, Auswahl aus `Controller.Countries`);
Methoden, die nicht ins Zielland liefern, existieren für diese
Bestellung nicht (Feldfehler `shipping`). Die Bestellung friert
`country` ein (Feld an `shop_order`). Tests:
`TestShippingCountryPricesAndRestrictions`,
`TestCheckoutCountryShipping`.

### Strukturierte Adressen + globale Picker (Studio & Shop-Admin)

Adressen sind strukturiert gespeichert: `<prefix>_street`,
`<prefix>_house_number`, `<prefix>_postal_box`, `<prefix>_zip`,
`<prefix>_city`, `<prefix>_country` (Prefixe `address` und
`billing`) — an `shop_order` und `shop_customer` (Live migriert;
Legacy-Freitext `address`/`billing_address` bleibt als formatierte
Einzeiler-Version für Mails/Templates). Der Checkout
(`shop-checkout.html` im Skeleton) fragt die Teile einzeln ab; das
Backend validiert (`shop/address.go`: Längen-Caps; strukturiert
übermittelte Adressen verlangen PLZ+Ort; reine Freitext-Adressen
bleiben gültig), leitet `country` aus der Lieferadresse ab und
friert die Teile auf der Bestellung ein (auch signiert im
Bestätigungs-Payload). Die Kundenpflege im Shop-Admin und das
Studio (`AddressFields.tsx`, Feldtyp-Editoren) zeigen dieselbe
Gruppe: Strasse+Hausnummer, Postfach, PLZ+Ort+Land.

**Ein globaler Länder-/Sprach-Selector überall:** Studio
`CountryPicker`/`LanguagePicker` (Combobox: Suche im Feld,
Flaggen-Crests als echte SVGs aus `lipis/flag-icons`, 278 Assets,
`scripts/fetch-flags.sh`; `en` ohne Region zeigt GB; Listen öffnen
nach oben, wenn unten kein Platz ist — `PickerPopover`).
Der Shop-Admin spiegelt die Combobox in `admin.js`
(`buildCountryPicker`, gleiche Flip-Geometrie) und nutzt sie in
der Adressgruppe und in den Länderpreis-Zeilen. Die
Sprach-Anlage (`/admin/languages/new`) bietet alle 190 ISO-639-1-
Sprachen plus Regionalvarianten mit Flaggen; die Sprachen-Sidebar
zeigt die Flagge statt der Erdkugel.

**Admin-Dialoge:** Alle Shop-Settings-Dialoge folgen dem
Studio-Modal + `modal-form`-Feldlayout (`.field`-Klassen,
Studio-Tokens in `shop.css`): Header mit Schliessen, scrollbarer
Body, Footer-Aktionsleiste — einheitlich in allen Tabs.
- `admin.js` ist ohne Bundler; Syntaxprüfung z. B. mit
  `bun build admin.js --target=browser --outfile=/tmp/x.js`.

## Shop-Domänenlogik (`shop/`)

| Bereich | Datei | Kern |
|---|---|---|
| Seiten/Controller | `shop.go` | Katalog, Produkt, Checkout, Warenkorb, Bestätigung; `Registrations()` |
| Warenkorb | `cart.go` | Signierter Cart-Token (`TONKAGO_SHOP_CART_SECRET`), Repricing, Bestätigungs-Token (30 Tage TTL) |
| Preise/Rabatte | `pricing.go` | `Price` (Minor Units), Rabattarten `quantity`/`period`/`code`, Ziel (alle/Kunde/Gruppe), Einlösungs-Ledger mit Cap |
| Miete | `rental.go` | Mietpreise, Verfügbarkeit/Kollision, Reservierungsformular + Mail |
| Versand | `shipping.go` | `ShippingMethod` + Gewichte-Staffel + Zielländer/Preise pro Land, Kunden-Upsert |
| Währungen | `currency.go` | `shop_currency`-Kurse, `convertAmount`, `productPriceIn` (Feld → Umrechnung → Fehler), `shopCurrencies` |
| Zahlungen | `payments.go` | Anbieter-Registry (`invoice`/`prepay`/`installment`), `loadPaymentMethods` (Ziel alle/Kunde/Gruppe, Fallback Rechnung) |
| Katalog | `catalog.go` | Produkt-/Kategorie-Views, Rabatt-Laden, `customerForEmail` |
| Sichtbarkeit | `visibility.go` | `productVisibleFor` (Länder + Ziel), `countryInList` |
| Bestell-Positionen (Admin) | `admin.js` `orderPositions`/`positionsTableHtml` | Normalisiert den `cart_items`-Snapshot (Fallback Einzelprodukt), rendert Positionen + Versand + Gesamt |

## Konfiguration (Env)

| Variable | Zweck |
|---|---|
| `TONKAGO_SHOP_CART_SECRET` | HMAC-Secret für Warenkorb-/Bestätigungs-Tokens (Produktion: starke Entropy setzen) |
| `TONKAGO_SHOP_SITE_URL` | Absolute Basis für Links in Bestellmails |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID` | E-Mail-Dokument für Bestätigungs-/Tracking-Mails |
| `TONKAGO_SHOP_CURRENCY` | Shop-Default-Währung (Standard CHF; weitere über `price_<ccy>`/Kurse) |

## Offene Wünsche / Nächste Schritte

### Ausbaustufen (klein → gross, alles optional)

Der Shop bleibt mit jedem Schalter klein bedienbar; die Stufen
bauen aufeinander auf. Nichts davon ist Pflicht — ein Ein-Produkt-
Shop nutzt nur Stufe 1, ein internationaler B2B-Shop alle.

1. **Länder/Versand** *(gebaut)*: Zielländer + Preise pro Land an
   Versandarten, Länder-Selector als Core-Feldtypen
   `country`/`countries` mit Studio-Picker (Suche + Flaggen).
2. **Währungen** *(gebaut)*: Shop-Default-Währung
   (`TONKAGO_SHOP_CURRENCY`, Default CHF) + Preise je Produkt und
   Währung (`price`, `price_eur`, …) **und** Auto-Umrechnung mit
   gespeicherten Kursen (`shop_currency`: Kurs je Paar, kein
   Live-Abruf; Fallback-Kette Produktpreis → Umrechnung →
   Fehler/„nicht angeboten“). Checkout-Währungsauswahl
   (`currency`, eingefroren auf der Bestellung); Katalog/Produkt/
   Warenkorb/Checkout preisen in der gewählten Währung.
   **Nur veröffentlichte Kurse wirken** (site-Reader sieht nur
   Publiziertes) — im Shop-Admin (Tab *Währungen*) anlegen und im
   Studio veröffentlichen.
3. **Mehrwertsteuer**: Netto/Brutto je Produkt + Satz je Land
   (CH 8.1 %, DE 19 % …); Firma/Gruppe steuerbefreit (B2B, Reverse-
   Charge als 0-%-Satz). Checkout zeigt Netto + Steueranteil,
   Bestellung friert beide ein. Schalter pro Kunde/Gruppe, nicht
   global hart.
4. **Sichtbarkeit/Filter** *(gebaut)*: Produkte tragen
   `countries` (Zielländer, leer = überall) und `visible_target`
   (`all`/`customer`/`group` + `customer_email`/`group`, gleiches
   Zielmodell wie Rabatte/Zahlungen) an `shop_product`.
   `productVisibleFor` (`shop/visibility.go`) filtert Katalog,
   Produktdetail (`?country=`), Related (redaktionell + aus
   Bestellungen), Mietseite und das Checkout-Repricing
   (Zielland aus `country`-Select/Lieferadresse) — ein
   verstecktes Produkt ist auch per Slug nicht bestellbar.
   Zahlungsarten tragen zusätzlich `countries`
   (`availableForCountry`): z. B. Rechnung nur CH — die
   anonyme Vorschau zeigt nur unbeschränkte Methoden, der
   Checkout prüft gegen das Zielland. Admin: Länder-Feld im
   Zahlungsarten-Dialog, Sichtbarkeits-Spalte in der
   Produktliste (Bearbeitung der Produktfelder im Studio).
5. **Versand-Kategorien**: Produkt-Feld `shipping_category`
   (Brief/Post/Paket/Spedition/Abholung); Versandarten tragen
   dieselbe Kategorie; Checkout zeigt nur passende Kombinationen
   (Mischkorb: strengste Kategorie gewinnt, z. B. Spedition
   dominiert Post). Nicht versendbare Produkte (Abholung vor Ort)
   bleiben so sauber getrennt.
6. **Feature-Schalter**: Einstellungsobjekt `shop_settings`
   (Flags: Rabatte, Vermietung, Ratenzahlung, MwSt,
   Währungsumrechnung, Tracking-Mail …). Aus = Tab/Option
   verschwindet in der Shop-Admin, Backend validiert trotzdem
   serverseitig. Hält die Oberfläche für Endkunden klein.

**Empfehlung Reihenfolge:** 2 (Währungen, gebaut) → 4 (Sichtbarkeit/
Filter, inkl. Zahlungs-Land-Ziel) → 5 (Versand-Kategorien) →
3 (MwSt) → 6 (Feature-Schalter). Begründung: Währung+Filter
entsperren die meisten echten Shops; MwSt ist buchhalterisch
heikel und gehört erst mit sauberem Netto/Brutto-Modell.

1. **Echte Zahlungs-Gateways:** Anbieter-Registry ist da
   (`invoice`/`prepay`/`installment`); ein Gateway (Paylink/Stripe/
   Mollie) registriert sich als weiterer `PaymentProvider` in
   `payments.go` — `Charge` ist dann der echte Call, Checkout und
   Bestelldaten bleiben unverändert. Ratenzahlung aktuell nur als
   Notiz/Betragssplitt ohne Vertrag/Plan-Objekt.
2. **Bestellaktionen:** Statusübergänge als Buttons mit Workflow-
   Historie; Storno/Rückerstattung mit Auslöser-Notiz; Gutschein-
   Codes erzeugen.
3. **Versand:** Versandarten-Staffel im Dialog als Tabellen-Editor
   statt Roh-JSON; Versandklasse-Gewichtung der Produkte.
4. **Rabatte:** Gutschein-Code-Erzeugung mit Cap und Gültigkeits-
   fenster im Dialog; Redemptions-Ledger um Storno erweitern.
5. **Kunden:** Duplikat-Prüfung über E-Mail; DSGVO-Löschpfad
   (Papierkorb statt Hard-Delete).
6. **Reservierungen:** TOCTOU der Miet-Kollision durch DB-
   Serialisierung härten (offener Punkt aus dem Sicherheitsaudit).
7. **Produkt-Verwaltung im Bundle-Admin:** Anlegen/Bearbeiten von
   `shop_product` direkt (bisher nur über das Studio-Objekt-Grid).
8. **Tests:** Browser-/E2E-Abdeckung der neuen Einstellungsseiten
   (`scripts/e2e-shop.sh` um Versand-/Rabatt-CRUD erweitern).

## Verifikation (Stand dieser Sitzung)

- `go test ./...` im Bundle und im Skeleton: grün (inkl.
  `TestCheckoutTargetedDiscountAndPayment`,
  `TestLoadPaymentMethodsFallbackAndTargets`,
  `TestDiscountTargetCustomerAndGroup`,
  `TestCurrencyConversionAndFallback`,
  `TestCheckoutCurrencySelection`, `TestShopCurrenciesDiscovery`).
- `bun build` Syntaxprüfung von `admin.js`: grün.
- Live-Prüfung gegen die Instanz auf 8080: Währungen (Klasse
  `shop_currency` + Kurs CHF→EUR 1.10 veröffentlicht; Katalog/
  Checkout in EUR umgerechnet, z. B. *EUR 26.95* statt CHF 24.50;
  nur veröffentlichte Kurse wirken), Länder-Versand
  (Objekte mit `countries`/`country_prices` anlegen →
  `countries: option`-Validierung → Löschen 204), Checkout
  (`demo.com/bestellung` mit Zielland-Select), Feldtypen
  `country`/`countries` in `/fieldtypes`, Studio-Tests 106/106.
  Frühere Prüfungen: alle Seiten liefern 200 und das
  Studio-Modal-Markup (kein `<dialog>` mehr); Objekt-API-
  Roundtrip mit zielgerichteten Rabatten/Zahlungsarten und
  Kunden-Gruppe (Anlegen → Validierung (`target: option`) → Löschen
  204) bestätigt; Klassen `shop_discount`/`shop_customer` um die
  Ziel-/Gruppen-Felder erweitert, neue Klasse `shop_payment`
  angelegt; `shop_shipping`/`shop_order` um Länder-Felder.