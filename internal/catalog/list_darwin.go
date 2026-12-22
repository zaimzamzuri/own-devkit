package catalog

import _ "embed"

// File is the Mac's tool list: here, on the release with the signed lists,
// and in the kit's data folder.
const File = "catalog-mac.json"

//go:embed catalog-mac.json
var raw []byte
