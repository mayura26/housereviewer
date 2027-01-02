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

The viewing board can switch between cards and a matrix. On a wide screen, click a card to preview that apartment in the right-hand pane. Use Open on the card, or Open dossier in the preview, to go to the full dossier. The matrix lists each property as a row so pass, fail, and unknown checklist marks are easy to scan. Scan view shows rank, rent, layout, area, outdoor space, parking slots, score, the essential requirements, and amenities including pool, washing machine, dryer, and dishwasher. All checklist view shows every checklist item and the score. Click the Score header to sort highest first, then lowest first, then back to household rank order. Unscored properties stay last. Each checklist header has a small menu to keep any mix of Pass, Fail, and Unknown visible. Those column filters combine, and they stay in place when switching Scan and All checklist.

The board can filter by inspection status: All, No, Contacted, Booked, or Complete. That filter works with the search box on both cards and matrix.

Each apartment dossier groups inputs by viewing stage. Pre-viewing holds listing facts such as weekly rent, floor area, availability, lease duration, parking slots, and the hard requirements. Weekly rent is recorded as the listed amount. During viewing keeps the in-person cards for space and layout, light and outdoor space, property condition, and building practicalities. Closed-choice metrics record study space, wardrobe, kitchen space, storage, outdoor space, cleanliness, and NBN. Online research holds nearby amenities and neighbourhood checks. Inspection notes sit at the bottom, including inspection status of No, Contacted, Booked, or Complete.

The dossier also has a **Floor plan** card. When a listing or ingest payload includes a floor-plan image, it is stored on the rental. You can paste a floor-plan URL from the current or historical listing, set the scale from a measured wall, and place household furniture as scaled rectangles. The default pieces are the king bed with bedside tables, king bed alone, queen bed, both desks, and the bookcase. Extra pieces can be added with custom sizes.

When a listing is added or ingested, pool, washing machine, dryer, and dishwasher are filled from the listing text with the other facts. If the listing does not state them, they stay `UNKNOWN` until inspection. Process all still only scores.

The checklist also includes **Suitable location for parcels**. That item is checked at inspection.

If a listing is not suitable, open the dossier and use **Delete listing**. That removes the property and its inspection data from the board.

## Agent ingestion API

An external agent can create or update properties through the token-authenticated ingest API, including listing photos, floor plans, inspection times, and household rank. Hand the agent [`docs/INGEST_API.md`](docs/INGEST_API.md). The token is `INGEST_TOKEN` and must be sent as `Authorization: Bearer …`.

Rank 1 is the household's top choice. Ranking a property inserts it and shuffles the other ranks. Unranked properties stay unranked until a rank is set.
