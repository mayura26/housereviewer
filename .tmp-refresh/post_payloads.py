import json
import os
import urllib.request
from pathlib import Path

root = Path(r"d:\VSCode Projects\housereviwer")
token = ""
for line in (root / ".env").read_text(encoding="utf-8").splitlines():
    if line.startswith("INGEST_TOKEN="):
        token = line.split("=", 1)[1].strip()
        break
if not token:
    raise SystemExit("missing ingest token")

payloads = json.loads((root / ".tmp-refresh" / "payloads.json").read_text(encoding="utf-8"))
results = []
for payload in payloads:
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
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            body = json.loads(resp.read().decode("utf-8"))
            rental = body.get("detail", {}).get("rental", {})
            results.append({
                "ok": True,
                "status": resp.status,
                "created": body.get("created"),
                "address": rental.get("address"),
                "availability": rental.get("availability"),
                "floorPlanUrl": rental.get("floorPlanUrl"),
                "inspectionTimes": rental.get("inspectionTimes"),
                "weeklyRent": rental.get("weeklyRent"),
                "rank": rental.get("rank"),
            })
    except Exception as exc:
        err_body = ""
        if hasattr(exc, "read"):
            err_body = exc.read().decode("utf-8", errors="replace")
        results.append({
            "ok": False,
            "url": payload.get("url"),
            "error": str(exc),
            "body": err_body,
        })

print(json.dumps(results, indent=2))
