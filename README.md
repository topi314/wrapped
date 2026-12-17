# Wrapped

[![Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20me-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/topi3141)

Make a wrapped about anything: pick a design, fill in slides, add a song, then share it as a link people swipe through or save it as a video. It runs at [wrapped.topi.wtf](https://wrapped.topi.wtf).

- 16 designs with color presets, 13 fonts and over 30 transitions, ported from the club Wrapped of [campfire-tools](https://github.com/topi314/campfire-tools)
- Layouts for lists, numbers, charts, photos, quotes, a podium and more, plus a free canvas
- Built-in music or your own song
- Videos (MP4, WebM or GIF) are made in the browser, the server never renders anything
- No accounts. A project stays in the browser until it is saved online, which gives it a secret edit link

## Running it

```sh
cp example.config.toml config.toml
docker compose up -d --build
```

For the compose file, set these in `config.toml`:

| Section | Setting |
|---|---|
| `[backend]` | `data_dir = '/var/lib/wrapped/data'` |
| `[database]` | `host = 'db'` and `password = 'password'`, or your own in both files |

The website is at `localhost:8080`. `public_url` has to be the address people really use, because link previews contain it.

### Deploying

[deploy/](deploy) has what the server needs, for a Traefik in Docker with a network called `traefik`, an entrypoint called `https` and a certificate for the domain:

1. Copy `deploy/compose.yml` to the server, with `deploy/.env.example` as `.env` and `example.config.toml` as `config.toml` next to it.
2. In `.env`, set a database password.
3. In `config.toml`, set the same password, `host = 'db'`, `data_dir = '/var/lib/wrapped/data'`, an `admin_token`, and add the network of the proxy to `trusted_proxies`, usually `172.16.0.0/12`.
4. Run `docker compose up -d`.

With another proxy, replace the labels. It has to allow request bodies of at least `audio_size`, and without it in `trusted_proxies` everybody shares the same upload limits.

The [workflow](.github/workflows/docker.yml) tests every push and builds `ghcr.io/topi314/wrapped`. For pushes to `master` it then tells Watchtower to update the server, with two secrets. Without them it only builds.

| Secret | Value |
|---|---|
| `DEPLOY_URL` | `https://watchtower.topi.wtf/v1/update?image=ghcr.io/topi314/wrapped` |
| `DEPLOY_TOKEN` | the token of Watchtower's HTTP API |

**Back up** the database and `data_dir` together. The database has the projects, the folder has their pictures and songs.

### Taking something down

Set `admin_token` in the config. The code is the last part of the link to a wrapped. This deletes it with all of its files:

```sh
curl -X DELETE -H "Authorization: Bearer <admin_token>" https://wrapped.topi.wtf/api/admin/projects/<code>
```

## Developing

It needs Go, Node 24 and Postgres. Start the backend and the website's dev server next to each other, then open `localhost:3000`:

```sh
go run -tags dev .
```

```sh
cd service/backend/frontend
npm install
npm run dev
```

`localhost:3000/dev/gallery` shows every layout in every design. `?design=glow` and `?layout=list` only show one.

To build the website into the binary, run `npm run embed` before `go build`.

Tests that need a database only run when they are told where it is. They use the user and database `wrapped` with the password `password`:

```sh
WRAPPED_TEST_DATABASE=localhost:5432 go test ./...
```

After changing `internal/db/queries` or `internal/db/migrations`, run `sqlc generate`.

### Where things are

| Path | What |
|---|---|
| `main.go` | starts everything |
| `service/backend` | API, share pages, limits and cleanup |
| `service/backend/frontend/app/engine` | draws slides and makes videos, plain JavaScript without Vue |
| `service/backend/frontend/app/engine/layouts.js` | every layout with its form |
| `service/backend/frontend/app/engine/designs` | every design |
| `service/backend/frontend/app/utils/templates.ts` | the templates on the start page |
| `scripts/wrapped_music` | makes the built-in music |

**A new layout** is an entry in `layouts.js`. When no existing kind of slide fits, its drawing code goes into `extra.js`. The editor builds the form from the entry.

**A new design** is a file in `designs`, an entry in `designs/index.js` and its colors in `designs/palettes.js`. The comment at the top of `render.js` explains what a design can define.

The engine stays close to the one in campfire-tools on purpose, so changes can be copied between them. What differs: slides have their own length, songs can start later, and the layouts in `extra.js` only exist here.

## License

[Apache License 2.0](LICENSE). The fonts in `service/backend/frontend/public/fonts` have their own licenses next to them. The creatures in `service/backend/frontend/public/creatures` were drawn by tatsu.the.cat, all but the Bug Hexe, and these pictures are not covered by it.
