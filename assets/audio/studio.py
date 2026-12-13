#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["rich>=13"]
# ///
"""Generate a game's music and effects with mediagen, then pick the good ones.

    studio.json ──▶ studio.py ──▶ mediagen ──▶ takes/<kind>/<id>/take-N.opus + .json
     (prompts)       (queue)      (the API)         │ listen, keep, reject, rate
                        └────── on_change ◀─────────┘ puts accepted takes in the game

    ./studio.py                        # the web page: queue takes, listen, decide
    ./studio.py generate --takes 1     # or queue from here: one take of everything
    ./studio.py generate hub town --takes 3
    ./studio.py generate --kind sfx --takes 2 --dry-run    # check it, send nothing
    ./studio.py list                   # every entry and how its takes stand
    ./studio.py mark hub 2 accepted --rating 5

"--takes N" means "until each entry has N usable takes". Takes you rejected do
not count and takes already there do, so running it again only fills the gaps.

mediagen makes every request and owns the keys, proxy and errors: set it up
with `mediagen config init` and test it with `mediagen doctor`. $MEDIAGEN names
another binary.

The manifest, studio.json

    title      heading for the page
    takes      directory for takes, git-ignored ($STUDIO_TAKES_DIR overrides it)
    on_change  command run after a review, "{id}" filled in; it prints one JSON
               document with "summary", or "error" and "hint"
    groups     [{kind, title, entries,
                 tool      mediagen tool, such as music_compose or sound_effect
                 pick      "many" accepted takes are used, or "one"
                 start     true if a take has a loop start to set
                 playing   globs for the files the game plays now, with {id}
                 defaults  request fields every entry shares}]
    entries    [{id, request, detail, note}]

A request is exactly the JSON mediagen takes (`mediagen help music`). Nothing
in this file knows which game it serves: copy it, write a studio.json, and
point on_change at whatever installs a take.

For agents: --json before the command prints one JSON document.
"""

from __future__ import annotations

import argparse
import json
import mimetypes
import os
import re
import shutil
import subprocess
import sys
import threading
import time
import traceback
import urllib.parse
import webbrowser
from concurrent.futures import ThreadPoolExecutor
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

STATUSES = ("unreviewed", "accepted", "rejected")
AUDIO = {".opus": "audio/ogg", ".ogg": "audio/ogg", ".mp3": "audio/mpeg", ".wav": "audio/wav"}
RETRY_WAITS = (5, 20, 60)  # seconds, after a rate limit


class Problem(Exception):
    def __init__(self, message: str, hint: str | None = None, fatal: bool = False, retry: bool = False):
        super().__init__(message)
        self.message, self.hint, self.fatal, self.retry = message, hint, fatal, retry


def seconds_of(request: dict) -> float:
    return request.get("music_length_ms", 0) / 1000 or request.get("duration_seconds", 0)


# ── mediagen ─────────────────────────────────────────────────────────────────

def mediagen(tool: str, request: dict, *flags: str) -> dict:
    """Run one mediagen tool and return its JSON result."""
    binary = shutil.which(os.environ.get("MEDIAGEN", "mediagen")) or shutil.which(str(Path.home() / "go/bin/mediagen"))
    if not binary:
        raise Problem("mediagen is not installed", "go install github.com/pridkett/mediagen@latest", fatal=True)
    run = subprocess.run([binary, tool, "-", "--json", *flags], input=json.dumps(request), capture_output=True, text=True)
    try:
        result = json.loads(run.stdout)
    except ValueError:
        raise Problem(f"mediagen failed (exit {run.returncode})", (run.stderr or run.stdout).strip()[-400:] or None)
    if error := result.get("error"):
        status = error.get("details", {}).get("status")
        budget = "budget" in error["message"].lower()
        hints = error.get("hints", [])[:3] or (["the provider account is out of credit"] if status == 402 else [])
        raise Problem(error["message"], "; ".join(hints) or None,
                      # Bad settings, a refused key or an empty balance would fail every other job too.
                      fatal=error.get("kind") in ("config", "auth") or status == 402 or budget,
                      # Only when nothing was made: a retry after a timeout could pay twice.
                      retry=status in (429, 503) and not budget)
    return result


# ── the manifest and its takes ───────────────────────────────────────────────

class Studio:
    def __init__(self, manifest: Path):
        self.path = manifest.resolve()
        self.root = self.path.parent
        self.lock = threading.RLock()  # guards sidecars, the manifest and on_change
        self.load()

    def load(self) -> dict:
        """Read the manifest again, so edits by hand show up without a restart."""
        try:
            self.manifest = json.loads(self.path.read_text(encoding="utf-8"))
        except OSError as err:
            raise Problem(f"cannot read {self.path}", str(err))
        except ValueError as err:
            raise Problem(f"{self.path.name} is not valid JSON", str(err))
        self.takes = Path(os.environ.get("STUDIO_TAKES_DIR") or self.root / self.manifest["takes"]).expanduser().resolve()
        return self.manifest

    def find(self, ident: str, kind: str | None = None) -> tuple[dict, dict]:
        for group in self.manifest["groups"]:
            for entry in group["entries"]:
                if entry["id"] == ident and kind in (None, group["kind"]):
                    return group, entry
        raise Problem(f"no entry {ident!r} in {self.path.name}", "`studio.py list` shows the ids")

    def request(self, group: dict, entry: dict) -> dict:
        return {**group.get("defaults", {}), **entry["request"]}

    def folder(self, kind: str, ident: str) -> Path:
        return self.takes / kind / ident

    def read_takes(self, kind: str, ident: str) -> list[dict]:
        out = []
        for audio in self.folder(kind, ident).glob("take-*"):
            if audio.suffix not in AUDIO or not (m := re.fullmatch(r"take-(\d+)", audio.stem)):
                continue
            try:
                side = json.loads(audio.with_suffix(".json").read_text(encoding="utf-8"))
            except (OSError, ValueError):
                side = {}
            review = {"status": "unreviewed", "rating": 0, "start": 0.0, **side.get("review", {})}
            out.append({"take": int(m[1]), "file": "takes/" + str(audio.relative_to(self.takes)), **review,
                        "request": side.get("request", {}), "created": side.get("created"),
                        "game": (side.get("game") or {}).get("file")})
        return sorted(out, key=lambda t: t["take"])

    def review(self, ident: str, kind: str | None, take: int, changes: dict) -> dict:
        """Change a take's status, rating or start, then run on_change."""
        group, entry = self.find(ident, kind)
        with self.lock:
            audio = [f for f in self.folder(group["kind"], ident).glob(f"take-{take}.*") if f.suffix in AUDIO]
            if not audio:
                raise Problem(f"{ident} has no take {take}")
            path = audio[0].with_suffix(".json")
            before = path.read_text(encoding="utf-8") if path.exists() else None
            side = json.loads(before) if before else {"file": audio[0].name}
            review = {"status": "unreviewed", "rating": 0, "start": 0.0, **side.get("review", {})}
            if (status := changes.get("status")) is not None:
                if status not in STATUSES:
                    raise Problem(f"status must be one of {', '.join(STATUSES)}")
                review["status"] = status
            if changes.get("rating") is not None:
                review["rating"] = max(0, min(5, int(changes["rating"])))
            if changes.get("start") is not None:
                review["start"] = max(0.0, round(float(changes["start"]), 2))
            side["review"] = review
            path.write_text(json.dumps(side, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
            try:
                return self.on_change(ident)
            except Problem:  # the game did not change, so neither does the review
                path.write_text(before, encoding="utf-8") if before else path.unlink()
                raise

    def on_change(self, ident: str) -> dict:
        command = [part.replace("{id}", ident) for part in self.manifest.get("on_change", [])]
        if not command:
            return {"summary": "saved"}
        env = {**os.environ, "STUDIO_TAKES_DIR": str(self.takes)}
        run = subprocess.run(command, cwd=self.root, env=env, capture_output=True, text=True)
        try:
            result = json.loads(run.stdout)
        except ValueError:
            raise Problem(f"{command[0]} failed (exit {run.returncode})", (run.stderr or run.stdout).strip()[-400:] or None)
        if run.returncode or result.get("error"):
            raise Problem(result.get("error") or f"{command[0]} failed", result.get("hint"))
        return {"summary": result.get("summary", "saved")}

    def save_request(self, ident: str, kind: str, request: dict) -> dict:
        """Make a tweaked request the entry's own, in the manifest."""
        with self.lock:
            self.load()
            group, entry = self.find(ident, kind)
            defaults = group.get("defaults", {})
            entry["request"] = {k: v for k, v in request.items() if k not in defaults or defaults[k] != v}
            self.path.write_text(json.dumps(self.manifest, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        return {"summary": f"{ident}: saved in {self.path.name}"}

    def playing(self, group: dict, ident: str) -> list[str]:
        return [str(f.relative_to(self.root)) for pattern in group.get("playing", [])
                for f in sorted(self.root.glob(pattern.replace("{id}", ident)))]

    def state(self) -> dict:
        with self.lock:
            groups = [{"kind": g["kind"], "title": g["title"], "pick": g.get("pick", "one"), "start": bool(g.get("start")),
                       "entries": [{"id": e["id"], "detail": e.get("detail", ""), "note": e.get("note", ""),
                                    "category": e.get("category", ""), "request": self.request(g, e),
                                    "seconds": seconds_of(self.request(g, e)),
                                    "playing": self.playing(g, e["id"]), "takes": self.read_takes(g["kind"], e["id"])}
                                   for e in g["entries"]]} for g in self.load()["groups"]]
        return {"title": self.manifest["title"], "takes": str(self.takes), "groups": groups}

    def audio(self, name: str) -> Path | None:
        """A file the page may play: a take, or something the game plays."""
        if name.startswith("takes/"):
            path = (self.takes / name[len("takes/"):]).resolve()
            return path if path.is_relative_to(self.takes) and path.suffix in AUDIO else None
        for group in self.manifest["groups"]:
            for entry in group["entries"]:
                if name in self.playing(group, entry["id"]):
                    return self.root / name
        return None


# ── the queue ────────────────────────────────────────────────────────────────

class Queue:
    """Runs mediagen for queued takes, a few at a time."""

    def __init__(self, studio: Studio, workers: int = 2, on_finish=lambda job: None):
        self.studio, self.on_finish = studio, on_finish
        self.pool = ThreadPoolExecutor(workers)
        self.jobs: list[dict] = []
        self.lock = threading.Lock()

    def add(self, group: dict, entry: dict, request: dict | None = None) -> dict:
        kind, ident = group["kind"], entry["id"]
        with self.lock:
            used = [t["take"] for t in self.studio.read_takes(kind, ident)]
            used += [j["take"] for j in self.jobs if (j["kind"], j["id"]) == (kind, ident)]
            job = {"job": len(self.jobs) + 1, "kind": kind, "id": ident, "take": max(used, default=0) + 1,
                   "status": "queued", "request": request or self.studio.request(group, entry), "tool": group["tool"],
                   "started": None, "finished": None, "error": None, "hint": None}
            self.jobs.append(job)
        self.pool.submit(self.run, job)
        return job

    def missing(self, kinds: list[str], ids: list[str], takes: int) -> list[tuple[dict, dict]]:
        """One (group, entry) for every take needed to give each entry `takes` usable ones."""
        out = []
        for group in self.studio.load()["groups"]:
            for entry in group["entries"]:
                if (kinds and group["kind"] not in kinds) or (ids and entry["id"] not in ids):
                    continue
                have = sum(t["status"] != "rejected" for t in self.studio.read_takes(group["kind"], entry["id"]))
                with self.lock:
                    have += sum(j["status"] in ("queued", "running") and (j["kind"], j["id"]) == (group["kind"], entry["id"])
                                for j in self.jobs)
                out += [(group, entry)] * (takes - have)
        return out

    def run(self, job: dict) -> None:
        with self.lock:
            if job["status"] != "queued":
                return
            job.update(status="running", started=time.time())
        folder = self.studio.folder(job["kind"], job["id"])
        try:
            folder.mkdir(parents=True, exist_ok=True)
            (self.studio.takes / ".gitignore").write_text("*\n")
            request = {**job["request"], "output_name": f"take-{job['take']}"}
            for wait in (*RETRY_WAITS, None):
                try:
                    mediagen(job["tool"], request, "--out", str(folder))
                    break
                except Problem as err:
                    if not err.retry or wait is None:
                        raise
                    job["hint"] = f"rate limited, trying again in {wait} s"
                    time.sleep(wait)
                    job["hint"] = None
            job.update(status="done", hint=None)
        except Exception as err:  # noqa: BLE001 - shown on the job
            job.update(status="failed", error=getattr(err, "message", None) or str(err), hint=getattr(err, "hint", None))
            if getattr(err, "fatal", False):
                self.cancel("stopped after the failure above")
        job["finished"] = time.time()
        self.on_finish(job)

    def cancel(self, why: str = "cancelled") -> int:
        """Drop what has not started. Running takes finish, since they are already paid for."""
        with self.lock:
            waiting = [j for j in self.jobs if j["status"] == "queued"]
            for job in waiting:
                job.update(status="cancelled", error=why)
        return len(waiting)

    def progress(self) -> dict:
        now = time.time()
        with self.lock:
            return {"jobs": [{k: j[k] for k in ("job", "kind", "id", "take", "status", "error", "hint")}
                             | {"seconds": round((j["finished"] or now) - j["started"]) if j["started"] else 0}
                             for j in self.jobs]}


# ── the page ─────────────────────────────────────────────────────────────────

PAGE = r"""<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Audio studio</title>
<style>
  :root { color-scheme: light dark; --line: #8884; --muted: #888; --accent: #b07a2a; --ok: #3a8a3a; --no: #b33; }
  body { font: 15px/1.45 system-ui, sans-serif; max-width: 72rem; margin: 0 auto; padding: 1rem 1.25rem 7rem; }
  h1 { margin: .2rem 0; font-size: 1.4rem; border-bottom: 2px solid var(--accent); }
  .muted { color: var(--muted); font-size: .85rem; }
  .bar, .row { display: flex; gap: .6rem; flex-wrap: wrap; align-items: center; }
  .bar { margin: .75rem 0; }
  .bar button.on { background: var(--accent); color: white; }
  input[type=search] { flex: 1; min-width: 10rem; padding: .3rem .5rem; }
  .panel, section { border: 1px solid var(--line); border-radius: 8px; padding: .6rem .8rem; margin: .7rem 0; }
  section h2 { font-size: 1.05rem; margin: 0; }
  .take { border-top: 1px dashed var(--line); padding: .45rem 0; }
  .take.rejected { opacity: .5; }
  .take.accepted { box-shadow: inset 3px 0 0 var(--ok); padding-left: .5rem; }
  .seg { display: inline-flex; border: 1px solid var(--line); border-radius: 6px; overflow: hidden; }
  .seg button { border: 0; border-radius: 0; padding: .2rem .55rem; }
  .seg button.on.unreviewed { background: #8886; }
  .seg button.on.accepted { background: var(--ok); color: white; }
  .seg button.on.rejected { background: var(--no); color: white; }
  .stars button { border: 0; padding: 0 .1rem; font-size: 1.1rem; color: var(--muted); }
  .stars button.on { color: var(--accent); }
  .pill { font-size: .75rem; padding: .02rem .45rem; border-radius: 1rem; border: 1px solid var(--ok); color: var(--ok); }
  details { font-size: .85rem; margin-top: .25rem; }
  summary { color: var(--muted); cursor: pointer; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: .1rem .8rem; margin: .3rem 0; }
  dt { font-weight: 600; } dd { margin: 0; white-space: pre-wrap; }
  textarea { width: 100%; min-height: 6em; font: inherit; box-sizing: border-box; }
  input[type=number] { width: 6rem; }
  progress { flex: 1; min-width: 8rem; accent-color: var(--accent); }
  button { font: inherit; padding: .25rem .7rem; border-radius: 6px; border: 1px solid var(--line); background: none; cursor: pointer; }
  button.primary { border-color: var(--accent); }
  button.playing { background: var(--accent); color: white; }
  .error { color: var(--no); }
  section.busy { border-color: var(--accent); box-shadow: inset 4px 0 0 var(--accent); }
  .job { display: flex; gap: .7rem; align-items: center; flex-wrap: wrap; padding: .5rem .7rem; margin: .45rem 0;
         border: 1px solid var(--accent); border-radius: 6px; background: color-mix(in srgb, var(--accent) 16%, transparent); }
  .job.queued { border-style: dashed; background: none; }
  .job.failed { border-color: var(--no); background: color-mix(in srgb, var(--no) 14%, transparent); }
  .spinner { width: 1.1rem; height: 1.1rem; box-sizing: border-box; border: 3px solid var(--line); border-top-color: var(--accent);
             border-radius: 50%; animation: spin 1s linear infinite; }
  @keyframes spin { to { transform: rotate(1turn); } }
  @media (prefers-reduced-motion: reduce) { .spinner { animation-duration: 6s; } }
  .pill.new { border-color: var(--accent); background: var(--accent); color: white; }
  .running { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-variant-numeric: tabular-nums; }
  footer { position: fixed; inset: auto 0 0 0; background: Canvas; border-top: 2px solid var(--accent); padding: .5rem 1.25rem; }
  footer .row { max-width: 72rem; margin: 0 auto; }
  footer audio { flex: 1; min-width: 14rem; height: 2.2rem; }
</style>
<h1 id="title">Audio studio</h1>
<div class="muted" id="where"></div>
<div class="bar" id="tabs"></div>
<div class="panel" id="queue"></div>
<main id="list"></main>
<footer><div class="row"><span id="now" class="muted">Nothing playing</span>
  <audio id="player" controls></audio><span id="msg" role="status"></span></div></footer>
<script>
"use strict";
let state = null, tab = 0, filter = "", show = "review", jobs = [], want = {}, current = "", stale = false;
const seen = new Set();   // entries stay listed after a decision, until the view changes
const fresh = new Set();  // takes that arrived while the page was open and have not been played
const forms = {}, opened = new Set();   // typed requests and open <details>, kept across redraws
const byId = id => document.getElementById(id), player = byId("player");
const $ = (tag, attrs = {}, ...kids) => {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "value" || k === "checked") el[k] = v;
    else if (v === true) el.setAttribute(k, "");
    else if (v !== false && v != null) el.setAttribute(k, v);
  }
  el.append(...kids.flat().filter(k => k != null && k !== false));
  return el;
};
let sayTimer = null;
function say(text, bad, stay) {   // news clears itself; errors and work in progress stay
  clearTimeout(sayTimer);
  byId("msg").textContent = text; byId("msg").className = bad ? "error" : "muted";
  if (!bad && !stay) sayTimer = setTimeout(() => (byId("msg").textContent = ""), 6000);
}
async function call(path, body) {
  const res = await fetch(path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {});
  const data = await res.json();
  if (!res.ok) throw new Error(data.error + (data.hint ? " (" + data.hint + ")" : ""));
  return data;
}
const attempt = async (text, fn) => { say(text, false, true); try { say(await fn() || ""); } catch (err) { say(err.message, true); } };
const length = s => s < 90 ? `${Math.round(s)} s` : `${Math.round(s / 60)} min`;
const stem = file => file.replace(/\.\w+$/, "");
const busy = () => jobs.filter(j => j.status === "queued" || j.status === "running");

// One player for the page, so the list can redraw while something plays.
function play(file, label) {
  if (fresh.delete(stem(file))) document.querySelector(`[data-new="${CSS.escape(file)}"]`)?.remove();
  if (current === file && !player.paused) return player.pause();
  if (current !== file) { player.src = "/audio/" + encodeURI(file); current = file; byId("now").textContent = label; }
  player.play();
}
for (const ev of ["play", "pause", "ended"]) player.addEventListener(ev, markPlaying);
function markPlaying() {
  for (const b of document.querySelectorAll("button[data-file]")) {
    const on = b.dataset.file === current && !player.paused;
    b.classList.toggle("playing", on); b.textContent = on ? "❚❚" : "▶";
  }
}
const playButton = (file, label) => $("button", { "data-file": file, "aria-label": "Play " + label, onclick: () => play(file, label) }, "▶");

function fold(key, title, ...kids) {
  return $("details", { open: opened.has(key), ontoggle: ev => ev.target.open ? opened.add(key) : opened.delete(key) },
    $("summary", {}, title), ...kids);
}

async function load() {
  state = await call("/api/state");
  byId("title").textContent = state.title;
  byId("where").textContent = "Takes are in " + state.takes;
  draw();
}
// Redrawing would take the cursor out of a field, so wait until it is left.
const typing = () => byId("list").contains(document.activeElement) && /INPUT|TEXTAREA/.test(document.activeElement.tagName);
const refresh = () => { if (typing()) stale = true; else { stale = false; return load(); } };
byId("list").addEventListener("focusout", () => setTimeout(() => stale && refresh(), 200));

function draw() { drawTabs(); drawQueue(); drawList(); }

// Each entry shows its own jobs. Rows are reused, so their spinners keep turning.
const rows = new Map();
function jobRow(job, ahead) {
  let row = rows.get(job.job);
  if (!row || row.status !== job.status) {
    const icon = { running: $("span", { class: "spinner" }), queued: "⏳", failed: "✗", done: "✓" }[job.status];
    row = { status: job.status, text: $("span") };
    row.el = $("div", { class: "job " + job.status }, icon, $("strong", {}, `take ${job.take}`), row.text);
    rows.set(job.job, row);
  }
  row.text.textContent = {
    running: `generating… ${job.seconds} s` + (job.hint ? ` (${job.hint})` : ""),
    queued: ahead ? `waiting, ${ahead} ahead of it` : "waiting to start",
    failed: `failed: ${job.error}` + (job.hint ? ` (${job.hint})` : ""),
    done: "ready. Click outside the text field to show it.",
  }[job.status];
  return row.el;
}
function drawJobs() {
  const waiting = jobs.filter(j => j.status === "queued");
  for (const slot of document.querySelectorAll("[data-jobs]")) {
    const mine = jobs.filter(j => j.kind + "/" + j.id === slot.dataset.jobs), last = mine.at(-1);
    const entry = state.groups.flatMap(g => g.entries.map(e => [g.kind + "/" + e.id, e])).find(([k]) => k === slot.dataset.jobs)[1];
    const shown = mine.filter(j => j.status === "queued" || j.status === "running" || (j.status === "failed" && j === last)
      || (j.status === "done" && stale && !entry.takes.some(t => t.take === j.take)));
    const els = shown.map(j => jobRow(j, waiting.indexOf(j)));
    if (els.length !== slot.children.length || els.some((el, i) => el !== slot.children[i])) slot.replaceChildren(...els);
    slot.closest("section").classList.toggle("busy", shown.some(j => j.status === "running"));
  }
  const left = busy().length;
  document.title = (left ? `⏳ ${left} · ` : "") + state.title;
}

function drawTabs() {
  const waiting = g => g.entries.reduce((n, e) => n + e.takes.filter(t => t.status === "unreviewed").length, 0);
  const active = g => busy().filter(j => j.kind === g.kind).length;
  const views = [["review", "with unreviewed takes"], ["unfilled", "with nothing accepted"], ["all", "everything"]];
  byId("tabs").replaceChildren(
    ...state.groups.map((g, i) => $("button", { class: i === tab ? "on" : "", onclick: () => { tab = i; draw(); } }, `${g.title} · ${waiting(g)} to review` + (active(g) ? ` · ${active(g)} generating` : ""))),
    $("input", { type: "search", placeholder: "filter by name", "aria-label": "Filter by name", value: filter, oninput: ev => { filter = ev.target.value.toLowerCase(); drawList(); } }),
    $("select", { "aria-label": "Entries to show", onchange: ev => { show = ev.target.value; drawList(); } },
      views.map(([v, label]) => $("option", { value: v, selected: v === show }, "show " + label))));
}

function needed(g, takes) {
  const pending = busy();
  return g.entries.map(e => ({ e, n: Math.max(0, takes - e.takes.filter(t => t.status !== "rejected").length
    - pending.filter(j => j.kind === g.kind && j.id === e.id).length) })).filter(x => x.n);
}

function drawQueue() {
  const g = state.groups[tab], takes = want[g.kind] ||= 1, todo = needed(g, takes);
  const n = todo.reduce((a, x) => a + x.n, 0), secs = todo.reduce((a, x) => a + x.n * x.e.seconds, 0);
  const left = busy(), running = left.filter(j => j.status === "running"), failed = jobs.filter(j => j.status === "failed");
  const stopped = jobs.filter(j => j.status === "cancelled").length;
  byId("queue").replaceChildren(
    $("div", { class: "row" }, $("label", {}, `Give every ${g.title.toLowerCase()} entry at least `,
        $("input", { type: "number", min: 1, max: 10, value: takes, onchange: ev => { want[g.kind] = Math.max(1, +ev.target.value || 1); drawQueue(); } }), " usable take(s)"),
      $("button", { class: "primary", disabled: !n, onclick: () => fill(g, takes, n, secs) }, n ? `Generate ${n} (${length(secs)} of audio)` : "Nothing missing")),
    jobs.length ? $("div", { class: "row" },
      $("progress", { max: jobs.length, value: jobs.length - left.length, "aria-label": "Takes generated" }),
      $("span", {}, `${jobs.filter(j => j.status === "done").length} done, ${left.length} to go` + (failed.length ? `, ${failed.length} failed` : "") + (stopped ? `, ${stopped} cancelled` : "")),
      left.length > running.length ? $("button", { onclick: () => attempt("", async () => (await call("/api/cancel", {})).summary) }, "Cancel what hasn't started") : null) : "",
    // Always one line, so the buttons below do not move as takes finish.
    jobs.length ? $("div", { class: "muted running" }, running.map(j => `${j.id} take ${j.take}, ${j.seconds} s` + (j.hint ? ` (${j.hint})` : "")).join(" · ") || "Idle") : "",
    ...failed.slice(-3).map(j => $("div", { class: "error" }, `${j.id} take ${j.take}: ${j.error}` + (j.hint ? ` (${j.hint})` : ""))));
}

function fill(g, takes, n, secs) {
  if (confirm(`Generate ${n} take(s), ${length(secs)} of audio? This spends credits.`))
    attempt("queueing…", async () => { const r = await call("/api/fill", { kind: g.kind, takes }); poll(); return r.summary; });
}

let view = "";
function drawList() {
  const g = state.groups[tab];
  if (view !== (view = [tab, show, filter].join())) seen.clear();
  const shown = g.entries.filter(e => (e.id + " " + e.category).toLowerCase().includes(filter) &&
    (show === "all" || seen.has(e.id) || busy().some(j => j.kind === g.kind && j.id === e.id) || (show === "unfilled" ? !e.takes.some(t => t.status === "accepted") : e.takes.some(t => t.status === "unreviewed"))));
  for (const e of shown) seen.add(e.id);
  byId("list").replaceChildren(...(shown.length ? shown.map(e => entry(g, e)) :
    [$("p", { class: "muted" }, "Nothing to show. Choose “show everything”, or generate some takes above.")]));
  markPlaying();
  drawJobs();
}

function entry(g, e) {
  const order = { unreviewed: 0, accepted: 1, rejected: 2 };
  const takes = [...e.takes].sort((a, b) => order[a.status] - order[b.status] || b.rating - a.rating || b.take - a.take);
  return $("section", {}, $("h2", {}, e.id),
    $("div", { class: "muted" }, [e.category, e.detail].filter(Boolean).join(" · ")),
    e.note && $("div", { class: "muted" }, "Note: " + e.note),
    $("div", { class: "row" }, $("span", { class: "muted" }, "In the game now:"),
      e.playing.length ? e.playing.map(f => $("span", {}, playButton(f, f), " ", $("span", { class: "muted" }, f))) : "nothing"),
    $("div", { "data-jobs": g.kind + "/" + e.id }), takes.map(t => take(g, e, t)), generator(g, e));
}

function take(g, e, t) {
  const set = changes => attempt(changes.status === "accepted" || "start" in changes ? "importing…" : "saving…", async () => {
    const r = await call("/api/review", { kind: g.kind, id: e.id, take: t.take, changes }); await load(); return r.summary; });
  return $("div", { class: "take " + t.status },
    $("div", { class: "row" }, playButton(t.file, `${e.id} take ${t.take}`), $("strong", {}, `take ${t.take}`),
      fresh.has(stem(t.file)) && $("span", { class: "pill new", "data-new": t.file }, "new"),
      $("span", { class: "seg" }, ["unreviewed", "accepted", "rejected"].map(s => $("button", { class: (t.status === s ? "on " : "") + s,
        "aria-pressed": String(t.status === s), title: s, onclick: () => t.status !== s && set({ status: s }) },
        { unreviewed: "?", accepted: "✓ keep", rejected: "✗ reject" }[s]))),
      $("span", { class: "stars" }, [1, 2, 3, 4, 5].map(n => $("button", { class: n <= t.rating ? "on" : "", "aria-label": `${n} star(s)`,
        onclick: () => set({ rating: n === t.rating ? 0 : n }) }, "★"))),
      g.start && [$("label", { class: "muted", title: "seconds into the take where the loop begins" }, "loop starts at ",
          $("input", { type: "number", step: "0.01", min: "0", value: t.start, onchange: ev => set({ start: +ev.target.value }) })),
        $("button", { title: "use the player's position", onclick: () => current === t.file ? set({ start: player.currentTime }) : say("play this take first, then pause where the loop should begin", true) }, "use playhead")],
      t.game && $("span", { class: "pill" }, "→ " + t.game)),
    fold(`${t.file}`, "settings used" + (t.created ? " · " + t.created.slice(0, 16).replace("T", " ") : ""),
      $("dl", {}, Object.entries(t.request).flatMap(([k, v]) => [$("dt", {}, k), $("dd", {}, typeof v === "object" ? JSON.stringify(v) : String(v))])),
      Object.keys(t.request).length ? $("button", { onclick: () => { forms[e.id] = { ...t.request }; opened.add("gen " + e.id); drawList(); } }, "Use these settings for the next take") : "not recorded"));
}

// The form is the request itself, so any field mediagen takes can be in it.
function generator(g, e) {
  const req = { ...e.request, ...forms[e.id] };
  const set = (k, v) => { (forms[e.id] ||= { ...e.request })[k] = v; };
  const field = ([k, v]) => {
    if (typeof v === "boolean") return $("label", {}, $("input", { type: "checkbox", checked: v, onchange: ev => set(k, ev.target.checked) }), " " + k);
    if (typeof v === "number") return $("label", {}, k + " ", $("input", { type: "number", step: "any", value: v, oninput: ev => set(k, ev.target.valueAsNumber) }));
    if (typeof v !== "string") return null;
    return $("label", {}, k + " ", k === "prompt" || k === "text" ? $("textarea", { value: v, oninput: ev => set(k, ev.target.value) }) : $("input", { value: v, size: 30, oninput: ev => set(k, ev.target.value) }));
  };
  const all = Object.entries(req), long = ([k]) => k === "prompt" || k === "text";
  const body = () => ({ kind: g.kind, id: e.id, request: { ...e.request, ...forms[e.id] } });
  return fold("gen " + e.id, "Generate another", all.filter(long).map(field),
    $("div", { class: "row" }, all.filter(f => !long(f)).map(field)),
    $("div", { class: "bar" },
      $("button", { class: "primary", onclick: () => attempt("queueing…", async () => { const r = await call("/api/generate", body()); poll(); return r.summary; }) }, "Generate one take"),
      $("button", { onclick: () => attempt("saving…", async () => { const r = await call("/api/request", body()); delete forms[e.id]; await load(); return r.summary; }) }, "Save as this entry's settings"),
      $("button", { onclick: () => { delete forms[e.id]; drawList(); } }, "Reset")));
}

let timer = null, polled = false;
async function poll() {
  clearTimeout(timer);
  try {
    const before = new Map(jobs.map(j => [j.job, j.status]));
    jobs = (await call("/api/jobs")).jobs;
    const changed = jobs.filter(j => polled && before.get(j.job) !== j.status);
    const done = changed.filter(j => j.status === "done"), failed = changed.filter(j => j.status === "failed");
    for (const j of done) fresh.add(`takes/${j.kind}/${j.id}/take-${j.take}`);
    if (done.length || (stale && !typing())) await refresh();
    else if (changed.length || !polled) typing() ? drawTabs() : draw();
    drawJobs();
    if (failed.length) say(`${failed.at(-1).id} take ${failed.at(-1).take} failed`, true);
    else if (done.length) say(`✓ ${done.map(j => `${j.id} take ${j.take}`).join(", ")} ready`);
    polled = true;
    if (!byId("queue").contains(document.activeElement) || document.activeElement.tagName !== "INPUT") drawQueue();
  } catch (err) { say("the studio is not answering: " + err.message, true); }
  timer = setTimeout(poll, busy().length ? 1000 : 5000);
}
load().then(poll).catch(err => say(err.message, true));
</script>
"""


def serve(studio: Studio, queue: Queue, port: int, open_browser: bool) -> None:
    def fill(body: dict) -> dict:
        todo = queue.missing([body["kind"]], [], max(1, min(10, int(body["takes"]))))
        for group, entry in todo:
            queue.add(group, entry)
        return {"summary": f"{len(todo)} take(s) queued"}

    def generate(body: dict) -> dict:
        job = queue.add(*studio.find(body["id"], body["kind"]), request=dict(body["request"]))
        return {"summary": f"{job['id']} take {job['take']} queued"}

    posts = {
        "/api/fill": fill,
        "/api/generate": generate,
        "/api/cancel": lambda body: {"summary": f"{queue.cancel()} take(s) cancelled"},
        "/api/review": lambda body: studio.review(body["id"], body["kind"], int(body["take"]), dict(body["changes"])),
        "/api/request": lambda body: studio.save_request(body["id"], body["kind"], dict(body["request"])),
    }

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args) -> None:
            pass

        def ours(self) -> bool:
            """Only this page may call in: another site must not be able to spend credits."""
            hosts = {f"127.0.0.1:{httpd.server_port}", f"localhost:{httpd.server_port}"}
            origin = self.headers.get("Origin")
            return self.headers.get("Host") in hosts and (origin is None or origin.removeprefix("http://") in hosts)

        def reply(self, data: bytes, ctype: str, status: int = 200, **headers: str) -> None:
            self.send_response(status)
            for name, value in {"Content-Type": ctype, "Content-Length": str(len(data)), "Cache-Control": "no-store", **headers}.items():
                self.send_header(name.replace("_", "-"), value)
            self.end_headers()
            try:
                self.wfile.write(data)
            except (BrokenPipeError, ConnectionResetError):
                pass  # the browser stopped loading this clip

        def answer(self, fn) -> None:
            if not self.ours():
                return self.reply(b'{"error": "refused"}', "application/json", 403)
            try:
                result, status = fn(), 200
            except Problem as err:
                result, status = {"error": err.message, "hint": err.hint}, 400
            except Exception as err:  # noqa: BLE001 - every failure goes back to the page
                traceback.print_exc()
                result, status = {"error": f"{type(err).__name__}: {err}"}, 500
            self.reply(json.dumps(result).encode(), "application/json", status)

        def do_GET(self) -> None:
            path = urllib.parse.urlparse(self.path).path
            if path == "/":
                self.reply(PAGE.encode(), "text/html; charset=utf-8")
            elif path == "/api/state":
                self.answer(studio.state)
            elif path == "/api/jobs":
                self.answer(queue.progress)
            elif path.startswith("/audio/"):
                self.send_audio(urllib.parse.unquote(path[len("/audio/"):]))
            else:
                self.reply(b"not found", "text/plain", 404)

        def do_POST(self) -> None:
            fn = posts.get(self.path)
            if fn is None:
                return self.reply(b'{"error": "not found"}', "application/json", 404)
            body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
            self.answer(lambda: fn(json.loads(body)))

        def send_audio(self, name: str) -> None:
            path = studio.audio(name) if self.ours() else None
            if path is None or not path.is_file():
                return self.reply(b"no such audio", "text/plain", 404)
            data = path.read_bytes()
            ctype = AUDIO.get(path.suffix) or mimetypes.guess_type(path.name)[0] or "application/octet-stream"
            if m := re.fullmatch(r"bytes=(\d+)-(\d*)", self.headers.get("Range", "")):  # seeking
                first, last = int(m[1]), min(int(m[2] or len(data) - 1), len(data) - 1)
                if first > last:
                    return self.reply(b"", ctype, 416, Content_Range=f"bytes */{len(data)}")
                return self.reply(data[first:last + 1], ctype, 206, Accept_Ranges="bytes",
                                  Content_Range=f"bytes {first}-{last}/{len(data)}")
            self.reply(data, ctype, Accept_Ranges="bytes")

    try:
        httpd = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    except OSError as err:
        raise Problem(f"cannot listen on port {port}", f"{err.strerror}; is the studio already open? Try --port 0")
    url = f"http://127.0.0.1:{httpd.server_port}/"
    print(f"{studio.manifest['title']}: {url}  (Ctrl-C to stop)", flush=True)
    if open_browser:
        threading.Timer(0.3, webbrowser.open, [url]).start()
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        if n := queue.cancel():
            print(f"\n{n} queued take(s) dropped. Generate again later to fill the gaps.")


# ── command line ─────────────────────────────────────────────────────────────

def cmd_ui(args, studio: Studio) -> None:
    def report(job: dict) -> None:
        print(f"{'✓' if job['status'] == 'done' else '✗'} {job['id']} take {job['take']}"
              + (f": {job['error']}" if job["error"] else ""), flush=True)
    serve(studio, Queue(studio, args.workers, report), args.port, not args.no_browser)


def cmd_generate(args, studio: Studio) -> dict:
    from rich.console import Console
    from rich.progress import Progress

    con = Console(quiet=args.json)
    for ident in args.ids:
        studio.find(ident)
    finished = threading.Semaphore(0)
    queue = Queue(studio, args.workers, lambda job: finished.release())
    todo = queue.missing([args.kind] if args.kind else [], args.ids, args.takes)
    seconds = sum(seconds_of(studio.request(g, e)) for g, e in todo)
    size = f"{len(todo)} take(s), {seconds / 60:.1f} minutes of audio"
    if args.dry_run:
        for group, entry in {e["id"]: (g, e) for g, e in todo}.values():
            try:
                mediagen(group["tool"], studio.request(group, entry), "--dry-run")
            except Problem as err:
                raise Problem(f"{entry['id']}: {err.message}", err.hint)
        return {"summary": f"mediagen accepts every request. Would generate {size}.", "takes": len(todo), "seconds": seconds}
    con.print(f"[bold]{studio.manifest['title']}[/bold]: generating {size}")
    jobs, shown = [queue.add(g, e) for g, e in todo], set()
    with Progress(console=con, disable=args.json) as bar:
        task = bar.add_task("takes", total=len(todo))
        while any(j["status"] in ("queued", "running") for j in jobs) or len(shown) < len(jobs):
            finished.acquire(timeout=0.5)
            for job in jobs:
                if job["job"] not in shown and job["status"] in ("done", "failed", "cancelled"):
                    shown.add(job["job"])
                    bar.advance(task)
                    if job["status"] == "done":
                        con.print(f"[green]✓[/green] {job['id']} take {job['take']}")
                    elif job["status"] == "failed":
                        con.print(f"[red]✗[/red] {job['id']} take {job['take']}: {job['error']}" + (f" [dim]({job['hint']})[/dim]" if job["hint"] else ""))
    done = [{"id": j["id"], "take": j["take"]} for j in jobs if j["status"] == "done"]
    failed = [{"id": j["id"], "take": j["take"], "error": j["error"], "hint": j["hint"]} for j in jobs if j["status"] != "done"]
    if failed:
        first = failed[0]
        raise Problem(f"{len(done)} of {len(jobs)} takes generated; {first['id']}: {first['error']}",
                      first["hint"] or "run the same command again to fill the gaps")
    return {"summary": f"{len(done)} take(s) generated. Review them with ./studio.py", "generated": done}


def cmd_list(args, studio: Studio) -> dict:
    from rich.console import Console
    from rich.table import Table

    rows = []
    for group in studio.manifest["groups"]:
        if args.kind in (None, group["kind"]):
            for entry in group["entries"]:
                takes = studio.read_takes(group["kind"], entry["id"])
                rows.append({"kind": group["kind"], "id": entry["id"], "seconds": seconds_of(studio.request(group, entry)),
                             **{s: sum(t["status"] == s for t in takes) for s in STATUSES}})
    if not args.json:
        table = Table(title=studio.manifest["title"])
        for name in rows[0] if rows else ():
            table.add_column(name.capitalize())
        for row in rows:
            table.add_row(*(str(v) for v in row.values()))
        Console().print(table)
    return {"summary": f"{sum(r['accepted'] > 0 for r in rows)} of {len(rows)} entries have an accepted take.", "entries": rows}


def cmd_mark(args, studio: Studio) -> dict:
    return studio.review(args.id, None, args.take, {"status": args.status, "rating": args.rating, "start": args.start})


def parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="studio.py", description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--json", action="store_true", help="print one JSON document (for agents)")
    p.add_argument("--manifest", type=Path, default=Path(__file__).with_name("studio.json"), help="default: studio.json beside this script")
    sub = p.add_subparsers(dest="command", metavar="{ui,generate,list,mark}")
    u = sub.add_parser("ui", help="open the web page (the default)")
    u.add_argument("--port", type=int, default=8790, help="local port (default 8790; 0 picks a free one)")
    u.add_argument("--no-browser", action="store_true", help="print the address instead of opening it")
    u.set_defaults(run=cmd_ui)
    g = sub.add_parser("generate", help="generate takes until each entry has enough")
    g.add_argument("ids", nargs="*", help="entry ids (default: all)")
    g.add_argument("--kind", help="only this group, such as music or sfx")
    g.add_argument("--takes", type=int, default=1, help="usable takes each entry should have (default 1)")
    g.add_argument("--dry-run", action="store_true", help="have mediagen check the requests without sending them")
    g.set_defaults(run=cmd_generate)
    for command in (u, g):
        command.add_argument("--workers", type=int, default=2, help="requests at once (default 2)")
    ls = sub.add_parser("list", help="every entry and how its takes stand")
    ls.add_argument("--kind", help="only this group")
    ls.set_defaults(run=cmd_list)
    m = sub.add_parser("mark", help="review one take")
    m.add_argument("id")
    m.add_argument("take", type=int)
    m.add_argument("status", choices=STATUSES)
    m.add_argument("--rating", type=int, help="0 to 5")
    m.add_argument("--start", type=float, help="seconds into the take where the loop begins")
    m.set_defaults(run=cmd_mark)
    return p


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    args = parser().parse_args(argv)
    if args.command is None:
        args = parser().parse_args([*argv, "ui"])
    try:
        result = args.run(args, Studio(args.manifest))
    except KeyboardInterrupt:
        print("\ninterrupted; run the same command again to fill the gaps", file=sys.stderr, flush=True)
        os._exit(130)  # without waiting for the queue's threads
    except Problem as err:
        if args.json:
            print(json.dumps({"ok": False, "error": err.message, "hint": err.hint}))
        else:
            print(f"stopped: {err.message}" + (f"\n  {err.hint}" if err.hint else ""), file=sys.stderr)
        return 1
    if result and args.json:
        print(json.dumps({"ok": True, **result}, indent=2 if sys.stdout.isatty() else None, ensure_ascii=False))
    elif result:
        print(result["summary"])
    return 0


if __name__ == "__main__":
    sys.exit(main())
