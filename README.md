# TonkaGoShop

TonkaGoShop is an embedded e-commerce bundle for TonkaGo. It is maintained
in a separate repository and does not modify or import TonkaGoCore intenals.

## Scope

- Shop products and orders remain TonkaGo data objects.
- The bundle provides its own routes, templates, static assets and bricks.
- Core object, asset, search and permission APIs are used through public
  TonkaGo extension interfaces.
- The bundle has no database and no persistent shop storage.
- Status transitions are handled by a dedicated shop service.

## Initial structure

```text
TonkaGoShop/
├── go.mod
├── manifest.go
├── classes/
├── admin/
│   ├── templates/
│   └── static/
├── bricks/
└── README.md
```

The bundle registers through the public TonkaGo bundle API
(`tonkago.WithBundle`); it depends on the core only via that API and
never on core internals.

## TonkaGo host integration

The Studio navigation opens one Shop workspace with product and order
subtabs. The bundle supplies its own native Studio module; the existing
admin pages remain available in sandboxed iframes and as direct routes.
The subtabs use the shared document navigation with icons and an active label.
If the native module cannot load, the original iframe navigation remains
available. Its opt-in sidebar icon opens the Shop directly, including the
iframe fallback when the native module is unavailable.

Register the bundle from the customer's thin `main.go`:

```go
package main

import (
    shop "github.com/TonkaGo/TonkaGoShop"
    "github.com/tonkago/tonkago"
)

func main() {
    if err := tonkago.Run(
        os.Args[1:],
        os.Stdout,
        tonkago.WithBundle(shop.Bundle()),
    ); err != nil {
        panic(err)
    }
}
```

The bundle is compiled into the TonkaGo binary. It is not loaded from
`TONKAGO_DATA_DIR` or `TONKAGO_EXTENSIONS_DIR`.

## Small shop (public site)

The package `shop` (import path `github.com/TonkaGo/TonkaGoShop/shop`)
provides the public site part: catalog, product detail and a direct
checkout on the protected form pipeline (CSRF, rate limit, field errors,
local redirect, signed flash cookie).

- Orders are stored as validated unpublished `shop_order` objects under
  `/shop-bestellungen` (system identity; the controller decides the
  flow, the core enforces validation).
- Confirmation mail: publish the `site/emails/shop-order-confirm.html`
  document and set `TONKAGO_SHOP_ORDER_DOCUMENT_ID`; an operator copy
  rides along as Bcc with `TONKAGO_SHOP_BCC` (envelope only).
- Templates live in `templates/site/...`; copy them into the project
  theme (`cp -r templates/site/* <project>/templates/site/`).

Register the site part from the project binary together with the
bundle (see `cmd/tonkago` in the skeleton for the working example).

## Bricks

The shop bricks (`shop-product-list`, `shop-cart`, `shop-add-to-cart`)
ship **inside the bundle binary** under `bricks/` (`brick.json` +
`render.html` per folder, see `bricks.go`, `bundle.BrickProvider`).
They load before the project bricks directory: a project folder
`bricks/<key>` in `TONKAGO_BRICKS_DIR` with the same key overrides
the bundle brick (restyle or replace without forking the bundle).
Delete the folder and the bundle brick applies again. The starter
bricks (image, headline, …) stay plain disk extensions from the
TonkaGoBricks repository.

## Ausbau

Der geplante Ausbau (Kategorien, Varianten, Währungen, Rabatte,
Warenkorb, Bestellanfrage, Vermietung/Reservierung, Versand,
Zahlung, Statistik, Templatisierung) ist in [docs/roadmap.md]
(docs/roadmap.md) in Phasen mit Akzeptanzkriterien gegliedert.

## Lizenz

**PolyForm Shield 1.0.0** – siehe [LICENSE](LICENSE). Kommerzielle Nutzung erlaubt, Konkurrenzprodukte untersagt. Der Name "TonkaGo" ist Marke, siehe [TRADEMARK.md](TRADEMARK.md).
