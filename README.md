# House Reviewer

Personal rental inspection app. Paste a realestate.com.au or domain.com.au listing, work through the viewing checklist, flag unmet requirements and missing information, score apartments from 0-100, and compare them in chat.

## Stack

- Vanilla JS web components
- Go HTTP server
- Turso Cloud SQLite
- OpenAI `gpt-5.4`

## Local run

```bash
cp .env.example .env
# set APP_PASSWORD, and Turso / OpenAI values when you have them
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
- `PORT` (Coolify usually injects this)

Health check: `/api/health`

## Listing ingest

Only realestate.com.au and domain.com.au URLs are accepted. If a site blocks the automated fetch, paste the listing text and the same extraction path continues.

Missing facts stay `UNKNOWN`. They are never treated as a pass or a fail.
