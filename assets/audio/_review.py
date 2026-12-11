"""A small local web page for reviewing generated audio takes.

Nothing here knows about The Realms. A script hands serve() a Library, an
object with these methods:

    state()                         -> {"title": str, "groups": [Group, ...]}
    audio(path)                     -> Path of a file the page may play, or None
    generate(kind, ident, settings) -> {"take": int, ...}  one more take
    update(kind, ident, take, changes) -> {"summary": str, ...}
          changes holds any of "status", "rating" and "start"
    describe()  (optional)          -> str, one line for the header

A Group is {"kind", "title", "single", "entries": [Entry]}; "single" means an
entry plays one take (an effect), not a pool (music). An Entry is

    {"id", "status", "detail",
     "playing": [file, ...],                       what the game plays now
     "fields":  [{"name", "label", "type", "value", "step", "min", "max"}],
                                                   the generation settings form
     "has_start": bool,                            takes have a start offset
     "takes": [{"take", "file", "status", "rating", "settings", "start",
                "imported", "created"}]}

Each take is unreviewed, accepted or rejected, and rated 0-5. The page saves
every change at once. It is one HTML document with stock <audio> players,
served by http.server from the standard library: no framework, no build. It
binds to 127.0.0.1 only.
"""

from __future__ import annotations

import json
import mimetypes
import threading
import traceback
import urllib.parse
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, Callable

mimetypes.add_type("audio/ogg", ".opus")
mimetypes.add_type("audio/ogg", ".ogg")

PAGE = r"""<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Audio review</title>
<style>
  :root { color-scheme: light dark; --line: #8884; --muted: #888; --accent: #b07a2a; --ok: #3a8a3a; --no: #b33; }
  body { font: 15px/1.45 system-ui, sans-serif; max-width: 72rem; margin: 0 auto; padding: 1rem 1.25rem 4rem; }
  header { display: flex; gap: 1rem; align-items: baseline; flex-wrap: wrap; border-bottom: 2px solid var(--accent); }
  header h1 { margin: .2rem 0; font-size: 1.4rem; }
  .muted, header .where { color: var(--muted); font-size: .85rem; }
  nav { margin: .75rem 0; display: flex; gap: .5rem; flex-wrap: wrap; align-items: center; }
  nav button.on { background: var(--accent); color: white; }
  input[type=search] { flex: 1; min-width: 10rem; padding: .3rem .5rem; }
  section.entry { border: 1px solid var(--line); border-radius: 8px; padding: .6rem .8rem; margin: .7rem 0; }
  section.entry > h2 { font-size: 1.05rem; margin: 0; display: flex; gap: .6rem; align-items: baseline; flex-wrap: wrap; }
  .pill { font-size: .72rem; padding: .02rem .45rem; border-radius: 1rem; border: 1px solid var(--line); }
  .pill.final, .pill.accepted { border-color: var(--ok); color: var(--ok); }
  .pill.rejected { border-color: var(--no); color: var(--no); }
  .take { border-top: 1px dashed var(--line); padding: .45rem 0; }
  .take.rejected { opacity: .5; }
  .take.accepted { box-shadow: inset 3px 0 0 var(--ok); padding-left: .5rem; }
  .row { display: flex; align-items: center; gap: .6rem; flex-wrap: wrap; }
  .row audio { height: 2rem; flex: 1; min-width: 14rem; }
  .seg { display: inline-flex; border: 1px solid var(--line); border-radius: 6px; overflow: hidden; }
  .seg button { border: 0; border-radius: 0; padding: .2rem .55rem; }
  .seg button.on.unreviewed { background: #8886; }
  .seg button.on.accepted { background: var(--ok); color: white; }
  .seg button.on.rejected { background: var(--no); color: white; }
  .stars button { border: 0; padding: 0 .1rem; font-size: 1.1rem; color: var(--muted); background: none; }
  .stars button.on { color: var(--accent); }
  details { font-size: .82rem; color: var(--muted); margin-top: .25rem; }
  details dl { display: grid; grid-template-columns: max-content 1fr; gap: .1rem .8rem; margin: .3rem 0; }
  details dt { font-weight: 600; } details dd { margin: 0; white-space: pre-wrap; }
  .sub { font-size: .78rem; color: var(--muted); margin-top: .55rem; text-transform: uppercase; letter-spacing: .05em; }
  form.gen { display: grid; gap: .35rem; margin-top: .4rem; }
  form.gen textarea { width: 100%; min-height: 5em; font: inherit; font-size: .85rem; box-sizing: border-box; }
  form.gen .nums { display: flex; gap: 1rem; flex-wrap: wrap; align-items: center; }
  form.gen input[type=number] { width: 6rem; }
  input.start { width: 5rem; }
  .msg { font-size: .85rem; color: var(--muted); }
  .msg.error { color: var(--no); }
  button { font: inherit; padding: .25rem .7rem; border-radius: 6px; border: 1px solid var(--line); background: none; cursor: pointer; }
  button.primary { border-color: var(--accent); }
  button:disabled { opacity: .5; cursor: wait; }
  .empty { color: var(--muted); font-style: italic; }
</style>
<header><h1 id="title">Audio review</h1><span class="where" id="where"></span></header>
<nav id="tabs"></nav>
<main id="list"></main>
<script>
"use strict";
let state = null, group = 0, filter = "", show = "review";
const forms = {};  // id -> settings typed into its generate form, kept across reloads
const $ = (tag, attrs = {}, ...kids) => {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "value") el.value = v;
    else if (v === true) el.setAttribute(k, "");
    else if (v !== false && v != null) el.setAttribute(k, v);
  }
  el.append(...kids.flat().filter(k => k != null && k !== false));
  return el;
};
const player = file => $("audio", { controls: true, preload: "none", src: "/audio/" + encodeURI(file) });

async function call(path, body) {
  const res = await fetch(path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {});
  const data = await res.json();
  if (!res.ok || data.error) throw new Error(data.error + (data.hint ? " — " + data.hint : ""));
  return data;
}

async function load() {
  state = await call("/api/state");
  document.getElementById("title").textContent = state.title;
  document.getElementById("where").textContent = state.describe || "";
  render();
}

const count = (g, status) => g.entries.reduce((n, e) => n + e.takes.filter(t => t.status === status).length, 0);

function render() {
  const views = [["review", "with unreviewed takes"], ["takes", "with any takes"], ["all", "everything"]];
  document.getElementById("tabs").replaceChildren(
    ...state.groups.map((g, i) => $("button", { class: i === group ? "on" : "", onclick: () => { group = i; render(); } },
      `${g.title} · ${count(g, "unreviewed")} to review`)),
    $("input", { type: "search", placeholder: "filter by id", value: filter,
      oninput: e => { filter = e.target.value.toLowerCase(); renderList(); } }),
    $("select", { onchange: e => { show = e.target.value; renderList(); } },
      views.map(([v, label]) => $("option", { value: v, selected: v === show }, "show entries " + label))));
  renderList();
}

function renderList() {
  const g = state.groups[group];
  const shown = g.entries.filter(e => e.id.toLowerCase().includes(filter) &&
    (show === "all" || (show === "takes" ? e.takes.length : e.takes.some(t => t.status === "unreviewed"))));
  document.getElementById("list").replaceChildren(...(shown.length ? shown.map(e => entry(g, e)) :
    [$("p", { class: "empty" }, "Nothing to show here. Pick “show entries with any takes” or “everything”, or generate more.")]));
}

function entry(g, e) {
  const msg = $("span", { class: "msg" });
  const accepted = e.takes.filter(t => t.status === "accepted").length;
  const order = { unreviewed: 0, accepted: 1, rejected: 2 };
  const takes = [...e.takes].sort((a, b) => order[a.status] - order[b.status] || b.rating - a.rating || b.take - a.take);
  return $("section", { class: "entry" },
    $("h2", {}, e.id, $("span", { class: "pill " + e.status }, e.status),
      $("span", { class: "muted" }, `${e.takes.length} take(s), ${accepted} accepted`)),
    $("div", { class: "muted" }, e.detail),
    $("div", { class: "sub" }, g.single ? "In the game now" : `In the game now (${e.playing.length} in the pool)`),
    e.playing.map(f => $("div", { class: "row" }, $("span", { class: "muted" }, f), player(f))),
    takes.length ? $("div", { class: "sub" }, g.single
      ? "Takes: the best rated accepted take plays"
      : "Takes: every accepted take joins the pool, best rated first") : null,
    takes.map(t => take(g, e, t, msg)),
    generator(g, e, msg));
}

function take(g, e, t, msg) {
  const set = changes => update(g, e, t, changes, msg);
  const s = t.settings || {};
  return $("div", { class: "take " + t.status },
    $("div", { class: "row" },
      $("strong", {}, `take ${t.take}`),
      $("span", { class: "seg" }, ["unreviewed", "accepted", "rejected"].map(st =>
        $("button", { class: (t.status === st ? "on " : "") + st, title: st, onclick: () => t.status !== st && set({ status: st }) },
          { unreviewed: "?", accepted: "✓ keep", rejected: "✗ reject" }[st]))),
      $("span", { class: "stars", title: "your rating" }, [1, 2, 3, 4, 5].map(n =>
        $("button", { class: n <= t.rating ? "on" : "", onclick: () => set({ rating: n === t.rating ? 0 : n }) }, "★"))),
      e.has_start ? $("label", { class: "muted", title: "seconds into the take where the loop begins" }, "start ",
        $("input", { class: "start", type: "number", step: "0.1", min: "0", value: t.start,
          onchange: ev => set({ start: +ev.target.value }) })) : null,
      t.imported ? $("span", { class: "pill accepted" }, "→ " + t.imported) : null),
    $("div", { class: "row" }, player(t.file)),
    $("details", {},
      $("summary", {}, "settings used" + (t.created ? ` · ${t.created}` : "")),
      $("dl", {}, Object.entries(s).flatMap(([k, v]) => [$("dt", {}, k), $("dd", {}, String(v))])),
      $("button", { onclick: () => { forms[e.id] = { ...s }; renderList(); msg.textContent = `form filled from take ${t.take}`; } },
        "Use these settings for the next take")));
}

function generator(g, e, msg) {
  const typed = forms[e.id] || {};
  const inputs = {};
  const field = f => {
    const value = typed[f.name] ?? f.value;
    const input = f.type === "textarea"
      ? $("textarea", { value, oninput: ev => (forms[e.id] = { ...(forms[e.id] || {}), [f.name]: ev.target.value }) })
      : $("input", { type: "number", value, step: f.step, min: f.min, max: f.max,
          oninput: ev => (forms[e.id] = { ...(forms[e.id] || {}), [f.name]: ev.target.value }) });
    inputs[f.name] = input;
    return $("label", {}, f.label, " ", input);
  };
  const text = e.fields.filter(f => f.type === "textarea"), nums = e.fields.filter(f => f.type !== "textarea");
  const changed = Object.keys(typed).length > 0;
  return $("details", { open: changed },
    $("summary", {}, changed ? "Generate another (settings changed)" : "Generate another"),
    $("form", { class: "gen", onsubmit: ev => { ev.preventDefault(); generate(g, e, inputs, ev.submitter, msg); } },
      text.map(field), $("div", { class: "nums" }, nums.map(field),
        $("button", { class: "primary", type: "submit" }, "Generate"),
        changed ? $("button", { type: "button", onclick: () => { delete forms[e.id]; renderList(); } }, "Reset to the prompt file") : null,
        msg)));
}

async function update(g, e, t, changes, msg) {
  msg.className = "msg"; msg.textContent = changes.status === "accepted" || "start" in changes ? "importing…" : "saving…";
  try { const r = await call("/api/update", { kind: g.kind, id: e.id, take: t.take, changes }); await refresh(); toast(r.summary); }
  catch (err) { msg.className = "msg error"; msg.textContent = err.message; }
}

async function generate(g, e, inputs, button, msg) {
  const settings = Object.fromEntries(Object.entries(inputs).map(([k, el]) => [k, el.value]));
  button.disabled = true; msg.className = "msg"; msg.textContent = "generating… (music can take a minute)";
  try { const r = await call("/api/generate", { kind: g.kind, id: e.id, settings }); await refresh(); toast(`${e.id}: take ${r.take} is ready`); }
  catch (err) { msg.className = "msg error"; msg.textContent = err.message; button.disabled = false; }
}

function toast(text) {
  const where = document.getElementById("where");
  where.textContent = text;
  setTimeout(() => (where.textContent = state.describe || ""), 4000);
}

async function refresh() { const y = window.scrollY; await load(); window.scrollTo(0, y); }

load().catch(err => document.getElementById("list").textContent = err.message);
</script>
"""


def serve(library: Any, port: int = 8790, open_browser: bool = True,
          log: Callable[[str], None] = print) -> None:
    """Serve the review page until Ctrl-C. Requests are handled one at a time
    for writes (a lock), so two clicks never import into the score at once."""
    write_lock = threading.Lock()

    class Handler(BaseHTTPRequestHandler):
        server_version = "audio-review"

        def log_message(self, fmt: str, *args: Any) -> None:  # keep the console readable
            pass

        def send_json(self, data: Any, status: int = 200) -> None:
            body = json.dumps(data, default=str).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self) -> None:
            path = urllib.parse.urlparse(self.path).path
            if path == "/":
                body = PAGE.encode()
                self.send_response(200)
                self.send_header("Content-Type", "text/html; charset=utf-8")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
            elif path == "/api/state":
                self.guard(lambda: {**library.state(), "describe": getattr(library, "describe", lambda: "")()})
            elif path.startswith("/audio/"):
                self.send_audio(urllib.parse.unquote(path[len("/audio/"):]))
            else:
                self.send_json({"error": "not found"}, 404)

        def do_POST(self) -> None:
            path = urllib.parse.urlparse(self.path).path
            try:
                body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
            except ValueError:
                self.send_json({"error": "bad JSON"}, 400)
                return
            if path == "/api/generate":
                log(f"→ generating another take of {body.get('id')}")
                self.guard(lambda: library.generate(body["kind"], body["id"], body.get("settings") or {}), locked=True)
            elif path == "/api/update":
                log(f"→ {body.get('id')} take {body.get('take')}: {body.get('changes')}")
                self.guard(lambda: library.update(body["kind"], body["id"], int(body["take"]),
                                                  dict(body.get("changes") or {})), locked=True)
            else:
                self.send_json({"error": "not found"}, 404)

        def guard(self, fn: Callable[[], Any], locked: bool = False) -> None:
            """Run fn and answer with its result, or with the error a script
            raised (anything with .message and .hint, such as _console.Problem)."""
            try:
                if locked:
                    with write_lock:
                        result = fn()
                else:
                    result = fn()
                self.send_json(result)
            except Exception as err:  # noqa: BLE001 - every failure goes back to the page
                message = getattr(err, "message", None) or str(err) or type(err).__name__
                hint = getattr(err, "hint", None)
                if not hasattr(err, "message"):
                    traceback.print_exc()
                log(f"! {message}" + (f" ({hint})" if hint else ""))
                self.send_json({"error": message, "hint": hint}, 400)

        def send_audio(self, name: str) -> None:
            path = library.audio(name)
            if path is None or not path.is_file():
                self.send_json({"error": "no such audio"}, 404)
                return
            data = path.read_bytes()
            ctype = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
            start, end = 0, len(data) - 1
            ranged = self.headers.get("Range", "")
            if ranged.startswith("bytes="):  # browsers seek audio with ranges
                first, _, last = ranged[6:].partition("-")
                start = int(first) if first else max(0, len(data) - int(last))
                end = int(last) if first and last else len(data) - 1
                self.send_response(206)
                self.send_header("Content-Range", f"bytes {start}-{end}/{len(data)}")
            else:
                self.send_response(200)
            self.send_header("Content-Type", ctype)
            self.send_header("Accept-Ranges", "bytes")
            self.send_header("Content-Length", str(end - start + 1))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(data[start:end + 1])

    httpd = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    url = f"http://127.0.0.1:{httpd.server_port}/"
    log(f"review page at {url}  (Ctrl-C to stop)")
    if open_browser:
        threading.Timer(0.3, lambda: webbrowser.open(url)).start()
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        httpd.server_close()
