#!/usr/bin/env python3
"""Normalize Devin session event detail exports into JSONL/CSV inputs for DuckDB.

Input: raw/*_details_*.txt exported with devin_session_events(action="details").
Output: data/events.jsonl.gz plus flat CSV tables.
"""
import csv
import gzip
import json
import os
import re
import sys
import tarfile
from datetime import datetime, timezone
from pathlib import Path

BASE = Path(__file__).resolve().parents[1]
RAW = BASE / "raw"
DATA = BASE / "data"
BLOCK_RE = re.compile(r"(?ms)^--- (event-[^\s]+) ---\n(.*?)(?=^--- event-|\Z)")


def parse_ts(value):
    if not value:
        return None
    s = str(value).strip()
    if s.endswith(" UTC"):
        s = s[:-4] + "+00:00"
    elif s.endswith("Z"):
        s = s[:-1] + "+00:00"
    try:
        dt = datetime.fromisoformat(s)
    except ValueError:
        return None
    if dt.tzinfo is None:
        dt = dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def iso_ms(dt):
    if dt is None:
        return None
    return dt.isoformat(timespec="milliseconds").replace("+00:00", "Z")


def meta(body, name):
    mm = re.search(rf"^  {name}: (.*)$", body, re.M)
    return mm.group(1).strip() if mm else None


def parse_detail_text(text, session_order, session_id):
    rows = []
    decoder = json.JSONDecoder()
    for m in BLOCK_RE.finditer(text):
        event_id = m.group(1)
        body = m.group(2)
        typcat = meta(body, "type") or ""
        typ = typcat.split(" (")[0]
        cat = typcat.rsplit("(", 1)[-1].rstrip(")") if "(" in typcat else None
        direction = meta(body, "direction")
        created_at = meta(body, "created_at")
        cidx = body.find("  contents: ")
        content_raw = body[cidx + len("  contents: "):].strip() if cidx >= 0 else ""
        content = None
        parse_error = None
        if content_raw:
            try:
                content, _ = decoder.raw_decode(content_raw)
            except Exception as exc:
                parse_error = str(exc)[:300]
        row = {
            "session_order": session_order,
            "session_id": session_id,
            "event_id": event_id,
            "event_type": typ,
            "category": cat,
            "direction": direction,
            "created_at": created_at,
            "created_ts": iso_ms(parse_ts(created_at)),
            "content": content,
            "content_raw": None if content is not None else content_raw,
            "parse_error": parse_error,
        }
        if isinstance(content, dict):
            row.update({
                "timestamp": iso_ms(parse_ts(content.get("timestamp"))),
                "process_id": content.get("process_id") or content.get("process_uuid"),
                "shell_id": content.get("shell_id"),
                "command": content.get("command"),
                "exit_code": content.get("exit_code"),
                "starting_dir": content.get("starting_dir"),
                "message": content.get("message"),
                "username": content.get("username"),
            })
        rows.append(row)
    return rows


def session_key(path):
    m = re.match(r"(\d+)_([0-9a-f]{32})_details_", path.name)
    return (m.group(1), m.group(2)) if m else (None, None)


def write_csv(path, rows, fields):
    opener = gzip.open if path.suffix == ".gz" else open
    with opener(path, "wt", encoding="utf-8", newline="") as f:
        w = csv.DictWriter(f, fieldnames=fields, extrasaction="ignore")
        w.writeheader()
        for row in rows:
            w.writerow(row)


def main():
    DATA.mkdir(exist_ok=True)
    detail_files = sorted(RAW.glob("*_details_*.txt"))
    archive = BASE / "raw-details.tar.gz"
    if not detail_files and not archive.exists():
        raise SystemExit("raw/*_details_*.txt not found and raw-details.tar.gz is missing")
    events = []
    if detail_files:
        for path in detail_files:
            order, sid = session_key(path)
            events.extend(parse_detail_text(path.read_text(encoding="utf-8"), order, sid))
    else:
        with tarfile.open(archive, "r:gz") as tf:
            members = sorted((m for m in tf.getmembers() if m.isfile() and "_details_" in m.name), key=lambda m: m.name)
            for member in members:
                order, sid = session_key(Path(member.name))
                body = tf.extractfile(member).read().decode("utf-8")
                events.extend(parse_detail_text(body, order, sid))
    events.sort(key=lambda r: (r.get("session_order") or "", r.get("created_ts") or "", r.get("event_id") or ""))

    with gzip.open(DATA / "events.jsonl.gz", "wt", encoding="utf-8") as f:
        for row in events:
            f.write(json.dumps(row, ensure_ascii=False, separators=(",", ":")) + "\n")

    event_rows = []
    shell_starts = {}
    shell_rows = []
    file_rows = []
    message_rows = []
    mcp_rows = []
    skill_rows = []
    browser_rows = []
    subagent_rows = []
    subagent_starts = {}

    for r in events:
        c = r.get("content") if isinstance(r.get("content"), dict) else {}
        base = {
            "session_order": r.get("session_order"), "session_id": r.get("session_id"),
            "event_id": r.get("event_id"), "event_type": r.get("event_type"),
            "category": r.get("category"), "direction": r.get("direction"),
            "created_ts": r.get("created_ts"), "timestamp": r.get("timestamp") or r.get("created_ts"),
        }
        event_rows.append({**base, "process_id": r.get("process_id"), "shell_id": r.get("shell_id"), "command": r.get("command"), "exit_code": r.get("exit_code")})

        if r.get("event_type") == "shell_process_started":
            key = (r.get("session_id"), c.get("process_id"))
            shell_starts[key] = (r, c)
        elif r.get("event_type") in ("shell_process_completed", "shell_process_completed_background"):
            key = (r.get("session_id"), c.get("process_id") or c.get("process_uuid"))
            start = shell_starts.get(key)
            if start:
                sr, sc = start
                st = parse_ts(sc.get("timestamp") or sr.get("created_at"))
                en = parse_ts(c.get("timestamp") or r.get("created_at"))
                duration_ms = round((en - st).total_seconds() * 1000) if st and en else None
                command = sc.get("command")
                shell_rows.append({
                    **{k: base[k] for k in ("session_order", "session_id")},
                    "process_id": key[1], "shell_id": sc.get("shell_id"),
                    "start_event_id": sr.get("event_id"), "end_event_id": r.get("event_id"),
                    "start_ts": iso_ms(st), "end_ts": iso_ms(en), "duration_ms": duration_ms,
                    "command": command, "starting_dir": sc.get("starting_dir"),
                    "exit_code": c.get("exit_code"), "completion_type": r.get("event_type"),
                    "failed": int(str(c.get("exit_code")) not in ("0", "None", "")),
                    "output_chars": len(c.get("output_trunc") or ""),
                    "output_trunc": c.get("output_trunc") or "",
                })

        for upd in c.get("file_updates") or []:
            file_rows.append({
                **{k: base[k] for k in ("session_order", "session_id", "event_id", "event_type", "timestamp")},
                "action_type": upd.get("action_type"), "file_path": upd.get("file_path"),
                "start_line": upd.get("start_line"), "end_line": upd.get("end_line"),
                "lines_added": upd.get("lines_added"), "lines_removed": upd.get("lines_removed"),
                "has_write": c.get("has_write"), "edited_by_process_id": c.get("edited_by_process_id"),
            })

        if r.get("event_type") in ("initial_user_message", "user_message", "devin_message", "progress_update"):
            message_rows.append({
                **{k: base[k] for k in ("session_order", "session_id", "event_id", "event_type", "timestamp")},
                "username": c.get("username"), "origin": c.get("origin") or c.get("source"),
                "question_only": c.get("question_only"), "message": c.get("message"),
            })

        if r.get("event_type") == "mcp_tool_call":
            mcp_rows.append({
                **{k: base[k] for k in ("session_order", "session_id", "event_id", "timestamp")},
                "server": c.get("server"), "tool_name": c.get("tool_name"), "exit_code": c.get("exit_code"),
                "tool_input": c.get("tool_input"),
            })
        if r.get("event_type") == "subagent_started":
            subagent_starts[(r.get("session_id"), c.get("start_event_id"))] = (r, c)
        if r.get("event_type") == "subagent_finished":
            start = subagent_starts.get((r.get("session_id"), c.get("start_event_id")))
            if start:
                sr, sc = start
                st = parse_ts(sc.get("timestamp") or sr.get("created_at"))
                en = parse_ts(c.get("timestamp") or r.get("created_at"))
                subagent_rows.append({
                    **{k: base[k] for k in ("session_order", "session_id", "event_id")},
                    "start_ts": iso_ms(st), "end_ts": iso_ms(en),
                    "duration_ms": round((en - st).total_seconds() * 1000) if st and en else None,
                    "agent_id": c.get("agent_id"), "success": c.get("success"),
                    "task": sc.get("task"), "summary": c.get("summary"),
                })

        if r.get("event_type") == "skill_activated":
            skill_rows.append({
                **{k: base[k] for k in ("session_order", "session_id", "event_id", "timestamp")},
                "skill_name": c.get("skill_name"), "skill_path": c.get("skill_path"), "builtin": c.get("builtin"),
            })
        if r.get("category") == "browser":
            actions = c.get("actions") or []
            browser_rows.append({
                **{k: base[k] for k in ("session_order", "session_id", "event_id", "event_type", "timestamp")},
                "subagent_id": c.get("subagent_id"), "action_count": len(actions),
                "action_types": ",".join(str(a.get("action_type")) for a in actions if isinstance(a, dict)),
            })

    # A backgrounded process can emit both shell_process_completed_background and
    # shell_process_completed. Keep the final foreground completion when both exist.
    deduped_shell = {}
    for row in shell_rows:
        key = (row["session_id"], row["process_id"])
        old = deduped_shell.get(key)
        score = (row["completion_type"] == "shell_process_completed", row["end_ts"] or "")
        old_score = ((old or {}).get("completion_type") == "shell_process_completed", (old or {}).get("end_ts") or "")
        if old is None or score > old_score:
            deduped_shell[key] = row
    shell_rows = list(deduped_shell.values())

    write_csv(DATA / "events.csv.gz", event_rows, ["session_order","session_id","event_id","event_type","category","direction","created_ts","timestamp","process_id","shell_id","command","exit_code"])
    write_csv(DATA / "shell_commands.csv.gz", shell_rows, ["session_order","session_id","process_id","shell_id","start_event_id","end_event_id","start_ts","end_ts","duration_ms","command","starting_dir","exit_code","completion_type","failed","output_chars","output_trunc"])
    write_csv(DATA / "file_ops.csv.gz", file_rows, ["session_order","session_id","event_id","event_type","timestamp","action_type","file_path","start_line","end_line","lines_added","lines_removed","has_write","edited_by_process_id"])
    write_csv(DATA / "messages.csv.gz", message_rows, ["session_order","session_id","event_id","event_type","timestamp","username","origin","question_only","message"])
    write_csv(DATA / "mcp_tools.csv.gz", mcp_rows, ["session_order","session_id","event_id","timestamp","server","tool_name","exit_code","tool_input"])
    write_csv(DATA / "skills.csv.gz", skill_rows, ["session_order","session_id","event_id","timestamp","skill_name","skill_path","builtin"])
    write_csv(DATA / "browser_ops.csv.gz", browser_rows, ["session_order","session_id","event_id","event_type","timestamp","subagent_id","action_count","action_types"])
    write_csv(DATA / "subagent_runs.csv.gz", subagent_rows, ["session_order","session_id","event_id","start_ts","end_ts","duration_ms","agent_id","success","task","summary"])

    summary = {
        "events": len(events), "shell_commands_paired": len(shell_rows), "file_ops": len(file_rows),
        "messages": len(message_rows), "mcp_tools": len(mcp_rows), "skills": len(skill_rows), "browser_ops": len(browser_rows), "subagent_runs": len(subagent_rows),
    }
    (DATA / "normalize-summary.json").write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps(summary, ensure_ascii=False, indent=2))

if __name__ == "__main__":
    main()
