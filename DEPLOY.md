# Deploying Civora for free

Three free services, one job each:

| Piece | Where | Why |
|---|---|---|
| Database | Neon | Render's free Postgres expires after 30 days; Neon's does not |
| API | Render (free web service) | Builds the `Dockerfile` in this repo |
| UI | Vercel (Hobby) | Built for Next.js. Hobby is for non-commercial use only |

Prices and limits change. Check each provider's pricing page before you rely on them.

## What you do by hand

Do these in order. The API must be running before the UI is built, because the UI
fetches the list of elections during its build.

### 1. Make a secret for revalidation
Run `openssl rand -hex 24` and keep the result. This is `REVALIDATE_SECRET`. It is
the same value in GitHub and in Vercel.

### 2. Neon (database)
1. Create a project. Choose the newest Postgres version offered. The CI tests use 18.
2. Copy the **direct** connection string, not the one marked "pooled". The importer
   uses a session-level lock, which a pooler can break. Keep `sslmode=require` on the end.
3. Do not paste it anywhere public.

### 3. GitHub (this repo)
Settings, Secrets and variables, Actions, New repository secret:
- `PRODUCTION_DB_CONN_STR`: the Neon direct connection string.
- `REVALIDATE_SECRET`: the value from step 1.
- `UI_URL`: add it after step 6 (for example `https://civora-ui.vercel.app`).

### 4. Load the data
Actions tab, "Deploy data", Run workflow. **Untick "Dry run"** the first time, because
a dry run needs the tables to exist and the first run creates them. After that, a dry run
is a safe way to check the sheets against production.
The last step refreshes the UI's cache, and skips itself with a message until
`UI_URL` is set.

### 5. Render (API)
1. New, Blueprint, pick this repo. It reads `render.yaml`.
2. When asked for `DB_CONN_STR`, paste the Neon direct connection string.
3. Wait for the deploy, then open `https://<your-service>.onrender.com/health`
   (it should answer ok) and `/api/v1/elections` (it should list 8 elections).

### 6. Vercel (UI)
1. Add New, Project, import the `ctizin-ui` repo.
2. Environment variables:
   - `API_URL`: `https://<your-service>.onrender.com` with no trailing slash.
   - `REVALIDATE_SECRET`: the value from step 1.
3. Deploy. Then add `UI_URL` in GitHub (step 3) and run "Deploy data" again
   without the dry run to check that the cache refresh works.

### 7. Keep the API awake (UptimeRobot)
Add a monitor of type HTTP(s) on `https://<your-service>.onrender.com/health` with the
5-minute interval. Render puts a free service to sleep after 15 idle minutes.
The check also alerts you if the API goes down.
Point it at `/health` only. That route does not touch the database, so Neon can
still sleep, which keeps you inside its free compute hours.

## After the first deploy
- **New data:** edit the sheets, push, then run "Deploy data" (dry run first if unsure).
- **API changes:** Render redeploys on every push to `main`.
- **UI changes:** Vercel redeploys on every push to `main`.
- **First visit after a quiet spell:** pages that ask the API on every visit
  (today's governor, search, the date lookup) wait up to 10 seconds, then show a
  "waking up" note. Cached pages are not affected.

## Not tested from my side
These were written without running them, so expect to adjust on the first deploy:
- The Docker image build. Docker is not installed on the machine where it was written,
  but the same binary builds statically for Linux and answers `/health`.
- `render.yaml` against Render's current blueprint format.
- Whether the migrations apply on the Postgres version Neon gives you.
- The "Deploy data" workflow. It can only be run from the Actions tab once it is on `main`.
