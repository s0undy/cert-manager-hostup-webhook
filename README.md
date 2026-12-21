<div align="center">

<img src="docs/assets/logo.png" align="center" width="200px" height="200px"/>

# cert-manager - Hostup Webhook

[![CI][ci-badge]][ci]
[![Documentation][docs-badge]][docs]
[![License: Apache-2.0][license-badge]](LICENSE)

</div>

[ci-badge]: https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/actions/workflows/ci.yml/badge.svg?branch=main
[ci]: https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/actions?workflow=ci.yml
[docs-badge]: https://img.shields.io/badge/docs-pages-blue
[docs]: https://pages.josefssonit.se/cert-manager-hostup-webhook/
[license-badge]: https://img.shields.io/badge/license-Apache--2.0-blue

> [!NOTE]
> The latest version is **v0.3.1**.

> [!IMPORTANT]
> This is an independent community project. Neither the project nor its
> author is affiliated with, endorsed by, or sponsored by Hostup.

An [ACME DNS01](https://cert-manager.io/docs/configuration/acme/dns01/)
webhook solver for [cert-manager](https://cert-manager.io) that publishes
challenge records in [Hostup](https://hostup.se) DNS zones through the
[Hostup API v2](https://developer.hostup.se/).

The full documentation is published at
<https://pages.josefssonit.se/cert-manager-hostup-webhook/>. Its source is in
[docs/](docs/index.md) and builds with `mkdocs build`.

## Quickstart

The domain must be delegated to Hostup's nameservers
(`primary.ns.hostup.se`, `secondary.ns.hostup.se`); see
[Requirements](docs/requirements.md).

### 1. Create a Hostup API key

In Hostup's [API Management](https://cloud.hostup.se/api-management), create
a key with the `write:dns` scope, ideally limited to the zones you issue
certificates for.

### 2. Install the webhook and store the key

```shell
helm repo add s0undy https://git.josefssonit.se/api/packages/s0undy/helm
helm install cert-manager-hostup-webhook \
  s0undy/cert-manager-hostup-webhook --namespace cert-manager

kubectl -n cert-manager create secret generic hostup-api-key \
  --from-literal=api-key='<HOSTUP_API_KEY>'
```

### 3. Configure an Issuer

```yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt-staging
spec:
  acme:
    server: https://acme-staging-v02.api.letsencrypt.org/directory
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
```

More in [Installation](docs/installation.md) and
[Configuration](docs/configuration.md).

## Before you deploy

Read [Limitations](docs/limitations.md): Hostup allows 300 API requests per
5 minutes per key (about 100 challenges), and the webhook reads the named
API key Secrets only in the namespaces in `secretNamespaces` (by default
cert-manager's), so an Issuer in another namespace needs its namespace
added there.

## Development

How the webhook works, and how it is built, tested and released:
[Development](docs/development.md).

```shell
make test          # unit tests
make conformance   # cert-manager's DNS01 suite against the real API
make build         # container image
```

## License

Apache-2.0, see [LICENSE](LICENSE). Files that started from
[cert-manager/webhook-example](https://github.com/cert-manager/webhook-example)
(Apache-2.0), such as the Helm chart, `Dockerfile` and `Makefile`, say so in
their header.
