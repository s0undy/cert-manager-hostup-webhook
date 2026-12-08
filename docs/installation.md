# Installation

## 1. Install the webhook

Releases publish the Helm chart and a multi-arch (amd64, arm64) image to
`git.josefssonit.se`. The chart's image tag defaults to the chart's release.
Install it in cert-manager's namespace:

```shell
helm repo add s0undy https://git.josefssonit.se/api/packages/s0undy/helm
helm install cert-manager-hostup-webhook \
  s0undy/cert-manager-hostup-webhook --namespace cert-manager
```

The chart is also published as an OCI artifact, which needs no
`helm repo add`:

```shell
helm install cert-manager-hostup-webhook \
  oci://git.josefssonit.se/s0undy/charts/cert-manager-hostup-webhook \
  --namespace cert-manager
```

Chart values are described in [Configuration](configuration.md#chart-values).

## 2. Store the API key

The Secret must be in the Issuer's namespace. For a ClusterIssuer it must
be in cert-manager's cluster resource namespace, which is cert-manager's own
namespace for a default Helm install.

```shell
kubectl -n cert-manager create secret generic hostup-api-key \
  --from-literal=api-key='<HOSTUP_API_KEY>'
```

The webhook may only read Secrets whose names are listed in the chart's
`secretNames` (default `hostup-api-key`), and only in the namespaces in
`secretNamespaces` (default cert-manager's). For Issuers in other
namespaces, list those namespaces too; see
[Configuration](configuration.md#chart-values).

## 3. Configure an Issuer

Start with Let's Encrypt's staging server, then switch `server` to
`https://acme-v02.api.letsencrypt.org/directory` once it works.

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

The solver options are described in
[Configuration](configuration.md#solver-configuration).

## 4. Request a certificate

```yaml
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: example
  namespace: default
spec:
  secretName: example-tls
  issuerRef:
    name: letsencrypt-staging
    kind: ClusterIssuer
  dnsNames:
    - example.com
    - "*.example.com"
```

```shell
kubectl get certificate example
kubectl get challenges -A
```

The certificate should reach `Ready` within a minute or two. If it does
not, see [Troubleshooting](troubleshooting.md).
