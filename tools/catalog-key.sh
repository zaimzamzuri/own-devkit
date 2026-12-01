#!/bin/bash
# Makes the key the tool list is signed with: once, or again to replace a
# lost or exposed one. The private half goes straight into the repository's
# CATALOG_SIGNING_KEY secret and never touches the disk; the public half is
# written to internal/catalog/catalog-key.pem, to commit and release (OWN
# DevKit checks each tool list with it).
#
# From Git Bash, in this repository, with gh signed in:
#   bash tools/catalog-key.sh
set -euo pipefail
cd "$(dirname "$0")/.."
key=$(openssl genpkey -algorithm ed25519)
printf '%s\n' "$key" | openssl pkey -pubout -out internal/catalog/catalog-key.pem
printf '%s\n' "$key" | gh secret set CATALOG_SIGNING_KEY -R zaimzamzuri/own-devkit
unset key
echo "The private key is in the repository's CATALOG_SIGNING_KEY secret, and nowhere else."
echo "Commit internal/catalog/catalog-key.pem; OWN DevKit builds from then on check tool lists with it."
