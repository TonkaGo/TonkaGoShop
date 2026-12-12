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
| Bestellungen | `orders.html` | Grid, Statuswechsel, Tracking + Bestellmail | fertig |
| Reservierungen | `reservations.html` | Mietfenster, Kontaktdaten (PII-Split) | fertig |
| **Versand** | `shipping.html` | CRUD `shop_shipping` (Titel lokalisiert, Preis, Staffel-JSON, Abholung, aktiv) | **neu** |
| **Rabatte** | `discounts.html` | CRUD `shop_discount` (Art, Prozent, Menge, Zeitraum, Code, Ziel, aktiv) | **neu** |
| **Kunden** | `customers.html` | Bearbeiten von `shop_customer` (Name, E-Mail, Adressen, Kundengruppe) | **neu** |
| **Zahlungen** | `payments.html` | CRUD `shop_payment` (Anbieter, Label, Ziel, aktiv) | **neu** |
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
- `admin.js` ist ohne Bundler; Syntaxprüfung z. B. mit
  `bun build admin.js --target=browser --outfile=/tmp/x.js`.

## Shop-Domänenlogik (`shop/`)

| Bereich | Datei | Kern |
|---|---|---|
| Seiten/Controller | `shop.go` | Katalog, Produkt, Checkout, Warenkorb, Bestätigung; `Registrations()` |
| Warenkorb | `cart.go` | Signierter Cart-Token (`TONKAGO_SHOP_CART_SECRET`), Repricing, Bestätigungs-Token (30 Tage TTL) |
| Preise/Rabatte | `pricing.go` | `Price` (Minor Units), Rabattarten `quantity`/`period`/`code`, Ziel (alle/Kunde/Gruppe), Einlösungs-Ledger mit Cap |
| Miete | `rental.go` | Mietpreise, Verfügbarkeit/Kollision, Reservierungsformular + Mail |
| Versand | `shipping.go` | `ShippingMethod` + Gewichte-Staffel, Kunden-Upsert |
| Zahlungen | `payments.go` | Anbieter-Registry (`invoice`/`prepay`/`installment`), `loadPaymentMethods` (Ziel alle/Kunde/Gruppe, Fallback Rechnung) |
| Katalog | `catalog.go` | Produkt-/Kategorie-Views, Rabatt-Laden, `customerForEmail` |

## Konfiguration (Env)

| Variable | Zweck |
|---|---|
| `TONKAGO_SHOP_CART_SECRET` | HMAC-Secret für Warenkorb-/Bestätigungs-Tokens (Produktion: starke Entropy setzen) |
| `TONKAGO_SHOP_SITE_URL` | Absolute Basis für Links in Bestellmails |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID` | E-Mail-Dokument für Bestätigungs-/Tracking-Mails |

## Offene Wünsche / Nächste Schritte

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
  `TestDiscountTargetCustomerAndGroup`).
- `bun build` Syntaxprüfung von `admin.js`: grün.
- Live-Prüfung gegen die Instanz auf 8080: alle Seiten liefern 200
  und das Studio-Modal-Markup (kein `<dialog>` mehr); Objekt-API-
  Roundtrip mit zielgerichteten Rabatten/Zahlungsarten und
  Kunden-Gruppe (Anlegen → Validierung (`target: option`) → Löschen
  204) bestätigt; Klassen `shop_discount`/`shop_customer` um die
  Ziel-/Gruppen-Felder erweitert, neue Klasse `shop_payment`
  angelegt.