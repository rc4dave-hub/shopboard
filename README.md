# Shopboard

Shopboard is a small kanban app for a machine shop. It tracks boards, lists, and cards: who a job is assigned to, when it is due, what is left on the checklist, and the drawings or photos that go with it. It is meant to be hosted by you, on one machine, with no separate database to look after.

Everything persistent lives in one folder: a SQLite database and the attachment files.

## Run it on TrueNAS SCALE

These steps match Apps → Discover Apps → **Custom App** → **Install via YAML** on TrueNAS SCALE 24.10 (Electric Eel) and 25.04 / 25.10. The screen is sometimes labeled only “Install via YAML” behind the three-dot menu on the Discover page.

### 1. Create a dataset for the data

In **Datasets**, create a dataset that will hold the database and files. A typical path:

```text
/mnt/tank/apps/shopboard
```

Replace `tank` with your pool name. Use this dataset only for Shopboard.

Shopboard stores:

- `/data/shopboard.db` and the SQLite `-wal` / `-shm` files next to it
- `/data/attachments/` (drawings, photos, PDFs)
- `/data/secret.key` if you do not set `SHOPBOARD_SECRET`

Snapshot or copy the **whole dataset**. Copying only the `.db` file while the app is running can leave the WAL behind.

### 2. Permissions (UID 568)

The container starts as root, fixes ownership of `/data`, then drops to **UID 568 / GID 568**. That is the `apps` user and group on TrueNAS SCALE.

You can leave the dataset owned by root. The first start chowns it to `568:568`.

If you would rather not have the container start as root, set the dataset owner to `apps` (`568:568`) **before** installing, and add this under the service in the YAML:

```yaml
user: "568:568"
```

With `user:` set, the entrypoint does not chown anything. The dataset must already be writable by that uid, including the right to create `shopboard.db-wal` and `shopboard.db-shm` beside the database. A write ACL or Unix owner of `apps` / `apps` is enough. Do not point the volume at a directory the user cannot write.

To use a different account, change `PUID` and `PGID` together and chown the dataset to that pair.

### 3. Publish or build an image

TrueNAS pulls an image. It does not compile this repository. The compose file already uses `ghcr.io/rc4dave-hub/shopboard:latest`, which GitHub Actions publishes on a push to `main` (see [Publish the image](#publish-the-image)). Until that package exists and is public, build on a machine that has the source; see [Build on the machine that has the source](#build-on-the-machine-that-has-the-source).

### 4. Paste the compose file

1. Open `docker-compose.yml` in this repository. The image is already `ghcr.io/rc4dave-hub/shopboard:latest`.
2. Replace `/mnt/YOURPOOL/apps/shopboard` with the dataset path from step 1.
3. Set `TZ` to the shop’s timezone (`America/Chicago`, `America/Denver`, …). Due-date filters on the server use this zone. Tablets also use their own clock for the badges, so set the tablet to the same zone.
4. Set `SHOPBOARD_SECRET` to a long random string. On any machine with OpenSSL:

   ```sh
   openssl rand -hex 32
   ```

   Changing this later signs everyone out. Leave `SHOPBOARD_SECURE_COOKIE` at `0` if you open the app over plain HTTP. Set it to `1` only when a reverse proxy serves it over HTTPS.
5. In TrueNAS: **Apps → Discover Apps → Custom App → Install via YAML**. Name the application `shopboard`. Paste the YAML. Install.

The host port is **3001** (`3001:3001`). Change the left-hand number if 3001 is taken. The process inside the container keeps listening on 3001.

TrueNAS stays on Deploying until the container health check passes. The check is the `shopboard healthcheck` command in the compose file (it asks `http://127.0.0.1` and, if needed, `http://[::1]` for `/api/health`). When you upgrade an app that was pasted from an older compose file, replace the old `wget` healthcheck with:

```yaml
    healthcheck:
      test: ["CMD", "/usr/local/bin/shopboard", "healthcheck"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 15s
```

Pulling a new image does not change a healthcheck already saved in the TrueNAS YAML. That block overrides the image’s own `HEALTHCHECK`.

### 5. Open it and create the administrator

Browse to `http://<truenas-ip>:3001`.

The first account you create is the administrator. After the crew has accounts, open **People and settings** (the gear) and turn off **Allow new accounts**. You can still add people from that page.

Sign-in is a username and a password. Passwords are stored as bcrypt hashes. Sessions are random tokens in an HttpOnly cookie; only a hash of the token is stored.

### 6. Updates

Pull the new image in Apps (or replace the tag) and restart the application. Schema changes run when the process starts. Your dataset is not replaced.

### Logs

In the TrueNAS shell:

```sh
sudo docker logs shopboard
```

A healthy process logs `shopboard listening` and answers `GET /api/health` with `{"ok":true}`.

## The compose file

`docker-compose.yml` is the file to paste into TrueNAS. It does not build source. `docker-compose.local.yml` builds the image from this directory and stores data in `./data`.

```sh
docker compose -f docker-compose.local.yml up -d --build
```

Open `http://127.0.0.1:3001`. Stop it with:

```sh
docker compose -f docker-compose.local.yml down
```

`down` does not delete `./data`.

## Publish the image

`.github/workflows/docker.yml` runs the tests on every push and pull request. On a push to `main`, or on a tag such as `v1.2.0`, it builds `linux/amd64` and `linux/arm64` and pushes to GitHub Container Registry using `GITHUB_TOKEN` (`packages: write`):

```text
ghcr.io/rc4dave-hub/shopboard:latest
ghcr.io/rc4dave-hub/shopboard:<git-sha>
```

Tags that look like `v1.2.3` also get `1.2.3` and `1.2`.

GitHub keeps a new Container Registry package **private** even when the repository is public. TrueNAS cannot pull a private image without a login. To make it public:

1. Open https://github.com/rc4dave-hub?tab=packages and click **shopboard** (or open the package from the repository’s right-hand sidebar).
2. Open **Package settings**.
3. At the bottom, **Change visibility** → **Public** → confirm.

Until that is done, TrueNAS will fail to pull `ghcr.io/rc4dave-hub/shopboard:latest`.

The image is one process. There is no database container. SQLite is compiled into the binary (`modernc.org/sqlite`, no C library), so the amd64 and arm64 builds are the same source.

If you cannot publish from GitHub, build where Docker is installed and load the image onto TrueNAS:

```sh
docker build -t shopboard:local .
docker save shopboard:local | ssh root@truenas docker load
```

Then set `image: shopboard:local` in the YAML. TrueNAS will not pull it from the internet. You have to load a new image yourself for each update.

## Backups

The backup that matters is the dataset.

1. **Snapshots.** Data Protection → Periodic Snapshot Tasks. Snapshot the Shopboard dataset on a schedule (hourly or daily is plenty for a shop). ZFS snapshots the database, the WAL, and the attachment files together.
2. **Send the snapshots somewhere else.** A replication task to another pool, or off the machine, is what survives a dead boot drive.
3. **JSON export.** An administrator can use **People and settings → Download JSON**. That file is a readable copy of boards, lists, cards, checklists, comments, labels, and attachment *names*. It does **not** include password hashes or the files themselves. Use it when you want a copy you can read. Do not treat it as the only backup.
4. Restoring is rolling the dataset back to a snapshot, or replicating it onto a new pool and starting the app with that path. Stop the app first if you are copying files by hand.

## What the app does

- Boards, lists, and cards. Create, rename, reorder, archive, and restore each of them. Archived cards and lists can be deleted for good, which removes their files.
- Drag cards within a list and across lists. Drag lists to reorder them. On a touch screen, hold the card briefly, then drag; a quick swipe still scrolls. While a filter is on, dragging is paused so a search does not scramble the real order.
- A card has a title, markdown notes, colored labels, a due date, assigned people, checklists with a progress count, comments, and file attachments (photos show inline).
- Accounts. The first one is the administrator. The administrator adds and removes people, resets passwords, disables accounts, and can close registration.
- A board is visible to the whole shop, or only to people you add.
- Filter a board by text (title and notes), label, person, and due date (overdue, today, the next 7 days, or no date).
- Other people’s changes show up on their own: the open board refreshes about every 2.5 seconds, the board list about every 4 seconds. A card you are typing in is not overwritten mid-sentence.
- Light and dark appearance. The choice is remembered in the browser.

## Run from source (no Docker)

You need Go 1.22+ and Node 22+.

```sh
cd web && npm ci && npm run build && cd ..
SHOPBOARD_DATA=./data SHOPBOARD_ADDR=:3001 go run ./cmd/shopboard
```

Or `make run`, which expects the UI to be built already (`make ui` builds it). Tests:

```sh
go test ./...
```

`SHOPBOARD_DATA` defaults to `/data` when the variable is unset, which is correct in the container and wrong on a laptop. Set it when you run outside Docker.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `SHOPBOARD_DATA` | `/data` | Database, attachments, and optional `secret.key` |
| `SHOPBOARD_ADDR` | `:3001` | Listen address inside the container |
| `SHOPBOARD_SECRET` | file `secret.key` on first start | Mixes into session token hashes. Set this in compose so it is an explicit value you can write down. Changing it signs everyone out. |
| `SHOPBOARD_MAX_UPLOAD_MB` | `25` | Largest attachment (1–200) |
| `SHOPBOARD_SECURE_COOKIE` | off | Set to `1` when the site is HTTPS |
| `PUID` / `PGID` | `568` / `568` | User the process drops to, when started as root |
| `TZ` | container default (UTC if unset) | Shop timezone for server-side due dates |

## Layout of `/data`

```text
/data/shopboard.db
/data/shopboard.db-wal
/data/shopboard.db-shm
/data/secret.key          # only if SHOPBOARD_SECRET is unset
/data/attachments/<id>    # one file per attachment, id matches the export
```

Attachment responses are sent only to someone who can open that card’s board. The file name on disk is the id, not the original name, so an upload cannot write outside the attachments directory.
