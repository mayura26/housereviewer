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

summaries = get("/api/ingest/rentals")
out = []
for item in summaries:
    detail = get("/api/ingest/rentals/" + item["id"])
    r = detail["rental"]
    listing = {}
    try:
        listing = json.loads(r.get("listingJson") or "{}")
    except Exception:
        listing = {}
    checklist = {c["key"]: {"status": c["status"], "note": c.get("note", "")} for c in detail.get("checklist", [])}
    metrics = {m["key"]: m.get("value") for m in detail.get("metrics", [])}
    out.append({
        "id": r["id"],
        "address": r["address"],
        "rank": r.get("rank"),
        "weeklyRent": r.get("weeklyRent"),
        "bedrooms": r.get("bedrooms"),
        "bathrooms": r.get("bathrooms"),
        "parking": r.get("parking"),
        "hasStudy": r.get("hasStudy"),
        "furnished": r.get("furnished"),
        "availability": r.get("availability"),
        "leaseDuration": r.get("leaseDuration"),
        "floorArea": r.get("floorArea"),
        "floorPlanUrl": r.get("floorPlanUrl"),
        "imageUrl": r.get("imageUrl"),
        "inspectionTimes": r.get("inspectionTimes"),
        "inspectionDate": r.get("inspectionDate"),
        "inspectionStatus": r.get("inspectionStatus"),
        "notesStart": (r.get("notes") or "")[:80],
        "listingFacts": {
            "hasBathtub": listing.get("hasBathtub"),
            "hasAirConditioning": listing.get("hasAirConditioning"),
            "hasSecureParking": listing.get("hasSecureParking"),
            "hasInternalLaundry": listing.get("hasInternalLaundry"),
            "hasBalcony": listing.get("hasBalcony"),
            "hasPool": listing.get("hasPool"),
            "hasWasher": listing.get("hasWasher"),
            "hasDryer": listing.get("hasDryer"),
            "hasDishwasher": listing.get("hasDishwasher"),
            "nbn": listing.get("nbn"),
            "floorPlanUrl": listing.get("floorPlanUrl"),
        },
        "checklist": {k: checklist.get(k) for k in [
            "bathtub", "air_conditioning", "study", "unfurnished", "internal_laundry",
            "secure_parking", "balcony", "pool", "washer", "dryer", "dishwasher"
        ] if k in checklist or True},
        "nbnMetric": metrics.get("nbn"),
        "floorAreaMetric": metrics.get("floor_area"),
    })

print(json.dumps(out, indent=2))
