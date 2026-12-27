# Gonos

[![Docker Hub](https://img.shields.io/docker/v/gzurowski/gonos?sort=semver&label=Docker%20Hub)](https://hub.docker.com/r/gzurowski/gonos)
[![Docker Pulls](https://img.shields.io/docker/pulls/gzurowski/gonos?label=Docker%20Pulls)](https://hub.docker.com/r/gzurowski/gonos)

Gonos connects Sonos to a Subsonic-compatible music server such as
[Gonic](https://github.com/sentriz/gonic) or [Navidrome](https://www.navidrome.org/).
Available as a lightweight Docker image.

## How it works

Gonos is a service written in Go.
It translates [Sonos Music API](https://docs.sonos.com/docs/smapi) requests into Subsonic API calls and streams music from your server to your speakers.

Sonos needs a public HTTPS URL for Gonos.
Your music server can stay on your private network.

## Docker image

The Docker image contains only the Gonos binary and a bundle of trusted root certificates.
Omitting the shell and system utilities keeps the image lightweight and reduces its attack surface.
The image is tiny with less than 5 MB compressed (11 MB uncompressed).
It runs as a non-root user by default.

The image is available from two registries:

| Registry | Image |
| --- | --- |
| Docker Hub | [`gzurowski/gonos`](https://hub.docker.com/r/gzurowski/gonos) |
| GitHub Container Registry | [`ghcr.io/gzurowski/gonos`](https://github.com/gzurowski/gonos/pkgs/container/gonos) |

## Configuration

Gonos requires the following environment variables:

| Variable | Value |
| --- | --- |
| `GONOS_URL` | The public HTTPS URL of Gonos, such as `https://gonos.example.com` |
| `GONOS_SUBSONIC_URL` | The URL of your music server, such as `http://navidrome:4533` |
| `GONOS_SECRET` | A secret key. Generate it once with `openssl rand -hex 32`. |
