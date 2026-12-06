# Requirements

## cert-manager

The webhook is built and tested against **cert-manager v1.21.3**.
Installation is described in the
[cert-manager documentation](https://cert-manager.io/docs/installation/).

## A domain served by Hostup DNS

The domain's DNS zone must be managed in Hostup **and** the domain must be
delegated to Hostup's nameservers:

- `primary.ns.hostup.se`
- `secondary.ns.hostup.se`

Records in a Hostup zone for a domain delegated elsewhere (for example to
Cloudflare) are never served, so the ACME server cannot see the challenge
and validation fails. Check the delegation with:

```shell
dig +short NS example.com
```

## Hostup API key

Create an API key in Hostup's
[API Management](https://cloud.hostup.se/api-management). Only the account
owner can create keys.

- **Scope:** `write:dns` (it covers `read:dns`).
- **DNS restriction (recommended):** limit the key to the zones you issue
  certificates for. The webhook only sees the zones the key allows.
- **IP restriction (optional):** limit the key to your cluster's egress
  addresses.
- **Expiry:** at most one year, and it cannot be changed later. Plan for
  rotating the key before it expires.

Use the key for the webhook only. Hostup allows 300 requests per 5 minutes
per key; other users of the same key would make it run out unexpectedly.
See [Limitations](limitations.md#request-budget).
