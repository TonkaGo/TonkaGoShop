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

Core integration will be added only when TonkaGo's public bundle registration
API is available. Until then this repository is intentionally independent of
TonkaGoCore.

## TonkaGo host integration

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
