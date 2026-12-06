<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/logo-dark.svg">
    <img src="docs/logo/logo-light.svg" alt="ProofPost" height="48">
  </picture>
</h1>

Collect testimonials from your customers and show them on your website. Send a link, the customer writes a few words or records a short video on their phone, you approve it, and it appears on your site through a small embed.

Self-hosted, one binary, MIT licensed. Go backend, Nuxt dashboard, vanilla JS widget.

![Wall of love widget](docs/wall.png)

<p>
  <img src="docs/collect.png" alt="Collection page on a phone" width="260">
  <img src="docs/inbox.png" alt="Moderation inbox" width="560">
</p>

## Why

I looked at what people say about the hosted testimonial tools (Testimonial.to, Senja and others) on Reddit, review sites and indie hacker forums. The same complaints kept coming up, so ProofPost starts there.

| What people complain about | What ProofPost does |
|---|---|
| Prices climb quickly, and custom domains, branding removal and some widget types sit behind higher plans | Free and self-hosted. Your domain, your colors, every layout. |
| Limits on videos or projects | The only limit is your disk. |
| Tools that import or scrape reviews from Google and Facebook, which breaks those platforms' terms and shows words people never agreed to share | Collection only. Every testimonial comes from the customer through your page, with the exact consent sentence they agreed to stored alongside it. CSV imports need a consent column, and only rows marked yes come in. |
| Too much setup for a simple ask | Send a link. The customer is done in about a minute. Approve, and it is live. |
| Widgets that slow pages down or clash with the site's CSS | One small script, loaded lazily, rendered in a shadow root so styles cannot leak either way. |

## Features

**Collecting**

- Mobile-first collection page with star rating, text, and in-browser video recording (MediaRecorder; MP4 on Safari, WebM elsewhere), with file upload as a fallback
- Request links per job type, e.g. "How did the water heater replacement go?", with opens and replies counted
- QR codes and ready-to-paste email text for each link
- Consent checkbox required; the sentence the customer agreed to is saved with their testimonial
- Honeypot field and per-address rate limit on the public form, without storing IP addresses

**Moderating**

- Inbox with New, Approved and Hidden, search, tags and keyboard shortcuts
- Approve once, choose which widgets show it, feature the best ones
- Videos are converted to H.264 MP4 with a poster frame in the background (ffmpeg), so they play everywhere and start quickly
- CSV import with a preview of what will come in and why rows were skipped

**Showing**

- Three layouts: wall (masonry), carousel and single card
- The wall balances columns so there are no gaps: cards go into the shortest column and then grow to share the leftover height, so every column ends on the same line
- Live widget builder with colors, highlight cards, corner radius, fonts, average rating and stars
- Embed with two lines of HTML, or use the standalone page in an iframe
- The public feed never includes emails, IP hashes, hidden or pending testimonials

## Quick start

With Docker:

```bash
git clone https://github.com/primodevstudio/proofpost.git
cd proofpost
docker compose up -d
```

Open http://localhost:8080 and create your account.

From source (Go 1.26+, Node 20+, ffmpeg recommended):

```bash
make demo
```

That builds everything, loads a demo business and starts the server. Log in at http://localhost:8080 with `demo@example.com` / `proofpost-demo`.

## Embedding

Copy the snippet from the Widgets page:

```html
<div data-proofpost="WIDGET_TOKEN"></div>
<script src="https://reviews.example.com/embed.js" async></script>
```

New approvals show up without changing the snippet. For site builders that only allow iframes, use `https://reviews.example.com/w/WIDGET_TOKEN`.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `PROOFPOST_ADDR` | `:8080` | Listen address |
| `PROOFPOST_DATA` | `./data` | Folder for the SQLite database, videos and a random secret |
| `PROOFPOST_PUBLIC_URL` | | Public base URL. Used in widget media links and to mark the session cookie secure. |
| `PROOFPOST_TRUST_PROXY` | | Set to `1` behind a reverse proxy so the real client address is used for rate limiting |
| `PROOFPOST_MAX_VIDEO_MB` | `100` | Largest video upload |
| `PROOFPOST_PASSWORD` | | Lets `proofpost user add` and `user password` run without the prompt |
| `PROOFPOST_DEMO` | | `1` for a public demo, see below |
| `PORT` | | Used as the port when `PROOFPOST_ADDR` is not set, as on Railway |

All of them are in `.env.example`. Docker Compose picks up a `.env` file next to `compose.yaml`.

Accounts are managed from the command line:

```bash
proofpost user add --email you@example.com --name "Your Name"
proofpost user password --email you@example.com
```

Back up by copying the data folder.

## Deploying on Railway

The service builds from the `Dockerfile`; set the health check path to `/healthz`.

1. New service from this repo.
2. Add a volume mounted at `/data`, and set `RAILWAY_RUN_UID=0` (Railway volumes are owned by root and the image runs as an unprivileged user).
3. Set `PROOFPOST_PUBLIC_URL` to the service's URL and `PROOFPOST_TRUST_PROXY=1`.
4. Open the URL and create the first account.

For a public demo, set `PROOFPOST_DEMO=1` instead of creating an account. The data folder is wiped and the demo business is loaded on every start, the login page fills in the demo account, video uploads are turned off (everyone shares one login), and the process restarts itself at 03:00 UTC to start fresh.

## How it fits together

```
cmd/proofpost        CLI: serve, user, demo
internal/store       SQLite (pure Go driver, no CGO): spaces, requests, testimonials, widgets
internal/server      dashboard API, public form, widget feed, media with range requests, video worker
internal/media       upload sniffing, ffmpeg transcode and poster frames
internal/csvimport   CSV parsing with consent checks
widget/embed.js      the embed, served at /embed.js
dashboard/           Nuxt app built into web/dist and embedded in the binary
```

Uploads are checked by their content, not their file name or claimed type. Video files get random names and are served with `nosniff`. Dashboard sessions use an HttpOnly, SameSite=Lax cookie, and writes from other origins are refused.

## Development

```bash
go run ./cmd/proofpost serve        # API on :8080
cd dashboard && npm install && npm run dev
make test
```

## Roadmap

- Resumable video uploads for slow connections
- S3-compatible storage as an alternative to the local folder
- Postgres as an alternative to SQLite
- Sending request emails directly over SMTP
- Video transcripts

## Licence

MIT. See [LICENSE](LICENSE).
