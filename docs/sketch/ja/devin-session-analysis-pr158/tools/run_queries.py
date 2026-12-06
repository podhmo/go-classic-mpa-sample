#!/usr/bin/env python3
"""Run named DuckDB query sections and write results/*.csv."""
import csv
import re
import sys
from pathlib import Path

try:
    import duckdb
except ImportError as exc:
    raise SystemExit("python3 -m pip install --user duckdb") from exc

BASE = Path(__file__).resolve().parents[1]
SQL = BASE / "sql" / "queries.sql"
OUT = BASE / "results"
OUT.mkdir(exist_ok=True)
text = SQL.read_text(encoding="utf-8")
sections = []
current = None
buf = []
for line in text.splitlines():
    m = re.match(r"-- @([A-Za-z0-9_]+)\s*$", line)
    if m:
        if current:
            sections.append((current, "\n".join(buf).strip().rstrip(";")))
        current = m.group(1)
        buf = []
    elif current:
        buf.append(line)
if current:
    sections.append((current, "\n".join(buf).strip().rstrip(";")))

con = duckdb.connect(database=":memory:")
written = []
for name, sql in sections:
    if not sql:
        continue
    try:
        cur = con.execute(sql)
        if cur.description is None:
            print(f"{name}: setup ok")
            continue
        cols = [d[0] for d in cur.description]
        rows = cur.fetchall()
    except Exception as exc:
        print(f"{name}: ERROR {exc}", file=sys.stderr)
        raise
    path = OUT / f"{name}.csv"
    with path.open("w", encoding="utf-8", newline="") as f:
        w = csv.writer(f)
        w.writerow(cols)
        w.writerows(rows)
    written.append((name, len(rows), path.name))
    print(f"{name}: {len(rows)} rows -> results/{path.name}")
print(f"wrote {len(written)} result files")
