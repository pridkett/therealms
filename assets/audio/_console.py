"""Shared output for The Realms audio scripts.

Every script reports through one Console, which speaks in one of two ways:

* **People** see a titled run, with one line per step and tables. It uses
  rich when it is installed (the scripts' uv headers install it) and plain
  text otherwise.
* **Agents** pass --json and get exactly one JSON document on stdout when
  the command ends:

      {"ok": true, "command": "generate", "summary": "...", "result": {...},
       "events": [{"level": "ok", "message": "...", ...}, ...]}

  On failure it is {"ok": false, "command": ..., "error": ..., "hint": ...}
  and the exit status is 1. Nothing else is written to stdout. FFmpeg's own
  errors still go to stderr. When stdout is a terminal the document is
  indented and colored for reading; piped or captured, it is one compact line.

Scripts raise Problem(message, hint=...) for failures a person can fix.
Console.run turns a Problem into a readable message or a JSON error.
"""

from __future__ import annotations

import contextlib
import json
import sys
import time
from typing import Any, Callable, Iterable

try:  # rich is optional: python3 without uv still works, just plainer
    from rich.console import Console as RichConsole
    from rich.panel import Panel
    from rich.table import Table

    RICH = True
except ImportError:  # pragma: no cover - depends on the environment
    RICH = False


class Problem(Exception):
    """A failure the person running the script can fix, with a hint saying how."""

    def __init__(self, message: str, hint: str | None = None, **data: Any):
        super().__init__(message)
        self.message, self.hint, self.data = message, hint, data


class Console:
    def __init__(self, command: str, json_mode: bool = False):
        self.command, self.json = command, json_mode
        self.events: list[dict[str, Any]] = []
        self.started = time.monotonic()
        self.rich = RichConsole(stderr=False, highlight=False) if RICH and not json_mode else None

    # -- narration ---------------------------------------------------------

    def title(self, text: str, subtitle: str | None = None) -> None:
        if self.json:
            return
        if self.rich:
            self.rich.print(Panel.fit(f"[bold]{text}[/bold]" + (f"\n[dim]{subtitle}[/dim]" if subtitle else ""),
                                      border_style="magenta"))
        else:
            print(f"== {text} ==" + (f"\n   {subtitle}" if subtitle else ""))

    def _event(self, level: str, message: str, data: dict[str, Any]) -> None:
        self.events.append({"level": level, "message": message, **data})

    def info(self, message: str, **data: Any) -> None:
        self._event("info", message, data)
        self._say("dim", "·", message)

    def step(self, message: str, **data: Any) -> None:
        self._event("step", message, data)
        self._say("cyan", "→", message)

    def ok(self, message: str, **data: Any) -> None:
        self._event("ok", message, data)
        self._say("green", "✓", message)

    def warn(self, message: str, **data: Any) -> None:
        self._event("warn", message, data)
        self._say("yellow", "!", message)

    def _say(self, style: str, mark: str, message: str) -> None:
        if self.json:
            return
        if self.rich:
            self.rich.print(f"[{style}]{mark}[/{style}] {message}")
        else:
            print(f"{mark} {message}")

    @contextlib.contextmanager
    def working(self, message: str):
        """Show a spinner while something slow (an API call, FFmpeg) runs."""
        if self.rich:
            with self.rich.status(f"[cyan]{message}[/cyan]", spinner="dots"):
                yield
        else:
            if not self.json:
                print(f"… {message}", flush=True)
            yield

    def table(self, title: str, columns: list[str], rows: Iterable[Iterable[Any]]) -> list[dict[str, Any]]:
        """Show rows; return them as dicts keyed by column, for the JSON result."""
        rows = [list(r) for r in rows]
        records = [dict(zip([c.lower().replace(" ", "_") for c in columns], r)) for r in rows]
        if self.json:
            return records
        if self.rich:
            t = Table(title=title, title_style="bold", header_style="bold magenta", show_lines=False)
            for c in columns:
                t.add_column(c)
            for r in rows:
                t.add_row(*(str(v) for v in r))
            self.rich.print(t)
        else:
            print(title)
            widths = [max(len(str(c)), *(len(str(r[i])) for r in rows)) if rows else len(c) for i, c in enumerate(columns)]
            print("  ".join(c.ljust(w) for c, w in zip(columns, widths)))
            for r in rows:
                print("  ".join(str(v).ljust(w) for v, w in zip(r, widths)))
        return records

    # -- endings -----------------------------------------------------------

    def emit(self, document: dict[str, Any]) -> None:
        """Write the one JSON document: pretty on a terminal, one line otherwise."""
        text = json.dumps(document, default=str, ensure_ascii=False)
        if RICH and sys.stdout.isatty():
            RichConsole().print_json(text, indent=2)
        else:
            print(text)

    def done(self, summary: str, **result: Any) -> None:
        if self.json:
            self.emit({"ok": True, "command": self.command, "summary": summary, "result": result,
                       "seconds": round(time.monotonic() - self.started, 3), "events": self.events})
        elif self.rich:
            self.rich.print(f"[bold green]Done.[/bold green] {summary}")
        else:
            print(f"Done. {summary}")

    def fail(self, problem: Problem) -> None:
        if self.json:
            self.emit({"ok": False, "command": self.command, "error": problem.message,
                       "hint": problem.hint, **problem.data, "events": self.events})
        elif self.rich:
            body = f"[bold]{problem.message}[/bold]" + (f"\n\n[dim]{problem.hint}[/dim]" if problem.hint else "")
            RichConsole(stderr=True).print(Panel(body, title="[red]stopped[/red]", border_style="red"))
        else:
            print(f"stopped: {problem.message}" + (f"\n  hint: {problem.hint}" if problem.hint else ""), file=sys.stderr)

    def run(self, fn: Callable[[], None]) -> int:
        """Run a command body, turning a Problem (or Ctrl-C) into a clean ending."""
        try:
            fn()
            return 0
        except Problem as problem:
            self.fail(problem)
            return 1
        except KeyboardInterrupt:
            self.fail(Problem("interrupted"))
            return 130
