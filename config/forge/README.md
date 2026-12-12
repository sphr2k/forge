# Forge configuration contract

Forge serves the OCI reverse proxy, STS and health endpoints from one Go
HTTP listener. Release policies and broker credentials belong outside the source repository.

Set `POLICY_FILE` to an immutable forge/v1 document. Run
`forge validate <policy-file>` for offline schema, reference, binding,
permission and CEL checks. Runtime startup also performs OIDC discovery,
initializes configured issuers and requires `PUBLIC_URL` and `GHCR_PAT`.
`GHCR_USERNAME` defaults to oauth2. GitHub STS requires `GITHUB_APP_ID`
and a private key in `GITHUB_APP_PRIVATE_KEY_B64` or `GITHUB_APP_PRIVATE_KEY`.
Existing [OCI and STS policies](policy.example.yaml) require no Cloudflare
credentials. Human Cloudflare OIDC issuers do not enable outbound grants.

## GitHub Actions

[Example policy](actions.example.yaml) uses synthetic IDs and shows the
default Cloudflare limits. Replace all example identities and resources
under independent review. Enable only the audiences the workflow needs.

| Audience | Method and path | Result |
| --- | --- | --- |
| forge-github | POST /v1/sts/github/token | GitHub installation token |
| forge-oci | Registry operations under /v2/ | Authorized GHCR proxy |
| forge-cloudflare-api | POST /v1/sts/cloudflare/token | token, expires_at |
| forge-cloudflare-r2 | POST /v1/sts/cloudflare/r2 | access_key_id, secret_access_key, session_token, expires_at |

Use job-level `id-token: write` only in approved jobs. Request a fresh
GitHub OIDC token for the exact audience just before use. Send it as a
Bearer credential to STS with application/json. Keep secrets in process
memory, disable tracing, mask values before invoking tools and never put
credentials in logs, job outputs, artifacts or persistent registry config.
Use the returned expiry to plan a new exchange for long jobs.

The Actions issuer uses discovery and a single audience per JWT. All
principals require the configured owner and repository IDs, repository,
exact protected branch, event (push or workflow_dispatch), workflow
filename and CEL condition. Set environment to require a named environment.
For reusable workflows add `reusable` with the full
`owner/repo/.github/workflows/file.yml@<40-character-commit-sha>` and
call that exact revision. Both caller and job workflow must match.
A missing protection claim fails closed. Validate claims on the actual
consumer before activation.

## Cloudflare exchanges

A single account is configured. Each request must name it. Optional
`ttl_seconds` is a positive integer bounded by maxTTL. Policy durations
use Go syntax. The default lifetime is 15 minutes, maximum one hour,
with a 24-hour configuration ceiling. Times in responses are UTC RFC3339.

REST example for the fixture:

```json
{"account":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","api":[{"permissions":["Account Settings Read"]}],"ttl_seconds":600}
```

Each entry selects account permissions or names one exact zone ID with
`zone`. Forge resolves allowlisted selectable groups by native name and
scope. All requested resource and permission pairs require grants. No
wildcards or token management. Configure one account-owned `CLOUDFLARE_API_TOKEN`
with Account API Tokens Read and Edit and Workers R2 Storage Edit.
When the cloudflare section is present, startup requires successful account
token verification. Verification establishes identity and active status.
It does not prove that the configured permissions are sufficient.
REST grants also require permission discovery and an initial inventory pass.
Use one issuing process. Rotation changes the ownership signature, so
reconcile before replacing this root. Review failed revocations manually.

R2 example for the fixture:

```json
{"account":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","r2":{"bucket":"example-state","prefix":"production/network/","actions":["GetObject"]}}
```

Forge uses the verified token ID as the R2 access key ID and the lowercase
SHA-256 hex digest of the token value as the parent secret in memory.
Rotating the root affects REST cleanup and all derived R2 sessions.
Keep consumer grants limited to required resources. Local signing targets the
global account S3 endpoint. Prefixes are nonempty directories ending in
a slash. Each path segment uses ASCII letters, digits, dot, underscore
or hyphen and cannot be a relative navigation segment. Pass all three
credential fields to the S3 client.

Each successful exchange issues fresh credentials. A JWT can be reused
until expiry. Cloudflare exchanges share a per-principal fixed one-minute
window and concurrency cap. Account token creation serializes inventory
checks and reserves capacity for uncertain outcomes. A 429 includes
Retry-After. A failed create may still have consumed quota. Do not retry
ambiguous writes automatically. Periodic cleanup deletes only expired
tokens with verified ownership. Watch structured audit outcomes, inventory
and cleanup failures. Removing a grant does not revoke a delivered token.

For a private repository without branch protection, an independently reviewed
policy may set `actions.commit` to a full lowercase Git commit SHA. Only
`workflow_dispatch` is eligible. Both `sha` and `workflow_sha` must match
that pin, in addition to the repository, workflow and branch checks.
Every commit change requires another policy review. Omitting the pin keeps
the protected-ref requirement.
