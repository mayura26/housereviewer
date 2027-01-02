import json
import urllib.request
from http.cookiejar import CookieJar
from pathlib import Path

root = Path(r"d:\VSCode Projects\housereviwer")
password = ""
token = ""
for line in (root / ".env").read_text(encoding="utf-8").splitlines():
    if line.startswith("APP_PASSWORD="):
        password = line.split("=", 1)[1].strip()
    elif line.startswith("INGEST_TOKEN="):
        token = line.split("=", 1)[1].strip()

def ingest_get(path):
    req = urllib.request.Request(
        "http://localhost:8080" + path,
        headers={"Authorization": f"Bearer {token}"},
    )
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.loads(resp.read().decode("utf-8"))

summaries = ingest_get("/api/ingest/rentals")
by_addr = {}
for item in summaries:
    detail = ingest_get("/api/ingest/rentals/" + item["id"])
    by_addr[detail["rental"]["address"]] = detail

defries = by_addr["3C/14 Defries Avenue, Zetland, NSW 2017"]["rental"]
grand = by_addr["112/19 Grandstand Parade, Zetland, NSW 2017"]["rental"]
if defries.get("notes") != grand.get("notes"):
    raise SystemExit("Defries notes no longer match Grandstand; aborting restore")

snap = json.loads((root / ".tmp-refresh" / "533aa4434a0fa9a6133aa5cd54c11ab5.json").read_text(encoding="utf-8"))
notes = snap["rental"]["notes"]
if not notes.startswith("Ingested 2 Jan 2027 from the live realestate.com.au listing"):
    raise SystemExit("snapshot notes do not look like original Defries notes")

jar = CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
login_req = urllib.request.Request(
    "http://localhost:8080/api/login",
    data=json.dumps({"password": password}).encode("utf-8"),
    headers={"Content-Type": "application/json"},
    method="POST",
)
with opener.open(login_req, timeout=30) as resp:
    resp.read()

patch_req = urllib.request.Request(
    "http://localhost:8080/api/rentals/" + defries["id"],
    data=json.dumps({"notes": notes}).encode("utf-8"),
    headers={"Content-Type": "application/json"},
    method="PATCH",
)
with opener.open(patch_req, timeout=30) as resp:
    patched = json.loads(resp.read().decode("utf-8"))

after = ingest_get("/api/ingest/rentals/" + defries["id"])["rental"]
print(json.dumps({
    "restored": after.get("notes") == notes,
    "stillGrandstand": after.get("notes") == grand.get("notes"),
    "notesStart": (after.get("notes") or "")[:90],
    "rank": after.get("rank"),
    "inspectionStatus": after.get("inspectionStatus"),
    "floorPlanUrl": after.get("floorPlanUrl"),
    "placements": len((after.get("floorPlanLayout") or {}).get("placements") or []),
    "calibrationMetres": ((after.get("floorPlanLayout") or {}).get("calibration") or {}).get("metres"),
}, indent=2))
