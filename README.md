# GONOS

Gonos connects Sonos to a Subsonic-compatible music server such as
[Gonic](https://github.com/sentriz/gonic) or [Navidrome](https://www.navidrome.org/).

## How it works

Gonos is a service written in Go.
It translates [Sonos Music API](https://docs.sonos.com/docs/smapi) requests into Subsonic API calls and streams music from your server to your speakers.

Sonos needs a public HTTPS URL for Gonos.
Your music server can stay on your private network.

## Configuration

Gonos requires the following environment variables:

| Variable | Value |
| --- | --- |
| `GONOS_URL` | The public HTTPS URL of Gonos, such as `https://gonos.example.com` |
| `GONOS_SUBSONIC_URL` | The URL of your music server, such as `http://navidrome:4533` |
| `GONOS_SECRET` | A secret key. Generate it once with `openssl rand -hex 32`. |
