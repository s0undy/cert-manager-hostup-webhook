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

Releases are also pushed to GitHub's registry, `ghcr.io`, for when
`git.josefssonit.se` is down. The chart's image default points at
`git.josefssonit.se`, so set the image too:

```shell
helm install cert-manager-hostup-webhook \
  oci://ghcr.io/s0undy/charts/cert-manager-hostup-webhook \
  --namespace cert-manager \
  --set image.repository=ghcr.io/s0undy/cert-manager-hostup-webhook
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

## Upgrading from 0.2.x

The chart now uses the recommended `app.kubernetes.io/*` labels instead of
`app`, `chart`, `release` and `heritage`. This changes the Deployment's
selector, which Kubernetes does not allow on an existing Deployment, so
delete it before upgrading:

```shell
kubectl -n cert-manager delete deployment cert-manager-hostup-webhook
helm upgrade cert-manager-hostup-webhook \
  s0undy/cert-manager-hostup-webhook --namespace cert-manager \
  --reset-then-reuse-values
```

Challenges are not solved until the new pod is ready; cert-manager retries
them afterwards.

Without the delete, the upgrade fails with `field is immutable` and leaves
the webhook unreachable, as the Service already selects the new labels. To
recover, run the two commands above.

Update anything of your own that selects the old labels, such as
NetworkPolicies or monitoring.

## Upgrading from 0.1.x

The webhook now reads API key Secrets only in the namespaces listed in
`secretNamespaces`, which defaults to cert-manager's. ClusterIssuers keep
working as before. Issuers in other namespaces stop finding their key
(`reading secret ...: forbidden`) until their namespaces are listed:

```shell
helm upgrade cert-manager-hostup-webhook \
  s0undy/cert-manager-hostup-webhook --namespace cert-manager \
  --reset-then-reuse-values \
  --set 'secretNamespaces={cert-manager,team-a}'
```

Each listed namespace must exist. Setting `clusterWideSecretAccess=true`
restores the old access to every namespace instead.

The pod now runs as a non-root user (UID 65532) and the container listens
on 8443. The Service still exposes `service.port`, so Issuers need no
change.
