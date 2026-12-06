# Home

[cert-manager](https://cert-manager.io) issues and renews TLS certificates
in Kubernetes. For ACME DNS01 challenges it publishes a TXT record in the
domain's DNS zone, and DNS providers it does not support itself are added as
webhooks. This webhook is such a provider for [Hostup](https://hostup.se)
DNS: it publishes the challenge records in your Hostup DNS zones through the
[Hostup API v2](https://developer.hostup.se/).

DNS01 lets you issue wildcard certificates and certificates for hosts that
are not reachable from the internet.

- [Requirements](requirements.md) lists what you need.
- [Installation](installation.md) installs the webhook with Helm and
  configures an Issuer.
- [Limitations](limitations.md) explains what Hostup's API allows and how
  the webhook deals with it. Read it before you deploy.
