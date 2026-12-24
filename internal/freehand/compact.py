"""Compacts one Freehand session, run by Nushi's bridge (compact.go) with Freehand's own Python.

Reads {"session": folder, "keep": what the summary should keep} on stdin, and answers one line of JSON on stdout:
{"summary", "tokens"} or {"error"}. Freehand has no command for this, so it is Freehand's own compact_context, called
as its last resort for a full context calls it, under Freehand's lock on the session.
"""
import json
import sys


def compact(ask):
    from pathlib import Path

    from freehand import session
    from freehand.runtime import compaction
    from freehand.runtime.agent import Agent, SessionBusy

    agent = Agent(Path(ask["session"]))
    agent.log_to_stderr = False
    said = {}
    agent.observer = lambda kind, data: said.update({kind: dict(data)})
    try:
        with agent._session_lock():
            agent.start()
            problem = session.credentials_problem(agent.cfg)
            if problem:
                return {"error": problem}
            agent.load_transcript_if_edited(when="between turns")
            opts = compaction.settings(agent.cfg)
            # After a failed turn the newest messages may be what no longer fits (images count for little in
            # Freehand's estimate), so all but the last goes; so it does for a chat shorter than what is kept.
            recent = 0 if agent.meta.get("status") in ("error", "context_full") else opts["keep_recent_tokens"]
            if compaction.prepare(agent.items, recent) is None:
                recent = 0
            if compaction.prepare(agent.items, recent) is None:
                return {"error": "There's nothing to compact yet."}
            # In this process only: the session's config.json stays as it is.
            agent.cfg["compaction"] = {"enabled": True, "reserve_tokens": opts["reserve_tokens"],
                                       "keep_recent_tokens": recent}
            if ask.get("keep"):
                prompt = compaction.prompt
                compaction.prompt = lambda *a, **k: prompt(*a, **k) + "\n\n" + ask["keep"]
            if not agent.compact_context(force=True):
                return {"error": said.get("compaction_failed", {}).get("error") or "Freehand didn't compact the chat."}
            summary = compaction.text(agent.items[0].get("content"))
            return {"summary": summary.removeprefix(compaction.PREFIX).removesuffix(compaction.SUFFIX),
                    "tokens": int(said.get("compaction", {}).get("estimated_tokens_after") or 0)}
    except SessionBusy:
        return {"error": "The chat is running in another Freehand process."}


try:
    answer = compact(json.load(sys.stdin))
except (ImportError, AttributeError, KeyError, TypeError) as exc:
    answer = {"error": f"This version of Freehand can't compact a chat for Nushi ({type(exc).__name__}: {exc})."}
print(json.dumps(answer))
