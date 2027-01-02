import json
import urllib.request
from pathlib import Path

root = Path(r"d:\VSCode Projects\housereviwer")
token = ""
for line in (root / ".env").read_text(encoding="utf-8").splitlines():
    if line.startswith("INGEST_TOKEN="):
        token = line.split("=", 1)[1].strip()
        break

wanted = {
    "https://www.realestate.com.au/property-apartment-nsw-rosebery-445566848",
    "https://www.realestate.com.au/property-apartment-nsw-zetland-445803924",
    "https://www.realestate.com.au/property-apartment-nsw-waterloo-445642048",
    "https://www.realestate.com.au/property-apartment-nsw-zetland-445432896",
}
payloads = json.loads((root / ".tmp-refresh" / "payloads.json").read_text(encoding="utf-8"))
results = []
for payload in payloads:
    if payload["url"] not in wanted:
        continue
    data = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(
        "http://localhost:8080/api/ingest/rentals",
        data=data,
        method="POST",
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
        },
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        body = json.loads(resp.read().decode("utf-8"))
        rental = body.get("detail", {}).get("rental", {})
        results.append({
            "address": rental.get("address"),
            "floorPlanUrl": rental.get("floorPlanUrl"),
            "rank": rental.get("rank"),
        })
print(json.dumps(results, indent=2))
