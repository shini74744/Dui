# uTLS used by DUI

The production Go source and licenses come from [refraction-networking/utls](https://github.com/refraction-networking/utls/tree/aa6edf4b11af82e110eea845bb2983d30138d651) at `v1.8.3-0.20260301010127-aa6edf4b11af`. The upstream module checksum is `h1:er2acxbi3N1nvEq6HXHUAR1nTWEJmQfqiGR8EVT9rfs=`. The panel and Xray build from this copy.

The extension-list validation in `decodeInnerClientHello` in `ech.go` comes from Go 1.27.4 and addresses [GO-2026-6607](https://pkg.go.dev/vuln/GO-2026-6607). When updating uTLS, verify that its ECH parser includes the upstream fix.
