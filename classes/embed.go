// Package classes holds the data model of the shop in the form of the
// schema export of the studio.
package classes

import _ "embed"

// Schema is the JSON of the classes, field collections and select lists.
//
//go:embed schema.json
var Schema []byte
