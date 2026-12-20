# Configuration

## Solver configuration

Set in the Issuer under
`spec.acme.solvers[].dns01.webhook`:

| Field | Value |
| --- | --- |
| `groupName` | `acme.josefssonit.eu` (the chart's `groupName`) |
| `solverName` | `hostup` |
| `config.apiKeySecretRef.name` | Name of the Secret holding the API key. Required. |
| `config.apiKeySecretRef.key` | Key in that Secret. Required. |
| `config.ttl` | TTL of the challenge record in seconds, 60–86400. Default `60`. |

The Secret is read from the Issuer's namespace, or from cert-manager's
cluster resource namespace for a ClusterIssuer. Whitespace around the key
is ignored.

The zone is found by the zone cert-manager resolves for the domain (from
its SOA lookup), so it must match the zone's name in Hostup.

## Chart values

| Value | Default | Description |
| --- | --- | --- |
| `groupName` | `acme.josefssonit.eu` | API group the webhook serves; Issuers reference it. Leave it as is. |
| `secretNames` | `[hostup-api-key]` | Names of the Secrets the webhook may read. Add every `apiKeySecretRef.name` you use. |
| `secretNamespaces` | `[]` | Namespaces in which it may read them: those of your Issuers, and cert-manager's cluster resource namespace for ClusterIssuers. Each must exist before install. Empty means `certManager.namespace`. |
| `clusterWideSecretAccess` | `false` | Let it read `secretNames` in every namespace instead of only `secretNamespaces`. |
| `certManager.namespace` | `cert-manager` | Namespace cert-manager runs in, so it may call the webhook. |
| `certManager.serviceAccountName` | `cert-manager` | cert-manager's service account. |
| `replicaCount` | `1` | Webhook replicas. |
| `logFormat` | `""` | Log format, `text` or `json`. Empty means the webhook's default, `text`. |
| `extraArgs` | `[]` | Extra arguments for the webhook, such as `["--v=2"]`; see [Troubleshooting](troubleshooting.md#more-verbose-logs). |
| `image.repository` | `git.josefssonit.se/s0undy/cert-manager-hostup-webhook` | Image to run. |
| `image.tag` | `""` | Image tag; defaults to the chart's `appVersion`. |
| `image.pullPolicy` | `IfNotPresent` | |
| `image.pullSecrets` | `[]` | Secrets for pulling from a private registry, such as `[{name: my-registry}]`. They must exist in the release's namespace. |
| `service.type` / `service.port` | `ClusterIP` / `443` | Service cert-manager reaches the webhook through. The container listens on 8443. |
| `resources` | `{}` | Pod resources. |
| `podSecurityContext` | `runAsNonRoot`, `RuntimeDefault` seccomp | Pod security context. Merged with the defaults; set a field to `null` to remove it. |
| `securityContext` | read-only root filesystem, no privilege escalation, no capabilities | Container security context, merged likewise. |
| `nodeSelector`, `tolerations`, `affinity` | empty | Pod scheduling. |
| `podAnnotations` | `{}` | Annotations for the webhook pod. |
| `serviceAnnotations` | `{}` | Annotations for the Service. |
| `serviceAccountAnnotations` | `{}` | Annotations for the ServiceAccount. |
| `nameOverride`, `fullnameOverride` | `""` | Resource naming. |

Install with release name `cert-manager-hostup-webhook` to keep resource
names short; other release names are prefixed to the chart name.

To keep your values when upgrading, use `--reset-then-reuse-values`.
`--reuse-values` ignores the defaults of values added since the installed
version, including the security contexts, so the chart refuses to render
without those.
