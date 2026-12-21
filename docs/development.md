# Development

How the webhook works, why it is built the way it is, and how it is built,
tested and released. Hostup API behaviour it relies on is in
[Hostup API notes](hostup-api-notes.md); open work is tracked as
[issues](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues).

## Working on it

Tools are pinned in `mise.toml` (`mise install`).

```shell
make test                   # unit tests
make static-analysis        # golangci-lint (gofumpt, lll 80, misspell)
                            # and go vet, with and without `conformance`
make fmt                    # gofumpt -w
make license-check          # go-licenses; ignores licenses/ignore-list.txt
make conformance            # cert-manager's DNS01 suite, real API; see below
make e2e                    # staging certificate on kind, real API; see
                            # Testing
make build                  # container image for the local platform
make build-multiarch \
  BUILD_FLAGS=--push        # amd64 + arm64; needs a buildx builder that
                            # supports multi-platform builds
make rendered-manifest.yaml # render the chart into _out/
```

The documentation is built with MkDocs Material:

```shell
python3 -m venv /tmp/mkdocs
/tmp/mkdocs/bin/pip install mkdocs-material
/tmp/mkdocs/bin/mkdocs serve   # or: mkdocs build --strict
```

## Components

- `main.go`: the solver (`hostupSolver`, solver name `hostup`), registered
  with cert-manager's webhook server under `GROUP_NAME`.
- `internal/hostup`: a minimal client for the four Hostup calls the solver
  needs: `FindZone`, `ListTXT`, `CreateTXT`, `DeleteRecord`. API errors are
  parsed into `*hostup.Error` carrying the HTTP status, `code` and
  `requestId`.
- `deploy/cert-manager-hostup-webhook`: the Helm chart, based on
  cert-manager/webhook-example.

## Challenge flow

Both `Present` and `CleanUp`:

1. Decode the solver config (`apiKeySecretRef`, optional `ttl`, default 60,
   allowed 60–86400).
2. Read the API key from the Secret in the challenge's `ResourceNamespace`
   (the Issuer's namespace, or cert-manager's cluster resource namespace
   for a ClusterIssuer). Surrounding whitespace is trimmed.
3. Compute the record name relative to the zone: `ResolvedFQDN` minus
   `ResolvedZone`, lower-cased, trailing dots removed, `@` for the apex.
   Hostup expects relative names when creating records.
4. Look the zone up by `ResolvedZone` with `GET /dns-zones?name=`, unless
   its ID is cached. IDs are cached per API key (by its SHA-256) and
   lower-cased zone name for an hour, and dropped when the API answers
   `dns_zone_not_found` for them, so the retry looks the zone up again.

Then:

- **Present** creates the TXT record. Hostup returns the existing record
  when an identical one exists, so repeated calls are safe without listing
  first.
- **CleanUp** lists TXT records for the name and deletes only those whose
  value equals the challenge key, so other challenges for the same name
  (e.g. `example.com` and `*.example.com`) keep theirs. Deleting matches by
  listed ID because Hostup's delete returns 204 even for IDs that do not
  exist, so it cannot confirm anything on its own.

Each call is bounded by a 60 s context; the webhook library sets none.
Each call logs one line with `dnsName`, `zone`, `fqdn` and its outcome
(record IDs, or the error), and never the API key or `ch.Key`.

## Deliberate omissions

Left out to keep the code minimal; revisit if they turn out to matter.

- **No retries in the client.** cert-manager retries failed Present and
  CleanUp calls with backoff (see
  [Limitations](limitations.md#request-budget)). Hostup's per-key limit
  (300 requests per 5 minutes) usually answers with 500 and no
  `Retry-After`, so a client retry could not wait sensibly anyway.
- **No zone-list paging.** Zones are looked up with `?name=`, which
  returns at most one.
- **No zone override and no walking up labels.** For a domain hosted at
  Hostup, cert-manager's `ResolvedZone` (from the SOA lookup) equals
  Hostup's zone name. See [#31][issue-31] for untested layouts.
- **No quote stripping on TXT values.** Hostup returns values exactly as
  sent, without quotes.

## Fixes to the template

Things in cert-manager/webhook-example that did not work as-is:

- The Dockerfile built with `golang:1.23` while `go.mod` requires 1.26.
- The commented config example used `v1alpha1.SecretKeySelector`, which
  does not exist in that package; the type is in
  `github.com/cert-manager/cert-manager/pkg/apis/meta/v1`.
- The chart granted no permission to read Secrets. It now grants `get` on
  the names in `secretNames`, through a Role in each namespace in
  `secretNamespaces`, or a ClusterRole if `clusterWideSecretAccess` is set.
- The image ran as root and the Deployment had no security context. The
  image now runs as `65532`, the pod meets the `restricted` Pod Security
  Standard (read-only root filesystem, no capabilities, `RuntimeDefault`
  seccomp), and the server listens on 8443 since it cannot bind 443.
- The Makefile rendered the chart with Helm 2 syntax (`--name`) and never
  created the `_out` directory.
- `main_test.go` used a fake in-memory DNS server instead of the real
  provider.
- `COPY . .` would have copied local secrets into the build stage; a
  `.dockerignore` now excludes `.hostup-auth` and the test Secret.

## Build and release

- The Dockerfile cross-compiles: the build stages run on the build
  platform and set `GOOS`/`GOARCH`, and the final stage has no `RUN` step
  (the CA bundle is copied from the build stage). The CI runners are amd64
  with no QEMU, so any `RUN` in an arm64 stage would fail.
- The final stage is `scratch`: the static binary and the CA bundle are
  all it needs. There is no shell to `kubectl exec` into.
- CI (`.forgejo/workflows/ci.yml`, runner `docker`): static analysis
  (golangci-lint and `go vet`, both also with the `conformance` tag), unit
  tests, license check, build, `helm lint`.
- Release (`.forgejo/workflows/release.yml`), on a `v*` tag, in two jobs:
  - `image` (runner `dind`) pushes
    `git.josefssonit.se/s0undy/cert-manager-hostup-webhook:<tag>` and
    `:latest`, and the same tags of
    `ghcr.io/s0undy/cert-manager-hostup-webhook`, for amd64 and arm64,
    with SBOM (SPDX) and provenance (SLSA, `mode=max`) attestations.
    Images are not signed.
  - `publish` (runner `docker`, in `node:26-trixie`, which has the curl,
    git and node it uses) packages the chart with
    `--version <tag without v>` and `--app-version <tag>`, uploads it to
    the Forgejo Helm registry and pushes it to
    `oci://git.josefssonit.se/s0undy/charts` and
    `oci://ghcr.io/s0undy/charts`, then creates the Forgejo
    release with `.forgejo/scripts/create-release.sh`. The release notes
    list the commits since the previous tag, and serve as the changelog.

  Pushing needs a `RELEASE_TOKEN` secret with `write:package`, and a
  `GHCR_TOKEN` secret: a GitHub personal access token (classic) with
  `write:packages`, as GHCR accepts no fine-grained token. The release is
  created with the workflow's automatic token. GHCR makes a new package
  private: after the first push, make the image and
  `charts/cert-manager-hostup-webhook` packages public on GitHub.
  Re-running the workflow for a tag is safe: the image tags are pushed again, the registry
  replaces an existing chart version (Forgejo answers 201, not 409), the
  OCI push moves the chart's tag, and an existing release is left as it is.
- Conformance (`.forgejo/workflows/conformance.yml`, runner `docker`),
  started by hand (`workflow_dispatch`): writes the test Secret from the
  `HOSTUP_TEST_API_KEY` secret (a `write:dns` key restricted to
  `josefssonit.eu`) and runs `make conformance` against that zone.
- The chart in the repository has `appVersion: "latest"`, so installing
  from a checkout pulls the newest release's image, whatever the
  checkout's age.
- To release: push a tag such as `v0.1.2`.
- Dependencies are updated by the instance-wide Renovate
  (`renovate.json`; see the Dependency Dashboard issue): Go modules, the
  Dockerfile's pinned image digest, `mise.toml`, workflow actions and
  images, and, through regex managers, golangci-lint in the `Makefile` and
  the cert-manager version in `docs/requirements.md` and `hack/e2e.sh`.
  Go itself is bumped in `go.mod` (whose `go` directive CI's `setup-go`
  reads), `mise.toml` and the Dockerfile in one PR.

## Testing

Three layers, from cheapest to most realistic:

1. **Unit tests** (`make test`): the client against `httptest` servers, and
   the solver against a fake Hostup server that mimics the verified
   behaviour (deduplicating create, 204 on unknown delete) plus a fake
   Kubernetes clientset.
2. **Conformance** (`make conformance`): cert-manager's DNS01 suite against
   the real API and real DNS. It sits behind the `conformance` build tag
   because cert-manager's test package panics at init without envtest
   binaries, and runs in strict mode so the Extended tests run too. Needs
   `TEST_ZONE_NAME` and `testdata/hostup/secret.yaml`.
   There is no Hostup sandbox, so use a zone and key reserved for testing.
   Fails if any `cert-manager-dns01-tests` record is left in the zone
   afterwards. Runs on demand in CI, not on every push.
3. **End-to-end** (`make e2e`, `hack/e2e.sh`): on a throwaway kind
   cluster with its own kubeconfig, installs cert-manager from
   `oci://quay.io/jetstack/charts/cert-manager`, builds the image, loads
   it with `kind load` and installs the chart with `image.pullPolicy=Never`.
   It then issues a Let's Encrypt staging certificate for the zone apex
   and its wildcard (two TXT records with the same name at once) and
   checks that:
   - no `_acme-challenge` TXT record is left in the zone afterwards;
   - an invalid key surfaces `401 unauthorized` with a `requestId` on the
     Challenge;
   - the webhook logs contain no `sk_live`/`sk_test`, and do contain the
     Present and CleanUp lines.

   The cluster is deleted afterwards, also on failure. It needs what the
   conformance tests need (`TEST_ZONE_NAME`, `testdata/hostup/secret.yaml`)
   plus docker, kind, kubectl, helm, curl and jq. Not run in CI: the
   runners have no kind. Other zone layouts are covered on request; see
   [Testing other zone layouts](#testing-other-zone-layouts).

Results for v0.1.1 on `josefssonit.eu` (Hostup nameservers):

- Conformance passed in about 41 s, but only Basic ran: Extended was
  skipped because strict mode was off. With strict mode on (since
  2026-12-06), Basic and Extended pass in about 44 s.
- On kind with cert-manager v1.21.3, a staging certificate for
  `josefssonit.eu` and `*.josefssonit.eu` (two TXT records with the same
  name at once) reached `Ready`; both records were removed afterwards.
- Webhook logs contained no API key; an invalid key surfaced
  `401 unauthorized` with a `requestId` on the Challenge.
- `make e2e` (2026-12-06, cert-manager v1.21.3) passed all its checks.

## References

- cert-manager/webhook-example: https://github.com/cert-manager/webhook-example
- cert-manager v1.21.3 sources used: `pkg/acme/webhook/apis/acme/v1alpha1/`,
  `pkg/apis/meta/v1/`, `test/acme/`
- A comparable webhook: https://github.com/mbeham/cert-manager-webhook-hetzner

## Running the conformance tests

cert-manager requires DNS01 webhooks to pass its conformance suite. It runs
against the real Hostup API, so use a zone and a key restricted to it:

```shell
cp testdata/hostup/secret.yaml.example testdata/hostup/secret.yaml
# set the API key in secret.yaml (the file is gitignored)
TEST_ZONE_NAME=example.com. make conformance
```

The suite creates and deletes records under
`cert-manager-dns01-tests.<zone>`, and the test fails if any are left.
Delete leftovers by hand before the next run.

In CI, run the Conformance workflow from the repository's Actions tab.

## Testing other zone layouts

These need a domain or record set up by hand, so no test runs them by
default ([#31][issue-31]). The key in `testdata/hostup/secret.yaml` must be
allowed to manage the zone under test, and the zone must be served by
Hostup.

**Internationalised (IDN) zone:** give the name in punycode, the form
cert-manager passes to the webhook.

```shell
TEST_ZONE_NAME=xn--rksmrgs-5wao1o.se. make e2e
```

**Zone for a subdomain:** give the subdomain's own zone. Its parent must
delegate it to Hostup's nameservers.

```shell
TEST_ZONE_NAME=sub.example.com. make e2e
```

`make conformance` takes the same `TEST_ZONE_NAME` values.

**CNAME into a Hostup zone** (`cnameStrategy: Follow`): create this record
by hand, preferably in a zone the key cannot manage:

```text
_acme-challenge.app.example.org.  CNAME  _acme-challenge.app.example.com.
```

It must be an explicit record: since v1.22, cert-manager does not follow a
CNAME that comes from a wildcard. Keep the target's name starting with
`_acme-challenge`, which is what the check for leftover records looks for.
Then name the domain the certificate is for:

```shell
TEST_ZONE_NAME=example.com. TEST_CNAME_DOMAIN=app.example.org make e2e
```

On top of the usual checks, this issues a certificate for
`app.example.org` and checks in the webhook's log that the challenge record
was created in `example.com`, at the CNAME's target.

[issue-31]: https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/31
