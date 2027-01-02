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

ids = [
    "dafea28345b476eb3a3d14687bf947f9",
    "17b5b2baa6be93feed522c7042b306b7",
    "43cef19d71d4d9f5e87faec892528788",
    "8febbac2673555bb08271ced81107ae9",
    "214d30326702cdb2a31628123dee90f4",
    "a24eadc9d1eb4a776e84b172a3acaa06",
    "533aa4434a0fa9a6133aa5cd54c11ab5",
]
out = []
for rid in ids:
    detail = get("/api/ingest/rentals/" + rid)
    r = detail["rental"]
    listing = json.loads(r.get("listingJson") or "{}")
    checklist = [
        {"key": c["key"], "status": c["status"], "source": c.get("source"), "note": c.get("note", "")}
        for c in detail.get("checklist", [])
    ]
    metrics = [
        {"key": m["key"], "value": m.get("value"), "source": m.get("source")}
        for m in detail.get("metrics", [])
    ]
    out.append({
        "id": r["id"],
        "address": r["address"],
        "floorPlanUrl": r.get("floorPlanUrl"),
        "floorArea": r.get("floorArea"),
        "furnished": r.get("furnished"),
        "hasStudy": r.get("hasStudy"),
        "inspectionTimes": r.get("inspectionTimes"),
        "listingNbn": listing.get("nbn"),
        "listingFloorPlan": listing.get("floorPlanUrl"),
        "checklist": checklist,
        "metrics": metrics,
    })

Path(r"d:\VSCode Projects\housereviwer\.tmp-refresh\dump_rest.json").write_text(json.dumps(out, indent=2), encoding="utf-8")
print("wrote", len(out))
