"""A small local web page for reviewing generated audio takes.

Nothing here knows about The Realms. A script hands serve() a Library, an
object with five methods:

    state()                      -> {"title": str, "groups": [Group, ...]}
    audio(path)                  -> Path of a file the page may play, or None
    generate(kind, ident)        -> {"take": int, ...}   one more take, same prompt
    apply(kind, ident, keep, drop) -> {...}              keep/reject takes, drop pool files
    (optional) describe()        -> str                  one line for the header

A Group is {"kind": str, "title": str, "single": bool, "entries": [Entry]}.
"single" means an entry keeps exactly one take (an effect cue); otherwise it
keeps any number (a music pool). An Entry is

    {"id", "status", "prompt", "detail",
     "current": [{"file", "label", "removable"}],   what the game plays now
     "takes":   [{"take": n, "file"}]}              new takes waiting for review

The page is one HTML document with plain <audio> players and checkboxes,
served by http.server from the standard library: no framework, no build, no
JavaScript dependencies. It binds to 127.0.0.1 only.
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
  :root { color-scheme: light dark; --line: #8884; --muted: #888; --accent: #b07a2a; }
  body { font: 15px/1.45 system-ui, sans-serif; max-width: 70rem; margin: 0 auto; padding: 1rem 1.25rem 4rem; }
  header { display: flex; gap: 1rem; align-items: baseline; flex-wrap: wrap; border-bottom: 2px solid var(--accent); }
  header h1 { margin: .2rem 0; font-size: 1.4rem; }
  header .where { color: var(--muted); }
  nav { margin: .75rem 0; display: flex; gap: .5rem; flex-wrap: wrap; align-items: center; }
  nav button.on { background: var(--accent); color: white; }
  input[type=search] { flex: 1; min-width: 12rem; padding: .3rem .5rem; }
  section.entry { border: 1px solid var(--line); border-radius: 8px; padding: .6rem .8rem; margin: .7rem 0; }
  section.entry h2 { font-size: 1.05rem; margin: 0; display: flex; gap: .6rem; align-items: baseline; flex-wrap: wrap; }
  .status { font-size: .75rem; padding: .05rem .4rem; border-radius: 1rem; border: 1px solid var(--line); }
  .status.final { border-color: #3a8a3a; color: #3a8a3a; }
  .detail, .prompt { color: var(--muted); font-size: .85rem; margin: .2rem 0; }
  .prompt { max-height: 2.9em; overflow: hidden; cursor: pointer; }
  .prompt.open { max-height: none; }
  .row { display: flex; align-items: center; gap: .6rem; margin: .25rem 0; flex-wrap: wrap; }
  .row label { min-width: 9rem; }
  .row audio { height: 2rem; flex: 1; min-width: 14rem; }
  .row.rejected { opacity: .45; }
  .sub { font-size: .8rem; color: var(--muted); margin-top: .5rem; text-transform: uppercase; letter-spacing: .05em; }
  .actions { display: flex; gap: .5rem; margin-top: .5rem; align-items: center; flex-wrap: wrap; }
  .msg { font-size: .85rem; color: var(--muted); }
  .msg.error { color: #c33; }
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
let state = null, group = 0, filter = "", onlyTakes = true;
const $ = (tag, attrs = {}, ...kids) => {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (v === true) el.setAttribute(k, "");
    else if (v !== false && v != null) el.setAttribute(k, v);
  }
  el.append(...kids.flat().filter(k => k != null));
  return el;
};
const audio = file => $("audio", { controls: true, preload: "none", src: "/audio/" + encodeURI(file) });

async function call(path, body) {
  const res = await fetch(path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {});
  const data = await res.json();
  if (!res.ok || data.error) throw new Error(data.error + (data.hint ? " " + data.hint : ""));
  return data;
}

async function load() {
  state = await call("/api/state");
  document.getElementById("title").textContent = state.title;
  document.getElementById("where").textContent = state.describe || "";
  render();
}

function render() {
  const tabs = document.getElementById("tabs");
  tabs.replaceChildren(
    ...state.groups.map((g, i) => {
      const waiting = g.entries.reduce((n, e) => n + e.takes.length, 0);
      return $("button", { class: i === group ? "on" : "", onclick: () => { group = i; render(); } },
        `${g.title} (${waiting} to review)`);
    }),
    $("input", { type: "search", placeholder: "filter by id", value: filter,
      oninput: e => { filter = e.target.value.toLowerCase(); renderList(); } }),
    $("label", {}, $("input", { type: "checkbox", checked: onlyTakes,
      onchange: e => { onlyTakes = e.target.checked; renderList(); } }), " only entries with new takes"));
  renderList();
}

function renderList() {
  const g = state.groups[group];
  const shown = g.entries.filter(e => e.id.toLowerCase().includes(filter) && (!onlyTakes || e.takes.length));
  document.getElementById("list").replaceChildren(
    ...(shown.length ? shown.map(e => entry(g, e)) : [$("p", { class: "empty" },
      onlyTakes ? "Nothing waiting. Untick “only entries with new takes” to see everything, or generate more." : "No entries.")]));
}

function entry(g, e) {
  const msg = $("span", { class: "msg" });
  const box = (name, value, checked, hint) => $("input", { type: g.single && name === "keep" ? "radio" : "checkbox",
    name: `${name}-${e.id}`, value, checked, title: hint,
    onchange: ev => {
      // Dim every take that will be deleted (or pool file that will be dropped).
      for (const input of ev.target.closest("section").querySelectorAll(`input[name="${name}-${e.id}"]`))
        input.closest(".row").classList.toggle("rejected", name === "keep" ? !input.checked : input.checked);
    } });
  const sec = $("section", { class: "entry" },
    $("h2", {}, e.id, $("span", { class: "status " + e.status }, e.status)),
    e.detail && $("div", { class: "detail" }, e.detail),
    e.prompt && $("div", { class: "prompt", title: "click to expand", onclick: ev => ev.target.classList.toggle("open") }, e.prompt),
    e.current.length ? $("div", { class: "sub" }, g.single ? "In the game" : `In the game (${e.current.length} in the pool)`) : null,
    e.current.map(c => $("div", { class: "row" },
      $("label", {}, c.removable ? [box("drop", c.file, false, "tick to remove from the pool"), " drop "] : null, c.label),
      audio(c.file))),
    e.takes.length ? $("div", { class: "sub" }, g.single ? "New takes: choose one, or none" : "New takes: tick the ones to keep") : null,
    e.takes.map((t, i) => $("div", { class: "row" + (g.single ? " rejected" : "") },
      $("label", {}, box("keep", t.take, !g.single, g.single ? "use this take" : "keep in the pool"), ` take ${t.take}`),
      audio(t.file))),
    $("div", { class: "actions" },
      $("button", { onclick: ev => generate(g, e, ev.target, msg) }, "Generate another"),
      (e.takes.length || e.current.some(c => c.removable)) ?
        $("button", { class: "primary", onclick: ev => apply(g, e, sec, ev.target, msg) },
          e.takes.length ? "Save choices (unticked takes are deleted)" : "Save") : null,
      msg));
  return sec;
}

async function generate(g, e, button, msg) {
  button.disabled = true; msg.className = "msg"; msg.textContent = "generating… (music can take a minute)";
  try {
    const r = await call("/api/generate", { kind: g.kind, id: e.id });
    await refresh(`take ${r.take} ready`);
  } catch (err) { msg.className = "msg error"; msg.textContent = err.message; button.disabled = false; }
}

async function apply(g, e, sec, button, msg) {
  const keep = [...sec.querySelectorAll(`input[name="keep-${e.id}"]:checked`)].map(i => +i.value);
  const drop = [...sec.querySelectorAll(`input[name="drop-${e.id}"]:checked`)].map(i => i.value);
  const rejected = e.takes.length - keep.length;
  if (rejected && !confirm(`Delete ${rejected} take(s) of ${e.id}${keep.length ? ` and import ${keep.length}` : ""}?`)) return;
  button.disabled = true; msg.className = "msg"; msg.textContent = keep.length ? "importing…" : "saving…";
  try {
    const r = await call("/api/apply", { kind: g.kind, id: e.id, keep, drop });
    await refresh(r.summary || "saved");
  } catch (err) { msg.className = "msg error"; msg.textContent = err.message; button.disabled = false; }
}

async function refresh(note) {
  const y = window.scrollY;
  await load();
  window.scrollTo(0, y);
  console.log(note);
}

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
                self.guard(lambda: library.generate(body["kind"], body["id"]), locked=True)
            elif path == "/api/apply":
                log(f"→ saving choices for {body.get('id')}: keep {body.get('keep')} drop {body.get('drop')}")
                self.guard(lambda: library.apply(body["kind"], body["id"], list(body.get("keep", [])),
                                                 list(body.get("drop", []))), locked=True)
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
