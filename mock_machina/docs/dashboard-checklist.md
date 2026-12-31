# Dashboard browser checklist

The Go tests check every page the server renders and every action it takes. They can't run htmx or the dashboard's own script in a browser, so this checklist covers that part. Run it before a release that changes anything under `internal/control/ui/`.

Set up with the storefront example, which has every kind of route, a CRUD collection and three scenarios:

```sh
cd examples/storefront
mockmachina start
```

Open `http://localhost:4001/__mockmachina/ui/` and work through the list in each browser. Then do it again in the other theme (the "Toggle theme" button, or your system setting) and at phone width (about 400 pixels wide, or a phone on your Wi-Fi).

| # | Check | Chrome | Safari | Firefox |
| --- | --- | --- | --- | --- |
| 1 | Overview shows 14 routes, the request and error counts, coverage and "none" for the scenario | ✓ | | |
| 2 | Routes: typing in the filter narrows the list; the protocol tabs show only CRUD, WebSocket or SSE routes | ✓ | | |
| 3 | Clicking a state chip shows that state without pinning it; "Pin …" pins it, and `curl localhost:4001/checkout -X POST -H 'Content-Type: application/json' -d '{"items":[{"sku":"TEE","qty":1}]}'` then answers with that state | ✓ | | |
| 4 | "Remove pin" goes back to the route's own state | ✓ | | |
| 5 | "Make … the default" changes the file's `active` line (`git diff`), and the pin disappears | ✓ | | |
| 6 | Try it's copy button copies a working curl command | ✓ | | |
| 7 | Traffic: a `curl` shows up at the top within a second, with its duration; each filter shows only its rows | ✓ | | |
| 8 | Pause holds rows back and counts them; resume fills them in; "Clear view" empties the list | ✓ | | |
| 9 | Data lists `cart_items`; deleting an item removes it from `curl localhost:4001/cart/items` | ✓ | | |
| 10 | Scenarios: applying `checkout-fails` pins its routes, and Overview names it | ✓ | | |
| 11 | Coverage ticks a state after a request reaches it; "Not fully served" hides finished routes | ✓ | | |
| 12 | Reset clears pins, the scenario, coverage, counts and data | ✓ | | |
| 13 | Saving a routes or scenario file updates the page without reloading it | ✓ | | |
| 14 | Stopping the mock shows "disconnected, retrying"; starting it again shows "live" | ✓ | | |
| 15 | <kbd>⌘K</kbd> finds a route and <kbd>↵</kbd> opens it; <kbd>g</kbd> <kbd>t</kbd>, <kbd>p</kbd> and <kbd>?</kbd> work | ✓ | | |
| 16 | Everything above works with the keyboard alone |  | | |
| 17 | The browser console shows no errors and no Content Security Policy violations | ✓ | | |
| 18 | From another device, with `start --host 0.0.0.0`: the sign-in page refuses a wrong token, accepts the right one, and the dashboard works | ✓ | | |
| 19 | Overview: the contract status panel counts routes by status and each links to a filtered Routes list; the Errors tab shows only error rows, live too | ✓ | | |
| 20 | Routes: the pane shows owners, the call count (it goes up with a `curl` and back to 0 after reset) and the shown state's webhooks | ✓ | | |
| 21 | Coverage: the four cards match the rows; clicking a grey state pins it; "Serve next unseen" names the state it pinned; "Copy QA checklist" copies the gaps | ✓ | | |
| 22 | Scenarios: "Save current states" writes `scenarios/<name>.yaml` (`git status`) and its card appears without reloading; a taken name is refused and keeps what was typed; each card's commands copy | ✓ | | |
| 23 | Data: "Add an item" adds to `curl localhost:4001/cart/items`; bad JSON and a duplicate id are refused | ✓ | | |
| 24 | Sidebar: Search and Shortcuts open their dialogs; API docs opens Swagger UI with the current routes, and `/__mockmachina/openapi.yaml` downloads | ✓ | | |
| 25 | Routes: the Response, Rules and Webhooks tabs show the chosen state's details, and say so when a state has no rules or webhooks | ✓ | | |
| 26 | Settings lists each setting and where it came from, never the token's value; its theme choice switches the theme and System follows the computer | ✓ | | |
| 27 | At phone width: no sideways scrolling on any view; the menu opens the drawer with focus inside, Esc and a link close it, and a route's details come before the list | ✓ | | |
| 28 | With reduce motion set in the system, rows, dialogs and buttons don't animate | ✓ | | |
| 29 | From another device, signed in: the API docs and `/__mockmachina/openapi.yaml` open |  | | |
| 30 | Edit a state: status and latency save, the file's diff is only those lines, and the next `curl` gets the change | | | |
| 31 | The edit dialog checks as you type: a bad latency shows an error, a good one says "Looks good"; a save with an error writes nothing | | | |
| 32 | Changing the file in your editor while the dialog is open makes Save say "changed on disk since you opened it" | | | |
| 33 | New route and New state (from the New menu and from the pane) write lint-clean files the mock serves | | | |
| 34 | Edit details changes the summary, status and owners; deleting a state asks for a successor when it's active; deleting a route removes it, and its file when it was the last one | | | |
| 35 | Data: Edit on a row changes the item for `curl localhost:4001/cart/items`, keeping its id | | | |
| 36 | Settings: saving the proxy changes one line of `config.yaml`, and requests that match no route go to the new backend | | | |
| 37 | Import / Export: Preview lists what a spec would add and writes nothing; Import writes it; the three Export links download | | | |
| 38 | With `--hosted`, none of the editing buttons, the New menu or the config form appear | | | |
| 39 | Edit details → Behaviours: turning on cursor pagination with size 5 writes one `paginate:` line, and the next `curl` of the route has 5 items and a `nextCursor` | | | |
| 40 | A rate limit of 2 per minute: the third request answers 429 with `Retry-After`; Traffic shows it with the reason "rate limit"; Reset clears it | | | |
| 41 | The route pane's behaviours line reads right for the storefront's `orders.list`, `products.list`, `orders.invoice` and `session.avatar` | | | |
| 42 | Edit a state: a download speed of 20KB/s writes `speed: 20KB/s`, and `curl` of the invoice takes about 0.4 s | | | |
| 43 | Upload checks appear only on POST, PUT, PATCH and CRUD routes; the avatar route refuses a GIF with 415 | | | |
| 44 | Serve: with a backend set, Real backend sends the next request there (Traffic tags it "real backend"); Make default writes one `serve:` line; reset puts the file's setting back. Without one, only Mock is enabled | | | |
| 45 | Network: Slow 3G from the top bar makes the next request take over 200ms and shows a toast; Offline drops requests while the dashboard keeps working; reset puts back Normal | | | |
| 46 | Save current states with Flaky selected writes `network: flaky` into the scenario; applying it later selects Flaky | | | |
| 47 | Preview: a templated state's panel fills in the body; changing the seed changes the data; the call count doesn't move | | | |
| 48 | Traffic for this route lists only that route's requests, and new ones appear without a reload | | | |
| 49 | Live sessions: connecting to a WebSocket route lists the session and its messages within 2 seconds; closing it removes the session | | | |
| 50 | With a backend set, Record real responses shows Stop recording and a toast; without one, the panel isn't there | | | |
| 51 | A request to a proxied route appears in the panel within 2 seconds, with its route and what was swapped; the email in the backend's answer isn't in the recording | | | |
| 52 | Save as state writes one new state with the scrubbed body (one-state git diff) that `lint` accepts, and the next request with that state gets it | | | |
| 53 | A recording of a path no route covers saves as a new route with `{id}` in its path | | | |

The ✓ marks in the Chrome column are from headless Chrome driven over the DevTools protocol on 2026-12-23, in light and dark at 1280 pixels and with rows 27 and 28 at 390 pixels, except row 18, which is from 2026-10-15. Row 16 needs a person: the run covered the palette, shortcuts, dialogs, chips and the drawer by keyboard, not every row. Safari and Firefox haven't been run.
