# Setup Guide

This guide sets up a [Sonos content service](https://docs.sonos.com/docs/content-service-get-started) for your Sonos S2 system.
The service plays music from a Subsonic-compatible music server.
The guide uses these components:

- [Gonos](https://github.com/gzurowski/gonos) lets the Sonos app browse and play your music.
- [Gonic](https://github.com/sentriz/gonic) is the Subsonic-compatible music server.
- [Caddy](https://caddyserver.com/) is the reverse proxy. It receives the HTTPS requests from Sonos and passes them to Gonos.
- [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/) replaces Caddy if you cannot forward ports on your router.

You need:

- A domain (e.g., `example.com`).
- A [Sonos developer account](https://developer.sonos.com/).
- A computer that hosts Caddy, Gonos and Gonic. This guide assumes you run these components with [Docker Compose](https://docs.docker.com/compose/).
