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

rows = []
for item in get("/api/ingest/rentals"):
    detail = get("/api/ingest/rentals/" + item["id"])
    r = detail["rental"]
    listing = json.loads(r.get("listingJson") or "{}")
    metrics = {m["key"]: m.get("value") for m in detail.get("metrics", [])}
    rows.append({
        "rank": r.get("rank"),
        "address": r["address"],
        "floorPlan": r.get("floorPlanUrl") or "",
        "listingFloorPlan": listing.get("floorPlanUrl") or "",
        "nbnFact": listing.get("nbn") or "",
        "nbnMetric": metrics.get("nbn") or "",
        "floorArea": r.get("floorArea"),
        "inspections": r.get("inspectionTimes") or [],
        "notesPreserved": bool(r.get("notes")),
    })
print(json.dumps(rows, indent=2))
