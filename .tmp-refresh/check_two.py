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

for rid in ["a24eadc9d1eb4a776e84b172a3acaa06", "533aa4434a0fa9a6133aa5cd54c11ab5", "43cef19d71d4d9f5e87faec892528788"]:
    r = get("/api/ingest/rentals/" + rid)["rental"]
    listing = json.loads(r.get("listingJson") or "{}")
    print(json.dumps({
        "address": r["address"],
        "updatedAt": r.get("updatedAt"),
        "floorPlanUrl": r.get("floorPlanUrl"),
        "listingFloorPlan": listing.get("floorPlanUrl"),
        "layout": r.get("floorPlanLayout"),
    }, indent=2))
