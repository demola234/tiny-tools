# Hosting a mock

`mockmachina start` serves your laptop and its Wi-Fi out of the box. This page is for running it where other people, CI or the internet can reach it: a shared server, a container platform, or behind a reverse proxy.

## What changes once other machines can reach the mock

When `--host` makes the mock reachable from the network (`0.0.0.0`, a LAN address, or the Docker image's default), three things switch on by themselves:

| | On this machine only | Reachable from other machines |
| --- | --- | --- |
| Control API and dashboard | Open | Need the control token ([who can use it](control-api.md#who-can-use-it)) |
| Webhooks and the proxy | Can call any address | Can't call loopback, private, link-local or cloud metadata addresses ([outbound requests](#outbound-requests)) |
| Rate limit | Off | 50 requests a second per client, bursts of 100 ([limits](#limits)) |

The request body limit (1 MiB) and the CRUD collection limit (1,000 items) apply everywhere.

## Outbound requests

A contract can send a webhook to any URL, and a template can take the URL from the request (`url: "{{ header.x-hook-url }}"`). On a mock other machines can reach, that would let anyone make it call your machine, your network or a cloud metadata service. So webhooks and the proxy refuse those addresses, checked on the address actually dialed, after DNS:

```text
webhook POST http://10.0.0.5/hooks failed (from payments.payment:ok): Post "http://10.0.0.5/hooks": dial tcp 10.0.0.5:80: outbound connection refused to 10.0.0.5: it's a private address, which a mock other machines can reach doesn't call; allow it with --allow-outbound (or MOCKMACHINA_ALLOW_OUTBOUND) 10.0.0.5
```

Allow what you need by range, address or host name. The flag repeats; the environment variable takes a comma-separated list:

```sh
mockmachina start --host 0.0.0.0 --allow-outbound 10.0.0.0/8 --allow-outbound api.internal
MOCKMACHINA_ALLOW_OUTBOUND=10.0.0.0/8,api.internal mockmachina start --host 0.0.0.0
```

The real backend you pass with `--proxy`, or name in `config.yaml`, is allowed: you chose it. In [hosted mode](#hosted-mode) only `--proxy` counts, since `config.yaml` comes from the contract.

The allow list is never read from `config.yaml`, so a contract can't switch the check off for whoever runs it.

## Limits

| Limit | Flag | Default | Answer when it's hit |
| --- | --- | --- | --- |
| Request body | `--max-body` | 1 MiB (at most 64 MiB) | `413` `body_too_large` |
| Requests per client | `--rate-limit`, `--rate-burst` | 50 a second, bursts of 100; only once other machines can reach the mock | `429` `rate_limited`, with `Retry-After` |
| Items per CRUD collection | `--max-items` | 1,000 | `507` `collection_full` |

`--rate-limit 0` turns the rate limit off, for a load test or a test suite that sends many requests at once. Setting `--rate-limit` yourself applies it on loopback too. Behind a [trusted proxy](#behind-a-reverse-proxy), each client the proxy names gets its own allowance.

## Behind a reverse proxy

A proxy in front of the mock (nginx, Caddy, a load balancer) connects from its own address, so tell the mock which addresses are proxies. Their `X-Forwarded-For` and `X-Forwarded-Proto` headers are believed, and nobody else's:

```sh
mockmachina start --trusted-proxy 127.0.0.1 --trusted-proxy 10.0.0.0/8
```

With that, the rate limit counts the real client, the dashboard's sign-in cookie is `Secure` when the client used HTTPS, and Try it's commands use `https://`.

A request that came through a proxy never counts as coming from this machine, trusted or not. A proxy on the same machine connects from loopback, and nginx sends `Host: localhost` by default; without this rule every request it passed on would get the control API without a token. Set the token (`MOCKMACHINA_CONTROL_TOKEN`) and send it, or sign in to the dashboard with it.

## Hosted mode

`--hosted` (or `MOCKMACHINA_HOSTED=1`) is for a mock whose files come from a deployed commit and whose URL is public:

- Actions that write files are refused with `403` `hosted`: "Make … the default", `persist: true`, and "Save current states". The dashboard hides their buttons and shows a "hosted" label.
- States that are HTML, XHTML or SVG, by `Content-Type` or by the look of the body, are refused with `403` `html_refused`, so the URL can't host a phishing page. Every response gets `X-Content-Type-Options: nosniff`.
- The outbound check and the rate limit apply even on loopback.

Like the allow list, hosted mode is never read from `config.yaml`.

## On a container platform

Platforms that run one container per service usually give it one port, set `$PORT`, and check health over HTTP:

```sh
mockmachina start --plain --host 0.0.0.0 --hosted --grpc-shared --log-format json --dir /mock/.mockmachina
```

- **`$PORT`** is the port when `--port` isn't given, ahead of `config.yaml`.
- **`--grpc-shared`** serves gRPC on the HTTP port, over HTTP/2 without TLS (or over `--https`), instead of `--grpc-port`.
- **`GET /__mockmachina/healthz`** answers `{"status":"ok","routes":14}` to anyone, for health checks.
- **`--log-format json`** writes one JSON object per line: the banner and notes, and a `request` record per request with the method, path, status, route, state, reason, any problem, and `duration_ms`.
- **`GET /__mockmachina/metrics`** answers in Prometheus's text format: the route count, requests by kind, route and status, and time to answer by route. It follows the control API's rules, so a scraper on another machine sends the token.

## In Docker and Docker Compose

The image runs `start --plain --host 0.0.0.0`, so a container is reachable from other machines and everything above applies. Two things you may notice:

- **Webhooks to another container** go to a private address, so allow it by its service name: `MOCKMACHINA_ALLOW_OUTBOUND=app`.
- **Requests from your machine** arrive through Docker's network, not loopback, so the rate limit counts them. A test suite that sends bursts may want `--rate-limit 0`.

```yaml
services:
  mock:
    image: ghcr.io/demola234/mockmachina:latest
    ports: ["4001:4001"]
    volumes: ["./.mockmachina:/mock/.mockmachina"]
    environment:
      MOCKMACHINA_ALLOW_OUTBOUND: app
      MOCKMACHINA_CONTROL_TOKEN: change-me
  app:
    build: .
```

Settings in the dashboard shows what's in effect: the address, whether hosted mode is on, the outbound policy, trusted proxies, and how the control token is set (never its value).
