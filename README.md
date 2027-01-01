# House Reviewer

Personal rental inspection app. Paste a realestate.com.au or domain.com.au listing, work through the viewing checklist, flag unmet requirements and missing information, score apartments from 0-100, rank them by household preference, scan every property in a board matrix, and compare them in chat.

## Stack

- Vanilla JS web components
- Go HTTP server
- Turso Cloud SQLite
- OpenAI `gpt-5.4`

## Local run

```bash
cp .env.example .env
# set APP_PASSWORD, INGEST_TOKEN, and Turso / OpenAI values when you have them
./run.sh
```

`run.sh` builds the binary and starts the server. If `.env` is missing, it copies `.env.example` first.

If Turso credentials are empty, the app uses a local SQLite file at `data/housereviwer.db`.

Open http://localhost:8080 and sign in with `APP_PASSWORD`.

## Coolify

Build from the included `Dockerfile`. Set:

- `APP_PASSWORD`
- `SESSION_SECRET`
- `OPENAI_API_KEY`
- `TURSO_DATABASE_URL`
- `TURSO_AUTH_TOKEN`
- `INGEST_TOKEN` (at least 32 characters; generate with `openssl rand -hex 32`)
- `PORT` (Coolify usually injects this)

Serve the app over HTTPS in production. Keep `INGEST_TOKEN` out of git and rotate it if it leaks.

Health check: `/api/health`

## Listing ingest

Only realestate.com.au and domain.com.au URLs are accepted. If a site blocks the automated fetch, paste the listing text and the same extraction path continues.

Missing facts stay `UNKNOWN`. They are never treated as a pass or a fail.

The viewing board can switch between cards and a matrix. The matrix lists each property as a row so pass, fail, and unknown checklist marks are easy to scan. Scan view shows rank, rent, layout, area, outdoor space, score, the essential requirements, and amenities including pool, washing machine, dryer, and dishwasher. All checklist view shows every checklist item.

Fill amenities reads stored listing text and updates only pool, washing machine, dryer, and dishwasher. It does not re-extract rent, layout, or other checklist answers. Inspection answers for those amenity items are kept. Process all still only scores.

The checklist also includes **Suitable location for parcels**. That item is checked at inspection.

## Agent ingestion API

An external agent can create or update properties through the token-authenticated ingest API, including listing photos, inspection times, and household rank. Hand the agent [`docs/INGEST_API.md`](docs/INGEST_API.md). The token is `INGEST_TOKEN` and must be sent as `Authorization: Bearer …`.

Rank 1 is the household's top choice. Ranking a property inserts it and shuffles the other ranks. Unranked properties stay unranked until a rank is set.
