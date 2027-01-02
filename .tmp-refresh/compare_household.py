import json
import urllib.request
from pathlib import Path

root = Path(r"d:\VSCode Projects\housereviwer")
token = ""
for line in (root / ".env").read_text(encoding="utf-8").splitlines():
    if line.startswith("INGEST_TOKEN="):
        token = line.split("=", 1)[1].strip()
        break

def get(path):
    req = urllib.request.Request(
        "http://localhost:8080" + path,
        headers={"Authorization": f"Bearer {token}"},
    )
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.loads(resp.read().decode("utf-8"))

snap_dir = root / ".tmp-refresh"
for item in get("/api/ingest/rentals"):
    snap_path = snap_dir / f"{item['id']}.json"
    current = get("/api/ingest/rentals/" + item["id"])
    cr = current["rental"]
    if not snap_path.exists():
        print(json.dumps({"address": cr["address"], "snapshot": "missing"}))
        continue
    snap = json.loads(snap_path.read_text(encoding="utf-8"))
    sr = snap["rental"]
    snap_metrics = {m["key"]: m.get("value") for m in snap.get("metrics", [])}
    cur_metrics = {m["key"]: m.get("value") for m in current.get("metrics", [])}
    metric_diffs = {k: {"before": snap_metrics.get(k), "after": cur_metrics.get(k)} for k in sorted(set(snap_metrics) | set(cur_metrics)) if snap_metrics.get(k) != cur_metrics.get(k)}
    snap_check = {c["key"]: (c.get("status"), c.get("source")) for c in snap.get("checklist", [])}
    cur_check = {c["key"]: (c.get("status"), c.get("source")) for c in current.get("checklist", [])}
    check_diffs = {k: {"before": snap_check.get(k), "after": cur_check.get(k)} for k in sorted(set(snap_check) | set(cur_check)) if snap_check.get(k) != cur_check.get(k)}
    print(json.dumps({
        "address": cr["address"],
        "notesChanged": (sr.get("notes") or "") != (cr.get("notes") or ""),
        "notesBefore": (sr.get("notes") or "")[:90],
        "notesAfter": (cr.get("notes") or "")[:90],
        "inspectionBefore": [sr.get("inspectionDate"), sr.get("inspectionStatus")],
        "inspectionAfter": [cr.get("inspectionDate"), cr.get("inspectionStatus")],
        "rankBefore": sr.get("rank"),
        "rankAfter": cr.get("rank"),
        "metricDiffs": metric_diffs,
        "checklistDiffs": check_diffs,
    }))
