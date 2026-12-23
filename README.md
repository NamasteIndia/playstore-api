<div align="center">

<img src="https://play.rajkumaar.co.in/apple-touch-icon.png" alt="Play Store API" width="84" height="84" />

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
| `GET` | `/healthz` | `{"status":"ok"}`, for health checks |

**App support.** Play's "App support" section comes back as `website`, `supportEmail`, `privacyPolicy`, `developerAddress`, and the "About the developer" block as `developerLegalName`, `developerLegalEmail`, `developerLegalAddress`, `developerPhone`. Any of them is `""` when the listing does not show it.

`id` accepts `[A-Za-z0-9._-]{1,200}`. `gl` is an optional ISO country code — ratings are region-specific, so pass one (e.g. `&gl=IN`) when the default returns `0`.

Any response field works as `<field>` — `version`, `downloads`, `downloadsExact`, `rating`, `noOfUsersRated`, `lastUpdated`, `launchDate`, `developer`, `category`, and the rest of the 24.

**Versions as a phone sees them.** Many big apps ship several builds, so their Play page shows "Varies with device" instead of a number. Set `PLAY_DEVICE_EMAIL` and `PLAY_DEVICE_AAS_TOKEN` (a spare Google account) and every lookup asks Play's device API as a Pixel 8 on Android 14 (arm64) would. `version` then holds the exact version that phone gets, for every app, and `versionCode` its build code. If the device lookup fails, `version` falls back to the page's text and `versionCode` is left out.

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
| `API_KEY` | — | set it to turn on the rate limit: callers that send it as `X-API-Key` are not limited |
| `RATE_LIMIT_PER_MINUTE` | `30` | requests a minute per address without the key (only when `API_KEY` is set) |
| `DEFAULT_GL` | `US` | fallback country code |
| `GIN_MODE` | — | `release` in production |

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

**Never older than the page.** A staged rollout can serve the device an older build than the one the store page already lists. When the page shows a number and the device's is older, the page's number is kept (with no `versionCode`), so a site watching for updates never sees Play "go back". The device reports **Android 16** by default; set `PLAY_DEVICE_ANDROID=14` to switch back.

**Never steps back.** The API remembers the highest version it has reported for each app, across all countries, for 30 days. A later lookup that sees an older release can't lower the answer: for example a staged rollout, a timed-out device lookup, or a lagging page. Run one instance, or set `REDIS_URL`, so every instance shares that memory.

**Backup accounts in other countries.** Play's store country belongs to the account, so an account from India never sees apps banned there. Add backups as `PLAY_DEVICE_EMAIL_2` / `PLAY_DEVICE_AAS_TOKEN_2` (up to `_5`). They're asked only when the accounts before them find nothing or fail. To make a US account, create the Gmail account and open the Play Store with it while connected from the US (a VPN works), then get its token the same way.

A one-time `oauth2_4/...` sign-in token (the `oauth_token` cookie from Google's embedded sign-in page) works too: the API trades it for the lasting token on first use. It can't be traded twice, though, so after a restart it fails. Prefer the `aas_et/...` token. Spaces, line breaks or quotes pasted around either value are ignored.

## Develop

```bash
go run ./cmd/playstore-api
go test ./internal/...         # unit + security regression suites (also run on every pull request)
```

## Notes

- Unofficial — this reads public Play Store pages (and, when configured, Play's device API for every app's version); be gentle, the cache does the rest.
- `rating` / `noOfUsersRated` can be `0` for the default region; use `&gl=CC`.
- New package IDs trigger a live scrape on first request; subsequent hits are cached.

## License

[MIT](LICENSE) · Built by [Rajkumar](https://rajkumaar.co.in)
