# TonkaGoShop

Shop-Bundle für [TonkaGo](https://github.com/TonkaGo/TonkaGoCore): Katalog,
Warenkorb, Bestellungen und Vermietung. Produkte und Bestellungen sind normale
Datenobjekte, der Shop hat keine eigene Datenbank.

> **Stand 0.1.0, in Entwicklung.** Die Klassen musst du noch selbst anlegen, siehe
> [Klassen anlegen](#2-klassen-anlegen). Online-Zahlung gibt es nicht, nur
> Rechnung, Vorkasse und Raten.

## Funktionen

| Bereich | Inhalt |
|---|---|
| **Katalog** | Kategorien, Varianten, verwandte Produkte, Sichtbarkeit nach Land und Kundengruppe |
| **Warenkorb und Bestellung** | signierter Warenkorb, Formularschutz, Bestätigungsmail |
| **Preise** | mehrere Währungen mit Kursen, Rabatte nach Menge, Zeitraum oder Code |
| **Versand** | Staffeln nach Gewicht, Zielländer, Preise pro Land, Abholung |
| **Vermietung** | Tages- und Wochenpreise, Verfügbarkeit, Reservierung |
| **Verwaltung** | eigener Menüpunkt **Shop** mit Produkten, Bestellungen, Reservierungen, Kunden, Versand, Rabatten, Zahlungen, Währungen |

Alle Einzelheiten: [docs/FUNKTIONEN.md](docs/FUNKTIONEN.md).

## Einbauen

### 1. Registrieren

```go
import (
	shopbundle "github.com/TonkaGo/TonkaGoShop"
	"github.com/TonkaGo/TonkaGoShop/shop"
)

tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithBundle(shopbundle.Bundle()),          // Verwaltung und Bricks
	tonkago.WithControllers(shop.Registrations()),    // öffentliche Seiten
)
```

Danach das Image neu bauen.

### 2. Klassen anlegen

Der Shop liest Datenobjekte mit festen Schlüsseln. Lege die benötigten Klassen im
Studio an:

| Schlüssel | Inhalt |
|---|---|
| `shop_product` | Produkte |
| `shop_category` | Kategorien |
| `shop_order` | Bestellungen |
| `shop_customer` | Kunden |
| `shop_shipping`, `shop_payment` | Versand- und Zahlungsarten |
| `shop_discount`, `shopredemption` | Rabatte und ihre Einlösungen |
| `shop_currency` | Wechselkurse |
| `shop_reservation`, `shop_reservation_contact` | Vermietung |

Für den Anfang reicht `shop_product` mit diesen Feldern:

| Feld | Typ | Hinweis |
|---|---|---|
| `title` | Eingabe, lokalisiert, Pflicht | |
| `description` | Textbereich | |
| `price` | Zahl, Pflicht | in Rappen oder Cent: `2450` = 24.50 |
| `stock` | Zahl, Pflicht | Lagerbestand |
| `images` | Assets | |
| `product_type` | Auswahl, Pflicht | `kauf` oder `vermietung` |

Im Katalog erscheinen nur veröffentlichte Produkte.

Die Felder der Bestellung stehen im Testskript
[scripts/e2e-shop.sh](scripts/e2e-shop.sh).

### 3. Templates übernehmen

```bash
cp -r templates/site/* <projekt>/templates/site/
```

Danach im Studio je eine Seite mit `shop-catalog.html`, `shop-product.html`,
`shop-cart.html`, `shop-checkout.html` und `shop-confirm.html` anlegen. Welche
Werte jedes Template bekommt, steht in [docs/contracts.md](docs/contracts.md).

### 4. Einstellungen

| Variable | Bedeutung |
|---|---|
| `TONKAGO_SHOP_CART_SECRET` | Schlüssel für Warenkorb und Bestätigung; in Produktion setzen: `openssl rand -hex 32` |
| `TONKAGO_SHOP_SITE_URL` | Adresse der Website für Links in Mails |
| `TONKAGO_SHOP_ORDER_DOCUMENT_ID` | ID des E-Mail-Dokuments für die Bestätigung |
| `TONKAGO_SHOP_BCC` | Kopie jeder Bestellmail an den Betreiber |
| `TONKAGO_SHOP_CURRENCY` | Standardwährung, sonst `CHF` |

Für die Bestätigung ein [E-Mail-Dokument](https://github.com/TonkaGo/TonkaGoCore/blob/main/docs/emails.md)
mit dem Template `site/emails/shop-order-confirm.html` anlegen und
veröffentlichen.

Wer den Shop verwalten darf, bekommt das Recht `shop.manage`.

## Bricks

| Brick | Zeigt |
|---|---|
| `shop-product-list` | veröffentlichte Produkte |
| `shop-add-to-cart` | Formular zum Warenkorb |
| `shop-cart` | Einstieg zum Warenkorb |

Sie sind im Bundle enthalten. Zum Anpassen den Ordner aus `bricks/` ins Projekt
kopieren: Ein Projekt-Brick mit gleichem Schlüssel hat Vorrang.

## Entwicklung

```bash
gofmt -l . && go vet ./... && go test ./...
```

| Ordner | Inhalt |
|---|---|
| `shop/` | Logik und öffentliche Seiten |
| `admin/` | Verwaltung im Studio |
| `templates/`, `bricks/` | Vorlagen zum Übernehmen |
| `translations/` | Texte, deutsch und englisch |

Das Bundle nutzt nur die öffentliche Bundle-Schnittstelle des Cores. Der geplante
Ausbau steht in der [Roadmap](docs/roadmap.md).

## Lizenz

**PolyForm Shield 1.0.0** – siehe [LICENSE](LICENSE). Kommerzielle Nutzung erlaubt, Konkurrenzprodukte untersagt. Der Name "TonkaGo" ist Marke, siehe [TRADEMARK.md](TRADEMARK.md).
