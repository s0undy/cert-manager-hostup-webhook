# Hostup API notes

What the webhook relies on from the Hostup v2 DNS API: what the docs and
the OpenAPI spec say, what was verified against the live API, and what is
still unverified.

## Overview (from the docs)

- Base URL: `https://cloud.hostup.se/api/v2`; the version is in the path.
- Auth: `Authorization: Bearer sk_live_...`. Keys are created by the
  account owner under API Management and shown once. `sk_test_` keys act
  on real services too: there is no sandbox.
- Scopes: `read:dns` (list zones and records) and `write:dns` (create and
  delete records; includes `read:dns`).
- Keys can be restricted to certain zones (and records), to an IP
  allow-list, and given an expiry date. Zones outside the restriction are
  invisible to the key.
- Errors are RFC 7807 problem details (`application/problem+json`) with
  `code` and `requestId`; branch on `code` and log `requestId`. The
  gateway in front of the API uses a different, simpler shape for some
  errors (e.g. 504 `TIMEOUT`).
- Rate limits: 300 requests per rolling 5 minutes per key; over it, most
  endpoints return `500 internal_error` (sometimes 429
  `API_KEY_RATE_LIMIT_EXCEEDED`) with no `Retry-After`, and the docs say
  to wait five minutes. The spec says every 429 carries `Retry-After` and
  `X-RateLimit-*` headers. Per IP: 300 per minute and 2,500 per 15 minutes,
  answered with 429 `rate_limit_exceeded` and `Retry-After`.

Endpoints used:

- Find a zone (`read:dns`): `GET /dns-zones?name=example.com`, take
  `data[0].id`. The zone list is paged by cursor (`limit` up to and by
  default 1000, `hasMore`, `nextCursor`), but `name` returns only that
  zone. Unicode and punycode forms of `name` both match; the zone's `name`
  comes back in Unicode.
- List TXT records (`read:dns`):
  `GET /dns-zones/{id}/records?type=TXT&name=_acme-challenge`. Not paged:
  all records come in one response, including the SOA and apex NS records.
- Create a record (`write:dns`): `POST /dns-zones/{id}/records` with
  `{type, name, value, ttl}`; `name` is relative to the zone; 201. `ttl`
  defaults to 3600. TXT values are sent without quotes; the server adds
  them and splits values longer than 255 characters into several strings.
- Delete a record (`write:dns`):
  `DELETE /dns-zones/{id}/records/{recordId}`; 204.

## Compared with the OpenAPI spec

The spec (`https://developer.hostup.se/openapi.json`, `info.version`
2.0.0) was read on 2026-12-06. It agrees with everything above and with
the live tests below, with these additions and differences:

- `DnsZone.recordCount` is an integer and optional; the live API returns
  `null`.
- `DELETE .../records/{id}` returns 204 also for a zone that is on another
  account; an unknown zone ID returns 404 `dns_zone_not_found` (as seen
  live). The webhook only deletes IDs it has just listed in the zone.
- A key restricted to certain records sees only those records. The
  webhook needs the key to see the `_acme-challenge` records it creates.
- A 403 for a missing scope lists the scopes needed in `requiredScopes`.
- The record update endpoint (`PUT .../records/{recordId}`) replaces the
  whole record; a missing `name` means the apex and a missing `ttl` 3600.
  The webhook does not use it.

Drift is not detected automatically: the conformance suite and the e2e
test, both run on demand, are what would catch an API change.

## Verified against the live API

Tested 2026-12-05 with a key that has `write:dns` and is restricted to one
zone.

- `GET /dns-zones` lists only the zones the key's DNS restriction allows.
- `GET /dns-zones?name=<zone>` is case-insensitive and accepts a trailing
  dot. An unknown name returns 200 with `data: []`, not 404.
- `recordCount` in the zone list is `null`, although the docs call it an
  integer. Clients must not require it.
- `POST .../records` with a relative `name` (`_cm-webhook-test`) returns 201
  and the record with a full name (`_cm-webhook-test.<zone>`), without a
  trailing dot.
- Two TXT records with the same name and different values coexist.
- Re-creating an identical TXT record returns 201 with the existing record's
  ID; no duplicate is made.
- TXT values are returned exactly as sent, without quotes. A 300-character
  value is returned as one unsplit string.
- `GET .../records?type=TXT&name=` accepts a relative label or a full name,
  and matches case-insensitively.
- The record list includes the zone's SOA record.
- `DELETE .../records/{id}` returns 204 for a real ID and for a non-existent
  ID alike. An unknown zone ID returns 404 `dns_zone_not_found`.
- `ttl` outside 60–86400 returns 400 `invalid_request` with
  `errors[].pointer` = `/ttl`.
- A missing key returns 401 `unauthorized` as problem details with a
  `requestId`.

## DNS serving

- A Hostup zone is only served if the domain is delegated to Hostup's
  nameservers (`primary.ns.hostup.se`, `secondary.ns.hostup.se`).
- The SOA of a Hostup zone names `dns1.hostup.se` as the primary.
  `dns1.hostup.se` (198.41.223.166) and `dns2.hostup.se` (162.159.8.245)
  are Cloudflare anycast addresses, so Hostup DNS appears to be hosted on
  Cloudflare.
- `josefssonit.se` is delegated to the owner's own Cloudflare account.
  Querying `dns1.hostup.se` directly returned that Cloudflare zone, not the
  Hostup zone, so records created through the API were never published.

## Propagation

Measured on `josefssonit.eu` (delegated to Hostup's nameservers), timed
from when the API call returned. The five timed runs polled both
nameservers directly about every half second:

| When (UTC)       | Served after (primary / secondary) | Gone after (primary / secondary) |
| ---------------- | ---------------------------------- | -------------------------------- |
| 2026-12-06       | 15 s / 15 s                        | within 10 s                      |
| 2026-12-06 17:11 | 6.8 s / 6.8 s                      | 11.5 s / 11.5 s                  |
| 2026-12-06 17:12 | 10.9 s / 10.9 s                    | 6.7 s / 0.5 s                    |
| 2026-12-06 17:12 | 10.5 s / 11.0 s                    | 10.4 s / 10.9 s                  |
| 2026-12-06 17:13 | 8.4 s / 8.4 s                      | 13.1 s / 13.1 s                  |
| 2026-12-06 17:14 | 8.8 s / 8.8 s                      | 11.0 s / 11.0 s                  |

A new TXT record (TTL 60) was served by both nameservers 7–15 s after the
create call returned, and gone from both 1–13 s after deletion. All runs
were on a Sunday; none at a busy hour yet.

## Not verified

- Zone layouts not yet tested: [#31](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/31). Propagation at a busy
  hour: [#6](https://git.josefssonit.se/s0undy/cert-manager-hostup-webhook/issues/6).

## Sources

- https://developer.hostup.se/endpoints/domain-services/#dns-zones-and-records
- https://developer.hostup.se/endpoints/domain-services/get-v2-dns-zones/
- https://developer.hostup.se/endpoints/domain-services/get-v2-dns-zones-id-records/
- https://developer.hostup.se/endpoints/domain-services/post-v2-dns-zones-id-records/
- https://developer.hostup.se/endpoints/domain-services/delete-v2-dns-zones-id-records-recordid/
- https://developer.hostup.se/concepts/authentication/
- https://developer.hostup.se/concepts/versioning/
- https://developer.hostup.se/concepts/rate-limits/
- https://developer.hostup.se/concepts/errors/
- https://developer.hostup.se/concepts/pagination/
- https://developer.hostup.se/openapi.json
