<div align="center">

<img src="internal/api/static/apple-touch-icon.png" alt="Play Store API" width="84" height="84" />

# Play Store API

**Every app on Play. One GET request.**

Real-time Google Play metadata — versions, installs, ratings, screenshots — as clean JSON.
No key. No signup. Open source.

[**Try it live → play.rajkumaar.co.in**](https://play.rajkumaar.co.in)

[![build image](https://github.com/rajkumaar23/playstore-api/actions/workflows/build.yaml/badge.svg)](https://github.com/rajkumaar23/playstore-api/actions/workflows/build.yaml)
[![nightly test](https://github.com/rajkumaar23/playstore-api/actions/workflows/test.yaml/badge.svg)](https://github.com/rajkumaar23/playstore-api/actions/workflows/test.yaml)
[![License: MIT](https://img.shields.io/badge/license-MIT-2ee584)](LICENSE)
![Go](https://img.shields.io/badge/go-1.26-00add8?logo=go&logoColor=white)
![Docker](https://img.shields.io/badge/docker-ghcr.io-2496ed?logo=docker&logoColor=white)
<br>
![Requests / 24h](https://img.shields.io/endpoint?style=flat&color=success&url=https://play.rajkumaar.co.in/stats/badge/requests24h)
![2xx share](https://img.shields.io/endpoint?style=flat&color=success&url=https://play.rajkumaar.co.in/stats/badge/successRatePct)
![Cache hit](https://img.shields.io/endpoint?style=flat&color=blue&url=https://play.rajkumaar.co.in/stats/badge/cacheHitRatePct)
![Uptime](https://img.shields.io/endpoint?style=flat&color=success&url=https://play.rajkumaar.co.in/stats/badge/upPct)

<a href="https://play.rajkumaar.co.in">
  <img src="docs/assets/playstore-api-hero.png" alt="Play Store API playground showing a live DoorDash request, public stats, and the app response preview" width="1000" />
</a>

</div>

---

## Show me

```bash
curl "https://play.rajkumaar.co.in/json?id=com.dd.doordash"
```

```json
{
  "packageID": "com.dd.doordash",
  "name": "DoorDash: Food, Grocery, More",
  "version": "15.299.7",
  "downloads": "50,000,000+",
  "downloadsExact": 91787576,
  "lastUpdated": "Nov 3, 2026",
  "launchDate": "Mar 26, 2015",
  "developer": "DoorDash",
  "category": "Food & Drink",
  "rating": "4.7",
  "noOfUsersRated": "6,303,190",
  "logo": "https://play-lh.googleusercontent.com/…",
  "banner": "https://play-lh.googleusercontent.com/…",
  "screenshots": ["https://play-lh.googleusercontent.com/…", "…"],
  "website": "https://www.doordash.com/",
  "privacyPolicy": "https://www.doordash.com/privacy/",
  "supportEmail": "support@doordash.com",
  "developerAddress": "…",
  "developerLegalName": "…",
  "developerLegalEmail": "…",
  "developerLegalAddress": "…",
  "developerPhone": "…",
  "latestUpdateMessage": "…",
  "description": "Delivery anywhere you are. …"
}
```

All **24 fields**, in one object, scraped on demand and cached. The [playground](https://play.rajkumaar.co.in) runs these requests live in your browser — no curl required.

## Endpoints

| Method | Path | Returns |
|---|---|---|
| `GET` | `/json?id=<pkg>[&gl=CC]` | the full object above |
| `GET` | `/<field>?id=<pkg>[&gl=CC]` | one field, [shields.io](https://shields.io) badge format |
| `GET` | `/apks?id=<pkg>` | download links for a free app's original APKs, arm64 and armv7; off by default, needs the API key ([details](#original-apks)) |
| `GET` | `/healthz` | `{"status":"ok"}`, for health checks |
| `GET` | `/stats` | fixed public aggregates (24h requests, success rate, cache-hit rate, p95 latency, scrape uptime); `503` until populated |
| `GET` | `/stats/badge/<metric>` | [shields.io endpoint](https://shields.io/badges/endpoint-badge) JSON for `requests24h`, `requestsPerSec`, `successRatePct`, `cacheHitRatePct`, `p95LatencyMs`, `upPct` |

`POST /stats` is the small ingest endpoint used by a LAN-side publisher; it accepts a fixed
JSON schema and requires `Authorization: Bearer <token>` matching `STATS_TOKEN_HASH`.


**App support.** Play's "App support" section comes back as `website`, `supportEmail`, `privacyPolicy`, `developerAddress`, and the "About the developer" block as `developerLegalName`, `developerLegalEmail`, `developerLegalAddress`, `developerPhone`. Any of them is `""` when the listing does not show it.

`id` accepts `[A-Za-z0-9._-]{1,200}`. `gl` is an optional ISO country code — ratings are region-specific, so pass one (e.g. `&gl=IN`) when the default returns `0`.

Any response field works as `<field>` — `version`, `downloads`, `downloadsExact`, `rating`, `noOfUsersRated`, `lastUpdated`, `launchDate`, `developer`, `category`, and the rest of the 24.

**Lookup order.** 1) The store page, **global**: no country unless you pass `gl` (or set `DEFAULT_GL`). 2) Only if that page shows no version number ("Varies with device") or can't be read at all, Play's device API with `PLAY_DEVICE_EMAIL` / `PLAY_DEVICE_AAS_TOKEN` (a spare Google account), looked up by package name as a Pixel 8 on Android 16 would. `version` then holds the exact version that phone gets and `versionCode` its build code; for an app whose page couldn't be read, only `name`, `developer`, `version` and `versionCode` are filled in.

## Badges in your README

```markdown
![Downloads](https://img.shields.io/endpoint?color=success&url=https://play.rajkumaar.co.in/downloads?id=com.dd.doordash)
![Version](https://img.shields.io/endpoint?color=blue&url=https://play.rajkumaar.co.in/version?id=com.dd.doordash)
![Rating](https://img.shields.io/endpoint?color=orange&url=https://play.rajkumaar.co.in/rating?id=com.dd.doordash)
```

![Downloads](https://img.shields.io/endpoint?color=success&url=https://play.rajkumaar.co.in/downloads?id=com.dd.doordash)
![Version](https://img.shields.io/endpoint?color=blue&url=https://play.rajkumaar.co.in/version?id=com.dd.doordash)
![Rating](https://img.shields.io/endpoint?color=orange&url=https://play.rajkumaar.co.in/rating?id=com.dd.doordash)

These badges are being served by this very API as you read this. Add `&style=for-the-badge&color=…` for styling — see [shields.io](https://shields.io).

## Self-host it

```bash
git clone https://github.com/rajkumaar23/playstore-api && cd playstore-api
docker compose up -d          # API on :5003, Redis, Prometheus on :5004
```

Or run the image on its own (in-memory cache) or against your own Redis:

```bash
docker run -d -p 8000:8000 ghcr.io/namasteindia/playstore-api:main
docker run -d -p 8000:8000 -e REDIS_ADDRESS=your-redis:6379 ghcr.io/namasteindia/playstore-api:main
```

| Env | Default | Meaning |
|---|---|---|
| `SERVER_PORT` | `$PORT`, else `5003` | HTTP port (the image sets `PORT=8000`) |
| `PORT` | `8000` in the image | HTTP port when `SERVER_PORT` is unset (what Koyeb injects) |
| `METRICS_PORT` | `5004` (`off` in the image) | Prometheus `/metrics`; `off` disables it |
| `REDIS_ADDRESS` | — | `host:port` of your Redis; empty means an in-memory cache |
| `REDIS_URL` | — | `redis://` or `rediss://` URL (e.g. Upstash); wins over `REDIS_ADDRESS` |
| `CACHE_TTL` | `6h` | how long responses are cached. Every miss is a live lookup at Google, so a much shorter time with many apps risks blocks on the server or the device account |
| `NEGATIVE_CACHE_TTL` | `15m` | how long failed keys stay negative-cached |
| `API_KEY` | — | callers that send it as `X-API-Key` skip the per-IP limit; setting it also turns the rate limit on |
| `DEFAULT_GL` | global | country used when a request has no `gl`; empty or `GLOBAL` asks the store page with no country |
| `GIN_MODE` | — | `release` in production |
| `RATE_LIMIT_ENABLED` | on when `API_KEY` is set | `true` / `false` overrides |
| `RATE_LIMIT_GLOBAL_RPS` | `12` | uncached requests/sec across all clients |
| `RATE_LIMIT_GLOBAL_BURST` | `20` | global burst allowance |
| `RATE_LIMIT_IP_RPS` | `1` | requests/sec per client IP |
| `RATE_LIMIT_IP_BURST` | `5` | per-IP burst allowance |
| `STATS_TOKEN_HASH` | — | SHA-256 hex of the bearer token accepted by `POST /stats`; empty disables ingest |

**Rate limits:** cached responses cost microseconds and are bounded per IP only (1 req/s,
burst 5). Uncached requests — the ones that buy a live upstream scrape — additionally spend
from a shared global budget of 12/sec across all clients. Over either limit you get `429`
(the per-IP one carries `Retry-After`). Static assets (landing page, icons) are exempt.
Tune or disable them with the env vars above.

**Public stats snapshot:** stored in Redis under `playstore:stats:v1` with **no TTL**, so run
Redis with `maxmemory-policy volatile-lru` (cache entries all carry TTLs) to keep the snapshot
out of eviction candidates.

## Deploy on Koyeb

[![Deploy to Koyeb](https://www.koyeb.com/static/images/deploy/button.svg)](https://app.koyeb.com/deploy?type=git&repository=github.com/NamasteIndia/playstore-api&branch=main&builder=dockerfile&name=playstore-api&ports=8000;http;/&env[CACHE_TTL]=6h&env[DEFAULT_GL]=US)

Or by hand: **Create Web Service → GitHub → `NamasteIndia/playstore-api`, branch `main`, builder Dockerfile**, then:

1. **Ports:** `8000`, HTTP, public path `/`.
2. **Health check:** HTTP, port `8000`, path `/healthz`.
3. **Environment:** nothing is required. Optional: `CACHE_TTL`, `DEFAULT_GL`, `API_KEY` as a secret (**give your own site the same key first**, or it gets limited too), and `REDIS_URL` as a Koyeb **secret** if you want a cache that survives restarts or is shared across instances. Never put the Redis password in the repo.
4. **Optional, exact versions:** add `PLAY_DEVICE_EMAIL` and `PLAY_DEVICE_AAS_TOKEN` as Koyeb **secrets** (see below).
5. Deploy. The API answers at `https://<app>-<org>.koyeb.app/json?id=com.whatsapp`.

One instance with the in-memory cache is enough for a single site; add `REDIS_URL` before scaling to more than one instance.

### Getting the device-API token

Use a spare Google account made for this, never your main one: Play can rate-limit or ban an account that looks automated.

1. On an Android phone, install the [Authenticator](https://github.com/whyorean/Authenticator) app, sign in with the spare account, and copy the token it shows. It starts with `aas_et/`.
2. In Koyeb, add two secrets: `PLAY_DEVICE_EMAIL` (the account's address) and `PLAY_DEVICE_AAS_TOKEN` (the token). Then redeploy.
3. The log says `play device versions: on`. Request an app whose page says "Varies with device" and check that `version` is a number and `versionCode` is present. Cached answers refresh after `CACHE_TTL`.

The token lasts until you change the account's password or sign it out under Google Account → Security → Your devices.

**Device settings.** The device reports **Android 16** by default; set `PLAY_DEVICE_ANDROID=14` to switch back.

**Never steps back.** The API remembers the highest version it has reported for each app, across all countries, for 30 days. A later lookup that sees an older release can't lower the answer: for example a staged rollout, a timed-out device lookup, or a lagging page. Run one instance, or set `REDIS_URL`, so every instance shares that memory.

**Backup accounts in other countries.** Play's store country belongs to the account, so an account from India never sees apps banned there. Add backups as `PLAY_DEVICE_EMAIL_2` / `PLAY_DEVICE_AAS_TOKEN_2` (up to `_5`). They're asked only when the accounts before them find nothing or fail. To make a US account, create the Gmail account and open the Play Store with it while connected from the US (a VPN works), then get its token the same way.

A one-time `oauth2_4/...` sign-in token (the `oauth_token` cookie from Google's embedded sign-in page) works too: the API trades it for the lasting token on first use. It can't be traded twice, though, so after a restart it fails. Prefer the `aas_et/...` token. Spaces, line breaks or quotes pasted around either value are ignored.

### Original APKs

`GET /apks?id=com.whatsapp` (header `X-API-Key: <API_KEY>`) signs in to Play as an arm64 phone and as an armv7 phone and returns, for each, the version and the download links of every APK part, with sizes and checksums. The files are the developer's own, unchanged. The Telegram bot uses it to send them to you.

- **Off by default.** It needs `API_KEY`, `PLAY_DOWNLOAD_EMAIL` and `PLAY_DOWNLOAD_AAS_TOKEN` (get the token as above).
- **Use a third spare account.** Downloading this way is against Google Play's terms and can get the account banned. The `PLAY_DEVICE_*` accounts are never used for it, so version checks survive a ban.
- **At most 10 apps in 24 hours**, to keep that account unremarkable. `PLAY_DOWNLOAD_DAILY_LIMIT` changes it.
- **Free apps only.** An app with a price is refused before anything is requested, so it can't cost money.
- **No file passes through this server.** It answers a few KB of JSON; the caller downloads from Google. Links expire, so use them right away. Nothing is cached.

```json
{"packageID": "com.whatsapp", "name": "WhatsApp Messenger", "builds": [
  {"arch": "arm64-v8a", "version": "2.26.1.1", "versionCode": 262601001, "files": [
    {"name": "base", "url": "https://play.googleapis.com/…", "size": 61234567, "sha256": "<hex>"}]}]}
```

An architecture Play has no build for is left out of `builds` and explained under `missing`.

## Develop

```bash
go run ./cmd/playstore-api
go test ./internal/...         # unit + security regression suites (also run on every pull request)
```

## Notes

- Unofficial — this reads public Play Store pages (and, when configured, Play's device API for every app's version); be gentle, the cache does the rest.
- `rating` / `noOfUsersRated` can be `0` for the default region; use `&gl=CC`.
- Country codes are normalized to uppercase, so `&gl=us` and `&gl=US` share one cache entry.
- New package IDs trigger a live scrape on first request; subsequent hits are cached.
- `cacheHitRatePct` counts package-data cache lookups only: negative-cache probes bypass the hit/miss counters, so retries of failed packages do not distort the rate.

## License

[MIT](LICENSE) · Built by [Rajkumar](https://rajkumaar.co.in)
