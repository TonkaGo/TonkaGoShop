// Package templates holds the page and mail templates of the shop and the
// style sheet and script they load.
package templates

import "embed"

// Files are named like project templates (site/documents/shop-cart.html).
//
//go:embed site
var Files embed.FS

// Public is served below /b/shop/.
//
//go:embed public
var Public embed.FS
