(function () {
  var root = document.documentElement;
  var themeKey = "mockmachina-theme";
  try {
    var saved = localStorage.getItem(themeKey);
    if (saved === "light" || saved === "dark") root.dataset.theme = saved;
  } catch (e) {}

  var connection = "connecting";
  var paused = false;
  var missed = 0;
  var pendingG = 0;
  var goKeys = { o: "", r: "routes", t: "traffic", d: "data", s: "scenarios", c: "coverage" };

  function byId(id) { return document.getElementById(id); }
  function base() { return document.body.dataset.base || "/__mockmachina/ui/"; }
  function typing(el) { return el && el.closest && el.closest("input, textarea, select, [contenteditable]"); }

  function showConnection() {
    var el = byId("connection");
    if (!el) return;
    el.dataset.state = connection;
    el.textContent = connection === "live" ? "live" : connection === "disconnected" ? "disconnected, retrying" : "connecting";
  }

  function showPause() {
    var button = byId("traffic-pause");
    if (!button) return;
    button.setAttribute("aria-pressed", paused ? "true" : "false");
    var label = button.querySelector(".pause-label");
    var use = button.querySelector("use");
    if (label) label.textContent = paused ? (missed ? "Resume (" + missed + " new)" : "Resume") : "Pause";
    if (use) use.setAttribute("href", paused ? "#i-play" : "#i-pause");
  }

  function togglePause() {
    if (!byId("traffic")) return;
    paused = !paused;
    if (!paused && missed && window.htmx) {
      htmx.ajax("GET", location.pathname + location.search, { target: "#traffic", select: "#traffic", swap: "outerHTML" });
    }
    missed = 0;
    showPause();
  }

  function openDialog(id) {
    var dialog = byId(id);
    if (!dialog || dialog.open) return;
    document.querySelectorAll("dialog[open]").forEach(function (d) { d.close(); });
    dialog.showModal();
    if (id === "palette") {
      var input = byId("palette-input");
      input.value = "";
      input.focus();
    }
  }

  // The phone drawer shows a copy of the sidebar, taken when it opens, so it
  // matches the page even after #app re-renders. Ids are dropped from the copy.
  function openDrawer() {
    var drawer = byId("nav-drawer");
    var sidebar = document.querySelector("#app .sidebar");
    if (!drawer || !sidebar) return;
    var copy = sidebar.cloneNode(true);
    copy.querySelectorAll("[id]").forEach(function (el) { el.removeAttribute("id"); });
    byId("nav-drawer-body").replaceChildren(copy);
    openDialog("nav-drawer");
  }

  function paletteLinks() { return Array.prototype.slice.call(document.querySelectorAll("#palette-results a")); }

  function selectLink(links, index) {
    links.forEach(function (a, i) { a.setAttribute("aria-selected", i === index ? "true" : "false"); });
    if (links[index]) links[index].scrollIntoView({ block: "nearest" });
  }

  function paletteKeys(event) {
    var links = paletteLinks();
    var current = links.findIndex(function (a) { return a.getAttribute("aria-selected") === "true"; });
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      var step = event.key === "ArrowDown" ? 1 : -1;
      selectLink(links, Math.min(Math.max(current + step, 0), links.length - 1));
    } else if (event.key === "Enter" && links.length) {
      event.preventDefault();
      location.href = links[Math.max(current, 0)].href;
    }
  }

  function addCopyButtons(scope) {
    scope.querySelectorAll("pre[data-copy]").forEach(function (pre) {
      if (pre.querySelector(".copy")) return;
      var button = document.createElement("button");
      button.type = "button";
      button.className = "copy";
      button.textContent = "Copy";
      pre.appendChild(button);
    });
  }

  function copy(button) {
    var code = button.parentElement.querySelector("code");
    var done = function () { button.textContent = "Copied"; setTimeout(function () { button.textContent = "Copy"; }, 1500); };
    var select = function () {
      var range = document.createRange();
      range.selectNodeContents(code);
      var selection = getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      button.textContent = "Selected, press ⌘C";
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(code.textContent).then(done, select);
    } else {
      select();
    }
  }

  document.addEventListener("htmx:sseOpen", function () { connection = "live"; showConnection(); });
  document.addEventListener("htmx:sseError", function () { connection = "disconnected"; showConnection(); });
  document.addEventListener("htmx:afterSwap", function (event) {
    var editor = byId("editor");
    if (event.target.id === "editor-body" && editor && !editor.open && event.target.childElementCount) {
      document.querySelectorAll("dialog[open]").forEach(function (d) { d.close(); });
      editor.showModal();
    }
    showConnection();
    showPause();
    if (event.target.id === "palette-results") selectLink(paletteLinks(), 0);
  });
  function syncThemeChoice() {
    var current = root.dataset.theme || "system";
    document.querySelectorAll("[data-theme-choice]").forEach(function (input) { input.checked = input.value === current; });
  }

  function markReady(scope) {
    if (scope.matches && scope.matches("form[hx-post]")) scope.dataset.ready = "";
    scope.querySelectorAll("form[hx-post]").forEach(function (form) { form.dataset.ready = ""; });
  }

  document.addEventListener("htmx:load", function (event) { addCopyButtons(event.detail.elt); syncThemeChoice(); markReady(event.detail.elt); });

  // htmx binds swapped-in forms when the swap settles, a moment later. A click
  // in between would submit the form natively and leave the page. So stop the
  // native submission and let htmx process the form now: its submit listener
  // then handles this same event, as listeners added to the target before the
  // event reaches it do. htmx learns the clicked button from a click it missed,
  // so the button's name and value ride along in a hidden field for this one
  // submission.
  document.addEventListener("submit", function (event) {
    var form = event.target;
    if (!form.matches("form[hx-post]") || "ready" in form.dataset || !window.htmx) return;
    event.preventDefault();
    var button = event.submitter;
    if (button && button.name) {
      var field = document.createElement("input");
      field.type = "hidden";
      field.name = button.name;
      field.value = button.value;
      form.appendChild(field);
      setTimeout(function () { field.remove(); }, 0);
    }
    htmx.process(form);
    form.dataset.ready = "";
  }, true);
  document.addEventListener("change", function (event) {
    var input = event.target;
    if (!input.matches || !input.matches("[data-theme-choice]")) return;
    try {
      if (input.value === "system") {
        delete root.dataset.theme;
        localStorage.removeItem(themeKey);
      } else {
        root.dataset.theme = input.value;
        localStorage.setItem(themeKey, input.value);
      }
    } catch (e) {}
  });

  // A route's own traffic list takes only that route's rows from the stream.
  var routeOf = /data-route="([^"]*)"/;
  document.addEventListener("htmx:sseBeforeMessage", function (event) {
    var only = event.target.dataset && event.target.dataset.route;
    if (only) {
      var m = routeOf.exec((event.detail && event.detail.data) || "");
      if (!m || m[1] !== only) {
        event.preventDefault();
        return;
      }
    }
    if (paused && event.target.id === "traffic") {
      event.preventDefault();
      missed++;
      showPause();
    }
  });
  document.addEventListener("htmx:sseMessage", function (event) {
    var list = event.target;
    var cap = Number(list.dataset && list.dataset.cap);
    while (cap > 0 && list.children.length > cap) list.lastElementChild.remove();
  });

  // A page the browser keeps in its back/forward cache would keep its live
  // stream open, and browsers allow six connections per host: a few pages
  // later every request queues. Close the stream on the way out, and reload
  // a page brought back from the cache so it's current and live again.
  window.addEventListener("pagehide", function () {
    var data = document.body && document.body["htmx-internal-data"];
    var source = data && data.sseEventSource;
    if (source) source.close();
  });
  window.addEventListener("pageshow", function (event) {
    if (event.persisted) location.reload();
  });

  var toastTimer = 0;
  document.addEventListener("toast", function (event) {
    var el = byId("toast");
    if (!el) return;
    el.textContent = event.detail && event.detail.value ? event.detail.value : String(event.detail || "");
    el.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.hidden = true; }, 6000);
  });

  document.addEventListener("editorDone", function () {
    var editor = byId("editor");
    if (editor) editor.close();
  });

  document.addEventListener("click", function (event) {
    var target = event.target;
    if (target.closest("[data-close-editor]")) byId("editor").close();
    var menu = target.closest(".new-menu");
    document.querySelectorAll(".new-menu[open]").forEach(function (m) { if (m !== menu || target.closest(".new-menu-items")) m.open = false; });
    if (target.closest("#nav-drawer a")) {
      byId("nav-drawer").close();
    }
    if (target.closest(".theme")) {
      var dark = root.dataset.theme ? root.dataset.theme === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
      root.dataset.theme = dark ? "light" : "dark";
      try { localStorage.setItem(themeKey, root.dataset.theme); } catch (e) {}
      syncThemeChoice();
    } else if (target.closest("#nav-open")) {
      openDrawer();
    } else if (target.closest("#palette-open")) {
      openDialog("palette");
    } else if (target.closest("[data-dialog]")) {
      openDialog(target.closest("[data-dialog]").dataset.dialog);
    } else if (target.closest("#traffic-pause")) {
      togglePause();
    } else if (target.closest("#traffic-clear")) {
      var list = byId("traffic");
      if (list) list.replaceChildren();
    } else if (target.closest(".copy")) {
      copy(target.closest(".copy"));
    } else if (target.matches("dialog")) {
      target.close();
    }
  });

  document.addEventListener("keydown", function (event) {
    if (event.target.id === "palette-input") {
      paletteKeys(event);
      return;
    }
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      openDialog("palette");
      return;
    }
    if (event.metaKey || event.ctrlKey || event.altKey || typing(event.target) || document.querySelector("dialog[open]")) return;
    if (pendingG && Object.prototype.hasOwnProperty.call(goKeys, event.key)) {
      pendingG = 0;
      location.href = base() + goKeys[event.key];
      return;
    }
    pendingG = event.key === "g" ? Date.now() + 1000 : 0;
    if (event.key === "/") {
      event.preventDefault();
      var filter = document.querySelector("#route-filter input[type=search]");
      if (filter) filter.focus(); else openDialog("palette");
    } else if (event.key === "?") {
      openDialog("shortcuts");
    } else if (event.key === "p") {
      togglePause();
    }
  });
  setInterval(function () { if (pendingG && Date.now() > pendingG) pendingG = 0; }, 500);
})();
