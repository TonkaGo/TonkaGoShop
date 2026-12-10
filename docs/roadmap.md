# TonkaGoShop — Bauplan

Leitprinzip: **Der Shop erfindet nichts, was Core und Studio schon
können.** Objektklassen, Feldtypen, Versionen, Veröffentlichung,
Bäume, Rechte, Element-Extras, Abhängigkeiten, Thumbnail-Pipeline und
Formular-Pipeline sind Core-Features; der Shop nutzt sie über die
öffentliche Bundle-Oberfläche (`bundle.Host`, page controllers,
E-Mail-Dokumente, Klassen-JSON) und liefert nur die Differenz:
Shop-Domänenlogik (Preise, Rabatte, Reservierungen) und die
aufbereiteten Views. Wo ein Core-Feature fehlt, steht der Core-Auftrag
in der Phase — der Shop wartet darauf, statt eine Doppelfunktion zu
bauen.

## Core-/Studio-Funktionen, die der Shop (wiederverwendet)

| Shop-Bedarf | Existierendes Core-/Studio-Feature |
|---|---|
| Produkt-/Order-Datenmodell | Objektklassen + JSONB `objects.data`, kein eigenes Schema |
| Kategorien-Baum | Objekt-Baum (Parent-Ordner), Objektbaum im Studio, Verschieben/Sortieren |
| Varianten | **Kind-Objekte mit `inherit_parent`** (Core, in Umsetzung): Produkt = Eltern-Objekt, Variante überschreibt einzelne Feldwerte |
| Bilder | `assets`/`asset`-Felder + Thumbnail-Pipeline (`<picture>`-Vorschau im Studio) |
| Kategorien-Zuordnung | `multiselect`-Feld oder `relation` auf Kategorie-Objekt |
| Bestellstatus | `select`-Feld; Statusanzeige in der Grid-Übersicht mit Zeilauswahl |
| Bestellhistorie | Objekt-Versionen (Wiederherstellen im Studio) |
| Bestellnotizen | Element-Extras (Notizen) — kein eigenes Log-Feld nötig |
| Zusammen gehörende Produkte | `relations`-Feld `related` (Redaktion wählt im Studio) |
| Bestätigungs-/Status-Mails | E-Mail-Dokumente (`site/emails/…`) mit Editables + Mail-Log |
| Formulare (Checkout, Anfrage) | `site`-Form-Pipeline: CSRF, Rate-Limit, Feldfehler, Flash |
| Bestellsuche | Studio-Grid-Übersichten + Quick-Search (Ctrl+K) |
| Rechte | Rollen mit Workspace-Grants + Klassen-Whitelist (`allowed_classes`) |
| CSV-Export der Bestellungen | Grid-Export im Studio (bereits gebaut) |
| Statusübergänge dokumentieren | Workflow-Status (`config/workflows.json`), nicht Eigenbau |
| Vererbung von Attributen (Phase 3) | Abhängig vom geplanten Core-Feature „Objektvererbung" (AGENTS.md, Geplant) |

**Regel:** Bevor der Shop eine Funktion baut, prüft die Phase die
Tabelle oben. Doppelfunktionen sind ein Bug, kein Feature.

## Stand heute (v0.1.0)

- Klassen `shop_product` (Titel, Beschreibung, Preis, Stock, Bilder,
  Aktiv-Flag) und `shop_order` (Produkt, Menge, Preis, Status, Kontakt,
  Adresse) — via `demo-setup.sh` idempotent angelegt.
- Öffentliche Seiten: Katalog, Produktdetail, Direkt-Checkout über die
  geschützte Form-Pipeline; Bestellungen als unveröffentlichte Objekte;
  Bestätigungsmail (ENV-gesteuertes Dokument) mit BCC; Statusseiten im
  Studio (Iframe + natives Modul).

## Phase 1 — Katalog auf Core-Features

**Ziel:** Strukturierter Katalog, ohne dass der Shop eine eigene
Datenverwaltung baut.

1. **Kategorien** als Objekt-Klasse `shop_category` im Objekt-Baum
   (`/shop-kategorien/<name>/`): Titel, Beschreibung, Sichtbarkeit.
   Der Katalog-Controller listet per `?category=`-Filter (ObjectFilter
   nach Parent), Brotkrumen aus dem Pfad — beides Core-Basisfunktionen.
2. **Produkt → Kategorie** über ein `multiselect`-Feld `categories`
   (Studio rendert die Multiselect-Box schon generisch); kein eigener
   Kategorie-Zuordnungs-Mechanismus.
3. **Varianten als Kind-Objekte mit Objektvererbung** (`inherit_parent`,
   Core-Funktion in Umsetzung): Das Produkt ist das Eltern-Objekt und
   definiert Standard-Titel/Preise/Stock/Beschreibung; eine Variante
   erbt die Elternwerte und überschreibt genau die Felder, die sie
   braucht (SKU, Ausprägung, Preis, Stock, EAN). Varianten sind echte
   Objekte: Der Objektbaum verwaltet sie, Versionen/Veröffentlichung/
   Rechte wirken pro Variante, der Shop liest effektive Werte über den
   Core-Auflösungspfad — kein eigenes Varianten-UI, keine doppelte
   Speicherung. Fallback bleibt: fehlende Override = Elternwert.
4. **Preise/Währungen**: Feld `prices` (JSON-Map Währung → Ganzzahl
   Rappen). Standard-Währung als ENV `TONKAGO_SHOP_CURRENCY` (Default
   CHF); die Währungsliste kommt aus dem Klassenfeld-Optionsset, damit
   das Studio sie editiert. Kein eigenes Settings-UI.
5. **Rabatte** als Objekt-Klasse `shop_discount` (Typ, Wert, von/bis,
   Code, aktiv): Mengenrabatt, Aktionszeitraum, Code-Rabatt. Der
   Shop-Service rechnet die effektiven Preise (Ganzzahl-Arithmetik,
   dokumentierte Reihenfolge); der Kunde sieht die Zusammensetzung im
   Warenkorb.

**Core-Aufträge aus dieser Phase:** keine — Feldtypen reichen.

**Akzeptanz:** Katalog filtert nach Kategorie; Produktdetail zeigt
Variantenauswahl; Preisbildung deterministisch (Unit-Tests über
Rundung/Rabattreihenfolge); Studio zeigt alle Felder ohne eigene
Widgets. Varianten: Eine Variante erbt alle Elternwerte und trägt nur
ihre Overrides (Preis, Stock, SKU); eine Änderung am Elternwert ändert
die geerbte Anzeige der Variante sofort, ohne deren Snapshot zu
ändern (kein Versionsrauschen).

## Phase 2 — Warenkorb & Bestellanfrage

**Ziel:** Bestellanfrage als Standardfluss; Warenkorb nur aus dem,
was nötig ist.

1. **Warenkorb** als signiertes Cookie (gleiches Signatur-Muster wie
   das Session-/Flash-Cookie des Cores) mit Positionen
   (Produkt-/Variant-Key, Menge, eingefrorener Einzelpreis, Rabatt-Split).
   Keine Cart-Objekte für Gäste — Objekt-Carts erst mit Login (Phase 4).
2. **Bestellanfrage**: Order entsteht aus dem Warenkorb (ein
   `shop_order`-Objekt, Positionen als `fieldcollection`-Einträge mit
   eingefrorenen Preisen). Bestätigungslink per GET → POST (Newsletter-
   Muster, kein fangbarer GET-Schreibzugriff).
3. **Statusfluss** über das `select`-Feld (`requested` neu aufnehmen:
   angefragt → bestätigt → bezahlt → versendet → abgeschlossen,
   storniert) + Workflow-Definition im Core (`workflows.json`) für die
   Übergänge; Übergänge nur mit `shop.manage` im Studio.
4. **Bestell-Mails** als E-Mail-Dokumente mit Positionsliste
   (`.Data`-Vertrag dokumentiert); Operator-Kopie per BCC-Feld.

**Core-Aufträge:** keine (Workflows existieren; Form-Pipeline existiert).

**Akzeptanz:** Gast fragt aus dem Warenkorb an, bestätigt per Link;
Bestellung mit eingefrorenen Preisen erscheint im Studio; unbestätigte
Anfragen laufen nach Ablauf in `verfallen` (Cleanup im Bundle-Worker).

## Phase 3 — Vermietung & Reservierung

**Ziel:** Zeitraum statt Menge, ohne eigenen Kalender-Kern.

1. **Produkttyp** als `select`-Feld (`kauf`/`vermietung`) plus
   Vermiet-Felder (Tag/Wochenpreis über die Preis-Map, Optionen).
2. **Reservierungen** als Objekt-Klasse `shop_reservation` (Produkt-
   Relation, Zeitraum via `date`/`time`-Felder, Status, Kontakt).
   Kollisionsprüfung (überlappende bestätigte Reservierungen) ist
   Shop-Service-Logik auf Objekt-Lesezugriffen.
3. **Availability-Widget** öffentlich: einfache Statusabfrage
   (`GET ?product=&from=&to=`), Server rendert frei/belegt — kein
   eigenes Kalender-Framework.

**Core-Abhängigkeit:** Die Varianten-Objekte aus Phase 1 setzen die
Objektvererbung voraus (Migration 0043 `inherit_parent`, Service-
Auflösung, Studio-Anbindung) — Phase 1 der Produktvarianten startet,
sobald die Vererbung end-to-end ausgerollt ist. Bis dahin baut Phase 1
die Teile, die ohne Vererbung funktionieren: Kategorien, Preis-/Währungs-
Felder, Rabattklasse und der Preisservice.

## Phase 4 — Accounts, Versand, Zahlung

**Ziel:** Der kommerzielle Teil; Rechnungsversand zuerst, Zahlprovider
als Interface.

1. **Kunden-Konto**: registrierte Customer-Objekte (`shop_customer`:
   Email, Adressen als `fieldcollection`-Einträge, Rechnungs-/Liefer-
   Adresse getrennt) — Login über die Studio-User-Infrastruktur nur,
   wenn der Core einen öffentlichen Customer-Login liefert; bis dahin
   Gast-Flow mit E-Mail-Identifikation.
2. **Versand** als Objekt-Klasse `shop_shipping` (Methode, Grundpreis,
   Gewichts-/Größenstaffeln als JSON-Regel, Abholung): Der Shop rechnet
   aus Produkt/Variant-Gewicht; Abholung ist Preis 0.
3. **Zahlung** als `PaymentProvider`-Interface im Bundle: Erster
   Provider ist „Rechnung" (PDF-Bestellbestätigung per Mail). Externe
   Provider (Twint/Stripe) kommen als Implementierungen hinter dem
   Interface — keine Core-Änderung.
4. **Tracking** als Felder `tracking_code`/`tracking_url` an der Order;
   Statuswechsel „versendet" triggert die Mail über ein E-Mail-Dokument.
5. **Zusammen-gekauft-Statistik**: lesende Aggregation über bestätigte
   Orders (Shop-Service), Anzeige als „passend dazu"-Liste im Produkt-
   Controller. Redaktionelle Alternativen: `relations`-Feld `related`.

## Phase 5 — Template-Verträge & Bricks

**Ziel:** Alle Shop-Flächen thematisierbar, ohne Bundle-Kopie.

1. **Feste `.Data`-Verträge** je Seite (Katalog, Produkt, Warenkorb,
   Checkout, Reservation): dokumentierte Struktur, die Themes nutzen —
   der Shop liefert die Daten, das Theme entscheidet über die Optik.
2. **Shop-Bricks** (Produktliste, Warenkorb-Widget, Add-to-Cart) über
   die Brick-Registry des Cores — die erscheinen im Studio in der
   Block-Palette und sind per Drag&Drop einbaubar, ohne eigene
   Seitensyntax.
3. **Übersetzungen** über die Sprachkette des Cores (Fallback-Kette
   aus den Systemeinstellungen); E-Mail-Dokumente mehrsprachig.

## Architektur-Regeln (gültig für alle Phasen)

- **Keine eigene DB im Bundle, keine Doppelfunktionen:** Vor jedem
  Eigenbau die Core-/Studio-Funktionstabelle prüfen.
- **Geld ist ein Integer** (Rappen/Cent), nie float; Währung gehört
  zum Preis, Rundung nur im Shop-Service.
- **Preise frieren ein** beim Legen in Warenkorb/Order.
- **Bestellanfrage ist der Standard-Fluss**; Bezahlung ist ein
  Statuswechsel.
- **Rechte:** Studio-Aktionen brauchen `shop.manage` (Manifest-
  Permission); öffentliche Seiten laufen über die Form-Pipeline.
- **Mails** über E-Mail-Dokumente, nie Hardcode-HTML.
- **Jede Phase endet mit** Klassen-JSON, Admin-Ansichten, öffentlichen
  Templates, E2E-Skript (isoliertes PostgreSQL + Mailpit), grünen
  Tests und aktualisiertem README/AGENTS.md.
