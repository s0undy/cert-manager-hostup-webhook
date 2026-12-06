# cert-manager webhook for Hostup

An [ACME DNS01](https://cert-manager.io/docs/configuration/acme/dns01/)
webhook solver for cert-manager that publishes challenge records through the
[Hostup v2 DNS API](https://developer.hostup.se/endpoints/domain-services/).
Based on [cert-manager/webhook-example](https://github.com/cert-manager/webhook-example).

## Requirements

- cert-manager installed in the cluster.
- A domain whose DNS zone is managed by Hostup **and** whose nameservers
  point to Hostup (`primary.ns.hostup.se`, `secondary.ns.hostup.se`).
  Records in a Hostup zone for a domain delegated elsewhere are never
  served, so validation fails.

## 1. Create a Hostup API key

In the Hostup client area, under
[API Management](https://cloud.hostup.se/api-management):

- Scope: `write:dns` (includes `read:dns`).
- DNS restriction: only the zones you issue certificates for.
- Optionally an expiry date and an IP allow-list for the cluster's egress
  addresses.

## 2. Install the webhook

Releases publish the chart and a multi-arch (amd64, arm64) image to
`git.josefssonit.se`. The chart's image tag defaults to the release.

```sh
helm repo add s0undy https://git.josefssonit.se/api/packages/s0undy/helm
helm install cert-manager-hostup-webhook \
	s0undy/cert-manager-hostup-webhook --namespace cert-manager
```

Chart values:

- `groupName` (default `acme.josefssonit.eu`): API group the webhook
  serves; referenced by Issuers. Leave it as is.
- `secretNames` (default `[hostup-api-key]`): names of the Secrets the
  webhook may read. Add every `apiKeySecretRef.name` you use.
- `certManager.namespace` / `certManager.serviceAccountName`: where
  cert-manager runs, so it may call the webhook.
- `image.*`, `resources`, `nodeSelector`, `tolerations`, `affinity`.

## 3. Store the API key

The Secret must be in the Issuer's namespace. For a ClusterIssuer it must be
in cert-manager's cluster resource namespace, which is cert-manager's own
namespace for a default Helm install.

```sh
kubectl -n cert-manager create secret generic hostup-api-key \
	--from-literal=api-key=sk_live_...
```

## 4. Configure an Issuer

```yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt-staging
spec:
  acme:
    server: https://acme-staging-v02.api.letsencrypt.org/directory
    email: you@example.com
    privateKeySecretRef:
      name: letsencrypt-staging-account
    solvers:
      - dns01:
          webhook:
            groupName: acme.josefssonit.eu
            solverName: hostup
            config:
              apiKeySecretRef:
                name: hostup-api-key
                key: api-key
              ttl: 60 # optional, 60-86400, default 60
```

## How it works

- **Present** finds the zone named by cert-manager's resolved zone and
  creates a TXT record for the challenge. Hostup returns the existing record
  if an identical one exists, so retries are safe.
- **CleanUp** lists the TXT records for the challenge name and deletes only
  those holding this challenge's key, so concurrent challenges for the same
  name (e.g. `example.com` and `*.example.com`) are unaffected.

Verified API behaviour is recorded in [docs/api-notes.md](docs/api-notes.md).

## Troubleshooting

Errors include Hostup's error `code` and `requestId`; quote the `requestId`
when contacting Hostup support.

- `finding zone ... zone not found`: the key's DNS restriction excludes the
  zone, or the zone is not on the account.
- `401 unauthorized`: the key is wrong, revoked or expired, or the
  request came from an IP the key does not allow.
- `403`: the key lacks the `write:dns` scope, or the zone is outside its
  DNS restriction.
- `429 rate_limit_exceeded`, or `500` under load: Hostup allows 300
  requests per 5 minutes per key. cert-manager retries with backoff.
- `reading secret ...: forbidden`: add the Secret's name to the chart's
  `secretNames`.
- Challenge stuck on "propagation check failed": check that the domain's
  nameservers are Hostup's (`dig NS <domain>`).

## Development

Tools are pinned in `mise.toml` (`mise install`).

```sh
make test                   # unit tests
make build                  # container image for the local platform
make build-multiarch \
	BUILD_FLAGS=--push      # amd64 + arm64; needs a buildx builder that
	                        # supports multi-platform builds
```

CI (`.forgejo/workflows/ci.yml`) runs formatting, vet, unit tests and
`helm lint`. Pushing a `v*` tag runs `release.yml`, which pushes the image
and the chart; it needs a `RELEASE_TOKEN` secret holding a Forgejo token
with the `write:package` scope.

### Conformance tests

cert-manager requires DNS01 webhooks to pass its conformance suite. It runs
against the real Hostup API (there is no sandbox), so use a test zone and a
key restricted to it:

```sh
cp testdata/hostup/secret.yaml.example testdata/hostup/secret.yaml
# edit secret.yaml and set the API key (the file is gitignored)
TEST_ZONE_NAME=example.com. make conformance
```

## License

Apache 2.0, see [LICENSE](LICENSE).
