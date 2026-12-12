# Forge

Forge authorizes OCI proxy operations and exchanges verified OIDC workload
identities for scoped GitHub installation tokens, Cloudflare account tokens
and temporary R2 credentials.

See the [configuration contract](config/forge/README.md) for policy validation
and example requests. Keep deployment policies and credentials private.

Run `mise run check` to test and lint. The pinned sphr2k/ci workflow uses ko
to publish signed candidate images for Linux amd64 and arm64. Deployment
approval remains independent of image publication.

After building `bin/forge`, run `uv run --with cryptography python test/forge/smoke.py`
for isolated HTTP tests against a local registry fixture.

## OCI installer for mise

Forge also maintains the [mise-oci Lua backend](mise-oci.md). Its entry points
live at the repository root for installation by mise. It runs independently of
the Go service. Use the plugin environment for development and CI.

```sh
mise -E plugin install
mise -E plugin run plugin-ci
```

The plugin uses the MIT license in [LICENSE.mise-oci](LICENSE.mise-oci).
