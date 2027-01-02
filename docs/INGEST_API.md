# House Reviewer Ingestion API

This spec is for an agent that feeds rental properties into House Reviewer. Use HTTPS in production. Authenticate every ingest request with a bearer token. Do not use the browser session cookie.

Base URL: `https://YOUR_HOST`  
Local example: `http://localhost:8080`

## Authentication

Set `INGEST_TOKEN` on the server. The token must be at least 32 characters. Generate one with:

```bash
openssl rand -hex 32
```

Send the token only in the `Authorization` header:

```http
Authorization: Bearer YOUR_INGEST_TOKEN
```

Rules:

- Use HTTPS for any non-local host.
- Never put the token in the URL, query string, cookie, or request body.
- Do not send `token`, `access_token`, `ingest_token`, `api_key`, or `authorization` query parameters. Those requests are rejected.
- Keep payloads within the size limits below.
- If the token leaks, rotate `INGEST_TOKEN` on the server.

If `INGEST_TOKEN` is not configured, ingest routes return `503`.

Missing, malformed, or incorrect tokens return:

```json
{"error":"unauthorized"}
```

with HTTP `401`.

## Limits

- JSON body: 256 KiB
- `listingText`: 64 KiB
- `url`, `imageUrl`, and `floorPlanUrl`: 2 KiB
- `listingDescription` and `notes`: 4 KiB
- Other short text fields: 512 characters
- `features`: at most 40 items, 200 characters each
- `inspectionTimes`: at most 20 items, 128 characters each
- Authenticated requests are not rate limited, so an agent can batch quickly
- Repeated failed authentication is rate limited and returns `429`

POST and PATCH requests must use `Content-Type: application/json`. Unknown JSON fields are rejected.

## Allowed listing URLs

Only these hosts are accepted:

- `realestate.com.au` and its subdomains
- `domain.com.au` and its subdomains

The URL must be `http` or `https`, must not include credentials, and must use the default port.

## Household requirements

Use these when deciding what to extract. Do not invent missing facts.

- Maximum rent: `$1,200` per week, recorded as the listing weekly rent amount
- Unfurnished
- `3` bedrooms, or `2` bedrooms plus `1` study
- `2` bathrooms
- Bathtub
- Air conditioning

Also extract parking count and whether the listing mentions secure parking. Inspection records parking as `None`, `1`, or `2` slots.

Also extract these amenities when the listing states them. They are not hard requirements:

- Pool
- Washing machine
- Dryer
- Dishwasher

If a fact is not stated on the listing, omit it. Omitted facts stay `UNKNOWN`. Do not guess `false` or `0`. A hair dryer is not a clothes dryer. Laundry alone does not mean a washer or dryer is included.

## Endpoints

### `GET /api/ingest/health`

Token-protected ping.

```bash
curl -sS "$BASE_URL/api/ingest/health" \
  -H "Authorization: Bearer $INGEST_TOKEN"
```

Response `200`:

```json
{"ok":true}
```

### `GET /api/ingest/rentals`

List stored properties. Optional `url` query parameter looks up one listing URL.

```bash
curl -sS "$BASE_URL/api/ingest/rentals" \
  -H "Authorization: Bearer $INGEST_TOKEN"

curl -sS "$BASE_URL/api/ingest/rentals?url=https%3A%2F%2Fwww.realestate.com.au%2Fproperty-apartment-nsw-zetland-433597962" \
  -H "Authorization: Bearer $INGEST_TOKEN"
```

Response `200` is an array of compact property summaries. Raw listing HTML and extract text are omitted. If `url` is supplied and no match exists, the array is empty.

Ranked properties are listed first, in household rank order (`1` is the top choice). Unranked properties follow, newest update first.

Each summary includes `imageUrl`, `floorPlanUrl`, `floorPlanStored`, `inspectionTimes`, and `rank`:

```json
[
  {
    "id": "…",
    "url": "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
    "address": "930/20 Gadigal Ave, Zetland, NSW 2017",
    "weeklyRent": 1150,
    "imageUrl": "https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
    "floorPlanUrl": "https://i2.au.reastatic.net/800x600/floorplan-aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
    "floorPlanStored": false,
    "inspectionTimes": ["Sat 3 Jan 10:00 am - 10:15 am"],
    "rank": 1,
    "score": 82,
    "unmetCount": 0,
    "missingCount": 4
  }
]
```

`imageUrl` is the stored listing photo, or an empty string if none is stored. `floorPlanUrl` is the stored listing floor-plan image URL, or an empty string if none is stored. `floorPlanStored` is `true` when a copied floor-plan image is stored in the database. A property can have a stored copy even when `floorPlanUrl` is empty. `inspectionTimes` is the listing open-for-inspection schedule as an array. It is `[]` when no times are stored. `inspectionTimes` is not the household booked `inspectionDate`. `rank` is the household preference rank, or `null` when the property is unranked. Rank is separate from the 0-100 inspection `score`.

Call this before creating properties so you can skip or update listings that are already stored.

### `GET /api/ingest/rentals/{id}`

Read one property, including checklist, metrics, flags, score if present, listing photo, inspection times, and household rank.

`rental.imageUrl` is the stored listing photo URL, or an empty string if none is stored. `rental.floorPlanUrl` is the stored listing floor-plan image URL, or an empty string if none is stored. `rental.floorPlanStored` is `true` when a copied floor-plan image is stored in the database. Furniture placement stays in the app and is not written by this API. The ingest API still accepts listing image URLs only. Copied images are uploaded in the app. `rental.inspectionTimes` is the listing open-for-inspection schedule. It is an array and is empty when no times are stored. These times come from the listing. They are not the household booked inspection date in `rental.inspectionDate`. `rental.inspectionStatus` is `no`, `contacted`, `booked`, or `complete`. `rental.rank` is the household preference rank. `1` is the top choice. `null` means unranked. Rank is separate from the 0-100 inspection score.

The checklist includes amenity items `pool`, `washer`, `dryer`, and `dishwasher`. If the listing does not state those facts, the items stay `UNKNOWN`. The checklist also includes `parcel_location` (`Suitable location for parcels`). That item is verified at inspection and stays `UNKNOWN` until then.

Each metric includes `kind`, `section`, and, for closed answers, `options`. A blank metric value means unknown. Do not treat a blank closed answer as `No` or `Small`. Metric `section` is one of `Pre-viewing`, `Space and layout`, `Light and outdoor space`, `Property condition`, `Building and practicalities`, or `Online research`. Checklist `section` uses those same names.

Exact metrics:

- `weekly_rent`: number, AUD per week
- `floor_area`: number, square metres
- `availability`: date or listing availability text
- `lease_duration`: lease text as written

Closed metrics:

- `master_dims`, `second_dims`, `kitchen_space`, `outdoor_dims`: `Small`, `Medium`, or `Large`
- `study_dims`: `None`, `Small`, `Medium`, or `Standalone`
- `wardrobe`: `None`, `Small`, `Medium`, or `Large`
- `storage`: `None`, `Additional storage`, `Storage cage`, or `Both`
- `parking_slots`: `None`, `1`, or `2`
- `cleanliness`: `Bad`, `Medium`, or `Good`
- `nbn`: `None`, `Available`, or `Embedded`
- `orientation`: `North`, `East`, `South`, `West`, or `Mixed`

This API does not accept metric answers on create or update. Inspection metrics stay as recorded in the app. Ranking is allowed through `rank` on create, update, or `PATCH /api/ingest/rentals/{id}`.

```bash
curl -sS "$BASE_URL/api/ingest/rentals/RENTAL_ID" \
  -H "Authorization: Bearer $INGEST_TOKEN"
```

Unknown IDs return `404` with `{"error":"rental not found"}`.

### `POST /api/ingest/rentals`

Create a property, or update the existing property with the same listing URL.

Send structured facts when you already have them. Also send `listingText` when you have the page text. If you send structured facts, the server stores them without GPT extraction. If you also send `listingText`, `imageUrl`, or `floorPlanUrl`, the server does not fetch the listing page. If you send only `url`, the server will try to fetch the listing. Listing sites often block automated fetches, so prefer structured facts plus `listingText`, `imageUrl`, `floorPlanUrl`, and `inspectionTimes`.

```bash
curl -sS "$BASE_URL/api/ingest/rentals" \
  -H "Authorization: Bearer $INGEST_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
    "address": "930/20 Gadigal Ave, Zetland, NSW 2017",
    "suburb": "Zetland",
    "weeklyRent": 1150,
    "bedrooms": 2,
    "bathrooms": 2,
    "parking": 1,
    "hasStudy": true,
    "furnished": false,
    "availability": "Available now",
    "leaseDuration": "12 months",
    "floorArea": 95,
    "hasBathtub": true,
    "hasAirConditioning": true,
    "hasSecureParking": true,
    "hasInternalLaundry": true,
    "hasBalcony": true,
    "hasPool": true,
    "hasWasher": true,
    "hasDryer": false,
    "hasDishwasher": true,
    "nbn": "nbn FTTB",
    "listingTitle": "2 bedder + study with car space",
    "listingDescription": "Unfurnished apartment with study, bathtub, air conditioning, secure parking, pool, washing machine and dishwasher.",
    "features": ["Study", "Built-in wardrobes"],
    "imageUrl": "https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
    "floorPlanUrl": "https://i2.au.reastatic.net/800x600/floorplan-aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
    "inspectionTimes": ["Sat 3 Jan 10:00 am - 10:15 am"],
    "rank": 1,
    "listingText": "930/20 Gadigal Ave, Zetland, NSW 2017\n$1,150 per week\nAvailable now\n2 bedder+Study\n2 bathrooms\nensuite with bath\nAir conditioning\nSecure parking\nUnfurnished\nWashing machine\nDishwasher\nNo dryer\nBuilding pool"
  }'
```

Update the same listing later by posting the same `url` again. Omitted fields do not wipe stored values. Sending `rank: null` clears the household rank.

#### Request fields

| Field | Type | Notes |
| --- | --- | --- |
| `url` | string | Required. realestate.com.au or domain.com.au listing URL. |
| `listingText` | string | Optional listing page text. |
| `address` | string | Optional. |
| `suburb` | string | Optional. |
| `weeklyRent` | number | Optional. AUD per week. |
| `bedrooms` | number | Optional. |
| `bathrooms` | number | Optional. |
| `parking` | number | Optional. |
| `hasStudy` | boolean | Optional. |
| `furnished` | boolean | Optional. `true` means furnished. |
| `availability` | string | Optional. |
| `leaseDuration` | string | Optional. |
| `floorArea` | number | Optional. Square metres. |
| `hasBathtub` | boolean | Optional. |
| `hasAirConditioning` | boolean | Optional. |
| `hasSecureParking` | boolean | Optional. |
| `hasInternalLaundry` | boolean | Optional. |
| `hasBalcony` | boolean | Optional. Also use for courtyard or garden. |
| `hasPool` | boolean | Optional. Building, complex, or listing pool. |
| `hasWasher` | boolean | Optional. Washing machine. |
| `hasDryer` | boolean | Optional. Clothes dryer. A hair dryer is not a dryer. |
| `hasDishwasher` | boolean | Optional. |
| `nbn` | string | Optional. |
| `listingTitle` | string | Optional. |
| `listingDescription` | string | Optional. |
| `features` | string array | Optional. |
| `notes` | string | Optional household notes. |
| `inspectionDate` | string | Optional household booked inspection date. This is not the listing open-for-inspection schedule. |
| `imageUrl` | string | Optional HTTPS listing photo URL from a realestate.com.au or domain.com.au image host. |
| `floorPlanUrl` | string | Optional HTTPS floor-plan image URL from a realestate.com.au or domain.com.au image host. Use the current listing or a historical listing image. |
| `inspectionTimes` | string array | Optional listing open-for-inspection times as shown on the listing. This is not the household booked `inspectionDate`. |
| `rank` | integer or null | Optional household preference rank. `1` is the top choice. Omit to leave the stored rank unchanged. Send `null` to clear the rank. |

Structured values override facts extracted from `listingText` or a fetched page. Send `imageUrl`, `floorPlanUrl`, and `inspectionTimes` when you have them. If `listingText` is present, the server reads photo, floor plan, and inspection times from that text when they are not sent as fields. The server fetches the listing page only when `listingText`, `imageUrl`, and `floorPlanUrl` are all omitted.

Omitted or empty `imageUrl` on update does not wipe a stored photo. Omitted or empty `floorPlanUrl` on update does not wipe a stored floor plan or a stored copied image. Omitted or empty `inspectionTimes` on update does not wipe stored times. Send a new allowed `imageUrl` or `floorPlanUrl`, or a non-empty `inspectionTimes` array, to replace the stored values.

Allowed `imageUrl` and `floorPlanUrl` hosts:

- `reastatic.net` and its subdomains
- `domainstatic.com.au` and its subdomains
- `rimh2.domain.com.au`

The `imageUrl` and `floorPlanUrl` must be `https`, must not include credentials, and must use the default HTTPS port.

#### Household ranking

`rank` is the household preference order, not the inspection score. Properties start unranked (`null`). Ranks are unique positive integers with no gaps.

Setting a rank inserts that property and shuffles the others:

- Ranked `A=1`, `B=2`, `C=3`. Set unranked `D` to `2`. Result: `A=1`, `D=2`, `B=3`, `C=4`.
- Moving an already ranked property uses the same insert logic.
- Clearing a rank with `null` unranks that property and compacts the remaining ranks.
- A rank past the end is clamped to the last valid slot.
- A rank less than `1` returns `400`.

List endpoints return ranked properties first, in rank order.

#### Response

Create returns `201`. Update returns `200`.

```json
{
  "created": true,
  "detail": {
    "rental": {
      "id": "…",
      "url": "https://www.realestate.com.au/property-apartment-nsw-zetland-433597962",
      "address": "930/20 Gadigal Ave, Zetland, NSW 2017",
      "weeklyRent": 1150,
      "bedrooms": 2,
      "bathrooms": 2,
      "scrapeStatus": "agent",
      "unmetCount": 0,
      "missingCount": 12,
      "imageUrl": "https://i2.au.reastatic.net/800x600/aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
      "floorPlanUrl": "https://i2.au.reastatic.net/800x600/floorplan-aeefa7591d60360d09d0638c596816e62f8cf5359f43fa4bb2b44bccd64ac7db/image.jpg",
      "inspectionTimes": ["Sat 3 Jan 10:00 am - 10:15 am"],
      "rank": 1
    },
    "checklist": [],
    "metrics": [],
    "flags": [],
    "score": null
  }
}
```

`created` is `true` for a new property and `false` when an existing URL was updated.

The rental object includes `imageUrl`, `floorPlanUrl`, `floorPlanStored`, `inspectionTimes`, and `rank`. `inspectionTimes` is always an array. `rank` is `null` when the property is unranked.

Inspection answers already recorded in the app are preserved, including closed metric choices. This API can set household rank. It does not score properties, delete them, change inspection checklist answers, or write inspection metrics.

### `PATCH /api/ingest/rentals/{id}`

Set or clear the household rank of an existing property without re-posting the listing URL.

```bash
curl -sS -X PATCH "$BASE_URL/api/ingest/rentals/RENTAL_ID" \
  -H "Authorization: Bearer $INGEST_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"rank":1}'
```

Send `{"rank":1}` to insert that property at rank 1 and shuffle the others down. Send `{"rank":null}` to clear the rank. `rank` is required.

Response `200` is the same sanitized property detail as `GET /api/ingest/rentals/{id}`, including `imageUrl`, `floorPlanUrl`, `floorPlanStored`, `inspectionTimes`, and `rank`.

Unknown IDs return `404` with `{"error":"rental not found"}`.

If a URL-only fetch is blocked, the property is still saved with `scrapeStatus` of `blocked`. Retry with `listingText` and structured facts.

## Error shapes

All errors are JSON:

```json
{"error":"message"}
```

| Status | Meaning |
| --- | --- |
| `400` | Invalid JSON, unknown fields, disallowed URL, invalid `imageUrl` or `floorPlanUrl`, invalid `rank`, or a value outside allowed limits |
| `401` | Missing or invalid bearer token |
| `404` | Property ID not found |
| `429` | Rate limit exceeded |
| `503` | Ingest API is not configured |

Internal extraction or database failures return `500` with `{"error":"request failed"}`.

## Agent workflow

1. `GET /api/ingest/rentals` and note listing URLs already stored.
2. Open each new realestate.com.au or domain.com.au listing.
3. Extract only facts that are actually stated, including a listing photo URL, a floor-plan image URL from the listing or its historical section, inspection times, and amenities such as pool, washing machine, dryer, and dishwasher when they are shown.
4. `POST /api/ingest/rentals` with `url`, structured facts, `listingText`, `imageUrl`, `floorPlanUrl`, and `inspectionTimes` when available. That payload is stored without GPT extraction or a live page fetch.
5. If a listing URL is already stored, post again to the same endpoint to update it. Send `hasPool`, `hasWasher`, `hasDryer`, and `hasDishwasher` when the listing states them. Do not send `parcel_location`; that checklist item is recorded in the app at inspection.
6. Leave unknown fields out of the JSON.
7. After a property exists, set household preference with `rank` on create or update, or with `PATCH /api/ingest/rentals/{id}`. Rank 1 is the top choice. Ranking a property shuffles the others.
