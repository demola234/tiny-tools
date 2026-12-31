# Changelog

All notable changes to MockMachina are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/). Release tags are `mock_machina/vX.Y.Z`.

## [0.5.0] - 2026-12-31

The running mock can be steered from the dashboard: where each route's answers come from, how bad the network is, and what's happening on each route right now. And what the real backend answers can become states, with personal data swapped for fakes first.

### Added

- A Serve toggle on each HTTP route (By status, Mock, Real backend) that lasts until you switch back or reset, like a pin, with "Make … the default" to write it to the file. `serve: auto` in the file format sends a route to the real backend once its contract status is `implemented`. `PUT` and `DELETE /__mockmachina/routes/{id}/serve`.
- Network profiles: Normal, Slow 3G (400ms ± 200ms, 50KB/s), Flaky (up to 1.5s, 1 in 10 connections reset) and Offline. Pick one from the top bar or with `PUT /__mockmachina/network`, for one request with `X-Mock-Network`, or in a scenario with `network:`. Save current states keeps it. They apply to mocked and proxied answers and gRPC calls (a dropped call answers `UNAVAILABLE`), never to the dashboard or control API. See [bad networks](docs/scenarios.md#bad-networks).
- A preview of any templated state with its templates filled in, from a seed and a locale, without counting a request; `GET /__mockmachina/routes/{id}/states/{state}/preview`.
- Traffic for this route on the route pane, updated live.
- Live WebSocket and SSE sessions on stream routes, with their latest messages; `GET /__mockmachina/sessions`.
- Recording real responses: with a backend set, Traffic's Record real responses keeps the last 50 answers from it, with emails, phone numbers, card numbers, tokens and secret fields swapped for fakes and credential headers dropped before anything is kept, and Save as state turns one into a state of its route or a new route. `POST`/`DELETE /__mockmachina/recording`, `GET /__mockmachina/recordings`, `POST /__mockmachina/recordings/{n}/save`. See [recording real responses](docs/dashboard.md#recording-real-responses), including what the scrubber doesn't catch.

### Changed

- A scenario can be network-only, and applying any scenario sets its network (normal when it names none).

## [0.4.0] - 2026-12-30

The dashboard edits the contract, not only shows it, and the file format gains the behaviours apps need screens for: pages, rate limits, downloads and uploads.

### Added

- `paginate` on a route serves its JSON list, or its CRUD collection, a page at a time: by cursor (`?cursor=`, `nextCursor`) or by page number (`?page=`, `?perPage=`, `X-Total-Count` and `Link`). `total` repeats the sample items, with new ids, until there are that many. See [pages](docs/file-format.md#pages).
- `rateLimit` on a route answers 429 with `Retry-After` and `X-RateLimit-*` headers after a number of requests in a window, counted per client, per `Authorization` header or for everyone, from a state you name or a built-in answer. Naming a state, pins and scenarios skip it. See [rate limits](docs/file-format.md#rate-limits).
- Downloads: body files are served with their real type (PDF, images, CSV, ZIP, audio and video), `download` names the saved file (`invoice-{{ path.id }}.pdf`), `speed` sends a state's body slowly (`200KB/s`), and a truncated fault can stop at a point (`at: 70%`). See [downloads](docs/file-format.md#downloads).
- Uploads: `request.upload` answers 413 `too_large` or 415 `wrong_type` for files over a size or of a type not listed, and `uploadSpeed` reads an upload slowly or stalls it. See [uploads](docs/file-format.md#uploads).
- The dashboard edits all of these (Edit details → Behaviours, and speeds in the state editor), the routes pane sums them up, and `PATCH` on routes and states takes them. OpenAPI export describes them, and import reads them back.
- The storefront example pages its orders, rate-limits its products, and gains an invoice download and an avatar upload.

- Edit a state from the Routes page: status, latency and jitter, fault, headers and JSON body. Add a route or a state, edit a route's summary, contract status, owners and active state, and delete states and routes. Every change is written one key at a time, so comments, blank lines and everything you didn't touch stay as they were; it's checked against the whole project before it's written; and a file changed since the dialog opened is never overwritten. The dialogs check as you type. See [editing](docs/dashboard.md#editing).
- Edit CRUD collection items on Data (memory only, like adding and deleting).
- Edit `config.yaml`'s proxy, seed and locale from Settings.
- An Import / Export dialog: preview and import an OpenAPI, Swagger or Postman spec as `mockmachina import` would, and download the routes as OpenAPI or as a Postman collection and environment (`/__mockmachina/postman.json`, `/__mockmachina/postman-environment.json`).
- Control API endpoints for all of it: `POST`, `PATCH` and `DELETE` on `/__mockmachina/routes/{id}` and its states, `PUT /__mockmachina/collections/{name}/{id}`, `PATCH /__mockmachina/config` and `POST /__mockmachina/import`, with `hash` to refuse stale edits and `?dry_run=1`. See [editing files](docs/control-api.md#editing-files).

### Changed

- `--max-body` no longer reads a request body of known length before the route sees it, so a state can set how fast it's read. Bodies over the limit, and bodies of unknown length, are refused or read as before, and every route still reads the whole body before answering.
- CORS now exposes the paging, rate-limit and download headers to browser apps.

### Fixed

- After a few page changes the dashboard could stop answering clicks: each page the browser kept in its back/forward cache held its live-update connection open, and browsers allow six per host. The connection now closes when you leave a page, and a page brought back from the cache reloads.

## [0.3.0] - 2026-12-24

The dashboard catches up with the plan for it: coverage you can work through, scenarios you can save, items you can add, and API docs, with a look to match: icons, motion, a phone layout and a Settings view. The mock can now be hosted where others reach it, with outbound and inbound limits, reverse-proxy support, a hosted mode, health checks, JSON logs and metrics. This release also fixes security issues in 0.2.0; upgrade if a reverse proxy sits in front of your mock.

### Added

- Coverage: cards for states seen, error states seen, states never seen and routes fully covered, and a bar on each route. Click a state nobody has seen to pin it, or "Serve next unseen" to pin the first gap, routes in id order and then states in file order. "Copy QA checklist" copies the gaps as Markdown. `POST /__mockmachina/coverage/next` does the same for scripts, and `GET /__mockmachina/coverage` gains `unseen`, `error_served`, `error_total`, `routes_covered` and `routes_total`.
- Overview: a contract status panel counting routes by status, each linking to the routes with that status (`routes?status=draft`), and an Errors tab on the newest requests.
- Routes: the pane shows the route's backend and frontend owners, the webhooks of the state shown, and how many calls the route has had since start or reset. `GET /__mockmachina/routes` gains `calls` and `owners`.
- Scenarios: "Save current states" writes every pin to a new `.mockmachina/scenarios/<name>.yaml`, never overwriting a file; `POST /__mockmachina/scenarios` does the same for scripts. Each card has copyable commands to use the scenario from a test.
- Data: "Add an item" adds JSON to a collection as `POST` on its CRUD route would; `POST /__mockmachina/collections/{name}` does the same for scripts. Memory only, never `data/`.
- Look and feel: line icons (Lucide, ISC, in one inline sprite), short motion that switches off with the system's reduce-motion setting, and a phone layout with the sidebar in a drawer. The sidebar groups views under Contract and Runtime, and the top bar shows a breadcrumb.
- Settings: a read-only view of what the mock runs with and where each value came from, from the sidebar or the command palette. It names how the control token is set, never its value, and picks the dashboard's theme.
- Hosting: `--hosted` (or `MOCKMACHINA_HOSTED`) refuses file writes and HTML, XHTML or SVG responses and keeps every limit on; `--trusted-proxy` believes `X-Forwarded-For` and `X-Forwarded-Proto` from your reverse proxies; `--grpc-shared` serves gRPC on the HTTP port; `$PORT` sets the port; `GET /__mockmachina/healthz` for health checks; `--log-format json`; `GET /__mockmachina/metrics` in Prometheus's format; `--max-items` caps CRUD collections (1,000). Settings shows the outbound policy, trusted proxies and hosted mode.
- API docs: Swagger UI for the current routes at `/__mockmachina/docs/`, and the OpenAPI file at `/__mockmachina/openapi.yaml`, both following hot reloads. The sidebar links to them and gains Search and Shortcuts entries.

### Changed

- **Once other machines can reach the mock** (`--host 0.0.0.0`, a LAN address, or the Docker image), webhooks and the proxy refuse loopback, private, link-local and cloud metadata addresses, and each client gets 50 requests a second with bursts of 100. Allow addresses with `--allow-outbound` or `MOCKMACHINA_ALLOW_OUTBOUND`, and change or turn off the rate with `--rate-limit`. In Docker Compose, allow other services by name. See [hosting](docs/hosting.md).
- Request bodies over `--max-body` (1 MiB) get `413` instead of being cut off at 1 MiB without a word.
- **Clicking a state chip on Routes shows that state instead of pinning it.** A "Pin …" button pins it. Under the chips, Response, Rules and Webhooks tabs show the state's response, the rules that pick it and the webhooks it sends; a dot marks the state being served. Coverage's grey states still pin when clicked.
- The dashboard's sign-in cookie is scoped to `/__mockmachina/` instead of `/__mockmachina/ui/`, so a browser on another machine can open the API docs after signing in. The JSON API still ignores the cookie and needs the bearer header. A browser signed in before this change keeps its dashboard session, and signs in once more to open the docs.

### Fixed

- Try it sends a body made from the route's request schema, so its command gets through request validation instead of a 400.
- A click on a button the dashboard has just swapped in, before htmx binds it, no longer submits the form natively and leaves the page.

### Security

- The control API and dashboard no longer treat a request that came through a proxy as coming from this machine. A reverse proxy on the same machine connects from loopback and nginx, by default, sends `Host: localhost`, so in 0.2.0 every request it passed on got the control API without a token. Requests carrying `Forwarded`, `X-Forwarded-*` or `X-Real-IP` now need the token.
- `golang.org/x/net` 0.64.0 fixes excessive CPU use in IDNA processing, reachable through the proxy (GO-2026-7051).
- Release binaries are built with the newest stable Go instead of the `go.mod` minimum (1.26.0), so they carry the standard library's security fixes. Building from source still needs Go 1.26 or newer.

## [0.2.0] - 2026-10-15

The mock speaks more protocols, can be driven from tests, and has a dashboard.

### Added

- WebSocket and server-sent event routes: `route: WS /path` and `route: SSE /path`. States send messages on connect (`send`), answer client messages that match (`reply`, WS only), push on a timer (`every` and `push`), and end or drop the stream (`close`). Messages are JSON or text with templates, including `{{ message.x }}` in replies. A state with status 400 or more refuses the connection. `lint` checks every field, and `export` leaves stream routes out with a note.
- `webhooks` on a state: requests the mock sends after answering, with a delay (`after`), templated `url`, `headers` and `body`, and `retries` with backoff while the receiver fails. Each attempt is logged.
- GraphQL: `route: GRAPHQL /graphql` with `operation: GetUser`, one route per operation on a shared path. Operations are found from `operationName` or the query text, over POST and GET; rules and templates read `body.variables.x`; an unknown operation gets a GraphQL error with the closest match.
- gRPC: `.proto` files in `protos/` and `route: GRPC package.Service/Method`. Unary methods answer with a JSON `body` (checked against the output type by `lint`) or a `grpc` status and `message`; server-streaming methods use `send`, `every`/`push` and `close`. Rules and templates read the request as `body.<field>`, `x-mock-state` metadata picks a state, and server reflection works with grpcurl. Served on `ports.grpc` (default 4002) or `--grpc-port`, and reloaded live.
- Scenario files in `.mockmachina/scenarios/<name>.yaml` name a state for each of several routes. `lint` and `start` check every route and state, with a "did you mean". The `X-Mock-Scenario` header (or `x-mock-scenario` gRPC metadata) answers one request as the scenario says, after `X-Mock-State` and `?__state=` and before pins; an unknown name is a `400` with the closest match.
- A control API on the mock's own port under `/__mockmachina/`, for tests and scripts:
  - list routes, and pin a route to a state until reset (`PUT /__mockmachina/routes/{id}/state`), or write it to the file with `"persist": true`;
  - reset pins, the applied scenario, call counts, variables, CRUD collections, the request history and coverage;
  - list the newest 500 requests with session counts (`GET /__mockmachina/requests`) and stream every request, with its duration, and every hot reload as server-sent events (`GET /__mockmachina/events`);
  - show which states each route has served (`GET /__mockmachina/coverage`);
  - look at and delete CRUD items (`/__mockmachina/collections`);
  - list and apply scenarios (`/__mockmachina/scenarios`).
  Requests from this machine to `localhost`, `127.0.0.1` or `[::1]` need nothing. Anything else needs a bearer token, which `start` prints or takes from `MOCKMACHINA_CONTROL_TOKEN`; that includes a website that points its own name at this machine. Paths under `/__mockmachina/` are reserved.
- A dashboard at `/__mockmachina/ui/`, served by the mock and built into the binary: Overview, Routes (pin, unpin, make default), live Traffic with filters and pause, Data, Scenarios and Coverage, with ⌘K search and keyboard shortcuts. `start` prints its address, and a browser opening the mock's root (`/`) is sent there unless a route or the proxy answers `/`. Other machines sign in once with the control token. Every page sends a strict Content Security Policy, and changes need the dashboard's own `HX-Request` header.
- `scenario.schema.json` for editor autocomplete in scenario files.
- Docs: control API, dashboard and its browser checklist, and scenarios. The storefront example gains three scenarios and is still checked by the test suite.

### Changed

- Building from source or with `go install` needs Go 1.26 or newer (was 1.25). Release binaries, Homebrew, Scoop and Docker are unaffected.
- `mockmachina import` without a FILE, in a terminal, lists the specs found in this folder and below to pick from (also in the launcher). Schemas whose names the project already uses in another file are renamed with a prefix from the spec's file name, so an import never breaks the project.

### Security

- `golang.org/x/net` 0.60.0 fixes five HTTP/2 issues reachable through the gRPC server and the proxy: a server crash (GO-2026-6617), memory exhaustion from trailers (GO-2026-6603), high CPU from window changes (GO-2026-6611), a flow-control error (GO-2026-6612) and malformed headers accepted by the proxy's transport (GO-2026-6610).

## [0.1.2] - 2026-10-09


The first release: a mock HTTP server whose contract lives in your repository.

### Added

- `mockmachina init` creates `.mockmachina/` with settings and an example route; `--port`, `--no-example`, `--force`.
- `mockmachina add METHOD PATH` adds a route, naming it from the method and path (`GET /users/{id}` becomes `users.get`); `--name`, `--summary`.
- `mockmachina start` serves `.mockmachina/routes/*.yaml`, one file per resource with named routes and states.
  - A state is picked by the `X-Mock-State` header, then `?__state=`, then the route's `active` state, then its first state.
  - Responses carry `X-Mock-State` and `X-Mock-Route`; `--no-mock-headers` turns them off.
  - Per-state `latency`, up to 1 minute. A client that leaves early is logged as 499.
  - CORS on by default, with origin echoing, preflight answers and exposed mock headers; `--no-cors` turns it off.
  - Hot reload: saves apply to the next request, and a broken save keeps the last good version serving.
  - 404s list the closest routes; unknown states get a 400 with the valid states and a "did you mean".
  - A busy port suggests a free one.
- `mockmachina state set ROUTE STATE` changes a route's default by editing only its `active` line; `state list [ROUTE]`, with `--json`.
- `mockmachina lint` reports every problem with file, line and a likely fix, plus warnings; `--strict` fails on warnings.
- Optional `config.yaml` for `host` and `ports.mock`. Flags win over it.
- Every command finds `.mockmachina/` from any subfolder, and suggests the closest command when one is mistyped.
- JSON Schemas for route files and `config.yaml`, for editor autocomplete.
- `mockmachina diff [BASE[..HEAD]]` reports contract changes between git versions, each marked breaking, warning, info or safe; `--format text|json|markdown|github`, `--fail-on breaking|warning`.
- Diff reports name each changed route's owners: an Owners column and a "whom to ask" line in `--format markdown`, and `owners` in `--format json`.
- A GitHub Action (`demola234/tiny-tools/mock_machina`) runs `lint` and `diff` on pull requests: annotations on changed lines, one comment kept up to date, and a failing check on breaking changes unless the pull request has the `breaking-change` label.
- `mockmachina start --proxy URL` (or `proxy:` in `config.yaml`) sends requests that match no route to the real backend, and routes can opt in with `serve: proxy`. A request that asks for a state is still mocked.
- Rules: a route's `rules` pick the state from the request (path parameters, query, headers, cookies, JSON body fields, or how many times it's been called), with `eq`, `ne`, `in`, `matches`, `exists` and `gt`/`gte`/`lt`/`lte`. The log shows which rule matched.
- `mode: sequential` (each state in turn) and `mode: random` (a seeded pick).
- Templates in bodies and headers: `{{ path.id }}`, `{{ body.email }}`, `{{ uuid }}`, `{{ now }}`, `{{ random.int 1 100 }}` and `{{ fake.* }}` (names, emails, phones, cities, companies, words, prices, dates, image URLs) in `en` and `en_NG`. A value that is exactly one template keeps its type. `template: false` turns them off for a state.
- Schemas in `schemas/*.yaml` (JSON Schema 2020-12), referred to by name. Routes can declare `responses` (by status or `default`) and `request` (`params`, `query`, `headers`, `body`).
- `lint` checks every state's body against its response schema, in plain language with file and line, and reports undocumented statuses; `--format json|github` and `--only RESOURCE`.
- Request validation: a request that doesn't match the route's `request` schemas gets a 400 listing each problem. `validateRequest: false` on a state, or `start --no-request-validation`, turns it off.
- `body: generate` builds a state's body from its response schema, the same every run.
- `mockmachina import FILE` reads OpenAPI 3.0/3.1, Swagger 2.0 and Postman Collection v2.1, with guessed schemas for Postman; importing again merges without losing hand edits. `--dry-run`.
- `mockmachina export` writes OpenAPI 3.1 (MockMachina fields as `x-mockmachina`, exact round trip) or a Postman collection with an environment.
- `mockmachina docs --serve` and `docs -o DIR`: Swagger UI over the contract, bundled for offline use.
- `diff` reports field-level changes in response and request schemas.
- MCP `get_route` shows each route's `request` and `responses`.
- `latency: { base, jitter }` for responses that vary in time.
- `fault: timeout | reset | truncated`, or `{ type, rate, after }`, so apps can be tested against dropped connections, cut-off bodies and requests that never answer.
- `set` stores variables when a state is served; rules (`var.x`) and templates (`{{ var.x }}`) on any route read them, for sign-in and other flows. `null` removes one.
- `route: CRUD /path` serves an in-memory collection (list with filters, get, create, replace, update, delete), starting from `data/<collection>.json`. States still apply, so error screens stay testable.
- `diff` reports changes to modes, rules and faults; the MCP `get_route` tool shows them.
- The Flutter example signs in, uses a CRUD cart and handles a dropped checkout, all tested against the mock.
- `seed` and `locale` in `config.yaml`, and `start --seed`. The same seed gives the same responses, and `start` prints the seed when a project uses randomness.
- `mockmachina diff --live URL` compares the contract with a running API: statuses, content types, declared headers and JSON body shape. It sends only safe methods unless `--include-writes`; also `--header`, `--param` and `--timeout`. Routes can give path parameter values with `examples:`.
- `mockmachina mcp` lets AI assistants (Claude Code, Claude Desktop, Cursor, VS Code Copilot, ChatGPT) work with the contract over the Model Context Protocol. MockMachina never calls an AI itself.
  - Tools: `list_routes`, `get_route`, `lint`, `diff` and `diff_live` read the contract; `add_route`, `add_state` and `set_state` change it. Every write is checked before it's saved, and nothing is written if it would break a file.
  - Prompts: `suggest_states`, `draft_from_sample`, `explain_diff`, `check_live`.
  - `--print-config claude-code|claude-desktop|cursor|vscode` prints the setup; `--read-only` leaves out the writing tools; `--live-header` gives `diff_live` auth without putting tokens in the chat.
  - `--http ADDR` serves over HTTP for assistants that connect by URL, with `--token` (or `MOCKMACHINA_MCP_TOKEN`) required off this machine, and protection against browser pages and DNS rebinding.
- A `generated: true` field on routes and states marks what an AI assistant wrote. `lint` warns until a person reviews it and deletes the line.
- New `lint` warnings: a list route with no empty-list state, a route with a path parameter and no 404, and a write route with no 4xx.
- In a terminal, `mockmachina start` opens a live screen: routes and states on the left, requests on the right, and the header shows the address, seed and request rate. Enter on a state makes it the default (the routes file changes, as with `state set`), `/` filters, tab selects a request to see why it got its state, `r` reloads and `l` lists problems. Light and dark palettes follow the terminal. `start --plain`, and any output that isn't a terminal, keeps the log lines; `mockmachina tui` opens the screen too.
- `start --plain` in a terminal opens with a welcome card: the version, project, address, commands to try with this project's routes, and the seed and proxy notes.
- `mockmachina` on its own, in a terminal, opens a command picker: type to filter, choose a command, fill in what it needs (routes and states are listed from the project), see the exact command, and run it.
- `start --https` serves HTTPS with a certificate from a local certificate authority that MockMachina creates once, valid for `localhost`, the Android emulator's `10.0.2.2`, your LAN addresses and your computer's name. `--tls-cert` and `--tls-key` use your own certificate.
- `mockmachina cert` shows where the local CA is and how to trust it on each device; `--pem` prints it and `--install` trusts it on this computer and in a booted iOS Simulator.
- Releases: archives for macOS, Linux and Windows on amd64 and arm64, with checksums and an SBOM, on tags `mock_machina/vX.Y.Z`. An install script for macOS and Linux that checks checksums, a Homebrew tap (`demola234/tap/mockmachina`) and a Scoop bucket.
- A multi-arch Docker image, `ghcr.io/demola234/mockmachina`: static, non-root, serving `/mock/.mockmachina` on port 4001 and following edits.
- `mockmachina update` updates to the latest release: with `brew`, `scoop` or `go install` when it was installed that way, otherwise by replacing itself after checking the archive's checksum. `--check` only reports whether a newer release is out. Downloads show a progress bar, and a download that stops sending data for 30 seconds is abandoned.
- In a terminal, mockmachina asks `Update now? [Y/n]` when a newer release is out. It checks GitHub at most once a day, doesn't ask again about a version you said no to, and never asks in CI, in pipes, for development builds or for `update`, `mcp`, `--version` and `--help`. `MOCKMACHINA_NO_UPDATE_CHECK=1` turns it off.
- Docs: quickstart, file format, mobile setup (now with HTTPS), installing, HTTPS. Flutter example app with widget tests that run against the mock, and a storefront example that uses every feature and is checked by the test suite.
