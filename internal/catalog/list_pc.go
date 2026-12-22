//go:build !darwin

package catalog

import _ "embed"

// File is this system's tool list: here, on the release with the signed
// lists, and in the kit's data folder.
const File = "catalog.json"

//go:embed catalog.json
var raw []byte
