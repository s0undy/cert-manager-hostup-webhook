# Hostup API: verified behaviour (Stage 0)

Tested 2026-12-05 against `https://cloud.hostup.se/api/v2` with a key that
has `write:dns` and is restricted to one zone.

## Confirmed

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

- The zone's SOA names `dns1.hostup.se` as the primary. `dns1.hostup.se`
  (198.41.223.166) and `dns2.hostup.se` (162.159.8.245) are Cloudflare
  anycast addresses, so Hostup DNS appears to be hosted on Cloudflare.
- The test domain is delegated to the owner's own Cloudflare account
  (`dax`/`sara.ns.cloudflare.com`). Querying `dns1.hostup.se` directly
  returns that Cloudflare zone, not the Hostup zone, so records created
  through the API were never published.
- Propagation time could therefore not be measured. It needs a domain whose
  NS records point to Hostup.

## Propagation (josefssonit.eu, Hostup nameservers)

Measured 2026-12-06 on a domain delegated to `primary.ns.hostup.se` and
`secondary.ns.hostup.se`:

- A new TXT record (TTL 60) was served by both nameservers 15 s after the
  create call returned.
- After deletion it was gone from both within 10 s.
