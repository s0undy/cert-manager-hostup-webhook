# cert-manager webhook for Hostup: implementation plan

## Status (2026-12-06)

- Stages 0-6 are done. Test domain: `josefssonit.eu` (Hostup
  nameservers). Conformance passed in ~41 s; a Let's Encrypt staging
  certificate for `josefssonit.eu` and `*.josefssonit.eu` was issued on a
  kind cluster and both challenge records were cleaned up.
- Stage 7: README and the CI/release workflows are written; CI passed on
  the first push to Forgejo (run 63). The first release is `v0.1.0`.

Deliberate departures from the stages below, to keep the code minimal:

- The client does not retry. cert-manager already retries failed
  Present/CleanUp calls with backoff.
- No zone-list paging: zones are looked up with `?name=`, which returns at
  most one.
- Present does not list before creating: the API deduplicates identical
  records (verified).
- No `zoneName` override and no walking up labels: the zone is looked up
  by cert-manager's `ResolvedZone`, which matches Hostup's zone name for
  domains hosted there.
- The conformance test is behind the `conformance` build tag (cert-manager's
  test package panics at init without envtest binaries) and runs with
  `make conformance`; `make test` runs the unit tests.
- Multi-arch: the Dockerfile cross-compiles and has no RUN step in the
  final stage, so the amd64-only CI runners (no QEMU) can build arm64.

## Feasibility

Feasible. Hostup's v2 API provides every operation a DNS-01 solver needs,
and API keys can be restricted to specific zones (and records), which allows
a least-privilege setup.

Base URL: `https://cloud.hostup.se/api/v2`
Auth: `Authorization: Bearer sk_live_...`
Errors: RFC 7807 problem details; branch on `code`, log `requestId`.

- Find the zone ID (`read:dns`):
  `GET /dns-zones?name=example.com` -> `data[0].id`
- List the challenge records (`read:dns`):
  `GET /dns-zones/{id}/records?type=TXT&name=_acme-challenge`
- Create a record (`write:dns`):
  `POST /dns-zones/{id}/records` with `{type, name, value, ttl}` -> 201
- Delete a record (`write:dns`):
  `DELETE /dns-zones/{id}/records/{recordId}` -> 204

No existing Hostup webhook was found to reuse.

## Things to plan around

1. **Delete returns 204 even when nothing was deleted.** A wrong record ID
   or a foreign zone still gets 204. CleanUp must list the TXT records,
   match on the exact value (the challenge `Key`), and delete only that
   record ID.
2. **Create expects a relative name.** Send `_acme-challenge`, not the full
   domain name; `@` or an empty name means the zone apex. Responses return
   full domain names. Relative name = `ResolvedFQDN` minus `ResolvedZone`
   (both have trailing dots).
3. **TXT values go in without quotes.** The server adds them. The docs don't
   say whether list responses include quotes, so strip them when comparing.
4. **Create is idempotent.** An identical type+name+value returns the
   existing record with 201, which fits Present's repeat-call rule. Several
   TXT records under one name look allowed but aren't stated outright; the
   conformance test depends on it, so verify in Stage 0.
5. **No sandbox.** `sk_test_` keys act on real services. Test against a
   throwaway domain with a key limited to that zone.
6. **Rate limit: 300 requests / 5 min per key.** Going over often returns
   500 with no `Retry-After`. Cache zone IDs; don't retry 500s in a tight
   loop.
7. **Minimum TTL is 60 s.** Use 60. Nameserver propagation time is
   undocumented; measure it.
8. **Hostup's zone may not match cert-manager's.** `ResolvedZone` comes from
   the SOA lookup. If the zone lookup fails, walk up the labels.
9. **Template fixes needed:**
   - `Dockerfile` builds with `golang:1.23` but `go.mod` needs `go 1.26.0`.
   - The chart's `rbac.yaml` grants no permission to read Secrets.
   - The commented config example uses `v1alpha1.SecretKeySelector`, which
     doesn't exist there in cert-manager v1.21.3. Use
     `github.com/cert-manager/cert-manager/pkg/apis/meta/v1`.
   - `main_test.go` uses a fake in-memory DNS server; replace it with a
     real fixture.
10. **Go isn't set up locally.** mise has no Go version selected.

## Not verified

- The OpenAPI spec (`https://developer.hostup.se/openapi.json` returned 403
  to curl); API details come from the HTML docs.
- The record update (`PUT`) endpoint. Not needed.
- The conformance test's DNS polling interval in cert-manager v1.21.3.

## Stages

### Stage 0: Check the API by hand

Goal: confirm the API behaves as documented before writing code.

- [x] An `sk_live_` key exists with `read:dns`/`write:dns`, limited to a
      test zone.
- [x] With curl: find the zone, create two TXT records with the same name
      and different values, and confirm both exist.
- [x] Confirm whether listed values come back with quotes.
- [x] Delete one record by ID and confirm the other remains.
- [x] Record how many seconds pass before Hostup's authoritative
      nameservers serve the record (`dig @<ns> TXT ...`).
- [x] Findings written to `docs/api-notes.md`.

### Stage 1: Set up the project from the template

Goal: the project builds and the test command runs.

- [x] Template copied in, module renamed (e.g.
      `github.com/<you>/cert-manager-webhook-hostup`).
- [x] Chart renamed to `deploy/cert-manager-hostup-webhook`, `groupName`
      set to a domain you own.
- [x] `example/` package and fake DNS server removed.
- [x] Go version pinned with mise; Dockerfile's Go version matches `go.mod`.
- [x] `go build ./...` and `go vet ./...` pass.
- [x] `make setup-envtest` downloads the test binaries.

### Stage 2: Hostup API client (`internal/hostup`)

Goal: a small, tested client with only the calls the webhook needs.

- [x] `FindZone(name)`, `ListTXT(zoneID, name)`,
      `CreateTXT(zoneID, name, value, ttl)`, `DeleteRecord(zoneID, id)`.
- [x] Request timeout and user agent set; problem-details errors parsed
      into a typed error carrying `code` and `requestId`.
- [-] (Dropped, see Status.) 429 handled by waiting for `Retry-After`;
      POST/DELETE retries are bounded (safe, as both are idempotent).
- [x] Unit tests against `httptest.Server` cover success, 401, 403,
      404 `dns_zone_not_found`, 429, 500, zone-list cursor paging, and
      quote handling.

### Stage 3: Solver (`main.go`)

Goal: working Present, CleanUp and Initialize.

- [x] Config struct: `apiKeySecretRef` (`cmmeta.SecretKeySelector`),
      optional `ttl` (default 60), optional `zoneName` override.
- [x] Initialize creates a Kubernetes clientset; the API key is read from
      the Secret in `ResourceNamespace`.
- [x] Present computes the relative name, finds the zone (walking up labels
      if needed, cached), and skips creating if the value already exists.
- [x] CleanUp lists records, deletes only those whose value equals
      `ch.Key`, and treats "no match" as success.
- [x] Unit tests for relative-name edge cases: apex, nested subdomain,
      trailing dots, upper case, punycode.

### Stage 4: Conformance tests

Goal: the cert-manager test suite passes against real Hostup DNS.

- [x] `testdata/hostup/` holds `config.json` and a Secret manifest. The
      Secret is gitignored, with a committed `.example` copy. The fixture
      applies the manifests in that folder to each test namespace.
- [x] `main_test.go` uses `SetResolvedZone(os.Getenv("TEST_ZONE_NAME"))`
      and `SetManifestPath(...)`, with a propagation limit based on the
      Stage 0 timing.
- [x] `TEST_ZONE_NAME=yourtestzone.tld. make test` passes `RunBasic` and
      `RunExtended` (deleting one record keeps the others).
- [x] No `_acme-challenge` records are left in the zone afterwards.

### Stage 5: Container image and Helm chart

Goal: the webhook installs on a cluster.

- [x] Image builds for amd64 and arm64.
- [x] RBAC adds a Role or ClusterRole with `get` on `secrets`, limited by
      name if possible.
- [x] `helm lint` and `helm template` are clean.
- [x] Values document `groupName`, image, resources and the secret.

### Stage 6: End-to-end on a cluster

Goal: a real certificate is issued.

- [x] On a kind or k3s cluster with cert-manager, the chart is installed.
- [x] A Let's Encrypt **staging** ClusterIssuer and a Certificate for a
      test domain reach `Ready=True`. A wildcard certificate also works
      (two TXT records with the same name).
- [x] Challenge records are removed afterwards.
- [x] Logs show no API key and include `requestId` on errors.

### Stage 7: Docs and CI

Goal: others can install and maintain it.

- [x] README covers creating the key (scopes plus zone restriction), the
      Secret, an Issuer example, and troubleshooting by error code.
- [x] CI runs lint and unit tests, and builds and pushes the image.
      Conformance tests run only when started by hand, with secrets.
- [ ] A tagged release exists.

## Sources

- https://github.com/cert-manager/webhook-example
- cert-manager v1.21.3: `pkg/acme/webhook/apis/acme/v1alpha1/types.go`,
  `test/acme/*.go`, `pkg/apis/meta/v1/types.go`
- https://developer.hostup.se/endpoints/domain-services/#dns-zones-and-records
- https://developer.hostup.se/endpoints/domain-services/get-v2-dns-zones/
- https://developer.hostup.se/endpoints/domain-services/get-v2-dns-zones-id-records/
- https://developer.hostup.se/endpoints/domain-services/post-v2-dns-zones-id-records/
- https://developer.hostup.se/endpoints/domain-services/delete-v2-dns-zones-id-records-recordid/
- https://developer.hostup.se/concepts/authentication/
- https://developer.hostup.se/concepts/versioning/
- https://developer.hostup.se/concepts/rate-limits/
- https://developer.hostup.se/concepts/errors/
- https://github.com/mbeham/cert-manager-webhook-hetzner
