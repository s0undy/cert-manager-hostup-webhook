# Limitations

## Request budget

Hostup allows **300 API requests per 5 minutes per key**. Over that limit
most endpoints answer `500` (sometimes `429`) without saying when to
retry, and the docs say to wait five minutes.

Each challenge costs 3 requests: Present creates the record; CleanUp lists
the records and deletes the matching one. The first challenge in a zone
costs 1 more, to look the zone up; the webhook then remembers the zone's
ID for an hour (per pod, and per key). That is roughly 100 challenges per
5 minutes per key. Give the webhook its own key: other tools using the same
key share its budget.

The webhook does not retry on its own. cert-manager retries a failed
Present or CleanUp with a backoff per challenge that starts at 5 seconds
and doubles up to 30 minutes, and works on at most 60 challenges at once
(`--max-concurrent-challenges`). Its DNS self-check queries nameservers,
not the API. If the budget runs out while many challenges are pending, the
retries in the first few minutes (at 5, 15, 35, 75 and 155 seconds) can
keep the key over its limit; after that each challenge retries at most
about once per 5 minutes, with at most 2 requests a try, so even 60
challenges stay well under the limit and the key recovers within about
10 minutes. This comes from
cert-manager v1.21.3's source (`DefaultACMERateLimiter`), not from a load
test.

## Domains must use Hostup's nameservers

The webhook only writes records through Hostup's API. They are served only
if the domain is delegated to Hostup's nameservers; see
[Requirements](requirements.md#a-domain-served-by-hostup-dns).

## Zone layouts

The zone is looked up by the zone cert-manager resolves, which works when
the Hostup zone is the registered domain; a certificate for the apex plus
its wildcard is part of the end-to-end test. Not tested against the live
API yet ([#31](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/31);
see [how to test them](development.md#testing-other-zone-layouts)):

- internationalised (IDN) domains: cert-manager passes punycode, and
  Hostup says zone lookups accept both punycode and Unicode,
- Hostup zones for a subdomain,
- `_acme-challenge` CNAMEd into a Hostup zone (`cnameStrategy: Follow`).
  cert-manager then passes the CNAME's target and its zone, which the
  webhook uses like any other name.

## Propagation

A new record was served by Hostup's nameservers 7–15 seconds after it was
created, and gone within about 15 seconds of deletion (six measurements,
none at a busy hour; see
[Hostup API notes](hostup-api-notes.md#propagation) and
[#6](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/6)).

## Records per zone

Hostup publishes at most 200 customer-managed records per zone. Each
pending challenge adds one TXT record until it is cleaned up.

## Secret access

The webhook may read the Secrets named in `secretNames` only in the
namespaces listed in `secretNamespaces` (by default cert-manager's). Each
of those namespaces must exist before the chart is installed, and adding
an Issuer in a new namespace means adding it to `secretNamespaces`.
`clusterWideSecretAccess: true` avoids that, at the cost of letting the
webhook read those names in every namespace.
