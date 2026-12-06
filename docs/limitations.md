# Limitations

## Request budget

Hostup allows **300 API requests per 5 minutes per key**. Over that limit
most endpoints answer `500` (sometimes `429`) without saying when to
retry, and the docs say to wait five minutes.

Each challenge costs about 5 requests: Present looks up the zone and
creates the record; CleanUp looks up the zone, lists the records and
deletes the matching one. That is roughly 60 challenges per 5 minutes per
key. The webhook does not retry on its own; cert-manager retries failed
challenges with backoff. Give the webhook its own key. See
[#3](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/3).

## Domains must use Hostup's nameservers

The webhook only writes records through Hostup's API. They are served only
if the domain is delegated to Hostup's nameservers; see
[Requirements](requirements.md#a-domain-served-by-hostup-dns).

## Zone layouts

The zone is looked up by the zone cert-manager resolves, which works when
the Hostup zone is the registered domain. Not tested yet
([#4](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/4)):

- internationalised (IDN) domains,
- Hostup zones for a subdomain,
- `_acme-challenge` CNAMEd into a Hostup zone (`cnameStrategy: Follow`).

## Propagation

A new record was served by Hostup's nameservers about 15 seconds after it
was created, and gone about 10 seconds after deletion (measured once; see
[#6](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/6)).

## Records per zone

Hostup publishes at most 200 customer-managed records per zone. Each
pending challenge adds one TXT record until it is cleaned up.

## Secret access

The chart lets the webhook read Secrets with the names in `secretNames` in
**every** namespace, not only where Issuers live ([#14](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/14)).

## Container

The image runs as root and the chart sets no security context
([#13](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/13)).
