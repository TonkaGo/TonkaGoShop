# TonkaGoShop — Bauplan

Zielbild aus der Ideensammlung, geordnet in Bauphasen. Jede Phase ist
eine abgesteckte, testbare Ausbaustufe; nichts davon erfordert
Core-Änderungen — alles läuft über die bestehende Bundle-SDK-Oberfläche
(`bundle.Host`, Objektklassen, page controllers, E-Mail-Dokumente) und
Skeleton-Templates.

## Stand heute (v0.1.0)

- Objektklassen `shop_product` (Titel, Beschreibung, Preis, Stock,
  Bilder, Aktiv-Flag) und `shop_order` (Produkt, Menge, Preis, Status,
  Kontakt, Adresse).
- Öffentliche Seiten: Katalog, Produktdetail, Direkt-Checkout über die
  geschützte Form-Pipeline; Bestellungen als unveröffentlichte
  Objekte; Bestätigungsmail mit BCC; Statusseiten im Studio.

## Phase 1 — Katalog-Fundament

**Ziel:** Produkte werden strukturiert erfasst, Varianten und Preise
sind sauber getrennt.

1. **Kategorien** (`shop_category`): Baum über Parent-Ordner
   (`/shop/<kategorie>/`), Felder: Titel, Slug/Key, Beschreibung,
   Sortierung, Sichtbarkeit. Der Katalog-Seitencontroller filtert nach
   `?category=`; Brotkrumen aus dem Objektpfad.
2. **Produktvarianten** (`shop_variant` als Kind-Objekt oder
   strukturiertes Feld `variants` an `shop_product`): SKU, Ausprägungen
   (Größe/Farbe als JSON-Map), eigener Preis, eigener Stock,
   EAN/Artikelnummer. Regel: Das Produkt definiert Standard-Preis/Stock;
   eine Variante kann beide überschreiben.
3. **Preise & Währungen**: Feld `price` → `prices` (Map Währung →
   Betrag, z. B. `{"CHF": 24.5, "EUR": 22.9}`). Standard-Währung als
   Shop-Einstellung (Systemeinstellungen oder ENV `TONKAGO_SHOP_CURRENCY`,
   Vorgabe CHF). Anzeige währungsbewusst; Rundung und Nachkommastellen
   zentral im Service, nie im Template.
4. **Rabattmodelle** (Reihenfolge der Auswertung, alle als
   `shop_discount`-Objekte oder Settings-Einträge):
   - Mengenrabatt (ab X Stück -Y%)
   - Aktionszeitraum (gültig von/bis, optional Code)
   - Kunden-/Gruppenrabatt (später in Phase 4 mit Login)
   Der Service rechnet alle anwendbaren Rabatte auf einen effektiven
   Preis zusammen und dokumentiert die Zusammensetzung im Objekt
   (Transparenz im Warenkorb).

**Akzeptanz:** Katalogseite zeigt Kategorien-Filter; Produktdetail
zeigt Varianten-Auswahl; Preisbildung über Währungen und Rabatte
deterministisch; Klassen-Import über `classes/classes.json` erweitert.

## Phase 2 — Warenkorb & Bestellanfrage

**Ziel:** Kein Direktkauf mehr — Bestellanfrage als Standard, Bezahlung
optional als Follow-up.

1. **Warenkorb** (`shop_cart` + `shop_cartitem` als unveröffentlichte
   Objekte, identifiziert über signiertes Cart-Cookie wie das
   Session-Cookie; Gast-Käufer ohne Login möglich): Positionen mit
   Produkt/Variant-Slug, Menge, Einzelpreis-Freeze (bei Add), Rabatt-
   Split. Cookie-Laufzeit konfigurierbar.
2. **Bestellanfrage** (`shop_order` erweitert: `requested`-Status statt
   `paid`): Der Ablauf läuft auf die Pipeline aus Phase 1 hinaus —
   Bestellung entsteht aus dem Warenkorb, Mail mit Positionsliste,
   Bestätigungslink (GET → POST wie Newsletter-Double-Opt-in, damit
   keine Fang-Bestellungen möglich sind).
3. **Kommunikationsstatus je Bestellung**: `offen → bestätigt →
   bezahlt → versendet → abgeschlossen` plus `storniert`; Übergänge
   nur im Studio-Admin (Rolle `shop.manage`) mit Log-Feld.

**Akzeptanz:** Gast legt mehrere Positionen in den Warenkorb, fragt
an, bestätigt per Link, Bestellung erscheint im Studio; ohne
Bestätigung wird die Bestellung als `unbestätigt` markiert
(Aufräum-Job).

## Phase 3 — Vermietung & Reservierungsanfrage

**Ziel:** Vermietbare Produkte (Zeitraum statt Menge).

1. **Produkttyp** an `shop_product`: `kauf` | `vermietung`; bei
   Vermietung: Verfügbarkeitskalender (`shop_reservation`-Objekte je
   Zeitraum), Preis pro Tag/Woche (über die Preis-Map von Phase 1).
2. **Reservierungsanfrage** als eigener Order-Typ `shop_reservation`
   mit Zeitraum, Personenzahl/Optionen, Status (Anfrage → bestätigt →
   abgeholt → zurück → abgeschlossen). Kollisionsprüfung im Service
   (überlappende bestätigte Reservierungen blocken).
3. **Übersicht** im Studio: Kalenderansicht pro Vermiet-Produkt (später).

## Phase 4 — Accounts, Versand, Zahlung, Rechnungen

**Ziel:** Der kommerzielle Teil — erst wenn Phase 2/3 stabil sind.

1. **Registrierung/Login** über die Core-User-Service (oder OIDC, wenn
   der Core das hat): Adressbuch (`shop_address` je Kunden-Objekt),
   Rechnungs- vs. Lieferadresse getrennt.
2. **Versandarten** (`shop_shipping`): Preis je Methode, dynamisch nach
   Gewicht/Größe (Felder an Produkt/Variant: Gewicht_g, Länge/Breite/
   Höhe), Abholung (Preis 0, Text), dynamische Staffeln als
   JSON-Regeln. Der Service wählt die günstigste/erzwungene Methode.
3. **Zahlungsanbindung** als austauschbares Interface
   (`PaymentProvider`): Start mit "Bestellanfrage → Rechnung" (Rechnungs-
   PDF per Mail), dann z. B. Stripe/Twint/Postfinance als Provider-
   Implementierung im Bundle (kein Core-Bezug).
4. **Tracking** (Post/Swisspost/DHL-Links): Feld `tracking_code`,
   `tracking_url` an der Bestellung; Mail-Versand bei Statuswechsel
   `versendet`.
5. **Statistik**: „zusammen gekauft"-Paare (Co-Purchase-Zähler als
   abgeleitetes Objekt oder Echtzeit-Aggregation über Orders),
   Produktvorschläge im Katalog und im Warenkorb („kunden kauften auch").
6. **Währungs-Konverter** (optional): Fixkurs-Tabelle als
   Settings-Eintrag, nur Anzeige-Umrechnung, keine Live-Raten.

## Phase 5 — Templatisierung & Auslieferung

**Ziel:** Jede Shop-Seite bleibt über Theme-Templates überschreibbar,
auch für andere Bundles.

1. **Template-Verträge dokumentieren**: Welche `.Data`-Schlüssel liefern
   Katalog/Produkt/Warenkorb/Checkout (feste Datenstruktur statt
   ad-hoc-Maps) — Voraussetzung, dass Themes stabil bleiben.
2. **Brick-Bausteine** statt harter Seiten: Produkt-Liste, Warenkorb-
   Widget, Checkout-Formular als Bricks, die in beliebige Seiten
   eingebaut werden können (der Core rendert Bricks bereits über die
   Editable-Registry).
3. **Übersetzungen**: E-Mail-Dokumente und Seitentexte über die
   Sprachkette des Cores (Fallbacks aus den Systemeinstellungen).

## Architektur-Regeln (gültig für alle Phasen)

- **Keine eigene DB im Bundle:** Alles sind TonkaGo-Objekte; der Shop
  rechnet und validiert, der Core speichert.
- **Geld ist ein Integer** (Rappen/Cent), nie float; Währung ist
  Bestandteil des Preises, Rundung nur im Service.
- **Preise frieren ein:** Das Warenkorb-/Bestell-Objekt hält den
  effektiven Einzelpreis zum Zeitpunkt des Legens; spätere
  Preisänderungen ändern laufende Carts nicht.
- **Bestellanfrage ist der Standard-Fluss**; Bezahlung ist ein
  optionaler Statuswechsel, kein Pfad im Formular.
- **Rechte:** Studio-Aktionen brauchen `shop.manage`; öffentliche
  Seiten nutzen die Form-Pipeline (CSRF, Rate-Limit) ohne Login.
- **Mails** laufen über E-Mail-Dokumente (Bearbeitbarkeit im Studio),
  nicht über Hardcode-HTML.
- **Jede Phase endet mit** Klassen-JSON, Admin-Seiten, öffentlichen
  Templates, E2E-Skript (isoliertes PostgreSQL + Mailpit), grünen
  Tests und aktualisiertem README/AGENTS.md.
