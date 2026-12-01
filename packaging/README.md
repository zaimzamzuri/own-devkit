# Packaging

## Scoop

The manifest lives in its own bucket, [zaimzamzuri/scoop-bucket](https://github.com/zaimzamzuri/scoop-bucket) (`bucket/own-devkit.json`). It installs the `windows-x64` zip: OWN DevKit then keeps its tools, databases and settings in `%LOCALAPPDATA%\OWN DevKit`, outside Scoop's versioned app folder, so nothing needs `persist`. Its `checkver` and `autoupdate` follow the GitHub releases, with the hash taken from each release's `SHA256SUMS`. Installed with Scoop, OWN DevKit leaves its updates to `scoop update own-devkit`.

## winget

`winget/manifests/z/zaimzamzuri/OWNDevKit/VERSION/` holds the three manifests (version, installer, default locale) for [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs), checked with `winget validate`. They aren't submitted yet: to submit, copy the version's folder to the same path in a fork of winget-pkgs and open a pull request there. The package installs the `windows-x64` zip as a portable app, with `own` and `own-devkit` as its commands; OWN DevKit then leaves its updates to `winget upgrade zaimzamzuri.OWNDevKit`.
