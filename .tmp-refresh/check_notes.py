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

for item in get("/api/ingest/rentals"):
    r = get("/api/ingest/rentals/" + item["id"])["rental"]
    notes = r.get("notes") or ""
    print(json.dumps({
        "rank": r.get("rank"),
        "address": r["address"],
        "notesStart": notes[:140],
        "inspectionDate": r.get("inspectionDate"),
        "inspectionStatus": r.get("inspectionStatus"),
    }))
