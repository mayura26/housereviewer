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

ids = {
    "oriordan": "a24eadc9d1eb4a776e84b172a3acaa06",
    "defries": "533aa4434a0fa9a6133aa5cd54c11ab5",
    "grandstand": "43cef19d71d4d9f5e87faec892528788",
}
out = {}
for name, rid in ids.items():
    detail = get("/api/ingest/rentals/" + rid)
    r = detail["rental"]
    out[name] = {
        "notes": r.get("notes"),
        "inspectionDate": r.get("inspectionDate"),
        "inspectionStatus": r.get("inspectionStatus"),
        "weeklyRent": r.get("weeklyRent"),
        "floorArea": r.get("floorArea"),
        "metrics": {m["key"]: m.get("value") for m in detail.get("metrics", [])},
        "checklist": {c["key"]: [c.get("status"), c.get("source")] for c in detail.get("checklist", [])},
        "score": r.get("score"),
    }

# Also load snapshot metrics for oriordan/defries/grandstand
for name, rid in ids.items():
    snap = json.loads((root / ".tmp-refresh" / f"{rid}.json").read_text(encoding="utf-8"))
    out[name + "_snap"] = {
        "notesStart": (snap["rental"].get("notes") or "")[:120],
        "inspectionDate": snap["rental"].get("inspectionDate"),
        "inspectionStatus": snap["rental"].get("inspectionStatus"),
        "metrics": {m["key"]: m.get("value") for m in snap.get("metrics", [])},
        "checklistInspection": {c["key"]: [c.get("status"), c.get("source")] for c in snap.get("checklist", []) if c.get("source") == "inspection" and c.get("status") != "UNKNOWN"},
    }

print(json.dumps(out, indent=2))
