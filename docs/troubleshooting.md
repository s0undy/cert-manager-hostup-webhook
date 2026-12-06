# Troubleshooting

Start with the Challenge, which shows the webhook's last error:

```shell
kubectl get challenges -A
kubectl describe challenge <name> -n <namespace>
kubectl -n cert-manager logs deploy/cert-manager-hostup-webhook
```

The webhook logs one line per Present and CleanUp call, with the domain
(`dnsName`), `zone`, `fqdn` and the outcome: the created record's ID, the
deleted records' IDs, or the error. It never logs the API key or the
challenge token. Errors from Hostup include its error `code` and a
`requestId`; quote the `requestId` when contacting Hostup support.

| Error | Cause |
| --- | --- |
| `finding zone ... zone not found` | The key's DNS restriction excludes the zone, or the zone is not on the account. |
| `401 unauthorized` | The key is wrong, revoked or expired, or the request came from an IP the key does not allow. |
| `403` | The key lacks the `write:dns` scope, or the zone is outside its DNS restriction. |
| `429 rate_limit_exceeded`, or `500` under load | The key's budget of 300 requests per 5 minutes is used up. cert-manager retries with backoff. |
| `reading secret ...: forbidden` | The Secret's name is missing from the chart's `secretNames`, or its namespace from `secretNamespaces`. |
| `secret ... has no value for key` | `apiKeySecretRef.key` does not match a key in the Secret. |
| Challenge stuck on "propagation check failed" | The domain is not delegated to Hostup's nameservers (`dig NS <domain>`). |

If the zone is not found during cleanup, the webhook logs "CleanUp
skipped" and reports success, so the Challenge can be deleted. If the zone
still exists in Hostup, delete the leftover `_acme-challenge` TXT record by
hand.
