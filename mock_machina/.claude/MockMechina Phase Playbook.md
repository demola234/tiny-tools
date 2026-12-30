# MockMechina Phase Playbook

Oct 5, 2026 · @Ademola Kolawole

## How to use this playbook

This playbook plans MockMechina one phase at a time, in enough depth to start coding from it. Each phase is planned only after the previous one is reviewed, so later phases can learn from earlier ones. Phases 0 to 9 are built and released; Phase 3 was planned in conversation, so it has no section here. The Phase 9 follow-up and polish, Phase 9.5 and the roadmap after it are planned below.

Every phase section answers the same questions: what it delivers and doesn't, which decisions must close first, the flows, what gets built and where, the tools and things we need, the build order, and how we know it's done.

The "Phase version" column is the version each phase was planned under. Releases didn't follow it: phases were bundled into the releases in the last column.

| Phase | Phase version | Delivers | Status | Released in |
| --- | --- | --- | --- | --- |
| 0 | – | Repo, data model, loader, frozen file format, CI | Built | 0.1.0 |
| 1 | v0.1 | init, add, start, switchable states, hot reload | Built | 0.1.0 |
| 2 | v0.2 | Schemas, lint, OpenAPI / Swagger / Postman | Built | 0.1.0 |
| 3 | v0.3 | Diff, breaking changes, GitHub Action, verify, proxy | Built (`verify` became `diff --live`; recording left out); see [verification debt](#verification-debt) | 0.1.0 |
| 4 | v0.4 | MCP server, AI draft and suggest | Built; see [verification debt](#verification-debt) | 0.1.0 |
| 5 | v0.5 | Latency, faults, fake data, rules, CRUD | Built | 0.1.0 |
| 6 | v0.6 | WebSocket, SSE, webhooks, GraphQL and gRPC | Built | 0.2.0 |
| 7 | v0.7 | TUI, Docker, releases, HTTPS | Built; see [verification debt](#verification-debt) | 0.1.0 |
| 8 | v0.8 | Control API and live events | Built | 0.2.0 |
| 9 | v0.9 | Web dashboard, scenarios, coverage | Built; the Safari and Firefox checks didn't happen before release (see [verification debt](#verification-debt)) | 0.2.0 |
| 9 follow-up | – | Small gaps against the mockup | Built; Chrome checks done, Safari and Firefox left | 0.3.0 |
| 9 polish | – | Look and feel | Built; Chrome checks done, Safari and Firefox left | 0.3.0 |
| 9.5 | – | Hostable runtime | Built; Docker image checked only by the release job | 0.3.0 |
| 10a | – | Editing in the browser | Built; Chrome checks done, Safari and Firefox left | 0.4.0 |
| 10b | – | File-format behaviours: pagination, rate limits, file downloads and uploads | Built; Chrome checks done, Safari and Firefox left | 0.4.0 |
| 11 | – | Runtime controls: Serve toggle, network profiles, preview, route traffic, live sessions | Built; Chrome checks done, Safari and Firefox left | 0.5.0 |
| 12 | – | Recording real responses, with personal data swapped for fakes | Built; Chrome checks done, Safari and Firefox left | 0.5.0 |

Releases: 0.1.0 to 0.1.2 (2026-10-09), 0.2.0 (2026-10-15), 0.3.0 (2026-12-24, tag `mock_machina/v0.3.0`) and 0.4.0 (2026-12-30, tag `mock_machina/v0.4.0`: Phases 10a and 10b). 0.2.1 was never cut: its work was merged together with the 0.3.0 polish and shipped in 0.3.0. `CHANGELOG.md` keeps new work under `[Unreleased]`. Renaming that heading to `[x.y.z] - <date>` on `main` makes the release workflow tag it.

Scope and ordering came from an implementation plan artifact (`claude.ai/code/artifact/780af24a…`). It could no longer be read on 2026-12-23, so this playbook is now the only source of truth for scope and order.

### Verification debt

Checks the phases left for a person to do. They were never done before the releases that included them. Clear them before the next release that touches their area, and tick them off here.

| Phase | Check | Where it's described | Status |
| --- | --- | --- | --- |
| 3 | The manual checks for diff, the GitHub Action and `diff --live` | Phase 3 was planned in conversation; re-derive them from `docs/diff.md` | Open |
| 4 | ChatGPT connects to `mockmachina mcp --http` through a tunnel | Phase 4, build order task 11 | Open |
| 7 | Device checks for HTTPS (iOS, Android, Flutter on Android) | `docs/https.md` | Open |
| 7 | The multi-arch Docker image publishes on a release | Phase 7, build order task 3 | Open: check that the 0.2.0 image is on `ghcr.io` for amd64 and arm64 |
| 9 | The dashboard browser checklist in Safari and Firefox, both themes, phone width | `docs/dashboard-checklist.md`: Chrome done on 2026-12-23 for 27 of 29 rows (16, keyboard-only, and 29, docs from another device, need a person) | Open for Safari (turn on Develop → Allow Remote Automation, then `safaridriver --enable`) and Firefox (not installed here) |

## Phase 0: Foundations

### Goal and scope

Phase 0 produces no user-facing feature. It produces the two things every later phase builds on: a file format that won't need to change, and Go code that can load, validate and explain problems in that format. Getting these right is cheaper now than at any later point, because every phase after this reads the same files.

**In scope**

- Decisions that block everything else, written down as short decision records (ADRs).
- The Go repository: module, folder layout, package boundaries, build and lint tooling.
- The complete data model for every protocol and feature in the plan (HTTP, WebSocket, SSE, gRPC, rules, CRUD, callbacks), even though most of it won't be used until later phases.
- The project loader: reads `.mockmechina/`, keeps line numbers, validates, and reports every problem at once in plain language.
- A machine-readable schema of the route file format, so editors can autocomplete and check files as people type.
- The CLI skeleton with `--version` and a structural `lint` command.
- CI on macOS, Linux and Windows.

**Out of scope** (later phases)

- Serving any mock traffic (Phase 1).
- Validating response bodies against schemas (Phase 2). Phase 0 only checks that the files are well-formed and refer to things that exist.
- Templates, fake data, rules evaluation (Phase 5). Phase 0 parses and stores them but doesn't run them.
- Any terminal UI beyond plain output.

**Done when**

1. `mockmechina --version` runs on macOS, Linux and Windows from a CI-built binary.
2. An invalid `route.yaml` produces an error that names the file, the line, what's wrong, and the likely fix.
3. The file format document and its schema are published, and the six decisions below are recorded.

### Decisions to close first

Six decisions block the rest of Phase 0. Each becomes a one-page ADR in `docs/decisions/` (context, options, decision, consequences). Mark each one Agreed here before coding starts on the parts it affects.

| # | Decision | Options | Recommendation | Why | Status |
| --- | --- | --- | --- | --- | --- |
| 001 | How contracts are stored | Own route files with OpenAPI export; or OpenAPI files plus a states sidecar | Own route files, one folder per route | Easier to read and diff in PRs; holds states, rules and non-HTTP protocols natively; OpenAPI round-trips through `x-mockmechina-*` fields | Agreed 2026-10-06 |
| 002 | Template syntax and engine | Go `text/template`; Handlebars library; own small parser | Handlebars-like syntax with our own small parser | `text/template` can't read `{{fake 'person.fullName'}}`; the Go Handlebars library was archived in June 2025 | Agreed 2026-10-06 |
| 003 | YAML library | `gopkg.in/yaml.v3`; `go.yaml.in/yaml/v4` | `go.yaml.in/yaml/v4` (v3 at the new path if v4 has no stable tag yet) | The old path is frozen and gets security fixes only | Agreed 2026-10-06: v3 at new path (v3.0.5); v4 still rc-only |
| 004 | CLI stack | Plain Cobra; Cobra with Charm's Fang | Cobra + Fang v2, Fang used only in `main.go`; all Charm libraries on v2 | Styled help and errors for free; Fang is marked experimental, so keep it easy to remove | Agreed 2026-10-06 |
| 005 | Licence | MIT; Apache-2.0 | Apache-2.0 | Includes a patent grant; common for developer tools companies adopt | Agreed 2026-10-06 |
| 006 | Name and module path | Keep MockMechina; rename | Keep, if the checks pass | Check GitHub org, Go module path, Homebrew formula, ghcr.io and Docker Hub image names, and a domain before the first public commit | Agreed 2026-10-06: MockMachina, inside tiny-tools |

Decision 001 is the one that matters most: everything else in the playbook assumes own route files. If you'd rather store OpenAPI directly, say so now, because it changes the data model and loader sections below.

### Flows

**Developer flow at the end of Phase 0.** A contributor can clone the repo, run the checks, and see the loader explain a broken project:

```text
git clone github.com/<org>/mockmechina && cd mockmechina
make tools      # installs pinned golangci-lint
make test       # same checks CI runs

mockmechina --version
  mockmechina v0.0.0-dev (a1b2c3d)

mockmechina lint --dir testdata/projects/broken/.mockmechina
  routes/users.list/route.yaml:7: active state "emtpy" doesn't exist (did you mean "empty"?)
  routes/users.list/route.yaml:12: state "slow" body file "slow.json" not found
  routes/orders.get/route.yaml:3: unknown field "mehtod" (did you mean "method"?)
  3 problems in 2 files
  (exit code 1)
```

**Project load flow.** The same loader runs for `lint` now, and for `start`, hot reload, the control API and the dashboard later. It never stops at the first error, so people fix everything in one pass.

&#91;embedded content: project load flow · 6 steps\]

The result is either a usable project with warnings, or a list of errors that blocks use. `lint` prints them; from Phase 1, `start` refuses to start on errors and hot reload keeps serving the last good version.

### Repository layout and packages

Phase 0 creates the full folder structure but fills only the packages it needs. Later phases add files inside existing packages instead of reorganising.

```text
mockmechina/
├── cmd/mockmechina/main.go        entry point: build root command, run, map exit codes
├── internal/
│   ├── cli/                       one file per command
│   ├── model/                     plain data types, no file access
│   ├── config/                    load, validate, write .mockmechina/
│   ├── clock/                     Clock interface + real clock
│   └── seed/                      reproducible randomness
├── schema/route.schema.json       published schema of route.yaml
├── testdata/projects/             fixture projects shared by all tests
├── docs/
│   ├── decisions/                 ADR 001–006
│   └── file-format.md
├── .github/workflows/ci.yml
├── .golangci.yml  .gitattributes  Makefile
└── README.md  CONTRIBUTING.md  LICENSE
```

| Package | Phase 0 job | Can import | Never imports |
| --- | --- | --- | --- |
| `cmd/mockmechina` | Wire everything, call Fang, set exit code | `cli` | anything else directly |
| `internal/cli` | Root command, `--version`, `lint`, shared flags | `config`, `model` | runtime packages (they don't exist yet) |
| `internal/model` | Every type in the file format | standard library only | everything else |
| `internal/config` | Read, validate and write project files; the only package that touches `.mockmechina/` on disk | `model`, YAML library | `cli` |
| `internal/clock` | `Clock` interface so time can be faked in tests | standard library | – |
| `internal/seed` | `RandFor(seed, route, call, purpose)` so `--seed` gives the same results even with parallel requests | standard library | – |

These rules are enforced by a test that lists each package's imports and fails on a forbidden one, so the boundaries hold as the code grows.

Why `clock` and `seed` are in Phase 0 when nothing uses them yet: every later feature that waits or picks randomly (latency, failure rate, fake data) must go through them. Adding them first means no code ever calls `time.Now` or global random functions directly, which is much harder to fix later.

### Data model and file format

The format is frozen at the end of Phase 0. "Frozen" means later phases add behaviour for fields that already exist, not new fields. So the model covers every protocol and feature in the plan now, and the loader rejects anything it doesn't recognise, which also catches typos.

**Project folder**

```text
.mockmechina/
├── config.yaml                 project settings (optional; defaults apply)
├── schemas/*.yaml              shared JSON Schemas (used from Phase 2)
├── protos/**/*.proto           gRPC definitions (used from Phase 6)
├── data/*.json                 collection seed data (used from Phase 5)
└── routes/<route-id>/
    ├── route.yaml              one route
    └── *.json                  state bodies
```

**config.yaml**

```yaml
version: 1                 # format version; lets later releases migrate old projects
ports: { mock: 4001, grpc: 4002, control: 4000 }
host: 127.0.0.1
seed: 0                    # 0 = random each start; any other value = reproducible
locale: en_NG
proxy: { target: "", enabled: false }
ai: { enabled: false }
```

`version` is the one addition to the earlier plan. Without it, a future format change can't tell old files from new ones.

**route.yaml fields**

| Field | Type | Required | Used from | Notes |
| --- | --- | --- | --- | --- |
| `id` | string | yes | 0 | Must equal the folder name. Lowercase letters, digits, dots, dashes |
| `protocol` | `http` \| `ws` \| `sse` \| `grpc` | no | 0 | Defaults to `http` |
| `method` | HTTP method or `CRUD` | HTTP | 1 |  |
| `path` | string with `{param}` | HTTP, WS, SSE | 1 |  |
| `service`, `rpc` | string | gRPC | 6 | e.g. `shop.v1.OrderService`, `GetOrder` |
| `summary` | string | yes | 0 | One line, shown everywhere |
| `status` | `draft` \| `agreed` \| `implemented` \| `deprecated` | yes | 0 | New routes default to `draft` |
| `owners` | `{ backend, frontend }` | no | 0 | GitHub handles; used for review approvals in Phase 3 |
| `request`, `responses` | schema refs | no | 2 | Validated from Phase 2 |
| `active` | state name | yes | 1 | Must exist in `states` |
| `mode` | `active` \| `rules` \| `sequential` \| `random` | no | 5 | Defaults to `active` |
| `rules` | list of `{ when, state }` | no | 5 | Parsed and reference-checked in Phase 0 |
| `serve` | `auto` \| `mock` \| `proxy` | no | 3 | Defaults to `auto` |
| `crud` | `{ collection, idField }` | no | 5 |  |
| `states` | ordered map of name → state | yes | 0 | Order matters for sequential mode and fallback |
| `generated` | bool | no | 4 | Set by AI tools |
| `x-*` | anything | no | 0 | Kept as-is; lets imports round-trip unknown OpenAPI extensions |
| group | string | no | 2 | From an OpenAPI tag or Postman folder; groups routes in lists and the dashboard (added during Phase 2 planning) |

**State fields** (one shape, protocol-specific parts optional)

| Group | Fields | Used from |
| --- | --- | --- |
| HTTP response | `status`, `headers`, `body` (file, inline JSON, or `generate`) | 1 |
| Timing | `latency: 250ms` or `latency: { base, jitter }`, as Go duration strings (changed from `{ ms, jitter }` by Phase 0 Spec P0-01) | 1 (base), 5 (jitter) |
| Faults | `fault: timeout \| reset \| truncated` | 5 |
| Side effects | `set` (variables), `callbacks` | 5, 6 |
| WebSocket / SSE script | `onConnect`, `on`, `every`, `reject`, `fault` (drop, close, delay, duplicate) | 6 |
| gRPC | `code`, `message`, `metadata`, `trailers`, `stream` | 6 |
| Templates | `template: false` to turn templating off | 5 |
| Request checks | validateRequest: false (skip request validation for this state) | 2 |

**Naming rules**

- Route ids: `^[a-z0-9][a-z0-9.-]*$`, e.g. `users.list`, `orders.get`, `chat.room`.
- State names: `^[a-z][a-z0-9_]*$`, e.g. `success`, `server_error`.
- Body file names default to `<state>.json`.

The full format, with one complete example per protocol, goes in `docs/file-format.md`. The same rules are published as `schema/route.schema.json` so editors with YAML support (VS Code, JetBrains) autocomplete fields and flag mistakes as people type, by adding one comment line at the top of a route file:

```yaml
# yaml-language-server: $schema=https://<docs-site>/schema/route.schema.json
```

### Loader, validation and error messages

The loader is the part of Phase 0 people will feel every day: every mistake in a contract file shows up through it. Its errors follow one format and one standard.

**Error format**

```text
<file relative to .mockmechina, forward slashes>:<line>: <what's wrong> (<how to fix>)
routes/users.list/route.yaml:7: active state "emtpy" doesn't exist (did you mean "empty"? states: success, empty, unauthorized)
```

- Always the file and line. Never a Go stack trace or a raw YAML library message on its own.
- Say what's wrong in the project's words (route, state, body file), not the parser's.
- Offer the likely fix: a close match for typos (edit distance 2 or less), or the list of valid values.
- Report every problem in one run, sorted by file then line, then a count.

**Checks in Phase 0**

| Check | Example message | Severity |
| --- | --- | --- |
| YAML is well-formed | `route.yaml:4: bad indentation (YAML needs spaces, not tabs)` | Error |
| No unknown fields (except `x-*`) | `unknown field "mehtod" (did you mean "method"?)` | Error |
| Required fields present for the protocol | `HTTP route needs "path"` | Error |
| Enum values valid (`protocol`, `status`, `mode`, `serve`) | `status "aproved" isn't valid (draft, agreed, implemented, deprecated)` | Error |
| `id` matches folder name and naming rules | `id "users.list" doesn't match folder "users-list"` | Error |
| `active` and every rule's `state` exist | `rule 2 points to state "locked", which doesn't exist` | Error |
| Body files exist and stay inside the project | `body "../secrets.json" points outside the project` | Error |
| No two routes claim the same method and path (or gRPC method, or socket path) | `GET /users is defined in users.list and users.all` | Error |
| State names follow naming rules | `state "Server Error" should be lowercase with underscores, e.g. server_error` | Error |
| `config.yaml` version supported | `config version 2 needs a newer mockmechina (you have v0.1.0)` | Error |
| Route has no failure state | `users.list has no 4xx or 5xx state; apps can't test errors` | Warning |
| Route has no `owners` | `users.list has no owners; reviews can't be routed` | Warning |

Warnings print but don't change the exit code. `lint --strict` turns warnings into errors for teams that want that in CI.

**How the loader keeps line numbers.** YAML is decoded in two layers: first into the YAML library's node tree, which knows the line of every key, then into the model types. Each model value keeps a small `Source{File, Line}` record, so later checks (including Phase 2's schema checks) can point at the right line without re-reading the file.

**Writing files.** Only the `config` package writes, and always by writing a temporary file next to the target and renaming it over the original. A crash or power cut mid-write can never leave a half-written route file. Writes preserve comments and key order where the YAML library allows, so a CLI change to `active` doesn't reformat the whole file in the next PR diff.

### Tooling, dependencies and CI

Phase 0 keeps dependencies to the minimum the loader and CLI need. Every later dependency is added by the phase that uses it.

| Dependency | Why | Notes |
| --- | --- | --- |
| Go 1.26+ | Language and toolchain | 1.25 brought `testing/synctest`, used from Phase 1 for timing tests. Raised to 1.26 on 2026-10-15 for the `golang.org/x/net` HTTP/2 security fixes |
| `github.com/spf13/cobra` | Command tree and flags |  |
| `charm.land/fang/v2` | Styled help, errors, `--version`, completions | Experimental per its authors; isolated in `main.go` |
| `charm.land/log/v2` | Readable log and error output |  |
| `go.yaml.in/yaml/v4` | YAML with node positions for line numbers | ADR 003 |
| `golang.org/x/term` | Detect a real terminal vs CI or pipes |  |
| `github.com/google/go-cmp` | Readable diffs in tests | test only |
| `github.com/rogpeppe/go-internal/testscript` | Run the real CLI from scripted tests | test only |
| golangci-lint | Static checks, import rules | pinned version, installed by `make tools` |

**CI** (`.github/workflows/ci.yml`, on every push and pull request):

1. `go mod tidy` leaves no changes.
2. `go vet ./...` and `golangci-lint run`.
3. `go test -race -shuffle=on ./...` on Ubuntu, macOS and Windows.
4. Build the binary on each OS and run `mockmechina --version` (this is exit criterion 1).
5. Validate every fixture against `schema/route.schema.json`.

Golden test files are pinned to Unix line endings in `.gitattributes`, so Windows runs compare the same bytes.

**Things we need before or during Phase 0**

- [ ] GitHub organisation and the `mockmechina` repository
- [ ] Branch protection on `main`: CI must pass, one review
- [ ] Name checks for ADR 006: GitHub, Go module path, Homebrew, ghcr.io, Docker Hub, domain
- [ ] Licence chosen (ADR 005) and `LICENSE` committed
- [ ] Somewhere to publish `route.schema.json` with a stable URL (GitHub Pages on the repo is enough for now)
- [ ] Go 1.25+ and golangci-lint on each contributor's machine (`make tools`)
- [ ] A short `CONTRIBUTING.md`: how to run tests, how to write an ADR, commit message style

### Build order

Twelve tasks, in order. Each ends with something that can be checked. Sizes are relative (S about half a day, M one to two days, L three or more), to help split work, not deadlines.

| # | Task | Needs | Size | Done when | Status |
| --- | --- | --- | --- | --- | --- |
| 1 | Close ADRs 001–006 | – | S | Six ADR files merged, decisions marked Agreed above | To do |
| 2 | Repo scaffold: module, folders, Makefile, licence, CI with an empty test on 3 OSes | 1 | S | CI green on Ubuntu, macOS, Windows | To do |
| 3 | `main.go`, root command, `--version` via Fang, exit-code mapping | 2 | S | `mockmechina --version` prints version and commit in CI on all OSes | To do |
| 4 | Model types for every protocol, ordered states, durations, gRPC codes | 1 | M | Maximal example of each protocol decodes and re-encodes unchanged | To do |
| 5 | Error type, typo suggestions, collect-all reporting | 2 | S | Unit tests for message format and suggestions | To do |
| 6 | Loader: find routes, decode with line numbers, resolve bodies | 4, 5 | M | `shop` fixture loads; broken fixtures give exact messages | To do |
| 7 | Validation checks from the table above | 6 | M | One fixture and golden message per check | To do |
| 8 | Safe file writes (temp + rename), keeping comments and order | 6 | S | Round trip: load, write, load gives the same project; comments kept | To do |
| 9 | `route.schema.json` plus a test keeping it in step with the model | 4 | M | All fixtures validate; a field added to the model without the schema fails the test | To do |
| 10 | `lint` command (structural checks, `--strict`, exit codes) | 7 | S | testscript: broken project exits 1 with all problems listed | To do |
| 11 | `clock` and `seed` packages, import-rule test | 2 | S | `RandFor` gives the same values regardless of goroutine order | To do |
| 12 | `docs/file-format.md` with one full example per protocol; README and CONTRIBUTING | 9 | M | Reviewed by one backend and one frontend developer | To do |

Tasks 4, 5 and 11 can run in parallel once task 2 is done. Task 12's review is the real freeze point: after it, format changes need a new ADR and a migration.

### Tests, exit criteria and risks

**Tests**

| Kind | What it proves | Where |
| --- | --- | --- |
| Golden error messages | Each check in the validation table gives the exact expected message, file and line | `testdata/projects/broken-*`, `testdata/golden/` |
| Decode and round trip | State order kept; durations and gRPC codes parse; load → write → load is identical, comments kept | `internal/config`, `internal/model` |
| Schema sync | Every fixture validates against `route.schema.json`; the model and schema can't drift | `schema/` test |
| Import rules | No package imports what the layout table forbids | one test over `go list` output |
| Reproducible randomness | `RandFor` gives identical values across 100 parallel runs | `internal/seed` |
| CLI scripts | `--version`; `lint` on good and broken projects with the right exit codes | `testdata/script/*.txtar` |

The two exit criteria become scripts that CI runs on all three OSes: `exit_phase0_version.txtar` and `exit_phase0_invalid_route.txtar`.

**Exit checklist**

- [ ] ADRs 001–006 agreed and merged
- [ ] `mockmechina --version` passes in CI on macOS, Linux and Windows
- [ ] Broken fixtures produce file:line messages with fixes, all problems in one run
- [ ] `docs/file-format.md` and `route.schema.json` published and reviewed by one backend and one frontend developer
- [ ] Implementation plan's Phase 0 items ticked; this playbook updated with anything that changed

**Risks**

| Risk | Effect | Mitigation |
| --- | --- | --- |
| Format frozen with a gap | A later phase needs a breaking file change | Model every phase's fields now; review against the per-protocol examples before task 12 signs off; `version` field allows migrations |
| Windows path and line-ending bugs | Wrong messages or failing tests on Windows | CI on Windows from task 2; forward-slash paths in all messages |
| YAML library writes reformat files | Noisy PR diffs after CLI edits | Edit via the node tree to keep comments and order; round-trip test |
| Fang changes or stalls | CLI help and errors break on upgrade | Used in one place only; falling back to plain Cobra is a one-line change |

**Open questions for you**

1. Do you agree with ADR 001 (own route files rather than OpenAPI as the stored format)?
2. MIT or Apache-2.0?
3. Is there already a GitHub organisation for this, or should the repo start under your personal account?
4. Who can review the file format from the backend side before it's frozen?

Once Phase 0 is reviewed, Phase 1 (the core mock server) is planned next in the same depth.

## Phase 1: Core mock server (v0.1)

### Goal and scope

Phase 1 is the first release anyone outside the project would use. A Flutter developer points their app at `localhost:4001`, gets responses from files in `.mockmechina/`, and switches between success, empty and error screens without touching app code or restarting anything.

**In scope**

- Commands: `init`, `add`, `start` (plain log output), `state set`, `state list`.
- The HTTP mock server: route matching, picking a state per request, writing the response from files.
- Hot reload: edits to `.mockmechina/` apply to the next request.
- Fixed latency per state (`latency.ms`), so a "slow" state works from the first release.
- CORS on by default, for Flutter web and browser apps.
- A small Flutter example app, plus setup docs for emulators and simulators.

**Out of scope** (later phases)

- Checking bodies against schemas, and request validation (Phase 2).
- Jitter, failure rates, timeouts and resets, templates, fake data, rules (Phase 5). States in v0.1 return fixed files.
- WebSocket, SSE, gRPC (Phase 6). Routes with those protocols load and lint, but `start` skips them with a notice.
- The live terminal view (Phase 7). `start` prints one line per request.

**Assumptions** (from Phase 0's open questions, which aren't answered yet)

- Contracts are stored as our own route files (ADR 001 as recommended).
- Licence Apache-2.0. Neither affects Phase 1's design; ADR 001 would.

**Done when** a real Flutter app renders its success, empty and 401 screens by changing only the `X-Mock-State` header or running `mockmechina state set`, with no app restart.

### Flows

**First run.** From nothing to an app hitting the mock in about two minutes:

```text
cd my-flutter-app
mockmechina init
  ? Port for the mock server (4001)
  ? Add an example route? (Y/n)
  created .mockmechina/config.yaml
  created .mockmechina/routes/health.get/  (GET /health, state: ok)

mockmechina add GET /users
  created .mockmechina/routes/users.list/route.yaml  (state: success)
  created .mockmechina/routes/users.list/success.json
  next: edit success.json, add more states in route.yaml

mockmechina start
  loaded 2 routes from .mockmechina/
  serving on http://127.0.0.1:4001  (Ctrl+C to stop)
  10:42:01 GET /users 200 success active 3ms
```

**Switching states.** Two ways, for two situations:

1. **Per request**, for automated tests or trying one call: send `X-Mock-State: empty`, or add `?__state=empty` to the URL. Only that request is affected.
2. **As the default**, while clicking through the app by hand: `mockmechina state set users.list empty`. This writes `active: empty` to the route file, hot reload picks it up, and every following request gets the empty state until it's changed back. Because it's a file change, the team sees it in `git status` and can commit a shared default.

**Path of one request.**

&#91;embedded content: path of one request in v0.1 · 6 steps, 2 error exits\]

The whole path reads one snapshot of the project, taken when the request arrives. A file edit in the middle of a request never mixes two versions.

### Commands

Every command works without prompts (flags for everything) so it runs in scripts and CI. Prompts appear only when a value is missing and the command runs in a real terminal.

| Command | What it does | Key flags | Writes | Exit codes |
| --- | --- | --- | --- | --- |
| `init` | Creates `.mockmechina/` with `config.yaml` and an optional example route | `--port`, `--no-example`, `--yes`, `--force` (overwrite) | `config.yaml`, `routes/health.get/` | 0 created; 1 already exists without `--force` |
| `add METHOD PATH` | Creates a route folder with a `success` state | `--id`, `--status` (default `draft`), `--summary` | `routes/<id>/route.yaml`, `success.json` | 0; 1 id or method+path taken |
| `start` | Loads, serves, reloads on change, stops on Ctrl+C | `--port`, `--host` (default 127.0.0.1), `--no-cors`, `--no-mock-headers`, `--poll`, `--log-format text\|json` | nothing | 0 clean stop; 1 project has errors or port in use |
| `state set ROUTE STATE` | Makes STATE the default for ROUTE | – | `active:` in that `route.yaml` only | 0; 1 unknown route or state (with suggestions) |
| `state list ROUTE` | Shows states, marks the active one | `--json` | nothing | 0; 1 unknown route |
| `lint` | From Phase 0, unchanged |  | nothing |  |

**Route ids from `add`.** The id comes from the last fixed path segment plus an action, so ids read naturally in logs and PRs:

| Request | Id |
| --- | --- |
| `GET /users` | `users.list` |
| `GET /users/{id}` | `users.get` |
| `POST /users` | `users.create` |
| `PUT` or `PATCH /users/{id}` | `users.update` |
| `DELETE /users/{id}` | `users.delete` |
| `GET /users/{id}/orders` | `orders.list` (then `users-orders.list` if taken) |
| `GET /health` | `health.get` |

If the id is still taken, `add` asks for one in a terminal, or fails with a suggestion and `--id` in scripts.

**What `start` prints**

```text
loaded 4 routes from .mockmechina/  (skipped 1 gRPC route: served from v0.6)
serving on http://127.0.0.1:4001  (Ctrl+C to stop)
10:42:01 GET  /users        200 success       active   3ms
10:42:03 GET  /users        200 empty         header   2ms
10:42:05 GET  /usrs         404 –             –        1ms  closest: GET /users
10:42:09 reloaded: routes/users.list/route.yaml (active: success → unauthorized)
10:42:15 reload failed, still serving the previous version:
         routes/users.list/route.yaml:9: state "slow" body file "slow.json" not found
```

The fourth column says why that state was chosen (`header`, `query`, `active`), which answers the most common question during debugging: "why am I getting this response?"

### Runtime design

New package `internal/runtime`. It turns a loaded project into an HTTP handler; `start` wraps it in a server.

**Routing.** Go's built-in router (`net/http.ServeMux`) already understands `GET /users/{id}`, so no router library is needed. Two of its limits shape the design:

- Routes can't be removed from a router once added, so every reload builds a brand-new router and swaps it in whole.
- Adding two conflicting patterns crashes the program. The builder catches that and turns it into a normal error naming both route files, so a bad edit can't take the server down.

**Picking the state.** First match wins:

1. `X-Mock-State` header
2. `__state` query parameter. It's removed from the query before anything else sees it, so it never leaks into later phases' templates or proxied requests.
3. The route's `active` state
4. The first state listed (only reachable if `active` is missing, which lint already flags)

State names are case-sensitive. An unknown name returns `400`:

```json
{ "error": "unknown_state", "route": "users.list", "state": "emtpy", "valid": ["success", "empty", "unauthorized"], "hint": "did you mean \"empty\"?" }
```

**Writing the response**

| State has | Result |
| --- | --- |
| `body: file.json` | File contents, `Content-Type` from the extension (`.json` → `application/json`) unless `headers` sets one |
| Inline JSON or YAML `body` | Encoded as JSON |
| No body, or status 204/304 | Empty body, no `Content-Type` |
| `headers` | Added as given; they win over defaults |

Body files are read when the project loads, not per request, so a missing file is a load error and serving is just copying bytes from memory.

**Headers MockMechina adds:** `X-Mock-State: <state>` and `X-Mock-Route: <route id>`, so app developers can see in their network inspector which state they got. `--no-mock-headers` removes them for clients that reject unknown headers.

**Unmatched requests:** `404` with up to three closest routes, ranked by same method first, then by how few characters differ in the path:

```json
{ "error": "no_route", "method": "GET", "path": "/usrs", "closest": ["GET /users", "GET /users/{id}"] }
```

**CORS** (on by default):

- Reflect the request's `Origin` instead of `*`, with `Vary: Origin`, so apps that send cookies or auth headers work.
- Answer every browser preflight (`OPTIONS`) with `204`, allowing the requested method and headers. Preflights are not logged as requests.
- Expose `X-Mock-State` and `X-Mock-Route` so browser code can read them.

**Latency.** If a state sets `latency.ms`, wait that long before writing. The wait ends early if the client disconnects, so abandoned requests don't pile up. All waiting goes through the `clock` package from Phase 0, which makes it testable without real delays.

**Logging and events.** After each request, the runtime publishes one event (time, method, path, route, state, why it was chosen, status, duration). In Phase 1 the only listener is the log line; the terminal view (Phase 7) and control API (Phase 8) subscribe to the same events later. Publishing never waits on a slow listener.

**Binding and shutdown.** Listens on `127.0.0.1` by default, so nothing outside the machine can reach the mock unless `--host 0.0.0.0` is given (needed for physical phones and Docker). On Ctrl+C, stops accepting new requests and gives in-flight ones up to 5 seconds to finish.

**Speed target.** Overhead under 2 ms per request on a laptop, excluding configured latency. The mock should never be the slow part of an app.

### Hot reload

Any change under `.mockmechina/` applies to the next request, with no restart. The rule that keeps this safe: **a broken edit never replaces a working project.**

**How it works**

1. A file watcher (fsnotify) watches `.mockmechina/` and every folder inside it. The watcher isn't recursive on Linux, so new route folders are added to the watch list as they appear.
2. Events are grouped: the reload waits until 100 ms pass with no new events. Editors save in several steps (write a temp file, rename, change permissions), and one save shouldn't cause three reloads.
3. The whole project is loaded again with the Phase 0 loader, including body files.
4. If loading succeeds, a new router is built and swapped in at once. Requests already running finish on the old version; new ones use the new one.
5. If loading fails, the errors are logged and the previous version keeps serving. The next successful save recovers automatically.
6. A one-line summary of what changed is logged (routes added, removed, active state changed).

**Edge cases**

| Case | Behaviour |
| --- | --- |
| Editor temp and swap files (`.swp`, `~`, `.#file`, `4913`) | Ignored |
| Hidden files and folders, `.git` | Ignored |
| A route folder deleted | Route disappears on reload; requests to it get the 404 with suggestions |
| `.mockmechina/` itself deleted or renamed | Keep serving, log a warning, resume watching if it comes back |
| `config.yaml` port changed | Logged as "restart needed for port changes"; everything else in config applies live |
| Many files change at once (git checkout, branch switch) | Grouping turns it into one reload |
| Docker Desktop or network folders where file events don't arrive | `--poll 1s` checks modification times instead; documented for Docker users |
| `state set` while `start` runs | It's a file write, so it reaches the server through the same reload path; no special channel needed |

**Why `state set` writes a file** instead of telling the running server directly: it keeps one way to change anything (the files), works whether or not the server is running, and leaves a visible change in `git status`. The control API in Phase 8 follows the same rule.

### Flutter example app and mobile setup

The exit test needs a real app, and new users need something to copy. Both are served by `examples/flutter_shop/`, kept deliberately small.

**What the example app has**

- One Users screen with four visual states: loading spinner, list, empty message, and a "session expired" screen for 401. A retry button for 500.
- The API base URL from a build flag: `flutter run --dart-define=API_BASE_URL=http://10.0.2.2:4001`.
- A debug-only badge showing the `X-Mock-State` response header, so it's obvious which state the app received.
- A widget test that calls the mock with `X-Mock-State` set to each state and checks the right screen appears. This doubles as the template users copy for their own tests.
- Its own `.mockmechina/` folder with `users.list` and four states, so `mockmechina start` inside the example just works.

**Reaching the mock from each device**

| Where the app runs | Base URL | Extra setup |
| --- | --- | --- |
| iOS Simulator | `http://localhost:4001` | none |
| Android Emulator | `http://10.0.2.2:4001` (the emulator's name for the host machine) | Allow plain HTTP in the debug build (network security config); Android blocks it by default |
| Android phone over USB | `http://localhost:4001` | `adb reverse tcp:4001 tcp:4001` forwards the phone's port to the computer |
| iPhone or Android on Wi-Fi | `http://<computer's LAN IP>:4001` | `mockmechina start --host 0.0.0.0`; iOS debug builds need local networking allowed in Info.plist |
| Flutter web, Chrome | `http://localhost:4001` | none; CORS is on by default |
| Desktop (macOS, Windows, Linux) | `http://localhost:4001` | macOS apps need the network client entitlement |

This table becomes `docs/mobile-setup.md`, with copy-paste snippets for the Android network security config and the iOS Info.plist key. Phase 7's HTTPS support removes the plain-HTTP exceptions for teams that don't want them.

**Things we need for Phase 1**

- [ ] Flutter SDK, Xcode with an iOS Simulator, Android Studio with an emulator (for the manual exit check and the recording)
- [ ] One physical Android phone and one iPhone to verify the Wi-Fi and USB rows above
- [ ] Dependency: `github.com/fsnotify/fsnotify`, and `charm.land/huh/v2` for prompts
- [ ] A 30-second screen recording of the exit flow for the README
- [ ] `docs/quickstart.md`, `docs/states.md`, `docs/mobile-setup.md`

### Build order

The order gets a request served end to end first (tasks 1–3), then fills in behaviour, then the commands that edit files, then the example and docs.

| # | Task | Needs | Size | Done when | Status |
| --- | --- | --- | --- | --- | --- |
| 1 | `start` loads the project once and serves it (no reload yet); clean shutdown | Phase 0 | S | `curl localhost:4001/health` returns the example state | To do |
| 2 | Router builder: fresh router per project, conflict errors instead of crashes | 1 | M | Two routes with the same pattern give a file-named error, server stays up | To do |
| 3 | Response writing: body files read at load, content types, headers, 204 | 2 | S | Every state in the `shop` fixture returns its exact status, headers and body | To do |
| 4 | State selection: header, `__state`, active, first; 400 for unknown names | 3 | S | Precedence table test passes | To do |
| 5 | `X-Mock-*` headers, 404 with closest routes | 3 | S | Golden tests for both | To do |
| 6 | CORS middleware and `--no-cors` | 3 | S | Browser preflight and real request pass from a test origin | To do |
| 7 | Events and log lines, `--log-format json` | 4 | S | Log line shows state and why it was chosen | To do |
| 8 | Fixed latency through the clock, cancelled on disconnect | 4 | S | Timing test passes without real waiting | To do |
| 9 | Hot reload: watcher, grouping, swap, keep last good version, `--poll` | 2 | M | Edit, delete and broken-file tests pass under the race detector | To do |
| 10 | `init`, `add` (id rules), `state set`, `state list`, with prompts and flags | Phase 0 writer | M | testscript covers each command, including typos and collisions | To do |
| 11 | Flutter example app with its widget test and `.mockmechina/` | 1–9 | M | Widget test passes against a running mock | To do |
| 12 | Docs: quickstart, states, mobile setup; README recording | 11 | S | Someone new follows the quickstart without help | To do |

Task 10 can be built alongside tasks 2–9, since it only touches files through the Phase 0 writer. Release v0.1 when all twelve are Done and the exit tests pass.

### Tests, exit criteria and risks

**Tests**

| Kind | What it proves |
| --- | --- |
| State precedence table | Header beats query beats active beats first; unknown name gives 400 with suggestions |
| HTTP integration (real client against a test server) | Each `shop` fixture state returns its exact status, headers and body; `X-Mock-*` headers present or removed by flag |
| 404 and 400 golden files | Error bodies stay stable for apps that parse them |
| CORS | Preflight returns 204 with the right headers; real request reflects the origin |
| Latency (Go's fake-time test mode) | `slow` waits exactly its `latency.ms`; a disconnect ends the wait |
| Reload | Change `active`, add a route, delete a route, save a broken file: each behaves as the hot reload table says |
| Concurrency | 100 parallel requests during repeated reloads, run with the race detector |
| CLI scripts | `init`, `add` (incl. id collisions), `state set` with a typo, `state list --json`, `start` refusing a broken project |
| Flutter widget test | The example app shows the right screen for each state |

**Exit criteria as automated tests**

- `exit_phase1_states.txtar`: starts the server in the background, requests `/users` with no header, then with `X-Mock-State: empty` and `unauthorized`, checks bodies and statuses; runs `state set users.list empty`, waits for the reload log line, and checks the default response changed.
- The Flutter widget test in CI (Linux runner with Flutter installed), run against `mockmechina start`.
- Manual once, recorded for the README: the real app on an Android emulator and an iOS simulator, switching all three screens without a restart.

**Exit checklist**

- [ ] All twelve build tasks Done
- [ ] Exit scripts green on macOS, Linux and Windows
- [ ] Manual check done on both emulators, recording added to the README
- [ ] v0.1.0 tagged (release automation comes in Phase 7; a manual GitHub release with binaries built by CI is enough here)
- [ ] Plan doc's Phase 1 items ticked

**Risks**

| Risk | Effect | Mitigation |
| --- | --- | --- |
| File events missed in Docker or network folders | Edits don't apply; looks broken | `--poll` fallback, documented with Docker |
| Port 4001 already used | `start` fails confusingly | Clear message naming the port and `--port`; suggest the next free port |
| Plain HTTP blocked on Android and iOS | App can't reach the mock; first impression ruined | Mobile setup doc with copy-paste snippets; called out in the quickstart |
| State switching via files is too slow for clicking through screens | Frustration | Reload target under 200 ms after save; the terminal view in Phase 7 adds one-key switching |

**Open questions for you**

1. Is v0.1 released publicly, or shared privately with a few Flutter developers first? A private round would catch setup problems before strangers hit them.
2. Should the example app live in the main repo (`examples/`) or a separate repo? The main repo keeps it tested in CI; a separate repo is easier to clone on its own.
3. Do you have test devices for both Android and iOS, or should the manual check rely on emulators only?

When you're happy with Phase 1, Phase 2 (the contract layer) is next.

## Phase 2: Contract layer (v0.2)

### Goal and scope

In v0.1 a route is a set of canned responses. Phase 2 makes it a spec: every response has a shape (a schema), MockMechina checks that each state matches that shape, and the whole contract moves in and out of the formats backend teams already use. After this phase, backend can read, review and export the contract without learning anything new.

**In scope**

- Shared schemas in `.mockmechina/schemas/`, referenced from routes for request params, request body, and each response status.
- Full `lint`: every state body checked against its schema, every documented status covered by a state.
- Request validation in the mock: a wrong request gets a `400` that names the bad field.
- Route metadata (`summary`, `status`, `owners`) shown in `state list`, `lint` and errors.
- Bodies generated from schemas when a state has no example, so imported specs work straight away.
- Import from OpenAPI 3.0 / 3.1, Swagger 2.0 and Postman Collection v2.1.
- Export to OpenAPI 3.1 and Postman (with an environment file).
- `mockmechina docs`: Swagger UI over the exported spec.

**Out of scope** (later phases)

- Comparing versions and finding breaking changes (Phase 3).
- Fake-data templates such as `{{fake 'person.fullName'}}` (Phase 5). Phase 2's generated bodies come from the schema alone.
- AsyncAPI and proto import (Phase 6).

**Done when** a real backend OpenAPI spec imports, lints clean, exports back without losing any operation, and a state with a wrong field type fails `lint` with a file and line.

### Flows

Teams start from one of two sides, and Phase 2 has to serve both.

**Backend-first: the API already has a spec.**

```text
mockmechina import openapi.yaml
  read OpenAPI 3.0.3 · 24 operations, 41 responses, 17 schemas
  added   24 routes (status: draft)
  added   41 states (33 from examples, 8 generated from schemas)
  wrote   17 schemas to schemas/
  next: mockmechina lint, then mockmechina start

mockmechina lint          # 0 errors, 3 warnings (routes without owners)
mockmechina start         # frontend builds against it the same day
```

**Frontend-first: the API doesn't exist yet.**

```text
mockmechina add POST /login
write schemas/auth.yaml (LoginRequest, Session)
reference them in routes/auth.login/route.yaml
mockmechina lint          # catches a body that doesn't match its schema
mockmechina export --format openapi -o openapi.yaml   # hand to backend for codegen
mockmechina export --format postman -o postman/        # collection + environment
```

**Formats in and out.** Whatever comes in, the contract in `.mockmechina/` is what lint checks, the mock serves and every export is made from.

&#91;embedded content: formats in and out · 3 imports, 3 exports, one lint\]

A lint error blocks `export` (with `--force` to override), so a broken contract never reaches the backend team's tools.

### Schemas

**Where they live.** One YAML file per domain in `.mockmechina/schemas/` (`user.yaml`, `order.yaml`, `error.yaml`), each holding several named schemas. Routes point at them with a relative reference:

```yaml
# schemas/user.yaml
User:
  type: object
  required: [id, name, email]
  properties:
    id:    { type: string, pattern: "^u_" }
    name:  { type: string, minLength: 1 }
    email: { type: string, format: email }
    phone: { type: [string, "null"] }
UserList:
  type: object
  required: [users]
  properties:
    users:    { type: array, items: { $ref: "#/User" } }
    nextPage: { type: [integer, "null"] }
```

```yaml
# routes/users.list/route.yaml (excerpt)
request:
  query:
    page: { type: integer, minimum: 1 }
responses:
  200: { $ref: "../../schemas/user.yaml#/UserList" }
  401: { $ref: "../../schemas/error.yaml#/Error" }
```

Small one-off schemas can sit inline in the route; anything used twice belongs in `schemas/`.

**Dialect.** JSON Schema 2020-12, the version OpenAPI 3.1 uses, so exported specs need no translation. OpenAPI 3.0 imports use an older variant (`nullable: true` instead of `type: [x, "null"]`); the importer converts it on the way in. Formats like `email`, `date-time` and `uuid` are enforced, not just documented, because a mock that returns `"email": "not-an-email"` would hide app bugs.

**Library.** `santhosh-tekuri/jsonschema` v6: supports every draft from 4 to 2020-12, resolves `$ref` across files, and reports the exact location of each failure. Numbers are read without rounding, which matters for money in kobo.

**Errors in contract language.** Raw validator output reads like `jsonschema: '/users/1/email' does not validate with .../format`. MockMechina rewrites it:

```text
routes/users.list/success.json: users[1].email: "amaka@" isn't a valid email (schema User.email in schemas/user.yaml:8)
routes/users.list/success.json: users[0]: missing required field "name" (schema User in schemas/user.yaml:3)
```

Every message names the body file, the path inside the body, what's wrong, and the schema file and line that says so. When one problem causes a cascade (a missing object makes five nested checks fail), only the root cause is shown.

### Lint

Phase 0's structural checks stay. Phase 2 adds the checks that make the contract trustworthy. `lint` runs them all, and `start` runs them at startup and on every reload (warnings logged, errors keep the last good version).

**New checks**

| Check | Example message | Severity |
| --- | --- | --- |
| Every state's body matches the schema for its status | `success.json: users[1].email: "amaka@" isn't a valid email` | Error |
| Every documented status has at least one state | `users.list documents 401 but has no state returning 401` | Error |
| Every state's status is documented | `state "teapot" returns 418, which users.list doesn't document` | Error |
| Schema references resolve | `$ref ../../schemas/user.yaml#/Usr not found (did you mean User?)` | Error |
| Schemas themselves are valid JSON Schema | `schemas/user.yaml:6: "minLenght" isn't a schema keyword (did you mean minLength?)` | Error |
| Request example (if given) matches the request schema | `request example: page: -1 is below minimum 1` | Error |
| Generated bodies validate (sanity check on the generator) | `couldn't generate a valid body for schemas/order.yaml#/Order: recursive with no exit` | Error |
| Route has no failure state | `users.list has no 4xx or 5xx state` | Warning |
| Route has no owners | `users.list has no owners` | Warning |
| Schema guessed from Postman examples, not yet reviewed | `schemas/imported.yaml#/Cart was inferred; review optional and nullable fields` | Warning |
| Schema defined but never referenced | `schemas/user.yaml#/LegacyUser isn't used by any route` | Info |

**Output formats**

| Flag | For | Shape |
| --- | --- | --- |
| (default) | People in a terminal | Grouped by file, sorted by line, count at the end, colour when it's a terminal |
| `--format json` | Tools and editors | `[{severity, file, line, column, route, message, hint}]` |
| `--format github` | GitHub Actions | `::error file=...,line=...::message` so problems appear inline on the PR diff |

`--strict` turns warnings into errors. `--only route-id` lints one route, useful while editing. Exit code is 1 when there are errors (or warnings under `--strict`), 0 otherwise.

**Speed target.** Under one second for 200 routes, so lint can run on every save from an editor task without being noticed. Schemas are compiled once per run and cached.

### Request validation and generated bodies

**Request validation.** The mock now checks what the app sends, which catches frontend contract mistakes on the first request instead of in QA. It runs after the route matches and before a state is picked.

| Part of the request | Checked against | Example failure |
| --- | --- | --- |
| Path params | `request.params` schema | `id: "abc" doesn't match pattern ^u_` |
| Query params | `request.query` schema, after converting text to numbers and booleans where the schema says so | `page: "zero" isn't an integer` |
| Headers | `request.headers` schema (names case-insensitive) | `Authorization is required` |
| Body | `request.body` schema, when the content type is JSON | `body.email is required` |

A failure returns `400` and the state isn't served:

```json
{ "error": "invalid_request", "route": "auth.login", "problems": [ { "at": "body.email", "message": "is required" }, { "at": "body.password", "message": "must be at least 8 characters" } ] }
```

Rules that keep it from getting in the way:

- Only what the route documents is checked. A route with no `request` section accepts anything, so v0.1 projects keep working.
- Extra fields are allowed unless the schema says `additionalProperties: false`. Real apps send extra data.
- `X-Mock-State` and `__state` are never validated.
- A state can opt out with `validateRequest: false` (useful for a `validation_error` state that apps trigger on purpose with bad input).
- `start --no-request-validation` turns it off everywhere.
- The log line shows `invalid_request` with the first problem, so the developer sees it without opening the response.

**Generated bodies.** Imports often have schemas without examples. Rather than leaving empty states, MockMechina builds a body from the schema. In Phase 2 this is plain and predictable; Phase 5 makes it realistic with fake data.

| Schema says | Generated value |
| --- | --- |
| `example` or `examples` | That example, always first choice |
| `enum` / `const` | First enum value / the constant |
| `format: email`, `date-time`, `uuid`, `uri` | `user@example.com`, a fixed timestamp, a fixed UUID, `https://example.com` |
| string with `pattern` | A value matching the pattern if simple; otherwise flagged for an example |
| number / integer | `minimum` if set, else 1; respects `maximum` |
| array | `minItems` items, at least 1 |
| object | All required properties; optional ones left out |
| `null` allowed | Not null (the non-null shape is more useful to build screens against) |

Output is the same every run, so generated states can be committed and diffed. Generation stops at 6 levels deep for recursive schemas. Every generated body is validated against its schema; if that fails, lint reports it (the generator has a bug or the schema is contradictory). States created this way are marked `body: generate` in the route file, and `mockmechina state freeze ROUTE STATE` writes the generated body to a file so it can be edited by hand.

### Import and export

The rule for every format: **nothing the user wrote is ever lost.** Imports never overwrite hand-edited states, and exports carry MockMechina-only fields along so a round trip is exact.

**OpenAPI 3.0 and 3.1** (library: `getkin/kin-openapi`)

| OpenAPI | Becomes | Notes |
| --- | --- | --- |
| `operationId` | Route id | Slugged (`listUsers` → `users.list` when it fits the id rules, else kept as `listusers`) |
| No `operationId` | Route id from path and method | Same rules as `mockmechina add` |
| Path and method | `path`, `method` | `{param}` syntax is already the same |
| `summary`, `description` | `summary` | First line of description if no summary |
| `tags[0]` | `group` | Used by the dashboard later |
| Parameters, `requestBody` | `request` |  |
| Each response code | A `responses` entry and one state | `default` becomes a `server_error` state with 500 |
| One `example` | State body file |  |
| Several `examples` | One state per example, named after the example key | `empty`, `full_list` |
| No example | `body: generate` |  |
| `components/schemas` | Files in `schemas/`, one per tag or one `openapi.yaml` file | References rewritten to relative file refs |
| `x-mockmechina-*` | The MockMechina fields they hold (`active`, `owners`, `status`) | Written by our own export |
| Other `x-` fields | Kept on the route as-is | Exported again unchanged |

Everything imported starts as `status: draft`. Unsupported pieces (callbacks before Phase 6, links, security schemes beyond documenting them) are kept as `x-` data and listed in the import summary, never silently dropped.

**Swagger 2.0.** Converted to OpenAPI 3 in memory with the library's converter, then imported the same way. The summary says it was converted.

**Postman Collection v2.1** (own reader; the format is simple JSON)

| Postman | Becomes |
| --- | --- |
| Request | Route |
| Folder | `group` |
| Saved example response | State, named after the example, with its status and body |
| `{{baseUrl}}/users/{{userId}}` | `/users/{userId}`; `:id` style segments too |
| Example bodies | A schema guessed from all examples for that status: fields present in every example are required, mixed types become "one of". Marked as inferred and warned about in lint |

**Re-import (the second import of the same spec).** Matched by route id:

- New operations: added.
- Changed schemas or new response codes: updated, and the summary lists them.
- States you created or edited by hand, `active`, `owners`, `status`: kept.
- Operations gone from the spec: not deleted. Listed as "removed upstream" so a person decides.
- `--dry-run` prints the summary without writing.

**Export**

| Format | Command | What's in it |
| --- | --- | --- |
| OpenAPI 3.1 | `export --format openapi -o openapi.yaml` | Every route, schemas under `components`, each state as a named example on its response, MockMechina fields as `x-mockmechina-*`. Keys sorted so diffs are small. Validated before writing |
| Postman | `export --format postman -o postman/` | A collection with one request per route and each state as a saved example, a folder of ready requests per state with `X-Mock-State` set, and an environment file with `baseUrl = http://localhost:4001` |

**Round-trip guarantee.** For every spec in the test corpus: import, export, import again, and the two imported contracts are identical. This test is what keeps the "nothing lost" rule true as formats grow.

### Docs site, spec corpus and things we need

**`mockmechina docs`.** Two modes:

- `docs --serve`: serves Swagger UI at `http://localhost:4000/__mockmechina/docs` over a live export of the contract, refreshed on every reload. Each state shows up as a named example under its response, so backend sees exactly what frontend is building against.
- `docs -o site/`: writes the same pages as static files for GitHub Pages or any web host.

Swagger UI's files are bundled into the binary (it's Apache-2.0 licensed; its licence ships alongside). No internet needed. This also starts the use of port 4000, which the control API takes over in Phase 8.

**Spec corpus.** A set of real specs in `testdata/specs/` that every import, lint and export change is tested against. Each entry records its source and licence.

| Spec | Why it's in the corpus |
| --- | --- |
| OpenAPI Petstore (3.0 and 3.1 versions) | The standard small example; both dialects |
| Swagger 2.0 Petstore | Conversion path |
| One mid-size public API spec (30–100 operations, permissive licence) | Real-world size, `allOf`, `oneOf`, shared components |
| One Postman collection with saved examples | Postman import and schema guessing |
| Our own `shop` contract, exported | Round trip of MockMechina-only fields |
| A deliberately awkward spec we write (recursive schemas, discriminators, odd names) | Edge cases |

**Things we need for Phase 2**

- [ ] Dependencies: `github.com/santhosh-tekuri/jsonschema/v6`, `github.com/getkin/kin-openapi`
- [ ] A pinned Swagger UI release and a small script to update it
- [ ] The corpus files, with sources and licences noted in `testdata/specs/README.md`
- [ ] A real backend OpenAPI spec from a friendly team for the exit check (or the mid-size public one)
- [ ] A backend developer to read an exported spec and say whether they'd use it as-is
- [ ] Docs: `docs/contracts.md` (schemas and lint), `docs/import-export.md`

### Build order

Schemas and lint come first because import, export and request validation all depend on them. OpenAPI is built before Postman and Swagger because both reuse its pieces.

| # | Task | Needs | Size | Done when | Status |
| --- | --- | --- | --- | --- | --- |
| 1 | Schema registry: load `schemas/`, resolve refs across files, cache compiled schemas | Phase 1 | M | Refs between files resolve; bad refs give file:line errors | To do |
| 2 | Validate state bodies; rewrite errors into contract language, root cause only | 1 | M | Golden messages for type, required, format, enum failures | To do |
| 3 | New lint checks, output formats (text, json, github), `--strict`, `--only` | 2 | M | One fixture and golden output per check and format | To do |
| 4 | Lint on `start` and every reload | 3 | S | Broken body on save keeps the last good version and logs the error | To do |
| 5 | Request validation step, opt-outs, log line | 1 | M | 400 body golden; extra fields allowed; opt-outs work | To do |
| 6 | Body generator from schemas, `body: generate`, `state freeze` | 1 | M | 500 generated bodies per corpus schema all validate; output identical across runs | To do |
| 7 | OpenAPI import (3.0 and 3.1), including 3.0 `nullable` conversion | 6 | L | Petstore and the mid-size spec import and lint clean | To do |
| 8 | OpenAPI export 3.1 with `x-mockmechina-*`, validated before writing | 7 | M | Round trip identical for the whole corpus | To do |
| 9 | Re-import merge with `--dry-run` | 7 | M | Hand-edited states survive a re-import; summary golden | To do |
| 10 | Swagger 2.0 import via conversion | 7 | S | Swagger Petstore imports and lints clean | To do |
| 11 | Postman import with schema guessing; Postman export with per-state requests and environment | 7 | L | Collection imports; export opens in Postman with working state requests | To do |
| 12 | `docs --serve` and `docs -o` with bundled Swagger UI | 8 | S | Docs page shows every route and state offline | To do |
| 13 | Corpus harness in CI; docs pages | 8–12 | S | Corpus round trip runs on every PR | To do |

Tasks 5 and 6 can run in parallel with 3 and 4. Tasks 10 and 11 can run in parallel once 7 is done.

### Tests, exit criteria and risks

**Tests**

| Kind | What it proves |
| --- | --- |
| Lint goldens | Each check gives the exact message, file and line, in all three output formats |
| Error rewriting | Validator output becomes contract language; cascades collapse to the root cause |
| Request validation | Each part (params, query, headers, body) fails correctly; extra fields pass; opt-outs work |
| Generator properties | 500 generated bodies per corpus schema all validate; same input gives same output |
| Import mapping | Each row of the OpenAPI and Postman mapping tables has a fixture and expected route files |
| Round trip | Import → export → import is identical for every corpus spec, including `x-` fields |
| Re-import | Hand-edited states, `active`, `owners` and `status` survive; removed operations are reported, not deleted |
| Fuzzing (nightly) | Importers and the generator never crash on malformed or strange input |

**Exit criteria as automated tests**

- `exit_phase2_roundtrip.txtar`: import the mid-size spec, lint (no errors), export, re-import, compare.
- `exit_phase2_lint_type.txtar`: change a field in a state body from a number to a string; lint fails with file, path in the body, and line of the schema.
- Manual once: import a real team's spec, start the mock, and have the Flutter example (or that team's app) call two of its routes.

**Exit checklist**

- [ ] All 13 build tasks Done
- [ ] Exit scripts green on all three OSes
- [ ] A backend developer has read an exported spec and confirmed it's usable as-is
- [ ] v0.2.0 released; plan doc's Phase 2 items ticked

**Risks**

| Risk | Effect | Mitigation |
| --- | --- | --- |
| OpenAPI edge cases (`allOf` chains, discriminators, recursion) | Imports fail or lose detail | Unknown constructs kept as raw schema and exported unchanged; awkward-spec fixture; depth limit in the generator |
| Request validation rejects legitimate traffic | Teams turn it off and lose the benefit | Only documented parts checked, extra fields allowed, clear 400 body, per-state and global opt-outs |
| Postman schema guessing is wrong | Contract encodes bad assumptions | Always `draft`, always flagged in lint until a person edits the schema |
| Format errors too technical | People ignore lint | Rewriting into contract language, reviewed with someone who hasn't seen JSON Schema |

**Open questions for you**

1. When an imported spec has no `operationId`s, should ids follow our `users.list` style (readable, may differ from backend names) or keep a mechanical form close to the spec?
2. Should `export` refuse on lint errors by default (as planned), or only warn?
3. Is there a real team's spec available for the exit check, and can it be added to the corpus, or does it have to stay private?

Phase 3 (collaboration: diff, breaking changes, verify, proxy) is next.

### Re-plan for the current format (2026-10-08)

The sections above were written for the old layout (one folder per route, `route.yaml`, `$ref: ../../schemas/x.yaml#/User`). Phase 2 is built on the format that shipped: one file per resource, named routes, and the Phase 5 behaviour fields. Where this re-plan differs from the sections above, this re-plan wins.

**Schemas and references**

```yaml
# .mockmachina/schemas/users.yaml
User:
  type: object
  required: [id, name, email]
  properties:
    id: { type: string, pattern: "^u_" }
    name: { type: string, minLength: 1 }
    email: { type: string, format: email }
UserList:
  type: object
  required: [users]
  properties:
    users: { type: array, items: { $ref: User } }
    nextPage: { type: [integer, "null"] }
```

```yaml
# .mockmachina/routes/users.yaml
list:
  route: GET /users
  request:
    query: { page: { type: integer, minimum: 1 } }
  responses:
    200: UserList
    401: Error
  states:
    success: { body: users.json }
    unauthorized: { status: 401, body: { error: session expired } }
```

- **Names, not paths.** Schema names are unique across `schemas/*.yaml`. A route refers to one by name (`200: UserList`), and schemas refer to each other with `$ref: User`. An inline mapping is also allowed anywhere a name is. This is simpler than relative file paths, and OpenAPI's `#/components/schemas/User` maps to it one-to-one.
- **Dialect:** JSON Schema 2020-12, as in OpenAPI 3.1. Formats are enforced.
- **Route fields:** `request: { params, query, headers, body }` (each a schema, or a map of name to schema for params, query and headers) and `responses: { <status> | default: schema }`.
- **State fields:** `body: generate` builds the body from the response schema, and `validateRequest: false` lets a state accept anything.

**Build order**

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | `internal/schema`: load `schemas/*.yaml`, resolve name refs, compile with jsonschema v6, errors with file:line and "did you mean" | Bad refs and unknown keywords fail lint with file:line | Done |
| 2 | Route `request` and `responses`; lint: each state's body matches its status's schema, in contract language, root cause only; status coverage both ways | Golden messages for type, required, format, enum, pattern | Done. A documented status without a state is a warning, not an error |
| 3 | Request validation in the server: params, query (text converted to numbers and booleans per schema), headers, JSON body; 400 `invalid_request` with problems; `validateRequest: false`; `start --no-request-validation`; the log names the first problem | One test per part; extra fields allowed; opt-outs work | Done. An empty body reports `body: is required` |
| 4 | `body: generate`, deterministic from the schema (example, enum, format, min/max, required only); every generated body validated | 500 generated bodies across the corpus all validate; same every run | Done. Generation runs at load; a body that doesn't fit its schema asks for an example |
| 5 | `mockmachina import openapi.yaml` (3.0 and 3.1): routes per resource, schemas, one state per response and example, `x-mockmachina-*` round trip, summary output | Petstore 3.0 and 3.1 and the mid-size spec import and lint clean | Done. Corpus: 5 downloaded specs and one written for MockMachina; all import, write and load clean |
| 6 | Swagger 2.0 import, by converting to the same internal form | Swagger Petstore imports and lints clean | Done, converted in memory |
| 7 | `mockmachina export --format openapi` (3.1): states as named examples, Phase 5 fields as `x-mockmachina-*`, sorted keys | Import → export → import is identical for the corpus | Done. Round trip exact for the corpus; MockMachina fields travel as `x-mockmachina`; exports validated against the OpenAPI 3.1 schema in tests |
| 8 | Re-import merge: keeps hand-edited states, `active`, `owners` and `status`; reports operations removed upstream; `--dry-run` | Merge golden | Done. Edits in place keep comments and formatting |
| 9 | Postman: import with schema guessing (inferred schemas flagged in lint) and export with per-state requests and an environment | Collection imports; export opens in Postman | Done; guessed schemas are marked and warned about |
| 10 | `diff` sees schemas: a removed response field, a changed field type or a new required request field is breaking; a new optional field is safe | Rule table tested | Done |
| 11 | `mockmachina docs`: Swagger UI over a live export (`--serve`) or static files (`-o`) | Page lists every route and state offline | Done; Swagger UI 5.33.1 bundled, `just swagger-ui VERSION` updates it |
| 12 | MCP `get_route` shows schemas; lint `--format json|github`, `--only`; exit tests; docs; corpus README | Exit tests green on all three OSes | Done: `TestExitPhase2_RoundTrip`, `_LintType`, `_RequestValidation`; `lint --format`, `--only RESOURCE`; docs in contracts.md and import-export.md |

**Decided (2026-10-08):** our own OpenAPI 3.0/3.1 and Swagger 2.0 reader on go.yaml.in/yaml/v3, not kin-openapi; Swagger UI bundled into the binary. YAML stays in `internal/config`; a new `internal/schema` compiles and validates with jsonschema v6.

**Exit criteria**

- `TestExitPhase2_RoundTrip`: import the mid-size spec, lint clean, export, import again, compare.
- `TestExitPhase2_LintType`: change a field in a body from a number to a string; lint fails with the file, the path in the body and the schema.
- `TestExitPhase2_RequestValidation`: a request missing a required field gets a 400 naming it.


## Phase 4: AI through MCP (v0.4)

### Goal and scope

People already have an AI assistant: Claude Code, Claude Desktop, Cursor, Copilot, ChatGPT. Phase 4 doesn't add another one. It turns MockMachina into an MCP server, so the assistant a person already uses can read the contract, suggest what's missing and write routes and states. The assistant does the thinking. MockMachina does the reading, the writing and the checking, with the same validation as `add` and `lint`. MockMachina never calls a model and never holds an API key.

```text
person ──asks──▶ their assistant ──MCP tools──▶ mockmachina mcp ──▶ .mockmachina/
                 (reasoning)                     (validation, atomic writes)
```

**In scope**

- `mockmachina mcp`: an MCP server over stdio, for the project it finds from `--dir` or the current folder.
- Read tools: `list_routes`, `get_route`, `lint`, `diff`, `diff_live`.
- Write tools: `add_route`, `add_state`, `set_state`. All writes go through `internal/config`, and are validated and written atomically.
- A `generated` field, so anything an assistant writes is marked until a person reviews it.
- Prompts: ready-made tasks the assistant can offer (suggest missing states, draft from a sample response, explain a diff, check the live API).
- `--read-only`, which leaves out the write tools.
- `--print-config CLIENT`, which prints the setup snippet for each assistant.
- Streamable HTTP (`--http`) for assistants that only connect to remote servers, such as ChatGPT. Built last.
- More `lint` rules that suggest without AI: deterministic gaps every user gets.

**Out of scope**

- MockMachina calling a model itself, or a bring-your-own-API-key mode. Revisit only if someone needs suggestions in CI, where there's no assistant.
- Delete and rename tools. An assistant that removes routes is a bigger risk than one that adds them. People do that in the files.
- MCP resources, sampling and elicitation. Tools and prompts work in every client; the rest is uneven.
- A hosted service.

**Done when** a person connects Claude Code to `mockmachina mcp` with one command, asks "add the error states users.get is missing", approves the writes, and `mockmachina lint` passes with the new states marked `generated: true`.

### Flows

**Set up once.**

```text
$ mockmachina mcp --print-config claude-code
claude mcp add mockmachina -- mockmachina mcp --dir /Users/ada/shop/.mockmachina

$ mockmachina mcp --print-config cursor
{ "mcpServers": { "mockmachina": { "command": "mockmachina", "args": ["mcp", "--dir", "/Users/ada/shop/.mockmachina"] } } }
```

`--print-config` always writes an absolute `--dir`, because some clients (Claude Desktop) start servers from `/`.

**Suggest missing states.**

```text
you:       what states is users.get missing?
assistant: [calls get_route users.get, lint]
           users.get only has "found" (200). Apps also need:
           - not_found (404), when the id doesn't exist
           - unauthorized (401), when the session expired
           - server_error (500)
           Add them?
you:       yes
assistant: [calls add_state ×3, you approve each]
           Added 3 states to routes/users.yaml, marked generated: true.
           Review them, then delete the generated lines.
```

**Draft from a sample response.** Paste a JSON response from the real API, and the assistant calls `add_route` with it as the first state.

**Explain a diff, check the live API.** The assistant calls `diff` or `diff_live` and writes the PR comment or the drift summary in plain language.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P4-1 | Which MCP library? | The official `github.com/modelcontextprotocol/go-sdk`, pinned (v1.8.0 at planning). Only `internal/mcp` imports it (depguard) | Maintained with the spec; typed tool inputs and outputs with generated JSON Schemas. It needs Go 1.25.0, and so do all its dependencies, so our floor holds |
| P4-2 | Does MockMachina call a model? | No. No API keys, no provider clients | The person's assistant is better and already set up. Nothing to keep up to date per provider, no keys to leak |
| P4-3 | Transport | stdio first; streamable HTTP second, on `127.0.0.1` by default. Any other address needs `--token` (or `MOCKMACHINA_MCP_TOKEN`), checked as a bearer token | stdio covers every local client. HTTP is only for clients that can't start a process |
| P4-4 | How do writes happen? | Only through `internal/config` (`AddRoute`, a new `AddState`, `SetActive`). `internal/mcp` never touches files | One set of rules for the CLI and the assistant. A write that would break the contract is refused before anything is written |
| P4-5 | How are AI writes marked? | Routes and states written through MCP get `generated: true`. A new route also gets `status: draft`. `lint` warns until a person deletes the line | Reviewers see what nobody has checked. It's a plain line in the file, so removing it is the review |
| P4-6 | Are writes on by default? | Yes. Clients ask the person before each tool call. `--read-only` leaves the write tools out. Tools carry MCP hints (`readOnlyHint`, `idempotentHint`) so clients can tell them apart | Writing states is the point of the feature. Teams that want suggestions only have a switch |
| P4-7 | What does a bad tool call return? | A tool result with `isError` and the same message the CLI prints, including "did you mean". Not a protocol error | Assistants read tool results and correct themselves. Protocol errors usually stop them |
| P4-8 | How does `diff_live` get auth headers? | From launch flags (`mockmachina mcp --live-header "Authorization: Bearer $TOKEN"`) in the client's config. The tool has no headers input. Safe methods only, with no way to include writes | Tokens stay out of the chat and the model's context. The assistant can't send writes to a real API |
| P4-9 | What goes on stdout? | Only the protocol. Logs go to stderr | One stray line breaks the stdio connection. A test checks this |
| P4-10 | Package layout | `internal/mcp` (server, tools, prompts) imports `config`, `diff`, `live`, `gitfs`, `model`. `cli` imports `mcp`. Archtest records both | Same shape as `server` and `live`: the CLI wires it, the package does the work |

### Tools

Every tool has a typed input and output. The SDK makes the JSON Schemas from the Go structs, and a golden file holds the whole tool list, so any change to names, descriptions or schemas shows up in review.

| Tool | Input | Output | Built on | Hints |
| --- | --- | --- | --- | --- |
| `list_routes` | `resource?` | `[{id, method, path, summary, status, active, states: [{name, status}]}]` | `config.Load` | read-only |
| `get_route` | `id` | The route with its states, bodies, headers, latency, file and line | `config.Load`, `FindRoute` | read-only |
| `lint` | – | `{errors, warnings, problems: [{severity, file, line, message}]}` | The loader's problems | read-only |
| `diff` | `base?`, `head?` | The `diff --format json` object | `gitfs`, `diff.Compare` | read-only |
| `diff_live` | `url`, `params?` | The same object, for the live API | `live.Check` | read-only |
| `add_route` | `method`, `path`, `name?`, `summary?`, `states: [{name, status?, body?, headers?, latency?}]` | `{id, file, line}` | `config.AddRoute`, `AddState` | write |
| `add_state` | `route`, `name`, `status?`, `body?`, `headers?`, `latency?` | `{route, state, file, line}` | `config.AddState` (new) | write |
| `set_state` | `route`, `state` | `{route, previous, current}` | `config.SetActive` | write, idempotent |

`body` is JSON, written into the route file as YAML flow style when it's short and as a block when it isn't. Large bodies (over 4 KB) go to `routes/<resource>/<route>.<state>.json`, the same way people do it by hand.

### Prompts

| Prompt | Arguments | Asks the assistant to |
| --- | --- | --- |
| `suggest_states` | `route?` | Read the route (or all routes) and lint, propose the missing states apps need (errors, empty, slow), explain each, and write them only after the person agrees |
| `draft_from_sample` | `method`, `path`, `sample` | Turn a real response into a route, with an error state alongside it |
| `explain_diff` | `base?` | Run `diff` and write a short PR comment: what breaks, who owns it, what to do |
| `check_live` | `url` | Run `diff_live` and explain the drift, separating "the backend is wrong" from "the contract is out of date" |

The prompt texts live in `internal/mcp/prompts/*.md`, embedded with `embed`, so they can be read and reviewed as text.

### Lint without AI

Some suggestions need no model. They go in `lint`, as warnings, so everyone gets them:

- A list route (`GET` on a collection) with no empty state.
- A route with a path parameter and no 404 state.
- A write route (`POST`, `PUT`, `PATCH`) with no 4xx state.
- `generated: true` still present (P4-5).

`lint` already warns about routes with no error state. These follow the same pattern and wording.

### Build order

| # | Task | Needs | Size | Done when | Status |
| --- | --- | --- | --- | --- | --- |
| 1 | Add the SDK; depguard limits it to `internal/mcp`; archtest entries | – | S | `go` line unchanged, govulncheck clean, binary size change recorded | Done: v1.8.0, binary 13.8 → 16.5 MB |
| 2 | `generated` field at route and state level: loader, JSON Schema, file-format doc, lint warning | – | S | Fixture and golden for the warning; schema test passes | Done |
| 3 | `config.AddState`: insert a state under `states:` keeping the rest of the file byte for byte | – | M | Goldens for flow and block bodies, large bodies to files, duplicate names refused with a suggestion | Done; `AddRoute` also takes states now, for `add_route` |
| 4 | `internal/mcp` server with `list_routes` and `get_route` | 1 | M | In-memory client tests; tool list golden | Done, with `lint` brought forward from 6 |
| 5 | Write tools with `generated` marking and errors as results | 2, 3, 4 | M | Each write tool: success golden, refusal with "did you mean", file unchanged on refusal | Done, plus `generated` shown by `list_routes` and `get_route` |
| 6 | `lint`, `diff`, `diff_live` tools; `--live-header` | 4 | S | Same output as the CLI's JSON formats; `diff_live` never sends a write | Done; `diff` and the CLI share `config.LoadAt` |
| 7 | Prompts | 4 | S | Prompt list golden; each prompt's text renders with its arguments | Done |
| 8 | `mockmachina mcp` command: `--dir`, `--read-only`, stdio | 5, 6, 7 | M | A real client starts the binary and lists tools; nothing but protocol on stdout | Done |
| 9 | `--print-config` for claude-code, claude-desktop, cursor, vscode | 8 | S | Golden per client, absolute `--dir` | Done; uses the binary's full path, since some assistants start servers without your shell's `PATH` |
| 10 | Lint rules without AI | 2 | S | Fixture and golden per rule | Done |
| 11 | Streamable HTTP: `--http`, loopback default, `--token` | 8 | M | Token required off loopback; ChatGPT connects through a tunnel (manual) | Done: `/mcp`, token as a bearer header or `/mcp/<token>`; DNS-rebinding protection off when a token is set, so tunnels work. ChatGPT connection still to check by hand |
| 12 | Exit scripts, `docs/ai.md`, README, CHANGELOG | 8–11 | S | Exit scripts green on all three OSes | Done: `TestExitPhase4_Stdio`, `TestExitPhase4_ReadOnly`, `docs/ai.md` |

Tasks 2, 3 and 10 don't need the SDK and can start first. Task 11 can slip to a later release without blocking v0.4.

### Tests, exit criteria and risks

**Tests**

| Kind | What it proves |
| --- | --- |
| In-memory client | Each tool, called through `mcp.NewInMemoryTransports`, returns the right output or error |
| Tool and prompt goldens | Names, descriptions and schemas change only on purpose |
| Write safety | A refused write leaves every file byte for byte the same; `--read-only` has no write tools |
| Config edits | `AddState` keeps formatting and other routes untouched (goldens) |
| Live safety | `diff_live` sends only `GET`, `HEAD`, `OPTIONS`, whatever the input says |
| stdout | Running `mcp` over a real pipe writes only JSON-RPC to stdout |
| HTTP | Off loopback without a token, nothing is served |

**Exit criteria as automated tests**

- `exit_phase4_stdio` (`TestExitPhase4_Stdio`): a Go test builds the binary, connects with the SDK's command transport, adds a state, and checks that `lint` passes and the state has `generated: true`.
- `exit_phase4_readonly` (`TestExitPhase4_ReadOnly`): with `--read-only`, the tool list has no write tools and the project is unchanged after every call.
- Manual once: Claude Code and one other client connect with `--print-config` output, and the "users.get is missing states" flow works end to end.

**Exit checklist**

- [x] All 12 build tasks Done
- [ ] Exit tests green on all three OSes (green on macOS; Linux and Windows run in CI)
- [ ] Manual check with two clients
- [ ] v0.4.0 released

**Risks**

| Risk | Effect | Mitigation |
| --- | --- | --- |
| The assistant writes plausible but wrong states | Apps test against a made-up API | Marked `generated: true` and `status: draft`; lint warns until reviewed; `diff` shows them in PRs |
| Tokens leak into the chat | Secrets in model logs | Headers only from launch flags (P4-8) |
| SDK changes its API | Rework | Pinned version; only `internal/mcp` imports it |
| A dependency raises the Go floor | CI fails on the `go` line | Checked at planning; task 1 checks again; pin like `x/text` if needed |
| Assistant and person edit the same file at once | One edit lost | Atomic writes, so a file is never half-written; the last write wins. Revisit if it happens in practice |
| A stray log line on stdout | Client disconnects | stdout reserved for the protocol, with a test (P4-9) |
| ChatGPT's remote MCP rules change | HTTP task slips | Built last, checked at build time, not on the v0.4 critical path |

**Open questions for you**

1. Should writes be on by default (as planned, with the client asking each time), or should `--read-only` be the default?
2. Should a leftover `generated: true` be a warning (fails only with `--strict`), or an error that blocks merging?
3. Does v0.4 need ChatGPT, or can the HTTP transport come in a later release?

## Phase 5: Realistic behaviour (v0.5)

### Goal and scope

Until now, a route answers with whichever state is active, the same way every time. Phase 5 makes the mock behave like a real API:
- **Rules:** the state depends on the request. `id u_404` gets a 404, and a missing token gets a 401.
- **Templates:** bodies echo what was asked for and fill in realistic fake data.
- **Timing and faults:** responses arrive with jitter and sometimes fail the way networks do.
- **Memory:** some routes remember what happened, either through variables or a full in-memory CRUD collection.

App teams can then test real flows (log in, add to cart, see the cart) against the mock, not just single screens.

The file format for all of this was frozen in Phase 0 (P0-01, P0-03, P0-04, P0-10, P0-11, P0-18; spec §4.3–4.4). This phase builds what the format already promises, adapted to the single-file-per-resource layout.

**In scope**

- `mode: active | rules | sequential | random`, `rules: [{ when, state }]`, with every selector and matcher in spec §4.4.
- Templates in bodies and headers: `{{ path.id }}`, `{{ query.page }}`, `{{ body.email }}`, `{{ fake.person.name }}`, `{{ now }}`, `{{ uuid }}`. `template: false` turns them off for a state.
- Fake data with no dependency, in locales `en` and `en_NG`, deterministic from `seed`.
- `seed` and `locale` in `config.yaml`, with `--seed` on `start`. The seed is logged, so a run can be replayed.
- `latency: { base, jitter }`.
- `fault: timeout | reset | truncated`, or `{ type, rate, after }`.
- `set:` on a state, which stores variables that rules and templates can read. `call`, the per-route request count.
- `route: CRUD /path` with `crud: { collection, idField }`: an in-memory collection seeded from `data/<collection>.json`.
- Lint for all of the above, the JSON Schema and docs.

**Out of scope**

- Callbacks and webhooks, which go with WebSocket and SSE (Phase 6).
- Body generation from schemas (`body: generate`), which needs Phase 2.
- A reset endpoint, which comes with the control API (Phase 8). Until then, restarting the server or editing a data file resets state.

**Done when** the Flutter example can sign in (a rule on the password), see a list whose names come from `fake.person.name`, add an item to a CRUD cart and see it in the next GET, and get a reset connection from a `fault: reset` state. All of this runs in widget tests with a fixed seed.

### Flows

**A state picked by the request.**

```yaml
get:
  route: GET /users/{id}
  mode: rules
  rules:
    - when: { path.id: u_404 }
      state: not_found
    - when: { header.authorization: { exists: false } }
      state: unauthorized
  states:
    found:
      body: { id: "{{ path.id }}", name: "{{ fake.person.name }}", joined: "{{ fake.date.past }}" }
    not_found: { status: 404, body: { error: user not found } }
    unauthorized: { status: 401 }
```

When no rule matches, the active state is served. An explicit `X-Mock-State` or `?__state=` still wins over everything, so app tests stay in control.

**A flow with memory.**

```yaml
login:
  route: POST /session
  mode: rules
  rules:
    - when: { body.password: { ne: secret } }
      state: wrong_password
  states:
    ok: { set: { signed_in: true }, body: { token: "{{ uuid }}" } }
    wrong_password: { status: 401 }
me:
  route: GET /me
  mode: rules
  rules:
    - when: { var.signed_in: { exists: false } }
      state: signed_out
  states:
    ok: { body: { name: "{{ fake.person.name }}" } }
    signed_out: { status: 401 }
```

**A full collection.**

```yaml
items:
  route: CRUD /cart/items
  crud: { collection: cart_items }
  states:
    ok: {}
    down: { status: 503, body: { error: unavailable } }
```

| Request | Does |
| --- | --- |
| `GET /cart/items` | The list |
| `GET /cart/items/{id}` | One item, or 404 |
| `POST /cart/items` | Adds the item, gives it an `id` if it has none, and returns it with 201 |
| `PUT` / `PATCH /cart/items/{id}` | Replaces it, or merges the fields given |
| `DELETE /cart/items/{id}` | Removes it and returns 204 |

The collection starts from `data/cart_items.json` (a JSON array) when there is one. A state with no fields means "behave as CRUD"; any other state, chosen by header, rule or `active`, answers as usual. So `X-Mock-State: down` still tests the error screen.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P5-1 | Template syntax | `{{ selector }}` using the rule selectors (`path.id`, `query.page`, `header.x`, `body.a.b`, `var.x`, `call`), plus generators (`fake.*`, `uuid`, `now`, `now.unix`, `random.int 1 100`). No logic or loops | One vocabulary for rules and templates. Small enough to parse by hand and give file:line errors for. Logic belongs in rules and states |
| P5-2 | Where templates run | Only inside JSON string values and header values, never on raw bytes. A string that is exactly one `{{ }}` that yields a number or bool becomes that type | Escaping can't be got wrong, so no broken JSON. `"{{ random.int 1 5 }}"` can still be a number |
| P5-3 | Fake data source | Built-in word lists (names, emails, phones, cities, companies, words, dates) for `en` and `en_NG`. No dependency | A few hundred lines of data. Deterministic per seed, with no large dependency and no license review |
| P5-4 | Determinism | `internal/seed`: PCG from `math/rand/v2`, seeded from `seed` (0 = random, logged). Each request derives its own stream from the seed, the route and that route's call number | Same seed, same requests, same answers, even when requests run concurrently |
| P5-5 | `sequential` and `random` modes | `sequential` serves the states in order and stays on the last. `random` picks one from the seeded stream | Matches how people test retries ("fail twice, then succeed") and chaos |
| P5-6 | Precedence | Explicit state (header, query) > mode (rules, sequential, random) > `active` | Tests must always be able to force a state |
| P5-7 | Faults over HTTP | `timeout`: hold the request without answering until the client gives up (the client's deadline, or 5 minutes at most). `reset`: hijack the connection and close it with SO_LINGER 0, so the client sees a reset. `truncated`: announce the full Content-Length, send half the body, then close | These are the three failures apps most often handle badly. `rate` is a 0–1 probability from the seeded stream; `after` delays the fault |
| P5-8 | Variables and call counts | Kept in memory per server, shared by all routes. Route reloads keep them; restarting clears them | Flows survive editing a file mid-test. Phase 8's control API adds a reset |
| P5-9 | CRUD storage | In memory, seeded from `data/<collection>.json`. Edits to that file reset the collection. Ids: `idField` (default `id`); a missing id becomes a random `uuid` string | Predictable, and needs no database. Editing the file is the reset button until Phase 8 |
| P5-10 | `proxy` in `config.yaml` | Stays the plain URL string Phase 3 shipped, not the spec's `{ target, enabled }` | It already shipped, and a URL alone is simpler. Recorded here as a deliberate change from the spec |

### Lint

New errors, each with file and line:
- a rule's `state` that doesn't exist, with "did you mean";
- `mode: rules` without `rules`, or `rules` with another mode (rules alone imply `mode: rules`);
- an unknown selector scope or matcher;
- an operator mapping with more than one operator;
- an invalid regex in `matches`;
- a `path.x` that isn't a parameter of the route;
- a template that doesn't parse, or names an unknown generator;
- an unknown fault type, or a `rate` outside (0, 1];
- `seed` or `locale` out of range;
- a CRUD route without `crud`;
- `crud.collection` naming a data file that isn't a JSON array.

New warning: a rule that can never match because an earlier rule with the same `when` catches it first.

### Build order

Vertical slices. Each one ships working on its own.

| # | Task | Needs | Size | Done when | Status |
| --- | --- | --- | --- | --- | --- |
| 1 | `internal/seed`; `seed`, `locale` in config; `--seed`; seed logged at start | – | S | Same seed gives the same stream; seed 0 logs the one it picked | Done |
| 2 | Rules: loader for `mode`, `rules`, `when` (selectors, matchers, regex compiled at load); lint | – | M | Every selector and matcher has a load test and a problem test | Done. Change: `rules` without `mode` implies `mode: rules` instead of being an error |
| 3 | Rules in the server: request facts (path, query, header, cookie, JSON body), precedence, log shows `(rule 2)` | 2 | M | Table test over every matcher; explicit state beats rules | Done: `internal/match` (fuzzed), call counts kept across reloads, log shows `(rule N)` |
| 4 | `sequential` and `random` modes; `call` | 1, 3 | S | Order and seeded picks are deterministic | Done |
| 5 | Templates: parser, `{{ }}` in JSON strings and headers, typed single expressions, request selectors, `uuid`, `now`, `random.int`; `template: false` | 1 | M | Golden bodies; broken templates fail lint with file:line | Done |
| 6 | Fake data: `fake.*` generators, `en` and `en_NG` | 1, 5 | M | Every generator is deterministic per seed; lint lists the generators | Done |
| 7 | `latency: { base, jitter }` | 1 | S | Seeded jitter stays within base ± jitter (synctest) | Done |
| 8 | Faults: `timeout`, `reset`, `truncated`, `rate`, `after` | 1 | M | A real client sees a reset, a cut body and a timeout; rate ≈ p over 10,000 seeded requests | Done |
| 9 | `set` and `var`; variables shared and kept across reloads | 3, 5 | S | Login → me flow test | Done |
| 10 | CRUD: `route: CRUD`, collection from `data/`, ids, all five operations, states still win | 5 | L | Table test for every operation; data file edit resets it | Done; `crud` is optional (collection from the path, id field `id`) |
| 11 | MCP tools and `get_route` show modes, rules and faults; `diff` reports rule and mode changes | 2–10 | S | Goldens updated | Done |
| 12 | Exit tests, Flutter example flow, docs (`docs/behaviour.md`), schema, changelog | all | M | Exit criteria pass on three OSes | Done: `TestExitPhase5_Flow` (golden transcript, seed 42), `TestExitPhase5_Faults`, Flutter sign-in, cart and checkout tests, docs in file-format.md |

Tasks 2–4 can start without 1 if `random` waits. Tasks 7 and 8 are independent of rules and templates.

### Tests, exit criteria and risks

**Tests**

| Kind | What it proves |
| --- | --- |
| Matcher table | Every matcher against strings, numbers, missing values and bad types |
| Precedence | Header > query > rules or mode > active, for every mode |
| Template goldens | Request echo, typed values, escaping of quotes and newlines, `template: false` |
| Determinism | Same seed and same requests give the same bodies, concurrently too (`-race`) |
| Fault behaviour | Real `net/http` clients see `ECONNRESET`, `unexpected EOF` and a deadline |
| CRUD table | Each operation on an empty, a seeded and a missing item; ids; PATCH merges; 404s |
| Fuzzing | The template parser and rule matcher never panic on any input |

**Exit criteria as automated tests**

- `TestExitPhase5_Flow`: sign in with a wrong password (401), then the right one, then `GET /me` (200 with a fake name); add to a CRUD cart and list it, with seed 42 and golden bodies.
- `TestExitPhase5_Faults`: a `reset` state gives the client a connection reset, and a `truncated` state gives an unexpected EOF.
- The Flutter example's widget tests cover sign-in and the cart.

**Risks**

| Risk | Effect | Mitigation |
| --- | --- | --- |
| Templates grow into a language | Hard to read and lint | No logic in templates (P5-1); behaviour lives in rules and states |
| Faults behave differently per OS | Flaky tests on Windows | Exit tests check the client-side error class, not the message |
| Randomness makes tests flaky | Teams stop trusting the mock | Seeded everywhere (P5-4); seed logged; `--seed` to replay |
| CRUD state confuses a team sharing one mock | "Who deleted my item?" | Documented as per-server; data file edit resets it; Phase 8 adds a reset endpoint |
| Rules slow every request | Latency | Matchers compiled at load; request body read once, at most 1 MiB, only when a rule or template uses `body.*` |

**Answered (2026-10-07):** template syntax uses rule selectors (P5-1); fake data comes from built-in `en` and `en_NG` lists (P5-3); CRUD data stays in memory (P5-9).

## Phase 6: WebSocket and server-sent events (v0.6)

### Goal and scope

Apps with live features (chat, order tracking, notifications) can build against the mock: connect, get a welcome, receive pushed updates, have their messages answered, and see the connection drop. gRPC, webhooks and GraphQL wait for a later pass.

**In scope**

- `route: WS /path` and `route: SSE /path`, with path parameters, rules on connect, and every way of choosing a state that HTTP routes have (`X-Mock-State`, `?__state=`, rules, `active`, modes).
- Stream fields on a state, written as event blocks:
  - `send`: messages sent as soon as the client connects, in order;
  - `reply` (WebSocket only): a list of `{ when, send }`; when a client message matches, the mock answers;
  - `every` with `push`: messages sent on a timer, cycling through the list;
  - `close: { after, code, reason }` ends the stream; `close: { after, drop: true }` cuts the connection with no close frame.
- A message is inline YAML (sent as JSON) or a string (sent as text). Templates work in messages, plus `{{ message.x }}` in replies.
- `status` 400 or more refuses the connection with that HTTP response, so apps can test an expired token. `latency` and `fault` apply before the connection opens.
- `lint` checks every field, message templates, `when` selectors (`message.type`), and pairs `every` with `push`.
- The log line, terminal screen and request report show stream connections.
- Docs: a section in the file format, and the storefront example gets a chat room and live order tracking.

**Out of scope**

- SSE event names and ids, binary WebSocket frames, subprotocols.
- Checking messages against schemas, AsyncAPI import and export (export skips stream routes with a note), `diff` of stream fields.
- gRPC, webhooks and GraphQL.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P6-1 | How a state describes a stream | Event blocks (`send`, `reply`, `every` + `push`, `close`), chosen on 2026-10-13 | Short, covers chat, live updates, pings and drops, and each field can be linted |
| P6-2 | WebSocket library | `github.com/coder/websocket` v1.8.x | Context-aware, small, no dependencies, Go 1.23 floor |
| P6-3 | Routing | WS and SSE routes are served on `GET path`, so they can't share a path with a GET route | One handler per pattern, as the router needs |
| P6-4 | Origins | WebSocket accepts any origin unless `--no-cors` | Matches the CORS default for HTTP routes |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | Model and loader: WS and SSE methods, stream fields, `message` selector, lint checks, route schema | One fixture and golden problem per check | Done |
| 2 | SSE serving: state choice, send, every/push, close, refusal | A real HTTP client reads the expected events | Done |
| 3 | WebSocket serving: same plus reply and drop | A real WebSocket client sees welcome, reply, push and close codes | Done; tests run under -race |
| 4 | Log line, terminal screen, export note | Connections show in `start` and `tui` | Done: the log shows WS/SSE with 101 or 200; export and Postman leave stream routes out with a note |
| 5 | Docs and the storefront example | Example lints clean; a test drives its chat and tracking | Done: file-format section (its example is loaded by the doc test), storefront `live.yaml`, README, changelog |
| 6 | Webhooks: `webhooks` on a state (url, method, after, headers, body, retries), sent after the response, logged per attempt | A real receiver gets the body with the response's id; retries stop at the first 2xx | Done |
| 7 | GraphQL: `GRAPHQL` routes with `operation`, dispatch by operation name over POST and GET, variables through `body.variables`, unknown operations as GraphQL errors | Operations dispatch from operationName and from query text; rules on variables pick states | Done |
| 8 | gRPC: protos compiled with protocompile, `GRPC` routes for unary and server-streaming methods, `grpc`/`message` status, `x-mock-state` metadata, reflection, its own port with live reload | A real gRPC client gets bodies, statuses and a stream; `start` serves it and a saved change reaches it | Done. Client streaming and TLS for gRPC are left out |

## Phase 7: Packaging and a terminal UI (v0.7)

### Goal and scope

People get MockMachina without a Go toolchain, run it where they already run things (a container, a phone that needs HTTPS), and control it from one screen. After this phase:
- a release is a git tag that builds everything;
- Docker users have an image;
- iOS and Android apps can talk to the mock over trusted HTTPS;
- the terminal shows routes, states and requests live, and switches states with a key.

**In scope**

- **Releases:** a GitHub Actions workflow on `mock_machina/v*` tags, built with GoReleaser:
  - binaries for macOS, Linux and Windows on amd64 and arm64;
  - checksums and an SBOM;
  - the version stamped into `--version`;
  - an install script for macOS and Linux.
- **Docker:** a multi-arch image on `ghcr.io/demola234/mockmachina`. It's static and non-root, serves `/mock/.mockmachina` on `0.0.0.0:4001`, and polls for changes, since file events don't cross bind mounts.
- **HTTPS:** `start --https` serves TLS with a certificate from a local CA that MockMachina creates once. The certificate is valid for `localhost`, `127.0.0.1`, the machine's LAN addresses and the emulator aliases. `mockmachina cert` prints or installs the CA, with steps for iOS, Android and desktop. `--tls-cert` and `--tls-key` use your own certificate instead.
- **Terminal UI:** a full-screen view of the running mock. Details below.
- Docs: install, Docker and HTTPS pages; the mobile setup page gains HTTPS.

**Out of scope**

- **Package-manager publishing beyond what's chosen below:** each channel needs its own repository or account.
- **Signing binaries for macOS and Windows:** needs paid certificates. Revisit when there are users.
- **Editing routes in the UI:** states are switched, not edited. Editing stays in files, the editor and MCP.

**Done when:**
- a tag on a fork produces binaries, checksums and an image;
- `docker run -v $PWD/.mockmachina:/mock/.mockmachina -p 4001:4001 ghcr.io/demola234/mockmachina` serves the example project;
- the Flutter example passes over HTTPS on the iOS Simulator after `mockmachina cert --install`;
- the UI switches a state, and the next request gets it.

### The terminal UI

```text
┌ mockmachina · shop · http://127.0.0.1:4001 · seed 42 ───────────────────────┐
│ Routes                         │ Requests                                    │
│ ▸ users.list  GET /users       │ 12:01:03  GET  /users        200  success   │
│     ● success  200             │ 12:01:05  GET  /users/u_404  404  rule 1    │
│     ○ empty    200             │ 12:01:09  POST /session      400  invalid   │
│     ○ unauthorized 401         │                                              │
│   users.get   GET /users/{id}  │                                              │
│   session.create POST /session │                                              │
├────────────────────────────────┴────────────────────────────────────────────┤
│ ↑↓ move · enter set default state · / filter · r reload · l lint · q quit   │
└──────────────────────────────────────────────────────────────────────────────┘
```

| Part | Does |
| --- | --- |
| Routes | Every route, with its states. The active state is marked. `enter` makes the selected state the default, through `state set`, so the file changes as it does from the CLI |
| Requests | The live log, newest last. Selecting a request shows its status, state, rule, latency and the first lines of the body |
| Header | Project, address, seed and proxy target |
| Problems | Reload errors and lint warnings appear in a bar; `l` lists them |

It's the same server as `start`, with the same flags. Only the screen differs.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P7-1 | UI library | Bubble Tea v2, pinned to 2.0.9, the last release on Go 1.25 (2.0.10 needs Go 1.26). Lip Gloss is already in through Fang | Charm's stack is what Fang uses. Pinned, as `x/text` was, so the Go floor holds |
| P7-2 | UI architecture | `internal/tui` gets the project, a request stream and a `SetActive` function. It doesn't know about HTTP. Its tests drive the model with messages and compare rendered frames to goldens | Testable without a terminal; the server stays unaware of the UI |
| P7-3 | Release tooling | A small tested tool in the module (`tools/release`, logic in `internal/release`): cross-compile, archive, checksums, Homebrew formula, Scoop manifest, release notes from the changelog. The workflow uploads to the `mock_machina/vX.Y.Z` release | GoReleaser's open-source edition can't use monorepo tag prefixes (a Pro feature) and would create plain `vX.Y.Z` tags that collide with other projects in the repository |
| P7-4 | Local CA | Created on first `--https`, stored in the user config folder (`os.UserConfigDir()/mockmachina/ca`), ECDSA P-256, 10 years for the CA and 397 days for leaf certificates (the browser limit). Leaf certificates are made per start for the current addresses | Same approach as mkcert. Nothing secret lives in the repository |
| P7-5 | HTTPS and HTTP together | `--https` serves TLS only, on the same port. Mobile config switches the scheme | Two ports confuse people more than they help |
| P7-6 | Docker defaults | The image sets the host to `0.0.0.0`, the directory to `/mock/.mockmachina` and polling at 500 ms. Runs as UID 65532 (distroless nonroot) | Works with `-v` and `-p` and nothing else |

**Answered (2026-10-08):** `mockmachina tui` as its own command (P7-UI); `--https` with a local CA plus `--tls-cert/--tls-key`; publish to GitHub Releases, ghcr.io, a Homebrew tap (`demola234/homebrew-tap`) and a Scoop bucket (`demola234/scoop-bucket`). The tap and bucket steps run only when their token secrets are set.

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | `internal/release`: cross-compile, archives, checksums, formula and manifest rendering, notes from the changelog; `tools/release`; `just release-dry` | A dry run builds 6 archives, checksums, formula and manifest locally | Done; own tool because GoReleaser OSS has no monorepo tag prefixes; archives are reproducible |
| 2 | Release workflow on `mock_machina/v*` tags, with SBOM; install script | Workflow lints with actionlint; install script tested against a local archive | Done; install script tested against an httptest server, refuses a checksum mismatch |
| 3 | Dockerfile (multi-stage, distroless static, non-root) and image publishing in the release workflow | `docker run` on the example serves `/users` | Done; built and run under Colima (arm64, 29.8 MB, UID 65532): serves the storefront example, `state set` in the container and edits on the host apply live, `lint` runs read-only. Multi-arch push is checked on the first release |
| 4 | `internal/certs`: local CA, leaf certificates, storage, tests | Leaf verifies against the CA for every requested name | Done |
| 5 | `start --https`, `--tls-cert/--tls-key`, `mockmachina cert` (print, `--install`) | An HTTPS client trusting the CA gets `/users` | Done; `runStart` split into `openSession` and `session.run` so the UI can reuse it |
| 6 | `internal/tui` model: routes pane, states, requests pane, keys | Frame goldens for each view; key handling tests | Done. Styled with Lip Gloss (light and dark palettes from the terminal background) and animated from one clock: breathing live dot, request-rate sparkline, new requests flash and fade, spinner then ✓ toast on a state switch, pop on the new active state, blinking filter cursor. Ticks every 50 ms while something moves, 200 ms otherwise. Layout goldens are ANSI-stripped; one colored golden locks the look. Request details show method, path, status, route:state and note (latency and body would need the server to report them) |
| 7 | Wire the UI into the server: request stream, state switching, reload and problems | Switching a state in the UI changes the next response (test) | Done: `mockmachina tui` shares start's flags and session; Enter calls `config.SetActive`, reloads and problems stream to the screen; end-to-end test switches a state through the keyboard and checks the next response. Later: `start` opens the screen in a terminal (`--plain` for log lines), a welcome card, and a command launcher for bare `mockmachina` |
| 8 | Docs: install, Docker, HTTPS; mobile setup over HTTPS; changelog | Pages exist and examples run | Done: docs/install.md (Homebrew, Scoop, script, Go, Docker and Compose), docs/https.md (local CA, every device, Flutter on Android, Docker, removal, troubleshooting), HTTPS in mobile setup, quickstart, README, changelog |

## Phase 8: Control API and live events (v0.8)

### Goal and scope

Tests, scripts and (later) the dashboard drive a running mock over HTTP: see its routes, switch a route's state, put everything back to how it started, and watch requests as they happen. A Flutter integration test can flip `users.list` to `empty` before a step and reset afterwards, with no file edits and no restart.

**In scope**

- The API lives on the mock's own port under `/__mockmachina/`:
  - `GET /__mockmachina/routes` and `GET /__mockmachina/routes/{id}`: every route with its method, path, mode, active state, state names and any runtime pin;
  - `PUT /__mockmachina/routes/{id}/state` with `{"state": "empty"}`: pins the route to that state until reset or restart; `"persist": true` writes it to the routes file like `state set` instead;
  - `DELETE /__mockmachina/routes/{id}/state`: removes the pin;
  - `POST /__mockmachina/reset`: clears pins, call counts, variables and CRUD collections;
  - `GET /__mockmachina/events`: server-sent events, one `request` event per request the mock answers (HTTP, streams, GraphQL, gRPC, webhooks).
- Errors are JSON with a hint, like the mock's own: an unknown route or state names the closest match.
- Access: requests from this machine need nothing. Requests from other machines need `Authorization: Bearer <token>`; the token comes from `MOCKMACHINA_CONTROL_TOKEN`, or `start` makes one and prints it when `--host` isn't a loopback address. Requests carrying a browser `Origin` from another site are refused.
- A route path under `/__mockmachina/` is a load error.
- Docs: `docs/control-api.md`, and a snippet for Flutter integration tests.

**Out of scope**

- The dashboard (Phase 9), editing routes or bodies over the API, CORS for the control API, gRPC endpoints for control.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P8-1 | Where the API lives | Same port, under `/__mockmachina/`, chosen on 2026-10-14 | Nothing new to open, map in Docker or forward to a phone |
| P8-2 | What a state switch does | Runtime pin by default; `persist: true` writes the file, chosen on 2026-10-14 | Test suites switch states often and shouldn't touch files or git status. This departs from Phase 1's "state set writes a file" rule on purpose; `persist` keeps that path for the dashboard |
| P8-3 | Protection | Loopback is open; other machines need a bearer token, chosen on 2026-10-14 | Same model as `mcp --http`; `--host 0.0.0.0` on café Wi-Fi shouldn't let anyone flip states |
| P8-4 | Where pins live | In the server's memory with call counts and variables | Pins survive hot reloads, and reset clears everything in one place |
| P8-5 | Pin precedence | `X-Mock-State` and `?__state=` win over a pin; a pin wins over rules, modes and `active` | A single request can still ask for a state; the pin is the new default |
| P8-6 | Slow event listeners | Each listener has a buffer of 64; when it's full, events for that listener are dropped | Publishing never waits on a listener, as Phase 1 requires |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | Pins and reset in server memory; `control` reason | A pinned route answers with its pin, a header still wins, reset restarts sequences and clears pins | Done |
| 2 | Reserved prefix in the loader | A route under `/__mockmachina/` is a problem with file:line | Done |
| 3 | `control` package: routes, pin, unpin, persist, reset, JSON errors with hints | One test per endpoint and error | Done |
| 4 | Events hub and SSE endpoint | A subscriber reads a request event; a full listener never blocks publishing | Done |
| 5 | Access: loopback, token, origin | Tests for each case | Done |
| 6 | Wire into `start` and `tui`: mount, token note, reload swaps the project, events close on shutdown | `start` serves the API and a pin changes the next response | Done; the pin survives a reload and the event stream ends on Ctrl+C |
| 7 | Docs and changelog | `docs/control-api.md` with curl and Flutter examples | Done |

## Phase 9: Web dashboard (v0.9)

### Goal and scope

Someone running a mock opens `http://localhost:4001/__mockmachina/ui/` in a browser and manages it there. They see every route and its states, switch states, apply a scenario, look at the CRUD data, see which states the app has reached, and watch requests arrive live. The page is part of the binary and needs no install, no build step and no network.

The design follows the dashboard mockup the user shared, saved as [MockMechina Dashboard.html](MockMechina%20Dashboard.html):
- a dark and light theme;
- a sidebar with sections and counts;
- a top bar with the ports and connection status;
- a route list next to a detail pane;
- a ⌘K palette.

The mockup also shows team, review, cloud and billing views. Those need accounts or a hosted service, so they stay out of this phase.

The server renders the HTML with `html/template`, and htmx swaps the pieces into the page. The page's behaviour lives in Go handlers and templates, so it changes and is tested like the rest of the code. Every action reuses the operations behind the control API, and each new operation gets a JSON endpoint as well, so tests and scripts can do whatever the page does.

**In scope**

- **Shell.** Sidebar, top bar, theme toggle, keyboard shortcuts, and a ⌘K palette that jumps to a route or a view.
  - The sidebar has Overview, Routes, Traffic, Data, Scenarios and Coverage, with their counts, and the route groups as filters.
  - The top bar shows the HTTP and gRPC ports, the proxy target when there is one, and whether the page is connected.
- **Overview.**
  - Cards: routes, requests this session, errors this session, coverage.
  - The pinned routes and the last applied scenario.
  - The newest requests.
  - It shows only what a running mock knows: no greetings, team, review or staging cards.
- **Routes.**
  - A list grouped by `group`, with a filter box and protocol tabs (HTTP, WebSocket, SSE, gRPC). Each row shows the method, path and the state being served.
  - A read-only detail pane. Clicking a state chip pins that state, and "Make default" saves it to the routes file. Below the chips it shows:
    - the response: status, latency, fault, headers and the raw body template;
    - the rules and webhooks;
    - a preview of the rendered body with a fixed seed;
    - a "Try it" curl command with a copy button;
    - the precedence note (`X-Mock-State`, `?__state=`).
- **Traffic.** The live request log:
  - each row shows time, method, path, state and reason, status or gRPC code, and duration;
  - filters for all, errors, proxied and webhooks;
  - pause, and clear;
  - clicking a row opens its route.
- **Data.**
  - The CRUD collections with their item counts.
  - The selected collection as a table, with its endpoints and where it was seeded from.
  - Deleting an item, and resetting data and counters.
- **Scenarios.**
  - A new file type, `.mockmachina/scenarios/<name>.yaml`. Each file names a set of route states.
  - Cards for each scenario, with an Apply button.
  - A copyable `X-Mock-Scenario` header example.
- **Coverage.**
  - Which states of each route the mock has served this session, with the overall percentage.
  - States never reached are marked, so the person knows which screens to try next.
- **Hot reloads.** The page refreshes the routes, data and scenarios when the project reloads.
- **Connection.** The page shows when the mock stops and reconnects when it comes back.
- **Other machines.** A token login (P9-8).
- **Startup.** `start` and the TUI print the dashboard URL.
- **Docs.**
  - A dashboard section, and `docs/scenarios.md`.
  - Scenario files in `docs/file-format.md` and the JSON schemas.
  - The README and the changelog.

**Out of scope**

- **Editing in the browser.** No editing of routes, states, bodies, collections or quantities. "Make default" is the one write.
- **Mockup views that need accounts, a hosted service or features that don't exist yet:**
  - Review, Feature specs, Import / Export, People and teams, Billing, Settings;
  - Environments, Deploy to cloud, Simulators;
  - the Network throttle, New route, AI drafts;
  - "Save current states" as a scenario, and "Record real responses".
- **Hosted access.** A hosted MockMachina site that controls local mocks.
- **Bodies in the log.** Request and response bodies; events don't carry them.

### Endpoints

All pass the same access check as the Phase 8 control API.

**New JSON endpoints under `/__mockmachina/`**

| Request | Returns |
| --- | --- |
| `GET requests` | The newest requests, up to 500, newest first; also the session counts |
| `GET coverage` | For each route, the states served this session and the states not yet served |
| `GET collections` | Each CRUD collection with its item count and seed file |
| `GET collections/{name}` | The collection's items |
| `DELETE collections/{name}/{id}` | Removes one item |
| `GET scenarios` | Each scenario with its title, description and states |
| `POST scenarios/{name}/apply` | Applies the scenario (P9-15) |

**Dashboard under `/__mockmachina/ui/`**

| Request | Returns |
| --- | --- |
| `GET ui/` | Overview |
| `GET ui/routes`, `GET ui/routes/{id}` | The routes view, with the detail pane open for `{id}`; htmx asks for just the list or the pane |
| `GET ui/routes?q=&protocol=` | The filtered route list |
| `POST ui/routes/{id}/pin`, `.../unpin`, `.../default` | The updated detail pane and list row |
| `GET ui/routes/{id}/preview?state=` | The rendered body for that state |
| `GET ui/traffic?filter=` | The traffic view, with history rendered from `GET requests` |
| `GET ui/data`, `GET ui/data/{name}` | The data view |
| `POST ui/data/{name}/{id}/delete` | The updated table |
| `GET ui/scenarios`, `POST ui/scenarios/{name}/apply` | The scenarios view |
| `GET ui/coverage` | The coverage view |
| `POST ui/reset` | The current view, re-rendered |
| `GET ui/events?filter=` | Server-sent events: `request` with a rendered log row, and `reload` with `data: {}` |
| `GET ui/palette?q=` | Matching routes and views for ⌘K |
| `GET ui/static/{file}` | `htmx.min.js`, `sse.js`, `style.css`, `app.js` |
| `POST ui/login` (form: `token`) | Sets the session cookie and redirects to `ui/` |

### Scenario files

```yaml
# .mockmachina/scenarios/checkout-fails.yaml
title: Checkout fails
description: Card declined at payment; orders and profile still load.
states:
  payments.create: declined
  me.get: success
  orders.list: success
```

- The scenario's name is its file name.
- The loader checks every route id and state name, and an unknown one is a problem with file:line and the closest match, like every other reference.
- A scenario file is optional and additive, so existing projects don't change.

### Flows

1. The person runs `mockmachina start`, and the startup notes include `dashboard on http://localhost:4001/__mockmachina/ui/`.
2. Overview shows 15 routes, 0 requests and 0% coverage.
3. In Routes, they open `users.list` and click the `empty` chip. The route is pinned to `empty`, and the list row shows `empty`.
4. Their app calls `/users`. Traffic shows `GET /users empty · control 200 3 ms`, and Coverage marks `users.list/empty` as served.
5. In Scenarios, they apply "Checkout fails". Every pin is replaced by the scenario's states, and Overview names the scenario.
6. They edit `users.yaml`. The page re-renders the routes, and the pins stay.
7. Reset clears pins, the scenario, coverage, counts, variables and collections.
8. They press Ctrl+C. The page shows "disconnected" and reconnects when the mock is back.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P9-1 | Where the dashboard runs | Served by the mock at `/__mockmachina/ui/`, chosen on 2026-10-14 | Works offline and ships in the same binary. Same origin, so the Phase 8 origin check holds with no CORS |
| P9-2 | Front-end stack | Server-rendered `html/template` with htmx and its SSE extension, chosen on 2026-10-14 | Changes to the page are Go and template changes, tested in Go. No framework, no Node and no build step |
| P9-3 | Getting htmx | One pinned htmx 2.x release and the matching SSE extension, saved under `internal/control/ui/static/`. The playbook records the version and SHA-256. Pinned on 2026-10-15: `htmx.org@2.0.7` `htmx.min.js` sha256 `60231ae6ba9db3825eb15a261122d5f55921c4d53b66bf637dc18b4ee27c79f9`, and `htmx-ext-sse@2.2.3` `sse.min.js` sha256 `204a17ec2bf490b7df592f55ebe547e44b099fb53c88b442d0bced0e10327e12`; both match on jsDelivr and unpkg, and `TestUI_Static` checks them | No CDN at runtime, so it works offline. Upgrading is a deliberate change |
| P9-4 | Where the UI code lives | In `internal/control`, next to the JSON API, with `ui.go` and `ui/` for the templates and static files | One access check, one set of operations and one events hub, so the API and the page can't drift apart |
| P9-5 | Page security | Every UI response sends `Content-Security-Policy: default-src 'self'`. htmx runs with `allowEval: false` and `includeIndicatorStyles: false`, and `hx-on` is not used | A route name, path or body from a project file can never run as script. `html/template` escapes everything it writes |
| P9-6 | Forged requests | UI `POST`s also need the `HX-Request: true` header that htmx sends | Another site can't add a custom header without a CORS preflight, which the mock refuses |
| P9-7 | DNS rebinding | A loopback request without a token must also have a loopback `Host` (`localhost`, `127.0.0.1`, `[::1]`). This applies to the control API too | Today a site that resolves its own name to 127.0.0.1 passes the origin check, because its `Origin` matches its `Host` |
| P9-8 | Other machines | `ui/login` takes the control token and sets an `HttpOnly`, `SameSite=Strict` cookie scoped to `/__mockmachina/ui/`. The access check accepts it for UI paths | `EventSource` sends cookies but not headers. Same token as the API, and page script can't read it |
| P9-9 | Scope from the mockup | Overview, Routes, Traffic, Data, Scenarios and Coverage, chosen on 2026-10-14 | These work against a running mock. Team, review and cloud views need accounts or a service |
| P9-10 | Editing | Read-only, apart from pinning, "Make default", deleting a collection item, applying a scenario and reset, chosen on 2026-10-14 | Editing YAML from a form needs edits that keep comments and layout. That's a phase of its own |
| P9-11 | Scenario precedence | `X-Mock-State`, then `?__state=`, then `X-Mock-Scenario`, then pins, then rules, modes and `active` | A single request can still ask for one state. The header applies a scenario to one request without touching the server |
| P9-12 | What Apply does | It clears every pin, then pins each route the scenario names, and remembers the scenario's name until reset | A scenario is a whole-app situation, so leftover pins from before would mix two situations. It reuses pins, so reset and the precedence rules need nothing new |
| P9-13 | Request history | The API keeps the newest 500 requests in a ring buffer: O(1) to add one, O(n) to list them. Request and error counts are kept until reset | Traffic and Overview render history on load instead of starting empty. The memory used has a fixed cap |
| P9-14 | Coverage | A set of (route, state) pairs the mock served this session, kept in server memory and cleared by reset. The percentage is pairs served ÷ all pairs | It answers "which screens haven't we seen yet?" It counts states the mock served, not code that ran |
| P9-15 | Duration | `server.Request` gets the time from receiving the request to writing the response, using the clock package | Traffic shows it, and it shows when latency or faults are in play |
| P9-16 | Reloads | The hub sends a `reload` event when `Swap` runs, on both streams | The page learns about new routes and scenarios without polling |
| P9-17 | Own JS | One small `app.js`: the ⌘K palette's keys, shortcuts, the theme toggle, pausing the log, capping it at 500 rows, copy buttons and the connection status | The rest is htmx attributes on server-rendered HTML |
| P9-18 | Testing | Handler tests for every endpoint. Rendered fragments are compared with golden files in `testdata/golden/ui/`, which `-update` rewrites. A browser checklist covers htmx and `app.js` | Testing stays on stdlib and go-cmp, and the HTML is checked like the CLI output |
| P9-19 | The mock's root | A browser opening `GET /` is redirected (302) to the dashboard when no route matches `/` and there's no proxy, chosen on 2026-10-15. A browser opening a page is recognised by `Sec-Fetch-Mode: navigate` and `Sec-Fetch-Dest: document`; the redirect isn't reported as traffic | `/` belongs to the project's API, and apps following redirects silently would get HTML. Only people typing the address are sent on |

### Build order

**Backend first; each task starts with a failing test**

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | Close the rebinding gap (P9-7) in `control.refuse` | A loopback request with `Host: evil.example:4001` gets 403; `localhost`, `127.0.0.1` and `[::1]` still pass | Done; with a token set, the same request gets 401 and passes with the token |
| 2 | `reload` event from `Swap` | A subscriber reads `reload` after a swap | Done; it carries `data: {}`, because `EventSource` ignores an event with no data line |
| 3 | Request duration (P9-15) on HTTP, streams, GraphQL, gRPC and webhooks; `duration_ms` in events | A route with 120 ms latency reports at least 120 ms on a fake clock | Done; synctest checks 800 ms, 0 ms and a 404. Streams count the time to open, and webhooks their own call |
| 4 | Request history and counts (P9-13); `GET requests` | 501 requests keep the newest 500; reset zeroes the counts | Done; reset also empties the history. An error is a status of 400 or above, a gRPC code other than `OK`, a fault or a problem |
| 5 | Coverage in server memory (P9-14); `GET coverage` | Serving `users.list/empty` marks it, the percentage is right, and reset clears it | Done; recorded in `Options.reporter()`, so every protocol counts. Unknown states, rejected requests, clients that left, webhooks and proxied requests don't |
| 6 | Collections: `GET collections`, `GET collections/{name}`, `DELETE collections/{name}/{id}` | A POSTed item is listed and can be deleted; an unknown name gets a hint | Done; `Memory.Items` and `Memory.DeleteItem` share the collection the mock serves |
| 7 | Scenario files: model, loader checks, JSON schema, `lint` | A bad route or state is a problem with file:line and a hint; the schema test passes | Done; `scenario.schema.json`, `Project.Scenario(name)`, and a Scenarios section in `docs/file-format.md`. How to apply one is documented with tasks 8–9 |
| 8 | `X-Mock-Scenario` in the server (P9-11), with a `scenario` reason | The header serves the scenario's state, and `X-Mock-State` still wins | Done; also gRPC metadata. An unknown name is a 400 (`INVALID_ARGUMENT` for gRPC) with a hint on every route; a route the scenario doesn't name falls through; proxied routes in the scenario are mocked and the header isn't forwarded |
| 9 | `GET scenarios` and `POST scenarios/{name}/apply` (P9-12) | Apply replaces pins and the name shows in `GET scenarios` as `applied`; reset forgets it | Done; an unknown name is a 404 with a hint. Pinning afterwards keeps the name |
| 10 | Pull out the shared operations so the JSON and UI handlers use the same code | All earlier tests still pass unchanged | Done; `internal/control/ops.go` holds the views and operations, each returning a value or a `*failure` (status and problem). The JSON handlers only decode and encode |

**Dashboard**

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 11 | Shell: embed and serve static files with CSP and cache headers, the layout template, sidebar counts, top bar, the `HX-Request` check | Golden file for the shell; `htmx.min.js` serves with the CSP header; a POST without `HX-Request` gets 403 | Done; `ui.go`, `ui/layout.html`, `ui/overview.html` (placeholder until task 14), `style.css`, `app.js` (theme toggle). `Options.Name` from `start` names the project. Sidebar links to views not built yet answer 404 until tasks 12–17. The gRPC port and connection status join the top bar with task 13 |
| 12 | Routes view: list, filter, protocol tabs, detail pane, pin, unpin, Make default, preview, Try it | Golden files for the list, a filtered list, the pane, a pinned pane, a failed save and a preview | Done; golden files for the list, a filter, the CRUD tab, a pane and a pinned pane; tests for pin, a bad state, unpin, Make default and an unknown route. The pane shows the raw body: a rendered preview would run the mock's handler and change call counts, coverage and CRUD data, so it waits for a side-effect-free render. Copy buttons come with task 18 |
| 13 | Traffic view and UI events stream, with filters | Golden rows for each filter; a subscriber reads a rendered row and a reload | Done; one SSE connection per page on `<body>` drives live rows, the connection pill (live, disconnected) and a `reload` that re-renders `#app` (with `hx-disinherit`, so children don't inherit its target). Both streams share `serveEvents`. `start` passes the gRPC address with `SetGRPC`. The page has its own icon, so opening it adds no traffic. Sidebar counts refresh on reload or navigation, not per request |
| 14 | Overview | Golden file with routes, requests, pins and a scenario | Done; cards for routes and pins, requests and errors, states served, and the applied scenario; the newest 8 requests, live and capped with `data-cap`; pinned routes. The row template lives in `ui/rows.html` for every view |
| 15 | Data view | Golden files for the list, a table and an empty collection | Done; columns are the id field, then every field in first-seen order; nested values show as JSON; ids are path-escaped for delete. `POST ui/reset` clears everything and answers `HX-Refresh: true`, so any view can use it |
| 16 | Scenarios view | Golden file; Apply re-renders with the scenario marked | Done; a card per scenario (title or file name, description, each route's method, path and state), Apply or Apply again, the applied card marked, curl examples for the header and the apply endpoint, and an example file when there are none |
| 17 | Coverage view | Golden file with served and unreached states | Done; the overall percentage with a `<meter>` (the CSP blocks inline widths), each route's states in file order (served ones ticked, others dashed with a screen-reader label), an x/y count, a "Not fully served" filter and a reset button |
| 18 | `app.js` and `style.css`: palette, shortcuts, theme, pause, cap, copy, connection status, phone width | Browser checklist passes | Done; `GET ui/palette?q=` (tested in Go) feeds a `<dialog>` palette (⌘K, Ctrl K, `/`), with arrow keys and Enter; `g` then o/r/t/d/s/c, `p` to pause, `?` for shortcuts. Pause holds rows back and counts them, and resume refills from history. Clear empties the view only. Traffic caps at 500. Copy buttons go on `pre[data-copy]` and fall back to selecting the text. Driven in headless Chrome over the DevTools protocol on 2026-10-15: 19 checks passed, no console errors. Safari and Firefox are still on the checklist |
| 19 | Login for other machines (P9-8) | A non-loopback request with the cookie passes, and a wrong cookie gets 401; another device logs in and pins a state | Done; a refused dashboard request gets an HTML page that names nothing from the project: a token form (401) or how to allow other machines (403). `POST ui/login` and static files skip the token, but not the origin check. The cookie is the token, `HttpOnly`, `SameSite=Strict`, scoped to the dashboard and `Secure` over TLS; the JSON API still needs the header. Pages send `Referrer-Policy: same-origin`, because with `no-referrer` Chrome sends `Origin: null` on form posts and the origin check refused the login. Found and checked in headless Chrome over the LAN address on 2026-10-15 |
| 20 | Dashboard URL in `start` and the TUI | The startup note names the URL | Done; `dashboard on http://127.0.0.1:4001/__mockmachina/ui/` follows the control note, with "other machines sign in with the token" when the host isn't loopback. An unspecified host (`0.0.0.0`, `::`) prints `localhost`, for this note and the control note, so the URL opens. The welcome card lists it with the other notes, and the TUI header shows it last so a narrow terminal cuts it first. The start-test helpers `nextLine` and `expectLine` skip the note, since those tests read request logs |
| 21 | Docs, schemas, an example scenario in `examples/storefront`, and the changelog | `docs/scenarios.md`, a dashboard section with screenshots, and the checklist in `docs/` | Done; `docs/dashboard.md` (with two screenshots in `docs/images/`), `docs/scenarios.md`, `docs/dashboard-checklist.md`, links from the README, control API and file format docs; storefront gains `new-shopper`, `checkout-fails` and `bad-network-day`, and its walkthrough test now sends `X-Mock-Scenario` |

### Tests, exit criteria and risks

**Browser checklist** (Chrome, Safari and Firefox; light and dark; phone width)

1. Overview shows the right counts and the newest requests.
2. The route filter and protocol tabs narrow the list as you type.
3. Clicking a state chip pins it, and the next request answers with that state.
4. Removing the pin goes back to the route's own state.
5. "Make default" changes the file's `active` line, and the pin disappears.
6. The preview shows the rendered body, and Try it copies a working curl.
7. A request shows up in Traffic within a second, with its duration. Each filter shows only its rows.
8. Pause stops new rows, and resume adds new ones again. Clear empties the log.
9. Data lists collections, and deleting an item removes it from the next GET.
10. Applying a scenario pins its routes, and Overview names it.
11. Coverage marks a state after the app reaches it.
12. Reset clears pins, the scenario, coverage, counts and data.
13. Editing a routes or scenario file updates the page without reloading it.
14. Stopping the mock shows "disconnected", and starting it again reconnects.
15. ⌘K finds a route, and every shortcut works.
16. Everything above works with the keyboard alone.
17. The browser console shows no CSP violations.

**Exit criteria**

- `go test -race ./...` and golangci-lint pass.
- The checklist passes in all three browsers.
- The binary grows by less than 250 KB (htmx is about 50 KB of that).

**Risks**

- **Size.** This phase is about twice Phase 8. Tasks 1–10 are useful on their own through the JSON API, so they can be released first as v0.8.x if the dashboard runs long.
- **Scenarios change the file format.** The change only adds things. The loader, schema and docs change together in task 7.
- **Third-party code.** htmx and its SSE extension are code we didn't write, running against our CSP. Pin the version, record the checksum, and check the console in each browser.
- **Golden files.** They can hide a bad change if people update them without reading the diff. Keep each fragment small.
- **A fast event stream.** It could slow the page. `app.js` caps the log at 500 rows, and the UI stream drops events like the API stream does (P8-6).

## Phase 9 follow-up: gaps against the mockup

### Goal and scope

A comparison with [the mockup](MockMechina%20Dashboard.html) on 2026-10-15 found features that a local mock can offer and Phase 9 left out. This follow-up builds the small ones: those that sit on what already exists. They were meant to ship in 0.2.0, but 0.2.0 went out on 2026-10-15 without them, so they ship in **0.2.1**. Scope is unchanged.

**In scope**

- **Coverage:**
  - four summary cards: states seen, error states seen, never seen, and routes fully covered;
  - a bar on each route;
  - clicking a state not seen yet serves it (pins it);
  - "Serve next unseen";
  - "Copy QA checklist".
- **Overview:**
  - a contract status panel: routes by draft, agreed, implemented and deprecated;
  - an Errors filter on the newest requests.
- **Routes pane:** the route's backend and frontend owners, its webhooks for the state being served, and how many times the route has been called since start or reset.
- **Scenarios:**
  - copy buttons on each card;
  - "Save current states", which writes the current pins to a new scenario file.
- **Data:** "Add an item", which POSTs JSON into a collection as the CRUD route would.
- **Sidebar:** Search and Shortcuts entries, and an API docs link.
- **API docs:** Swagger UI for the current project at `/__mockmachina/docs/`, and the OpenAPI file at `/__mockmachina/openapi.yaml`.
- Each new action gets a JSON endpoint too, so scripts can do what the page does.

**Out of scope** (listed for later; see the comparison in the session notes)

- Runtime controls:
  - a Serve toggle per route;
  - network profiles;
  - a controllable clock.
- A rendered body preview, and a Review view of `diff` against `main`.
- Larger features:
  - a fake OIDC server;
  - recording real responses;
  - pagination and rate-limit behaviours;
  - editing routes in the browser.
- Anything needing accounts or a hosted service: feature specs, people and teams, billing, environments and deploying.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| G-1 | What counts as an error state | A status of 400 or above, a gRPC code other than `OK`, or a fault | The same test the request counts use, applied to the state instead of a request |
| G-2 | What "Serve next unseen" picks | The first state not served yet, in route id order and then file order. It pins that one state and the page names it | Predictable, so QA can work down the list; one pin at a time keeps the rest of the app as it was |
| G-3 | What "Save current states" writes | `scenarios/<name>.yaml` with every pinned route and its state, plus the title and description typed in. It refuses a name that already exists, an invalid name, or no pins. The file goes through the loader on the next reload like any other | Pins are the only runtime state a scenario can describe; never overwriting keeps a reviewed file safe |
| G-4 | What "Add an item" does | The same as POST on the collection's CRUD route: an id is filled in when missing, and a duplicate id is refused. It changes memory only, never `data/` | One set of CRUD rules; files stay the source of truth |
| G-5 | Where API docs live | `/__mockmachina/docs/` with the existing `internal/docs` Swagger UI, and `/__mockmachina/openapi.yaml` from the existing exporter, built from the project in memory so a reload shows up. They're outside the dashboard shell, under the control API's access rules | Reuses `mockmachina docs`; Swagger UI brings its own page and scripts, so it stays out from under the dashboard's CSP |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | Coverage cards and route bars | Golden file with each card and a bar | Done (`3b0bc18`); `errorState` in `ops.go` applies G-1 to states. The JSON gains `unseen`, `error_served`, `error_total`, `routes_covered`, `routes_total` |
| 2 | Coverage actions: click to serve, Serve next unseen, Copy QA checklist | A click pins the state; next unseen pins the first one in order and names it; the checklist lists every unseen state | Done (`faf5645`); `POST ui/coverage/pin` and `ui/coverage/next`, `POST /__mockmachina/coverage/next` (404 `nothing_unseen`). The checklist is a `<pre data-copy>` in a `<details>`, so no new script |
| 3 | Overview: contract status panel and an Errors filter | Golden file; the filter shows only error rows | Done (`f68e1f5`); no status counts as draft (`Status.Effective`). The Errors tab filters the live stream with `events?filter=errors`, as Traffic does, so `app.js` didn't change |
| 4 | Routes pane: owners, webhooks, call count (`Memory.Calls`) | Golden file; the count follows requests and reset | Done (`afef6d3`); `calls` and `owners` added to the routes JSON |
| 5 | Scenarios: copy buttons, and Save current states (`config.SaveScenario`, `POST /__mockmachina/scenarios`, a form) | The file is written and lints clean; a taken name, a bad name and no pins are refused | Done (`4df84e3`); the file is linked into place (`os.Link`), so a racing save can't overwrite. Errors `no_pins`, `bad_name`, `exists`. Needs `Memory.Pins` |
| 6 | Data: Add an item (`POST /__mockmachina/collections/{name}`, a form) | The item is listed with an id; bad JSON and a duplicate id are refused | Done (`14b1a4a`); `collection.insert` shared with the CRUD route; `Memory.AddItem` gives missing ids a random UUID. Errors `invalid_body`, `conflict` |
| 7 | Sidebar entries, API docs and the OpenAPI file | Docs show the current routes; the file downloads; a reload changes both | Done (`9d47e6c`); `control/docs.go`. The archtest package map lets `control` import `docs` and `openapi`. The session cookie's path widened to `/__mockmachina/` so the docs open from another machine; the JSON API still ignores it |
| 8 | Docs, changelog and checklist rows | `docs/dashboard.md` and `docs/control-api.md` cover every new action | Done; checklist rows 19–24 are new and not yet run in any browser |

## Roadmap after Phase 9: closing the gap with the mockup

Compared with [the mockup](MockMechina%20Dashboard.html) on 2026-10-15. The dashboard built in Phase 9 covers its runtime half: routes, traffic, data, scenarios and coverage. The rest falls into two kinds of work:

- **Local:** everything that works against one running mock and the git repository on your machine. It ships in the `mockmachina` binary, works offline and needs no account. The Phase 9 polish, then Phases 10 to 14 below.
- **Hosted:** everything that needs accounts, a server on the internet or billing, under mockmachina.dev. That's a separate product with its own plan: [MockMachina Cloud Plan](MockMachina%20Cloud%20Plan.md).

The mockup spells the name "MockMechina" in places; the product is MockMachina.

### Where each part of the mockup lands

| Mockup area | What it shows | Status or phase |
| --- | --- | --- |
| Shell | Sidebar with counts, top bar, ⌘K, shortcuts, theme | Built (Phase 9) |
| Shell | Icons, motion, a phone layout | Phase 9 polish |
| Shell | Settings | Phase 9 polish (read-only view of `config.yaml`); editing in 10; organisation settings in Cloud |
| Shell | Network selector, notification bell, "New" menu, project switcher, user menu | Network: 11. "New" menu: 10. Bell, switcher, user menu: Cloud |
| Overview | Cards, newest requests, contract status | Built, apart from contract status (follow-up) |
| Overview | "Get your team set up" checklist, "Since you last looked", breaking-change and staging cards | 13 (local, from git and `diff`); staging verify needs `diff --live` (13) |
| Routes | List, filter, states, pin, default, rules, Try it | Built |
| Routes | Owners, webhooks, call count | Follow-up |
| Routes | Viewing any state's response, rules and webhooks without pinning it (tabs) | Phase 9 polish |
| Routes | Serve toggle (by status, mock, real backend) | 11 |
| Routes | Rendered preview with seed and locale, "Traffic for this route", live socket and stream view | 11 |
| Routes | New state, edit status, latency, fault, headers and body, pagination and rate-limit behaviours, "Suggest missing states" | 10 (AI parts in 14) |
| Traffic | Live log, filters, pause | Built |
| Traffic | Record real responses | 12 |
| Data | Collections, items, delete, reset | Built; "Add an item" in the follow-up; quantity editing in 10 |
| Scenarios | Cards, apply, header examples | Built; copy and "Save current states" in the follow-up |
| Scenarios | A clock per scenario, owners on cards | Clock dropped with the simulators; owners in 13 |
| Coverage | Per-route states | Built; cards, click to serve, next unseen and QA checklist in the follow-up |
| Simulators | Fake OIDC sign-in server, clock | Dropped on 2026-10-15 |
| API docs | Generated docs, Export OpenAPI | Follow-up |
| Import / Export | Import dialog, export formats | 10 |
| Review | Contract diff, checks, AI explanation | 13; AI explanation in 14 |
| Feature specs | Specs as Markdown in the repo, with problem, goals, flows, sequence, design, decisions, risks | 13 (local viewer and editor); sharing outside the repo is Cloud |
| People and teams, Invite | `team.yaml`, roles, route group owners, setup message | 13 (as files and pull requests); GitHub team sync is Cloud |
| Connect your app, GitHub check, Open on a phone | Setup guides, workflow YAML, QR code to the LAN address | 13 |
| New route, Draft an endpoint with AI | `mockmachina add` in a dialog; AI draft | 10; AI draft in 14 |
| Environments, Deploy to cloud, custom domain, PR previews | Hosted mocks | Cloud |
| Billing, plans, invoices, payment, Enterprise, Delete organization, audit log, access, approvals | Accounts and money | Cloud |
| Alerts, notification bell, presence and typing, per-route discussion | Slack, Discord and email alerts; who's looking at a spec | Cloud (needs the realtime layer in the Cloud plan) |

**Unscheduled.** Found in the mockup on 2026-12-23, with no phase yet. Each one names the phase it most likely belongs to; confirm or cut it when that phase is planned.

| Mockup area | What it shows | Likely phase |
| --- | --- | --- |
| Routes | File responses: upload and download speed, a max size, "Replace file" | 10 (file format), 11 (runtime speeds) |
| Routes | Lint problems shown live in the route editor | 10 |
| Routes | Try it for WebSocket and gRPC: connect, send a message, send a ping, call a method | 11 |
| Routes | Versions of a route | 13 (from git history); Cloud if it needs hosted history |
| Traffic | Recordings hide personal data: emails, phone numbers and tokens are swapped for fakes | 12 (required before recordings can be committed) |
| Coverage | Coverage across sessions ("plus QA sessions this week") | 12 or 13 (a coverage file); Cloud for team-wide coverage |
| Scenarios | "Save current states" also saves the network profile | 11 (needs network profiles first) |
| Import / Export | Generate a TypeScript client (`gen client`) | 10 or later; not yet decided whether it belongs in the product |

### Phases

| Phase | Theme | Main work | Size |
| --- | --- | --- | --- |
| 9 follow-up | Small gaps | Already planned above; ships in 0.2.1 | S |
| 9 polish | Look and feel | Planned below; ships in 0.3.0, because PL-4 changes how state chips behave. Also strips or labels cloud-only parts of the shipped UI, and clears the Phase 9 browser debt | M |
| 9.5 | Hostable runtime | Planned below; ships in 0.3.x. Makes the binary safe to run on the internet: Docker self-hosting today, the Cloud plan's environment runtimes later | M |
| 10 | Authoring in the browser | Edits that keep comments and layout (built on `config`'s existing writers: `add`, `add_state`, `SetActive`); New route, New state and Edit route details dialogs (status, latency, jitter, fault, headers, body); behaviours (pagination, rate limit) in the file format; editing Settings (`config.yaml`); Import and Export dialogs; editing collection items | L |
| 11 | Runtime controls | A Serve toggle per route at runtime; network profiles (normal, slow 3G, flaky, offline) with a top-bar selector and `X-Mock-Network`; a side-effect-free render for the rendered preview; per-route traffic; a live view of WebSocket and SSE sessions | M |
| 12 | Recording | Recording proxied responses as new states. The simulators (clock, fake OIDC server) were dropped on 2026-10-15 | M |
| 13 | Team work in the repo | A Review view (`diff` against the base branch, lint, `diff --live` checks); "Since you last looked" from git history; feature specs in `.mockmachina/specs/` (viewer, then editor); `team.yaml` with people, roles and route-group owners, invites as a branch and a setup message; setup guides (connect your app, GitHub check, open on a phone with a QR code) and the onboarding checklist | L |
| 14 | AI on the running mock | MCP tools for the control API (pin, reset, scenarios, coverage, traffic); "Suggest missing states" and "Draft an endpoint" in the dashboard as a hand-off to your assistant first, with an opt-in direct call to the Claude API later (`ANTHROPIC_API_KEY`, off by default); an optional AI explanation in the pull-request comment | M |

Order, chosen on 2026-10-15 and revised on 2026-12-23, after 0.2.0 had shipped without the follow-up and polish:

| # | Work | Release |
| --- | --- | --- |
| 1 | Phase 9 follow-up | 0.2.1 |
| 2 | Phase 9 polish, cloud-only parts of the UI stripped or labelled, Safari and Firefox checks | 0.3.0 |
| 3 | Phase 9.5: hostable runtime | 0.3.x |
| 4 | The decisions below, then Phase 10 (editing, the heart of the Routes page) | 0.4.0 |
| 5 | Phases 11 and 14, in parallel | 0.5.0 |
| 6 | Phases 12 and 13, independent | 0.6.0 and later |

The Cloud plan's decisions can be settled alongside steps 4 to 6. Its first four phases (C1 to C4) need only Phase 9.5; C5 and C8 also need Phase 13. Each local phase gets its own section in this playbook, with decisions and a build order, before any code.

### Decisions to make before Phase 10

All three were accepted as recommended on 2026-12-23: the dashboard edits files only through the loader's writers with `lint` before every save, network profiles live in memory like pins, and AI hands off to your assistant first with a direct Claude API call as a later opt-in.

- **Should the dashboard edit files?** Phase 10 changes P9-10 ("read-only apart from pins and Make default"). Recommended: yes, but only through the loader's writers, never by rewriting a whole file, and every save is checked by `lint` before it's written.
- **Network profiles at runtime:** in memory like pins (recommended), or in `config.yaml`?
- **Where AI runs:** hand-off only, or also a direct API call with your key?

## Phase 9 polish: look and feel

### Goal and scope

Make the dashboard feel like the mockup, not only work like it. It ships in 0.3.0, after the follow-up's 0.2.1. It's a minor release because PL-4 changes what clicking a state chip does.

**In scope**

- **Icons:**
  - a line-icon set like the mockup's, kept in the repo as an SVG sprite (Lucide, ISC licence, only the icons used);
  - used in the sidebar, buttons, cards and empty states;
  - inline `<svg><use>` is allowed by the CSP.
- **Motion:**
  - new traffic rows fade and slide in;
  - htmx swaps settle with a short transition;
  - dialogs ease in, and chips and buttons respond on press;
  - everything is off under `prefers-reduced-motion`.
- **Phone layout:**
  - at narrow widths the sidebar becomes a drawer behind a menu button in the top bar;
  - traffic rows, the route list and the pane, tables and cards are made compact;
  - checked at 390 px with device emulation, not a wide window.
- **Settings:** a read-only view of the effective settings: host, ports, proxy, seed, locale, CORS, the control token's source (never its value), and the dashboard's theme. Editing comes in Phase 10.
- **All the states:** in the Routes pane, a state chip also opens that state's details without pinning it. Tabs for Response, Rules and Webhooks, and a "Pin this state" button, as in the mockup.
- **Visual pass against the mockup:** spacing, type sizes, colours of methods and statuses, card headers and empty states.
- **Nothing from the cloud half:** the visual pass copies the mockup's look, not its cloud-only parts. Leave out:
  - the bell, the organisation and project switcher, the user menu and the greeting by name;
  - the "Verify on staging" card, presence avatars and the cloud chip;
  - docs at a cloud URL.

  Where a view needs a place for one of these later, it says what's coming and nothing more.
- **Phase 9 verification debt:** run `docs/dashboard-checklist.md` in Safari and Firefox before 0.3.0 ships.

**Out of scope**

- Anything that changes files (Phase 10).

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| PL-1 | Icon source | Lucide icons copied into one SVG sprite, with their ISC licence notice | Matches the mockup's style; no font or network request; only the icons used ship |
| PL-2 | Motion | CSS only, under 200 ms, disabled by `prefers-reduced-motion` | Feels alive without slowing anyone down or adding script |
| PL-3 | Phone navigation | A `<dialog>` drawer for the sidebar below 760 px | Native focus handling and Esc; same markup as the desktop sidebar |
| PL-4 | Viewing a state vs pinning it | Clicking a chip shows the state; a separate "Pin" button pins it | Looking shouldn't change what the app receives; this changes Phase 9's "click to pin", so the docs and checklist change with it |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | Icon sprite and its use across the shell and views | Golden files show icons; no CSP errors in Chrome | Done (`d18da30`); `tools/icons` and `just icons 0.460.0`; an `icon` template helper; a test checks every icon used is in the sprite. The sprite's `hidden` attribute did nothing on SVG, so it's sized to zero (`7d1c320`) |
| 2 | Motion with reduced-motion support | Rows animate in Chrome; nothing animates with reduced motion emulated | Done (`fe21fa0`); `htmx-added` drives the entry transitions; `motion_test.go` fails on motion outside the reduced-motion block; checked in Chrome with reduced motion emulated |
| 3 | Phone layout: drawer, compact rows, pane and tables | Screenshots at 390 px for every view; no sideways scroll; the drawer works with the keyboard | Done (`0c55736`); the drawer copies the sidebar when it opens. Headless Chrome's `--window-size` misreports phone widths; measure with device emulation over DevTools instead |
| 4 | State tabs in the Routes pane (view, then pin) | Golden files for each tab; pinning still works; checklist updated | Done (`4ba43d5`); `?state=` and `?tab=`, server-rendered; Coverage's grey states still pin |
| 5 | Settings view | Golden file; the token's value never appears | Done (`e7d3e42`); `control.Setting` rows set by `start` with `SetSettings`; the token's source, never its value |
| 6 | Visual pass against the mockup, side by side | Screenshots of each view next to the mockup's; no cloud-only element ships | Done (`7d1c320`); sidebar background and Contract / Runtime headings, breadcrumb, wider search, connection dot; a test keeps cloud-only words off local pages |
| 7 | Browser checklist in Safari and Firefox, both themes, phone width | Every row of `docs/dashboard-checklist.md` ticked in all three browsers | Chrome done on 2026-12-23 (light and dark, 1280 and 390 px); it found two bugs, fixed in `d61d94f` (a click before htmx binds a swapped form left the page) and `b99e62f` (Try it had no request body). Safari and Firefox open |

## Phase 9.5: Hostable runtime

### Goal and scope

Make the `mockmachina` binary safe and practical to run on the internet. The Docker image already runs `start --host 0.0.0.0`, and the [Cloud plan](MockMachina%20Cloud%20Plan.md) runs one copy per hosted environment, but the server was built for one machine and its Wi-Fi. A review on 2026-12-23 found:

- `internal/server/webhook.go` and `proxy.go` call any address a contract or template names, including loopback, private ranges and cloud metadata (`169.254.169.254`): server-side request forgery;
- request bodies have no size limit (no `MaxBytesReader`), there's no inbound rate limit, and CRUD collections can grow without bound;
- behind a proxy that handles TLS, the dashboard cookie loses `Secure`, because `ui_login.go` reads it from `req.TLS`, and the "this machine" check in `control.go` sees the proxy's address;
- there's no health endpoint, `PORT` is ignored, and gRPC needs a second port, which one-port platforms such as Cloud Run don't offer;
- "Make default" and the other actions that write files have nowhere to write when the contract comes from a deployed commit;
- logs are plain lines, and there are no metrics to run a service or bill on;
- HTML bodies are served as they are, which Cloud plan decision C-7 says public environments must block.

Nothing here needs an account or the Cloud, and all of it is useful to anyone self-hosting the image today.

**In scope**

- **Outbound policy** for webhooks, the proxy and templated URLs:
  - loopback, link-local, private and metadata addresses are refused by default when the host isn't loopback;
  - the check runs at connect time, so DNS rebinding can't get round it;
  - a flag or `config.yaml` setting allows chosen hosts or ranges.
- **Inbound limits:**
  - a maximum request body size;
  - per-client rate limits;
  - a cap on items per CRUD collection;
  - read and write timeouts beyond today's `ReadHeaderTimeout`.

  All have defaults, and all can be changed.
- **Running behind a proxy:**
  - trust `X-Forwarded-For` and `X-Forwarded-Proto` only from configured proxies;
  - the Secure cookie and the "this machine" check use them.
- **Platform basics:**
  - `GET /__mockmachina/healthz`;
  - `PORT` honoured when `--port` isn't given;
  - gRPC served on the HTTP port (HTTP/2 without TLS) when asked.
- **Hosted mode:** a switch that turns off every action that writes files (Make default, `persist: true`, and later Save current states and Phase 10's editors). Turned-off actions answer with a clear problem, and the dashboard hides their buttons.
- **Logs and metrics:**
  - JSON logs through `log/slog` (`--log-format json`);
  - request counts and durations by route and status, on a metrics endpoint under the control API's access rules.
- **HTML bodies:** a setting that refuses `text/html` responses. Hosted mode turns it on.

**Out of scope**

- Accounts, deploys, routing between environments, TLS certificates for public domains: Cloud plan phases C1 to C4.
- Saving runtime state across restarts (pins, CRUD data, coverage). This is Cloud decision C-1's question; decide it there first.

### Decisions to close first

All five were accepted as recommended on 2026-12-23.

| # | Question | Options | Recommendation |
| --- | --- | --- | --- |
| H-1 | When the outbound policy applies | Always / only off loopback / only in hosted mode | Off loopback, and always in hosted mode. On a laptop, webhooks to `localhost` are the normal case and must keep working |
| H-2 | Name and shape of hosted mode | `--hosted` flag / `MOCKMACHINA_HOSTED` / `config.yaml` | A flag with an environment variable, never `config.yaml`: the contract's author shouldn't be able to turn safety off for whoever hosts it |
| H-3 | Default limits | Body size, rate, collection size | 1 MB bodies, 50 requests a second per client with bursts of 100, 1,000 items per collection; all configurable |
| H-4 | gRPC on one port | Always / opt-in | Opt in with a separate flag (`--grpc-shared`), not `--grpc-port 0`, because port 0 already means "any free port" (the start tests use it). Nothing changes for people using the two-port setup today |
| H-5 | Metrics format | Prometheus text / OpenTelemetry / JSON | Prometheus text, written by hand without the client library, to keep the binary small |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | Outbound policy: a guarded `net.Dialer` (`Control` hook) shared by webhooks and the proxy, plus an allow list | Tests: webhook and proxy to `127.0.0.1`, `10.0.0.1`, `169.254.169.254` and a name that resolves to loopback are refused off loopback and allowed on it; allowed hosts pass | Done; `server.Outbound`, checked in the dialer's Control hook. `start` restricts off loopback, `--allow-outbound` / `MOCKMACHINA_ALLOW_OUTBOUND` allow ranges or names, the proxy target is allowed, and Settings shows the policy |
| 2 | Inbound limits: body size, rate limit, collection cap, timeouts | Tests: an oversized body gets 413, a burst gets 429 with `Retry-After`, the 1,001st POST is refused with a problem | Done; `server.Limits` in front of the mock and control API: 413 over `--max-body` (1 MiB, at most 64 MiB, replacing a silent 1 MiB cut), 429 with `Retry-After` over `--rate-limit` / `--rate-burst` (50/s, 100), 507 past `--max-items` (1,000). Change from H-3: the rate limit is on by default only once other machines can reach the mock, like the outbound check, so local test suites aren't throttled; setting `--rate-limit` applies it anywhere. Read and write timeouts are left out: they would cut long-lived WebSocket and SSE connections |
| 3 | Trusted proxies: forwarded headers feed the Secure cookie and the "this machine" check | Tests: with a trusted proxy, `X-Forwarded-Proto: https` sets `Secure`; an untrusted sender's headers are ignored | Done; `server.Forwarded` with `--trusted-proxy` / `MOCKMACHINA_TRUSTED_PROXIES`. It drives the client IP (rate limit, "this machine"), the Secure cookie and Try it's scheme. Found and closed on the way: a request carrying forwarding headers from an untrusted sender no longer counts as local. Before, nginx on the same machine (loopback, `Host: localhost` by default) made every request it passed on look local, and the control API answered without a token |
| 4 | `healthz`, `PORT`, gRPC on the HTTP port | Tests: `healthz` answers 200 before and after a reload; `PORT=8080` listens there; a gRPC call works on the HTTP port | Done; `GET /__mockmachina/healthz` answers without the token; `PORT` counts when `--port` isn't given, ahead of `config.yaml`; `--grpc-shared` serves gRPC on the HTTP port over h2c (or h2 with `--https`), routed ahead of the limits so they don't read its streams |
| 5 | Hosted mode: write actions off, HTML refused, outbound policy on | Tests: every writing endpoint answers a problem; golden files show no write buttons; an HTML state is refused | Done; `--hosted` / `MOCKMACHINA_HOSTED`. Make default and Save current states answer 403 `hosted` and their buttons are hidden; states that are HTML, XHTML or SVG (by type, or sniffed) answer 403 with `nosniff`; outbound and rate limits always on; a proxy target from `config.yaml` isn't allowed automatically, only one from `--proxy`. A "hosted" pill in the top bar and a Settings line |
| 6 | `slog` JSON logs and the metrics endpoint | Golden log line; metrics follow requests and reset | Done; `--log-format json` (one `slog` record per line: banner, notes, and a `request` record with the same fields as the text line plus `duration_ms`); `GET /__mockmachina/metrics` in Prometheus text (routes gauge, requests by kind, route and status, duration summary by route), under the control API's access rules, cleared by reset |
| 7 | Docs (`docs/install.md` Docker section, a new "Hosting" page, `control-api.md`), changelog, Dockerfile defaults | The Docker image's `CMD` documents hosted mode; docs examples are run by the doc test | Done; `docs/hosting.md`, the control API's new endpoints and proxy rule, Docker notes in `install.md`, a Dockerfile comment, the changelog. The example log line is copied from a real run |

### Tests, exit criteria and risks

- **Exit:** the Docker image runs with hosted mode behind a TLS-handling proxy. Webhooks can't reach private addresses, the dashboard works over HTTPS with a Secure cookie, and limits and metrics behave as above. Everything is covered by Go tests under `-race`.
- **Risk: the outbound policy breaks local setups.** H-1 keeps loopback unrestricted. The policy's error names the setting that allows the host.
- **Risk: rate limits get in the way of load tests against the mock.** The limits are configurable, and a value of 0 turns them off.

## Phase 10a: editing in the browser

### Goal and scope

Let the dashboard change the contract, not only look at it, without ever surprising the files people also edit by hand. Phase 10 was sized L, so it's split. 10a edits what the file format already has; 10b adds the behaviours the mockup shows that the format doesn't have yet (pagination, per-route rate limits, file responses with speeds and a size cap), each with its own schema decisions. 10a ships in 0.4.0.

The three decisions from "Decisions to make before Phase 10" stand: the dashboard edits files only through the loader's writers with `lint` before every save, network profiles live in memory (Phase 11), and AI hands off to your assistant first (Phase 14).

**In scope**

- Edit a state: status, latency and jitter, fault, headers, body.
- New state and New route, from a "New" menu in the top bar.
- Edit a route's details (summary, contract status, owners, active state); delete a state or a route.
- Edit a CRUD collection's items (memory only, like adding and deleting).
- Edit `config.yaml` from Settings: proxy, seed, locale.
- Import and Export dialogs.
- Lint while typing, before anything is saved.
- A JSON endpoint for each action, so scripts can do what the page does.

**Out of scope**

- New file-format fields (10b).
- Editing schemas, rules, webhooks, streams and gRPC settings in the browser; they stay in your editor for now.
- Undo. Your files are in git.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P10-1 | How edits touch files | One key at a time. A new `config/edit.go` generalises `setActiveIn` and `replaceField`: replace or insert, and delete, a key inside a route or a state, re-encoding only that key's value. Everything else in the file stays byte for byte. Routes or states written on one line are refused with the message re-import uses | People's comments, ordering and layout survive; a reviewer sees a one-line diff |
| P10-2 | Lint before save | Every edit builds the new file bytes, plus any body file, and loads the project through `overlayFS`. If the edited file gains problems, nothing is written and the dialog shows them; otherwise `WriteFileAtomic`, and hot reload does the rest | The same rule `add` and `add_state` follow; the mock never serves a broken file because of the dashboard |
| P10-3 | Edits racing your editor | Each form carries the SHA-256 of the file when it was shown. A save is refused with "changed on disk since you opened this; reopen it" when the file differs | No silent overwrite of work done in an editor |
| P10-4 | Hosted mode | Every editing action goes through `writable()`: 403 `hosted`, buttons hidden | A hosted mock's files come from a commit |
| P10-5 | Bodies | Edited as JSON in a textarea. A body kept in a body file is edited in that file; a new body over 4 KB goes to one, as `add_state` does. Templated bodies stay text | Matches how the files are written by hand today |
| P10-6 | Deleting | Removes the key's block. A route's last state can't be deleted; deleting the active state asks which one becomes active. Both need a confirm step | A route always loads; nothing disappears on one click |
| P10-7 | `config.yaml` | Proxy, seed and locale are editable from Settings; host and ports are shown read-only with a restart note. Same splicer; the file is created when missing | Address changes already need a restart, and the reload says so |
| P10-8 | Import | The import core moves from `internal/cli` to `config.ImportSpec`, called by the CLI and the dashboard. The dialog uploads a spec within `--max-body`, shows a dry run, then applies | One import, two front ends; `control` can't import `cli` |
| P10-9 | Live lint | `POST …/check` with the dialog's form returns problems without writing; htmx sends it on input, 300 ms after typing stops | Errors show up while typing, from the same check the save uses |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | This section and the status table | Reviewed with the plan | Done |
| 2 | Edit engine: `EditState`, `EditRoute`, `DeleteState`, `DeleteRoute`, the overlay check and the file hash | Goldens show untouched lines identical around every kind of edit; one-line routes, stale hashes and edits that add a problem are refused | Done; `config/edit.go`. A state written on one line is rewritten whole, as a block; everything else is spliced a key at a time. Deleting a key takes the comment lines directly above it, except a comment that opens the file. An edit clears `generated: true`; a fault edit keeps `rate` and `after`; CRLF files stay CRLF |
| 3 | Edit a state: dialog, live lint, `PATCH /__mockmachina/routes/{id}/states/{state}` | Saving writes the file and the next request serves the change; a lint error shows and nothing is written | Done; the form opens in `#editor`, outside `#app`, sends only the fields that changed, and carries the file hash. Live lint is a dry run on input. Checked in headless Chrome against a copy of the storefront: a two-line diff, the next request served the change |
| 4 | New state and New route: "New" menu, dialogs, `POST` endpoints; `NewState` gains jitter and fault | Both write lint-clean files that load | Done; a "New" menu in the top bar and a "New state" button on each pane; `AddOptions.DryRun` and `AddStateWith` give both dialogs live lint; `POST /__mockmachina/routes` and `POST /__mockmachina/routes/{id}/states` (with `?dry_run=1`) |
| 5 | Route details and deleting, with confirmation | The last state can't be deleted; deleting the active state picks a new one | Done; an Edit details dialog (summary, contract status, owners, active state), Delete state with a successor picked for the active state, Delete route in the details dialog. A file left with no routes is removed. Found on the way: the check before saving now compares the whole project's problems before and after, so deleting a route or state a scenario names is refused |
| 6 | Collection items: `Memory.UpdateItem`, an Edit action on Data, `PUT /__mockmachina/collections/{name}/{id}` | Same rules as PUT on the CRUD route | Done; `collection.replace` is shared with PUT and PATCH on the CRUD route. Memory only, so the save sends the page back to the collection instead of waiting for a file reload |
| 7 | Settings editing: `config.SetConfig` | `config.yaml` changes by one line; host and ports stay read-only | Done; `config/configedit.go` with the same splicer, hash check and project-wide problem check, creating `config.yaml` when missing. The form says the proxy and locale apply on reload and a seed on restart, and that `--proxy` and `--seed` win. `PATCH /__mockmachina/config` |
| 8 | Import and Export dialogs; `config.ImportSpec` shared with the CLI | The `import` tests still pass; a dry run changes nothing | Done; the shared core is a new `internal/importer` package instead of `config.ImportSpec`, because importing reads specs with `openapi`, which sits above `config` in the package map. The CLI prints from its report, byte for byte as before. The dialog previews, then imports; Export adds Postman collection and environment downloads. `POST /__mockmachina/import` |
| 9 | Docs, checklist rows, changelog | `dashboard.md` explains the guarantees; `control-api.md` lists every endpoint | Done; an "Editing" section in `dashboard.md` with the three guarantees and a table of actions, an "Editing files" section in `control-api.md`, checklist rows 30–38, and the changelog |
| 10 | Browser run in Chrome: light, dark, 390 px | Every new row ticked; what it finds is fixed | Done; rows 30–38 pass in headless Chrome against a storefront copy (light, dark, 390 px, and `--hosted`). Two fixes came out of it: saves that make the page reload (Settings, Save current states) now also show a toast outside `#app`, so the confirmation survives the reload; and the live stream closes on `pagehide`, since pages kept in the back/forward cache held their streams open until the browser's six connections per host were used up and requests queued |

### Tests, exit criteria and risks

- **Exit:** against a copy of the storefront example, every edit leaves a minimal git diff, survives a reload, and is served on the next request; an invalid edit changes nothing; a file changed behind a form is never overwritten; hosted mode refuses every edit.
- **Risk: splicing breaks unusual YAML.** Anchors, aliases, multi-document files and one-line routes are refused with a message rather than edited. Goldens cover comments, blank lines, CRLF line endings and both block and flow bodies.
- **Risk: two dashboards editing the same file.** The hash check (P10-3) turns the second save into a "reopen it" message.

## Phase 10b: behaviours in the file format

### Goal and scope

Give the file format the behaviours the mockup's routes pane offers and real apps need screens for: lists that page, routes that rate-limit, files that download slowly or break off, and uploads that are too big, the wrong type or slow. Each is a few lines of YAML, works without the dashboard, and can be switched on from the dashboard through the 10a editor. Ships with 10a in 0.4.0. Decisions accepted on 2026-12-29. New keys follow the format's camelCase (`idField`, `validateRequest`).

**In scope**

- `paginate:` on a route: cursor or page-number style, sliced from the state's JSON array or the CRUD collection.
- `rateLimit:` on a route: a fixed window per client, token or everyone, answering 429.
- File downloads: real content types, `download:` filenames, a `speed:` on the state, and a cut-off point for the truncated fault.
- Uploads: `request.upload` with a size limit and accepted types, checked before rules; `uploadSpeed:` to read an upload slowly or stall it.
- The routes pane: "Add behaviour" (Pagination, Rate limit) and File response and Upload panels, editing through `config/edit.go`.
- JSON schema, lint rules, OpenAPI export, docs.

**Out of scope**

- A `{{#repeat}}` template block (P10b-1 makes it unnecessary for paging).
- Network profiles for the whole mock (Phase 11).
- Rate limits shared across routes (the server-wide `--rate` from 0.3.0 covers the whole mock).

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P10b-1 | Where paged items come from | Pages are sliced from the array the state already returns (the body itself, or the array field named by `items:`, defaulting to the body's only array field) or from the CRUD collection. `total: N` repeats the sample items until there are N, numbering a string or number `id` field so ids stay unique. Only 2xx JSON responses are paged; other states pass through | No new template language; a two-item sample becomes a 137-item list |
| P10b-2 | Paging styles | `style: cursor` (default): `?cursor=` in, the page wrapped as `{"items": […], "nextCursor": "…"}` when the body was a bare array, or `nextCursor` set beside the array field when it was an object; the cursor is an opaque base64 offset, `null` on the last page. `style: page`: `?page=` and `?perPage=` (names overridable with `params:`), `X-Total-Count` and a `Link` header with `next` and `last`; the body keeps its shape. `size:` is the page size (default 20, at most 1000); a bad cursor or page answers 400 | The two styles the mockup offers, matching common APIs |
| P10b-3 | Rate limit | `rateLimit: {limit: 60, per: 1m, by: client \| token \| all, state: <name>}`. A fixed window counted per route, on the mock's clock. Over the limit: 429 with `Retry-After`, `X-RateLimit-Limit`, `X-RateLimit-Remaining` and `X-RateLimit-Reset`, and the named state's body if `state:` is set, otherwise `{"error": "rate_limited"}`. Every answer under the limit carries the headers too. `client` is the client address as the server-wide limiter sees it (trusting `--trusted-proxy`); `token` is the `Authorization` header, falling back to the client. Reset data resets the counters | The app's 429 screen and backoff become testable per route; pins, scenarios and `X-Mock-State` still win, so a QA can force the limited state |
| P10b-4 | File downloads | Body files get content types from a fixed table (pdf, png, jpg, gif, webp, svg, csv, zip, mp4, mp3 and today's four) and `octet-stream` otherwise, kept fixed so answers don't depend on the OS. `download: invoice-{{path.id}}.pdf` on the route adds `Content-Disposition: attachment` (templated). `speed: 200KB/s` on a state sends the body at that rate (on the mock's clock, after latency). `fault: {type: truncated, at: 70%}` cuts the body at that point (default 50%, today's behaviour). Body files over 50 MB are a lint problem | A slow or broken download is one more state; the speed lives where latency lives |
| P10b-5 | Uploads | `request: {upload: {max: 5MB, types: [image/png, image/jpeg], field: file}}` on a route checks multipart and raw uploads before rules: over `max` answers 413 `too_large`, a type not listed answers 415 `wrong_type` (by the part's or request's `Content-Type`, then the file's first bytes). `uploadSpeed: 400KB/s \| stall` on a state reads the request slowly, or reads 60% of it and drops the connection | The app's upload error screens are reachable with real files, and a slow upload can be shown |
| P10b-6 | Precedence | The rate limit, then state selection (pins, `X-Mock-State`, scenarios, rules), then reading the body at the state's `uploadSpeed` and checking it against `request.upload` (a 413 or 415 answers instead of the state), then pagination on the chosen state's body, then speed and faults while writing. Revised in step 6: the body is read after the state is picked, so a state can set how fast it's read | Each behaviour sits where a real server would apply it |
| P10b-7 | Dashboard | The Response tab gains "Add behaviour: Pagination, Rate limit" panels on the route and a File response or Upload panel when the route has one; each saves through the 10a editor (one key at a time, checked first, hash-guarded) with `PATCH …/routes/{id}` and `…/states/{state}` gaining `paginate`, `rateLimit`, `download`, `upload`, `speed` and `uploadSpeed` | No second way to edit files |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | This section and the status table | Decisions accepted | Done |
| 2 | Model, loader, JSON schema and lint for all six keys | Fixtures load; each bad value is a lint problem with a line number; the schema validates the examples | Done; `model/behavior.go` and `config/behavior.go` (US spelling in code, as lint wants). `paginate: true` is the cursor default. Sizes read 5MB as 5,000,000 bytes and 5MiB as 5,242,880; speeds have a 1KB/s floor. The content-type table moved here from step 5, since the loader sets it. Body files over 50 MB are a problem |
| 3 | Pagination in the server, for state bodies and CRUD lists | Table tests for both styles, `total`, the last page, bad cursors and non-JSON states | Done; `server/paginate.go`. Object bodies keep their key order. A body with no array, or with two arrays and no `items:`, is served whole. `total` copies continue numbered ids (`u_2` → `u_3`, `ord_0099` → `ord_0100`, `9` → `10`) and give other ids a copy number (`alpha-2`). A CRUD list no longer filters by the paging parameters. CORS now exposes the paging, rate-limit and download headers |
| 4 | Per-route rate limits | Clock-driven tests: the window, `by:`, headers, `state:`, pins winning, Reset clearing counters | Done; `server/ratelimit.go`, counters in `Memory` (cleared by Reset). A state named by `X-Mock-State`, `?__state=`, a pin or a scenario skips the limit and isn't counted, so the limited state itself can be forced. `by: client` uses the same client address as `--rate` (honouring `--trusted-proxy`). Limited requests show in Traffic with the reason `rate limit` |
| 5 | Downloads: content types, `download:`, `speed:`, truncated `at:` | A 184 KB file at 200 KB/s takes ~0.9 s on the fake clock; the cut-off lands at the byte; `curl -OJ` saves the named file | Done; `server/download.go`. The file name is a template, sent only on 2xx answers through `mime.FormatMediaType`, with slashes and control characters replaced. A slow body goes out a tenth of a second's worth at a time, with `Content-Length` so apps can show progress, and stops when the client leaves. A truncated fault honours both `at` and `speed`. The `curl -OJ` check moves to the example run (step 9) |
| 6 | Uploads: `request.upload`, `uploadSpeed:` | 413 and 415 before rules; a stall drops the connection at 60% | Done; `server/upload.go`. `--max-body` no longer reads a body of known length up front (oversize and chunked bodies are handled as before), so the route reads it at the state's pace; every route still reads the whole body before answering. Multipart file parts (or the field named) and raw bodies are checked; a declared type of `application/octet-stream` or none is sniffed. A stall reads 60%, holds 5 s and resets the connection. Checked over a real connection: 600 KB at 200 KB/s took 3.2 s |
| 7 | OpenAPI export and import: paging parameters and headers, 429 responses, binary and multipart content | Export lints; a round trip keeps the behaviours as `x-mockmachina-*` extensions | Done; `openapi/behavior.go`. The keys ride in each operation's `x-mockmachina` block, like rules and owners. Plain OpenAPI gets the paging query parameters, `X-Total-Count` and `Link`, `X-RateLimit-*` and `Retry-After`, a 429 response (marked so import doesn't make a state of it), `Content-Disposition`, a binary schema for file states, and a `multipart/form-data` body with the accepted types. Import drops the paging parameters paginate implies. As before, `mockmachina import` writes the contract, not behaviours, into YAML |
| 8 | Dashboard panels and the editing endpoints for the new keys | Each panel writes a one-key diff and the next request behaves | Done; Edit details gains a Behaviours section (pagination, rate limit, download name, and uploads on routes that take a body), open when the route has one; the state editor gains download and upload speeds. The routes pane shows a one-line summary, like "Rate limit 5 per 1m by client · Uploads up to 5MB of image/png". `PATCH …/routes/{id}` takes `paginate`, `rateLimit`, `download` and `upload` (null removes), and `PATCH …/states/{state}` takes `speed` and `uploadSpeed`. Written through 10a's engine, so each is a one-key diff, checked first and hash-guarded |
| 9 | Example: storefront gains a paged list, a rate-limited route, an invoice download and an avatar upload | `mockmachina lint` is clean; the Flutter example still passes | Done; `GET /orders` pages by cursor (5 a page, 23 orders), `GET /products` allows 30 requests a minute and answers with its `too_many` state, `GET /orders/{id}/invoice.pdf` downloads a real one-page PDF (with `slow_download` and `cut_off` states), and `POST /me/avatar` takes a PNG or JPEG photo up to 2MB (with `slow_upload` and `stalled`). Checked with curl on a copy: `curl -OJ` saved `invoice-o_1001.pdf`; a GIF got 415; 2.1 MB got the route's 413 once `--max-body` allowed it, and the server-wide 413 before. Found on the way: paged items are now written compact, so copies and file items read alike. Lint clean; the Flutter example's 11 tests pass |
| 10 | Docs (`file-format.md`, `dashboard.md`), checklist rows, changelog; Chrome run in light, dark and 390 px | Every new row ticked | Done; a section per behaviour in `file-format.md` (each example is loaded by the docs test), the storefront README, `dashboard.md`, `control-api.md`, checklist rows 39–43 and the changelog. Rows 39–43 pass in headless Chrome against a storefront copy, with git diffs of one line per save. Fixed on the way: form fields in the editor dialogs now fill their column and shrink with it; before, selects overlapped the next field, and at 390 px inputs, the owners fields included, spilled out of the dialog |

### Tests, exit criteria and risks

- **Exit:** each behaviour is reachable from YAML alone and from the dashboard; `curl` shows the documented headers; lint catches every bad value; existing projects load and answer byte for byte as before.
- **Risk: slow writes tie up the server.** Speeds and stalls run on the request's context and the mock's clock; a client that goes away ends them, and tests use the fake clock instead of sleeping.
- **Risk: paging changes existing answers.** It only applies to routes that say `paginate:`; golden tests guard the rest.

## Phase 11: runtime controls

### Goal and scope

Let a running mock be steered from the dashboard without touching files: which routes go to the real backend, how bad the network is, and what's happening on each route right now. Decisions accepted on 2026-12-30. Ships in 0.5.0 with Phase 12.

**In scope**

- A Serve toggle per HTTP route (By status, Mock, Real backend), in memory, and `serve: auto` in the file format.
- Network profiles (Normal, Slow 3G, Flaky, Offline), from a top-bar selector, `X-Mock-Network` per request, and `network:` in scenarios.
- A rendered preview of any state, with a seed and a locale, that has no side effects.
- "Traffic for this route" on the route pane.
- A live view of open WebSocket and SSE sessions.

**Out of scope**

- Try it for WebSocket and gRPC (connect, send, call): later.
- A controllable clock: dropped with the simulators.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P11-1 | Serve toggle | In memory, like pins: it lasts until you switch back, reset or restart, and files don't change. "Make default" writes `serve:` through the 10a editor. `serve: auto` joins the file format: routes whose contract status is `implemented` go to the real backend, others are mocked. With no backend set (`proxy`), the toggle is disabled with a note. A request asking for a state (`X-Mock-State`, `?__state=`) or a scenario still gets the mock, as `serve: proxy` already does | Same model as pins, so `git status` stays clean; `auto` is the mockup's default and follows the contract |
| P11-2 | Network profiles | Normal: as the states say. Slow 3G: adds 400ms ± 200ms and sends at 50KB/s. Flaky: adds 0–1.5s and resets 1 in 10 connections. Offline: resets every connection. Seeded, so runs repeat. They apply to mock and proxied answers, never to the dashboard or control API. The selector sets the mock-wide profile in memory (reset puts back Normal); `X-Mock-Network: slow` picks one for a request; a scenario's `network:` applies with it, and "Save current states" saves it | Covers the mockup's three plus offline; per-request headers let a test pick one without touching shared state |
| P11-3 | Preview | `GET /__mockmachina/routes/{id}/states/{state}/preview?seed=&locale=` renders the state's headers and body with templates filled from a sample request (the route's `examples`, a sample body from the request schema). It doesn't count a call, set variables, fire webhooks or mark coverage | The mockup's "same seed, same data" panel, safe to open any number of times |
| P11-4 | Route traffic | The route pane lists that route's latest requests from the history and follows new ones over the existing live stream, filtered by route | No new storage; the same rows as Traffic |
| P11-5 | Live sessions | The server keeps open WebSocket and SSE sessions (route, state, opened, client, messages in and out, the last 20 messages) in memory; `GET /__mockmachina/sessions`, and a Sessions section on stream routes that updates live | What the app's socket is doing, while it does it |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | This section and the status table | Decisions accepted | Done |
| 2 | `serve: auto` and the runtime Serve override (`Memory`, `PUT`/`DELETE /__mockmachina/routes/{id}/serve`), honoured by the server | Table tests: each mode, auto by status, a state header still mocks, reset clears | Done; `Route.FromBackend(override)` decides; proxy and auto are refused with 409 `no_backend` when there's none (the `--proxy` flag, else `config.yaml`'s `proxy`). The routes JSON gains `serve` for HTTP routes. Also fixed a flaky WebSocket test that gave up after 20 messages while timer pushes queued |
| 3 | Serve toggle on the route pane, Make default | One-key diff on Make default; disabled without a backend | Done; By status, Mock and Real backend under the owners line, a note saying where requests go, and, while overridden, "Back to the file's …" and "Make … the default" (`RouteEdit.Serve`; `mock` removes the key) |
| 4 | Network profiles in the server, `X-Mock-Network`, `PUT /__mockmachina/network`, scenarios' `network:` | Seeded tests for each profile; the control API and dashboard unaffected | Done; `server/network.go`. A request's profile is `X-Mock-Network`, then its `X-Mock-Scenario`'s network, then the mock-wide one; an unknown name answers 400 `unknown_network`. Slow caps the body at 50KB/s alongside a state's own `speed` (the slower wins) and paces proxied answers too; streams get the delay and drops, not the cap. A scenario can now be network-only; applying one sets its network (normal when it has none). Traffic records the profile. `GET`/`PUT /__mockmachina/network`. gRPC isn't affected yet |
| 5 | Network selector in the top bar; Save current states saves it; Settings shows it | Selecting Slow 3G slows the next request; a saved scenario carries it | Done; the selector posts on change and answers with a toast saying what the profile does, so the page doesn't reload. Save current states writes `network:` when it isn't normal, and saves with only a network when nothing is pinned. Settings lists the profile. The top bar's backend pill now also honours `--proxy` |
| 6 | Preview endpoint and panel | No call, variable, webhook or coverage change after previews; same seed gives the same body | Done; `server.PreviewState` fills templates from a sample request (the route's `examples`, or the parameter's name), and `GET /__mockmachina/routes/{id}/states/{state}/preview?seed=&locale=` serves it; the seed defaults to the mock's. On the Response tab, templated states get a "Preview with templates filled in" panel with seed and locale, loaded when opened and on each change |
| 7 | Traffic for this route | Golden; new requests appear live | Done; the pane lists the route's last 20 requests and takes new ones from the page's live stream. Rows carry `data-route`, and `app.js` drops other routes' rows for a list with `data-route`, so moving between routes needs no new stream. The live check is in the Chrome run (step 9) |
| 8 | Live sessions: tracking, `GET sessions`, the Sessions section | A WebSocket test sees its messages listed; closing removes the session | Done; `server/sessions.go` keeps open WebSocket and SSE connections in `Memory` (reset leaves them: they're connections, not settings), recording what the mock sends and, for WebSockets, what the app sends, the last 20 messages each cut to 4 KB. `GET /__mockmachina/sessions?route=`. Stream routes get a Live sessions section that refreshes every 2 seconds |
| 9 | Docs, checklist rows, changelog; Chrome run in light, dark and 390 px | Every new row ticked | Done, apart from the changelog, which waits until 0.4.0 is cut so the entries land under 0.5.0. Docs in `scenarios.md` (Bad networks), `file-format.md`, `control-api.md` and `dashboard.md`; checklist rows 44–49 pass in headless Chrome against a storefront copy with a real backend (Python's http.server), at 1280 and 390 px, light and dark. The storefront's `bad-network-day` uses `network: slow`. Followed up: gRPC calls now take network profiles too (a drop answers `UNAVAILABLE`), and the top bar fits one row at 1280 px with a backend set (the search box shrinks first, the backend pill shows just the host, and the address pill hides below 1200 px); at 1024 px it wraps |

### Tests, exit criteria and risks

- **Exit:** every control works from the dashboard and the control API, changes nothing on disk unless asked (Make default), and reset puts everything back.
- **Risk: profiles hurting the dashboard.** They apply in the route handler only; the control API and dashboard are served before it.
- **Risk: sessions growing without bound.** Closed sessions are dropped; each keeps at most 20 messages, each cut to 4 KB.

## Phase 12: recording real responses

### Goal and scope

Turn what the real backend actually answers into states, so a contract fills itself from reality instead of guesswork, without ever writing anyone's personal data into the repository. Decisions accepted on 2026-12-30. Ships in 0.5.0.

**In scope**

- "Record real responses" on Traffic, and `POST`/`DELETE /__mockmachina/recording`.
- Recordings of proxied answers, with personal data swapped for fakes as they're captured.
- "Save as state" (or New route when no route matches), through the add-state and add-route writers.

**Out of scope**

- Recording straight to files, and a `start --record` flag: later, if wanted.
- Recording WebSocket, SSE and gRPC traffic.

### Decisions

| # | Question | Decision | Why |
| --- | --- | --- | --- |
| P12-1 | How recordings become states | While recording, the last 50 proxied answers are kept in memory (status, headers, body up to 1 MB, the matching route if any). Each has "Save as state", which adds a state through `AddStateWith` (lint-checked, a big body to a body file), or New route when none matched. Nothing is written without a click | Reviewed, deliberate additions; the files stay the source of truth |
| P12-2 | Personal data | Always swapped as an answer is captured, with no switch to turn it off: emails, phone numbers, card numbers (by Luhn), JWTs, long tokens, and the values of fields named like `password`, `token`, `secret`, `apiKey` become seeded fakes; `Set-Cookie`, `Authorization` and similar headers are dropped. Each recording lists what was swapped. Raw values are never kept, not even in memory | A recording can be committed safely; there's no way to leak by forgetting a setting |
| P12-3 | State names | Suggested from the status (`recorded`, `recorded_404`), editable in the dialog; taken names are refused by the writer | Readable defaults, no surprises |

### Build order

| # | Task | Done when | Status |
| --- | --- | --- | --- |
| 1 | This section | Decisions accepted | Done |
| 2 | `internal/scrub`: swap personal data in JSON and text bodies and headers, reporting each swap | Table tests for every kind, nested and in arrays; same seed, same fakes; nothing else changes | Done; no seed needed: fakes are numbered in the order values are found, and the same value always gets the same fake within a recording (`user1@example.com`, `+1 555 0101`, the test card `4242424242424242`, a fake JWT, `tok_fake_…`, `secret_N`). JSON keeps its key order; swaps report the JSON path. Cards need the Luhn check; UUIDs, IP addresses, dates and JSON numbers are left alone. Credential headers are dropped |
| 3 | Recorder: capture proxied answers while on, scrubbed, in a ring of 50; `POST`/`DELETE recording`, `GET recordings` | Raw values never stored; the ring drops the oldest | Done; `server/record.go` copies each backend answer in the reverse proxy's `ModifyResponse` (the app still gets it byte for byte), unzips gzip for the copy, scrubs body and headers, and keeps the result in `Memory`; a body over 1 MB is marked too big. The matching route rides in the request's context. Reset stops recording and clears the recordings, like the request history. Starting needs a backend (409 `no_backend`) |
| 4 | Save as state and New route from a recording (`POST /__mockmachina/recordings/{n}/save`) | The state lints clean and serves the recorded answer | Done; through `AddStateWith`, or `AddRoute` when no route matched, so both are lint-checked. The state keeps the status (unless 200), the scrubbed JSON body and descriptive headers (Cache-Control, ETag, Location, Retry-After and the like). The name defaults to `recorded` (`recorded_404` for other statuses, numbered when taken). A new route's path turns id-like segments into parameters (`/orders/o_1001` → `/orders/{id}`; `v2` stays). Only JSON bodies, or none, can be saved for now (422 `not_json`) |
| 5 | Traffic: Record button, recordings panel with what was swapped, the Save dialog | Golden; a save writes a one-state diff | Done; the panel shows only when there's a backend, refreshes every 2 seconds while recording, lists each recording's route (or "no route"), size and what was swapped (by JSON path), and marks saved ones. Save as state opens a dialog with the suggested name, the swap list, and the route or new path it will write; saving answers with a toast and refreshes the panel. A Lucide `circle-dot` icon was added to the sprite |
| 6 | Docs, checklist rows, changelog; Chrome run | Every new row ticked | Done; `dashboard.md` has "Recording real responses" with what's swapped and, plainly, what isn't caught; `control-api.md` lists the endpoints; checklist rows 50–53; the changelog. Rows 50–53 pass in headless Chrome against a storefront copy with Python's http.server as the backend. Saving an answer that doesn't match the route's response schema is refused with lint's message in the dialog, as it should be |

### Tests, exit criteria and risks

- **Exit:** recording a real backend and saving its answers gives lint-clean states with no personal data in them.
- **Risk: a kind of personal data the scrubber misses.** The swap list is shown before every save, the patterns are tested against a corpus of realistic payloads, and the docs say plainly what is and isn't caught.
