# Control API

A running mock answers a small HTTP API under `/__mockmachina/` on its own port. Tests and scripts use it to see the routes, switch a route's state, put everything back the way it started, and watch requests as they happen. Nothing extra to start or configure: if `mockmachina start` serves `http://localhost:4001`, the API is at `http://localhost:4001/__mockmachina/`.

| Request | What it does |
| --- | --- |
| `GET /__mockmachina/routes` | Every route: id, method, path, mode, active state, state names, its pin if it has one, its owners, and how many calls it has had since start or reset |
| `GET /__mockmachina/routes/{id}` | One route |
| `PUT /__mockmachina/routes/{id}/state` | Pin the route to a state: `{"state": "empty"}` |
| `DELETE /__mockmachina/routes/{id}/state` | Remove the pin |
| `POST /__mockmachina/reset` | Remove every pin and the applied scenario, and clear call counts, variables, CRUD collections, the request history and coverage |
| `GET /__mockmachina/requests` | The newest 500 requests, newest first, with how many requests and errors there have been since start or reset |
| `GET /__mockmachina/coverage` | For each route, the states the mock has served since start or reset, and the ones it hasn't |
| `POST /__mockmachina/coverage/next` | Pin the first state nobody has seen yet, and name it |
| `GET /__mockmachina/collections` | Every CRUD collection: its id field, seed file, routes and how many items it holds now |
| `GET /__mockmachina/collections/{name}` | One collection, with its items |
| `POST /__mockmachina/collections/{name}` | Add one item, as `POST` on the CRUD route would |
| `DELETE /__mockmachina/collections/{name}/{id}` | Remove one item, as `DELETE` on the CRUD route would |
| `GET /__mockmachina/scenarios` | Every scenario with its states, and which one was applied last |
| `POST /__mockmachina/scenarios` | Save the current pins as a new scenario file: `{"name": "checkout-fails", "title": "…", "description": "…"}` |
| `POST /__mockmachina/scenarios/{name}/apply` | Put the whole mock into a scenario |
| `GET /__mockmachina/events` | A server-sent event stream: one `request` event per request the mock answers, and a `reload` event when the project changes |
| `GET /__mockmachina/docs/` | API docs for the routes, in Swagger UI |
| `GET /__mockmachina/openapi.yaml` | The routes as an OpenAPI 3.1 file, as `mockmachina export` writes it |
| `GET /__mockmachina/healthz` | `{"status":"ok","routes":14}`, to anyone, for health checks |
| `GET /__mockmachina/metrics` | Requests and timings in Prometheus's text format ([hosting](hosting.md#on-a-container-platform)) |
| `POST /__mockmachina/routes` | Add a route ([editing](#editing-files)) |
| `PATCH /__mockmachina/routes/{id}` | Change a route's summary, status, owners, active state, `paginate`, `rateLimit`, `download` or `upload` |
| `DELETE /__mockmachina/routes/{id}` | Delete a route |
| `POST /__mockmachina/routes/{id}/states` | Add a state |
| `PATCH /__mockmachina/routes/{id}/states/{state}` | Change a state's status, latency, jitter, fault, headers, body, `speed` or `uploadSpeed` |
| `DELETE /__mockmachina/routes/{id}/states/{state}` | Delete a state |
| `PUT /__mockmachina/collections/{name}/{id}` | Replace a CRUD item, as `PUT` on its route would |
| `PATCH /__mockmachina/config` | Change `config.yaml`'s proxy, seed or locale |
| `POST /__mockmachina/import` | Import an OpenAPI, Swagger or Postman spec sent as the body |
| `GET /__mockmachina/postman.json`, `postman-environment.json` | The routes as a Postman collection and environment |
| `PUT /__mockmachina/routes/{id}/serve` | Serve an HTTP route from `mock`, `proxy` (the real backend) or `auto` until reset: `{"serve": "proxy"}`. 409 `no_backend` without a backend |
| `DELETE /__mockmachina/routes/{id}/serve` | Back to the file's `serve` |
| `GET /__mockmachina/network`, `PUT /__mockmachina/network` | The [network profile](scenarios.md#bad-networks) for every request: `{"network": "slow"}` (`normal`, `slow`, `flaky`, `offline`) |
| `GET /__mockmachina/routes/{id}/states/{state}/preview` | The state's headers and body with templates filled in from a sample request, `?seed=&locale=`; nothing is served or counted |
| `GET /__mockmachina/sessions` | Open WebSocket and SSE connections and their last 20 messages, `?route=` for one route |
| `POST /__mockmachina/recording`, `DELETE /__mockmachina/recording` | Start or stop [recording real responses](dashboard.md#recording-real-responses); 409 `no_backend` without a backend |
| `GET /__mockmachina/recordings` | What's been recorded, newest first, already scrubbed, with `swaps` saying what was replaced |
| `POST /__mockmachina/recordings/{n}/save` | Save recording `n` as a state of its route, or as a new route: `{"name": "recorded"}` (optional) |

Route paths under `/__mockmachina/` are reserved; `lint` and `start` report one as a problem.

The [dashboard](dashboard.md) at `/__mockmachina/ui/` does all of this from a browser.

## Switching states

```sh
curl -X PUT localhost:4001/__mockmachina/routes/users.list/state -d '{"state": "empty"}'
```

```json
{"id":"users.list","method":"GET","path":"/users","mode":"active","active":"success","states":["success","empty","unauthorized"],"pinned":"empty"}
```

A pin lives in the running server's memory. It survives hot reloads and lasts until you remove it, call reset or stop the server, and it never touches your files, so `git status` stays clean while a test suite flips states.

For each request, a pin comes after `X-Mock-State`, `?__state=` and `X-Mock-Scenario`, and before rules, modes and `active`. One request can still ask for a different state.

To change the default in the routes file instead, as `mockmachina state set` does, add `"persist": true`:

```sh
curl -X PUT localhost:4001/__mockmachina/routes/users.list/state -d '{"state": "empty", "persist": true}'
```

The file's `active` line changes, the server reloads it, and any pin on that route is removed.

## Errors

Errors are JSON, with the closest match when a name is mistyped:

```json
{"error":"unknown_state","route":"users.list","state":"emty","valid":["success","empty","unauthorized"],"hint":"did you mean \"empty\"?"}
```

| Status | `error` | When |
| --- | --- | --- |
| 400 | `bad_request` | The body isn't what the endpoint takes, like `{"state": "<name>"}` |
| 400 | `bad_name` | A scenario name that isn't lowercase letters, digits and dashes |
| 400 | `invalid_body` | An item that isn't one JSON object |
| 400 | `no_pins` | Saving a scenario with nothing pinned |
| 400 | `unknown_state` | The route has no such state |
| 401 | `forbidden` | Another machine sent no token, or the wrong one |
| 403 | `forbidden` | A browser page from another site, or another machine when no token is set |
| 404 | `unknown_route` | No route has that id |
| 404 | `unknown_collection` | No CRUD route uses that collection |
| 404 | `unknown_item` | The collection has no item with that id |
| 404 | `unknown_scenario` | No scenario file has that name |
| 404 | `nothing_unseen` | Every state has been served; reset to start again |
| 404 | `not_found` | No such endpoint; the body lists the endpoints |
| 409 | `conflict` | The collection already has an item with that id |
| 409 | `exists` | A scenario file with that name already exists |
| 409 | `not_saved` | `persist` couldn't write the file, for example because it has problems |

## Live events

```sh
curl -N localhost:4001/__mockmachina/events
```

```text
event: request
data: {"time":"2026-10-14T09:12:03.512Z","method":"GET","path":"/users","status":200,"route":"users.list","state":"empty","reason":"control","duration_ms":3}
```

`duration_ms` is how long the mock took, from receiving the request to finishing the response, including any `latency`. For a WebSocket or SSE stream it's the time to open the stream, and for a webhook it's the time the call to your URL took.

`reason` says why the state was chosen: `header`, `query`, `scenario` (the `X-Mock-Scenario` header), `control` (a pin), `rule` (with `rule`, its number), `sequential`, `random`, `rate limit` or `active`. Other fields appear when they apply: `grpc_code`, `problem`, `suggestion`, `fault`, `detail`, `proxied`, `webhook` and `network` (the profile, when not normal). HTTP, WebSocket, SSE, GraphQL, gRPC and webhook requests all show up.

When a routes file is saved and the project reloads, the stream sends:

```text
event: reload
data: {}
```

Fetch `routes` again to see the change. Pins survive a reload.

The stream never slows the mock down. A listener that falls more than 64 events behind misses events until it catches up.

## Request history

```sh
curl localhost:4001/__mockmachina/requests
```

```json
{"total":42,"errors":3,"requests":[{"time":"2026-10-14T09:12:03.512Z","method":"GET","path":"/users","status":200,"route":"users.list","state":"empty","reason":"control","duration_ms":3}]}
```

`requests` holds the newest 500, newest first, in the same shape as the events. `total` and `errors` count every request since the mock started or was reset, including ones that have dropped out of the list. A request counts as an error when its status is 400 or above, its gRPC code isn't `OK`, a fault was injected, or the mock reported a problem with it, such as no matching route or a client that left early.

## Coverage

```sh
curl localhost:4001/__mockmachina/coverage
```

```json
{"served":4,"total":12,"percent":33,"unseen":8,"error_served":1,"error_total":5,"routes_covered":1,"routes_total":4,"routes":[{"id":"users.list","method":"GET","path":"/users","served":["success","empty"],"unserved":["unauthorized"]}]}
```

Coverage answers "which screens haven't we seen yet?" A state counts once the mock has answered a request with it, whatever picked it: a header, a pin, a rule, a mode or `active`. It doesn't count when the request named a state the route doesn't have, failed validation, or left before the response. Webhooks and proxied requests don't count. `percent` is rounded down.

An error state answers with a status of 400 or above, a gRPC code other than `OK`, or a fault. A route is covered once every one of its states has been served.

Coverage measures the mock's answers, not your app's code. Reset starts it again.

To work through the gaps, ask for the next one:

```sh
curl -X POST localhost:4001/__mockmachina/coverage/next
```

```json
{"route":"users.list","state":"unauthorized"}
```

It pins the first state not served yet, taking routes in id order and then states in file order, and leaves other pins alone. Asking again before a request reaches that state names the same one. When nothing is left it answers `404` with `nothing_unseen`.

## CRUD collections

```sh
curl localhost:4001/__mockmachina/collections/cart
```

```json
{"name":"cart","id_field":"id","seed":"data/cart.json","routes":["CRUD /cart"],"count":2,"items":[{"id":"c_1","sku":"TEE"},{"id":"c_2","sku":"SCARF"}]}
```

To add an item, POST it as your app would:

```sh
curl -X POST localhost:4001/__mockmachina/collections/cart -d '{"sku":"HAT","qty":1}'
```

It answers `201` with the item. A missing id is filled in, and an id the collection already has answers `409` with `conflict`. Like the CRUD route, it changes memory only, never the seed file.

These show what the running mock holds, including whatever your app has added, changed or removed. `seed` appears when the collection started from a `data/` file. Deleting an item answers `204`, or `404` with `unknown_item`. A collection's name comes from its routes, so you can see it before the app makes its first request. Reset puts every collection back to its seed.

## Scenarios

```sh
curl -X POST localhost:4001/__mockmachina/scenarios/checkout-fails/apply
```

```json
{"applied":"checkout-fails","scenarios":[{"name":"checkout-fails","title":"Checkout fails","states":[{"route":"payments.create","state":"declined"},{"route":"orders.list","state":"success"}]}]}
```

Applying a [scenario](file-format.md#scenarios) removes every pin, then pins each route the scenario names to its state. Routes it doesn't name answer as they normally would. `applied` names the last scenario applied until reset; pinning or unpinning a route afterwards doesn't clear it. An unknown name answers `404` with `unknown_scenario` and the closest name.

To apply a scenario to one request only, without changing the server, send the `X-Mock-Scenario` header instead.

To turn what's pinned now into a scenario, save it:

```sh
curl -X POST localhost:4001/__mockmachina/scenarios -d '{"name":"checkout-fails","title":"Checkout fails"}'
```

```json
{"name":"checkout-fails","file":"scenarios/checkout-fails.yaml","states":2}
```

This writes `.mockmachina/scenarios/checkout-fails.yaml` with every pinned route and its state, ready to commit. It never overwrites a file: a name that's taken answers `409` with `exists`, a name that isn't lowercase letters, digits and dashes answers `400` with `bad_name`, and nothing pinned answers `400` with `no_pins`. The mock reads the new file on its next hot reload, like any other edit.

## Editing files

The editing endpoints change your files as the [dashboard](dashboard.md#editing) does: one key at a time, checked against the whole project before anything is written, and never over a change made since you read the file.

```sh
curl -X PATCH localhost:4001/__mockmachina/routes/users.list/states/empty -d '{"status": 503, "latency": "2s"}'
```

```json
{"file":"routes/users.yaml","hash":"9f3c…"}
```

- **Only the fields you send change.** A field set to `null`, `""` or `0` is removed from the state.
- **Behaviours** take the [file format's](file-format.md#pages) shapes, with sizes, speeds and windows as text: `{"paginate": {"style": "page", "size": 10}, "rateLimit": {"limit": 60, "per": "1m", "by": "token"}, "upload": {"max": "5MB", "types": ["image/png"]}, "download": "invoice.pdf"}` on a route, `{"speed": "200KB/s", "uploadSpeed": "stall"}` on a state. `null` (or `""`) removes one.
- **`hash`** is the file's SHA-256 as you last saw it, from the previous answer. Send it back, and an edit made since then is refused with `409` `stale` instead of being overwritten. Leave it out to skip the check.
- **`?dry_run=1`** checks without writing.
- **An edit that would break the project** answers `422` `invalid` with `problems`, the lines `lint` would print. Nothing is written.

```sh
curl -X POST localhost:4001/__mockmachina/routes -d '{"method": "GET", "path": "/health", "states": [{"name": "ok", "body": {"up": true}}]}'
curl -X DELETE 'localhost:4001/__mockmachina/routes/users.list/states/full?active=empty'
curl -X POST 'localhost:4001/__mockmachina/import?dry_run=1&name=shop.yaml' --data-binary @shop.yaml
```

Deleting the active state needs `active`, the state that takes over. In [hosted mode](hosting.md#hosted-mode) every editing endpoint answers `403` `hosted`.

## Who can use it

Requests from the same machine to `localhost`, `127.0.0.1` or `[::1]` need nothing. That covers tests, scripts, the iOS Simulator, and the Android emulator through `adb reverse`.

The address matters as well as the machine. A website can point its own name at `127.0.0.1` and send requests that come from your machine, so a request that names any other host needs the token too.

Requests from other machines need `Authorization: Bearer <token>`. When `--host` makes the mock reachable from the network, `start` prints the token:

```text
control API on http://0.0.0.0:4001/__mockmachina/; other machines send "Authorization: Bearer 6QXK2G…"
```

Set `MOCKMACHINA_CONTROL_TOKEN` to choose the token yourself; `start` then prints the variable's name instead of its value. In Docker, requests from the host come from the container network, not loopback, so they need the token too:

```sh
docker run -e MOCKMACHINA_CONTROL_TOKEN=secret -p 4001:4001 -v "$PWD/.mockmachina:/mock/.mockmachina" ghcr.io/demola234/mockmachina
curl -H 'Authorization: Bearer secret' localhost:4001/__mockmachina/routes
```

The API docs and the OpenAPI file follow the same rules. A browser signed in to the [dashboard](dashboard.md#from-another-machine) can open them too: the dashboard's cookie reaches every page under `/__mockmachina/`, but the JSON API still needs the header.

A request that came through a proxy, carrying `Forwarded`, `X-Forwarded-*` or `X-Real-IP`, never counts as coming from this machine, even when the proxy connects from loopback. Behind a reverse proxy, send the token; with `--trusted-proxy`, the client the proxy names is what counts. See [hosting](hosting.md#behind-a-reverse-proxy).

In [hosted mode](hosting.md#hosted-mode), actions that write files (`persist: true`, `POST /__mockmachina/scenarios`) answer `403` with `hosted`.

A browser page from another site can't use the API, even on your machine. Any request whose `Origin` doesn't match the mock's own address is refused.

## In Flutter tests

Pin a state before a test and reset after it:

```dart
Future<void> pin(Uri mock, String route, String state) async {
  final client = HttpClient();
  final request = await client.putUrl(mock.resolve('/__mockmachina/routes/$route/state'));
  request.write(jsonEncode({'state': state}));
  final response = await request.close();
  await response.drain<void>();
  client.close();
  if (response.statusCode != 200) {
    throw StateError('pinning $route to $state: ${response.statusCode}');
  }
}

Future<void> reset(Uri mock) async {
  final client = HttpClient();
  await (await client.postUrl(mock.resolve('/__mockmachina/reset'))).close();
  client.close();
}

void main() {
  tearDown(() => reset(baseUrl));

  testWidgets('shows the empty message', (tester) async {
    await pin(baseUrl, 'users.list', 'empty');
    // pump the screen and expect the empty state
  });
}
```

A pin applies to every request, including ones the app makes on its own, so this works for flows where you can't add `X-Mock-State` to each request.
