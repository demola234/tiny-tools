# Dashboard

A running mock serves a dashboard on its own port. Open the address `start` prints:

```text
dashboard on http://127.0.0.1:4001/__mockmachina/ui/
```

Opening the mock's own address, `http://127.0.0.1:4001/`, in a browser takes you there too. Only a browser opening the page is sent on: your app, curl and tests still get the mock's answer for `/`, and a route at `/` or a `--proxy` target always wins.

There's nothing to install and nothing to configure. The page is part of the `mockmachina` binary, works offline, and talks only to the mock that served it.

![The Routes view: storefront's routes on the left, and POST /checkout pinned to busy on the right](images/dashboard-routes.png)

## What you can do

| View | What it shows | What you can change |
| --- | --- | --- |
| Overview | Routes and pins, requests and errors since start or reset, states served, the applied scenario, the newest requests, routes by contract status | Show only errors in the newest requests; each card and status links to its view |
| Routes | Every route by resource, with the state it's serving; one route's owners and call count, its latest requests as they happen, open WebSocket and SSE sessions with their messages, and for any of its states the response, a preview with templates filled in, the rules that pick it, its webhooks and a curl command that works | Look at any state, pin one, remove a pin, or make the pinned state the file's default; serve the route from the mock or the real backend; edit a state, add a route or a state, edit a route's details, delete a state or a route ([editing](#editing)) |
| Traffic | Every request as it arrives: time, method, path, state, why that state, status and duration; with a backend set, the answers it recorded from it | Filter by errors, real backend or webhooks; pause; clear the view; [record real responses](#recording-real-responses) and save them as states |
| Data | Each CRUD collection, its endpoints and seed file, and its items as a table | Add, edit and delete items; reset data and counters |
| Scenarios | Each scenario's routes and states, which one is applied, and commands to use it from a test | Apply a scenario; save the current pins as a new scenario |
| Coverage | States seen, error states seen, states never seen, routes fully covered, and each route's states | Serve a state nobody has seen, or the next one in order; copy a QA checklist of the gaps; reset and start again |
| API docs | Swagger UI for the current routes, at `/__mockmachina/docs/`, and the OpenAPI file at `/__mockmachina/openapi.yaml` | Nothing; both follow your files as they change |
| Settings | What the mock runs with (address, real backend, seed, locale, headers, validation, how the control token is set) and where each value came from | The dashboard's theme, and `config.yaml`'s proxy, seed and locale. Host and ports stay in the file, since moving needs a restart; the token's value is never shown |

The top bar's **Network** selector makes every answer arrive [as on a slow, flaky or missing connection](scenarios.md#bad-networks), until you switch back or reset; **Save current states** keeps it in the scenario. Its **New** menu adds a route or a state, or opens **Import / Export**: preview and import an OpenAPI, Swagger or Postman file as `mockmachina import` would, or download the routes as OpenAPI or a Postman collection and environment.

Rules, webhooks, streams, gRPC settings and schemas aren't editable here yet; they stay in your editor.

**Looking and pinning.** Clicking a state on Routes only shows it: its response, the rules that pick it and its webhooks, in tabs. The mock keeps answering as before. "Pin …" makes the route answer with that state until you remove the pin, reset, or stop the server; a dot marks the state the route is serving now. Grey states on Coverage still pin when clicked, since serving them is the point there.

**Pins and the default.** A pin never touches your files, so `git status` stays clean. Two actions write a file:

- "Make … the default" changes the route's `active` line, as `mockmachina state set` does, and removes the pin.
- "Save current states" writes every pin to a new `.mockmachina/scenarios/<name>.yaml`. It never overwrites a file, and the new scenario's card appears when the mock reloads it.

**Working through coverage.** Click a grey state on Coverage to pin it, then open that screen in your app; it turns green after the next request reaches it. "Serve next unseen" does the same for the first gap, taking routes in id order and then states in file order. "Copy QA checklist" gives the gaps as a Markdown list for an issue or a pull request.

**Adding items.** "Add an item" on Data takes the JSON your app would POST, and follows the same rules: a missing id is filled in, and a duplicate id is refused. It changes memory only, never `data/`.

**Serve.** HTTP routes have **By status**, **Mock** and **Real backend** under their owners. The choice lasts until you switch back, reset or stop the mock, like a pin; **Make … the default** writes `serve:` to the file. By status sends routes whose contract is `implemented` to the real backend. Without a backend (`proxy` in `config.yaml`, or `--proxy`) only Mock is offered.

**Preview.** A state with `{{ }}` templates has **Preview with templates filled in** on its Response tab: the body as a request would get it, from a seed and a locale you can change. The same seed always gives the same data, and a preview doesn't count as a request.

**Reset** removes every pin and the applied scenario, and clears call counts, variables, CRUD collections, the request history and coverage. The page reloads with everything back to how the mock started.

**Hot reloads.** Save a routes or scenario file and the page updates by itself. Pins survive the reload.

## Editing

The dashboard changes your files the way a careful person would:

- **One key at a time.** Saving a state's status changes the `status:` line and nothing else. Comments, blank lines and the order of everything you didn't touch stay exactly as they were, so the git diff is the change you made. Only the fields you changed in a form are written: an untouched body keeps its formatting. A state written on one line, like `empty: { status: 204 }`, is rewritten as a block when you edit it.
- **Checked before it's written.** Every save loads the whole project with the change first. If it would give any file a problem (a status that isn't one, a latency over a minute, a scenario naming a state you're deleting), nothing is written and the dialog shows the problems. The dialogs check as you type, too.
- **Never over your editor.** A dialog remembers the file as it was when it opened. If the file changes on disk before you save, from your editor or another dashboard, the save is refused with "changed on disk since you opened it; reopen it".

What you can do, all from the Routes page unless it says otherwise:

| Action | Where | What it writes |
| --- | --- | --- |
| Edit a state | **Edit** on the Response tab | Its status, latency and jitter, fault, download and upload speeds, headers and JSON body. A body kept in its own file is written there. Editing a state removes `generated: true`, since a person has now looked at it |
| Add a state | **New state** next to the states, or the **New** menu | A new state after the route's last one, as `mockmachina add` would |
| Add a route | **New** menu | A new route in `routes/<resource>.yaml` |
| Edit a route's details | **Edit details** in the pane's header | Its summary, contract status, owners and active state, and under **Behaviours** its [pagination, rate limit, download name and upload checks](file-format.md#pages). The pane shows the behaviours a route has in one line under its owners |
| Delete a state | The bin next to **Edit** | The state's lines and the comment lines just above it. A route keeps at least one state; deleting the active state asks which one takes over |
| Delete a route | **Edit details**, then **Delete this route** | The route's lines; a file left with no routes is removed |
| Edit a collection item | **Edit** on a row on Data | Memory only, as `PUT` on the collection's route would; `data/` doesn't change |
| Edit `config.yaml` | Settings | The proxy, seed and locale. The proxy and locale apply as soon as the mock reloads; a new seed applies on restart; `--proxy` and `--seed` flags win over the file |

The mock reloads the file you saved, as it does after any edit, and the page follows. In [hosted mode](hosting.md#hosted-mode) none of this is offered: a hosted mock's files come from a deployed commit.

![The Traffic view: requests with their state, why it was picked, status and duration](images/dashboard-traffic.png)

## Recording real responses

With a real backend set (`proxy` in `config.yaml`, or `--proxy`), Traffic has **Record real responses**. While it's on, every answer that comes from the backend (routes served from it, and paths no route covers) is kept, up to the last 50, until you stop, reset or restart. Nothing is written until you press **Save as state** on one: it becomes a state of the route it matched, or a new route when none did, with id-like path segments turned into parameters (`/orders/o_1001` becomes `/orders/{id}`). Like every edit, it's checked by lint first. For now only answers with a JSON body, or none, can be saved.

**Personal data never reaches memory, let alone your files.** Each answer is scrubbed as it's captured, and the raw values aren't kept anywhere. There's no switch to turn this off.

| Swapped for a fake | Example | Becomes |
| --- | --- | --- |
| Email addresses | `amaka@gmail.com` | `user1@example.com` |
| Phone numbers (9 to 15 digits, with a `+` or separators) | `+234 803 555 0142` | `+1 555 0101` |
| Card numbers that pass the Luhn check | `4111 1111 1111 1111` | `4242424242424242` |
| JWTs | `eyJhbGci…` | a fake JWT |
| Long tokens (32 or more letters and digits) | `sk_live_…` | `tok_fake_1_…` |
| Any value under a field named like a secret: `password`, `token`, `secret`, `apiKey`, `credential`, `pin`, `cvv`, `ssn`, `otp` | `"accessToken": "abc"` | `"accessToken": "secret_1"` |

`Set-Cookie`, `Cookie`, `Authorization`, `X-Api-Key` and similar headers are dropped. The same value always gets the same fake within one answer, so an id that appears twice still matches. Each recording lists what was swapped, by JSON path, before you save it.

**What it doesn't catch.** Names, street addresses, dates of birth, national ID numbers in formats it doesn't know, free text that describes a person, and personal data inside images or other binary bodies. UUIDs, IP addresses, dates and JSON numbers are left as they are. Read a recording before you commit it, as you would any change.

## Keyboard

| Keys | What they do |
| --- | --- |
| <kbd>⌘K</kbd> or <kbd>Ctrl K</kbd> | Search routes and views; <kbd>↑</kbd> <kbd>↓</kbd> to move, <kbd>↵</kbd> to open |
| <kbd>/</kbd> | Filter routes on the Routes view, or search anywhere else |
| <kbd>g</kbd> then <kbd>o</kbd> <kbd>r</kbd> <kbd>t</kbd> <kbd>d</kbd> <kbd>s</kbd> <kbd>c</kbd> | Go to Overview, Routes, Traffic, Data, Scenarios or Coverage |
| <kbd>p</kbd> | Pause or resume Traffic |
| <kbd>?</kbd> | Show the shortcuts |
| <kbd>esc</kbd> | Close a dialog |

## Phones and motion

Below about 760 pixels wide the sidebar moves into a drawer behind the menu button, and a route's details come before the list. New requests slide in and dialogs ease in; with your system's reduce-motion setting on, nothing moves.

## Live updates

The page keeps one connection to the mock for live events. The pill in the top bar says `live` while it's connected. If you stop the mock it says `disconnected, retrying`, and it reconnects when the mock comes back.

Traffic adds each request at the top and keeps the newest 500. Pausing holds new rows back and counts them; resuming fills the list in from the mock's history, so nothing is missed. "Clear view" empties the list on screen only.

Counts in the sidebar and on the Overview cards refresh when you move between views or a file reloads, not on every request.

## From another machine

On your own machine the dashboard needs nothing. When `--host` makes the mock reachable from the network, other machines sign in once with the control token:

```text
control API on http://localhost:4001/__mockmachina/; other machines send "Authorization: Bearer 6QXK2G…"
dashboard on http://localhost:4001/__mockmachina/ui/; other machines sign in with the token
```

On the other device, open `http://<your computer's address>:4001/__mockmachina/ui/` and paste the token. The dashboard keeps it in a cookie that page scripts can't read, that only this mock's pages under `/__mockmachina/` receive, and that's sent over HTTPS only when the mock serves HTTPS. It opens the dashboard and the API docs; the JSON API ignores it and still needs the header. Set `MOCKMACHINA_CONTROL_TOKEN` to choose the token yourself; see [who can use the control API](control-api.md#who-can-use-it).

## Safety

The dashboard follows the [control API](control-api.md)'s rules, and adds a few of its own:

- Requests from this machine must name it as `localhost`, `127.0.0.1` or `[::1]`. A website that points its own name at your machine needs the token like any other machine.
- A page from another site can't use the dashboard. Requests carrying another site's `Origin` are refused, and every change needs the `HX-Request` header that only the dashboard's own page sends.
- Every dashboard page sends a Content Security Policy that only allows the dashboard's own files. The API docs are a separate page, outside it, because Swagger UI starts itself with an inline script. Route names, paths and bodies from your project are always shown as text, never run.
- The dashboard's scripts (htmx 2.0.7 and its server-sent events extension 2.2.3) ship inside the binary. Nothing loads from the internet.

## Browsers

The dashboard is checked in Chrome, Safari and Firefox, in light and dark themes and at phone width; see the [browser checklist](dashboard-checklist.md).
