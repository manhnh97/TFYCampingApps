# TFY Camp

A Go bot that watches public TestFlight pages and sends one Telegram message to each follower when a page changes. It does not join a beta, store Apple IDs, or capture request headers.

## What it uses

- Go 1.27
- PostgreSQL 16, through `github.com/jackc/pgx/v5`
- `gopkg.in/telebot.v3` for the Telegram Bot API
- `github.com/antchfx/htmlquery` to read the public page
- `github.com/joho/godotenv` for an optional `.env`

## How it is split

| Package | Job |
| --- | --- |
| `cmd/tfybot` | Starts the process and stops it on SIGINT or SIGTERM. |
| `internal/config` | Reads the environment. |
| `internal/telegram` | Handles commands. |
| `internal/tfpublic` | Fetches one public page. An unknown status is an error, not an open slot. |
| `internal/store` | Saves follows in PostgreSQL. |
| `internal/poller` | Checks followed codes. More codes wait longer, and more proxies shorten the wait. A closed beta waits one hour. |
| `internal/proxyrotate` | Uses the next proxy for each code. With no active proxy, it fetches directly. |
| `internal/notify` | Sends one message per follower. |

## Commands

- `/follow <code or https://testflight.apple.com/join/CODE>`
- `/unfollow <code or https://testflight.apple.com/join/CODE>`
- `/listapps`
- `/check <code or https://testflight.apple.com/join/CODE>`
- `/id`

Admin commands:

- `/users` lists every approved Telegram id, tier, app limit, follow count, and expiry.
- `/listapps <telegram id>` lists one user's follows.
- `/adduser <telegram id> <free|vip> [max apps]`
- `/proxylist`
- `/proxyset` replaces the whole proxy list.

A free user can follow 3 apps. A vip user can follow the `max apps` value, which defaults to 3. The bot only follows a user who is already in `approved_users`.

## Status

| Status | Meaning | Next check |
| --- | --- | --- |
| `open` | The beta is accepting testers. | Normal cycle. |
| `full` | The beta is full. | Normal cycle. |
| `closed` | The beta is not accepting new testers. | One hour. |
| gone | Apple returns HTTP 404 or 410. | The app and its follows are deleted after one notice. |

A timeout or a server error is not treated as gone.

## Run locally

```bash
./tfy setup
./tfy run
```

`./tfy setup` creates `.env` from `.env.example` when it is missing. Set `BOT_TOKEN`, `ADMIN_USER_ID`, and `DB_PASS` in that file. `./tfy run` starts the bot. `./tfy test` runs the tests. The database must already contain the existing tables. This repository does not create or change them.

## Run with Docker

```bash
./tfy setup
docker compose up --build
```

Compose starts PostgreSQL 16 and builds `Dockerfile.tfybot`. `docker/init-db.sh` only enables `pgcrypto` on a new database volume. It does not create the application tables.

## Configuration

| Name | Required | Meaning |
| --- | --- | --- |
| `DB_USER` | yes | PostgreSQL user. |
| `DB_PASS` | yes | PostgreSQL password. |
| `DB_HOST` | no | Default `localhost`. Docker uses `db`. |
| `DB_PORT` | no | Default `5432`. |
| `DB_NAME` | no | Default `testflighty_db`. |
| `BOT_TOKEN` | yes | Token from @BotFather. |
| `ADMIN_USER_ID` | yes | Your Telegram user id. |
| `CHECK_EVERY` | no | Gap between requests. `30s` to `24h`. Default `60s`. The full cycle grows with the code count and shrinks with the number of proxies that are on. |
| `WORKERS` | no | Pages fetched at once. `1` to `8`. Default `4`. |
| `USER_AGENT` | no | Replaces the default iPhone Safari user-agent. |
| `HEALTH_ADDR` | no | Enables `/healthz`, for example `127.0.0.1:8080`. |
| `SHUTDOWN_TIMEOUT` | no | `1s` to `2m`. Default `15s`. |

## Proxies

An admin uses two commands. `/proxylist` shows every proxy, whether it is `on` or `off`, and whether a live check says `alive` or `dead`. `/proxyset` replaces the whole list with the lines you send. `:` separates the proxy fields. `|` separates the proxy from `on` or `off`.

```text
/proxylist
3 | http:1.2.3.4:8080 | on | alive
4 | socks5:10.0.0.8:1080 | off | dead

/proxyset
http:1.2.3.4:8080 | on
socks5:10.0.0.8:1080:user:pass | off
```

`/proxylist` shows the address, `on` or `off`, and `alive` or `dead`. It does not show a proxy username or password. `alive` means the proxy reached Apple. `dead` means it did not answer within 5 seconds. `on` and `off` are still your choice. Leave a proxy out of `/proxyset` to delete it. A line without `|` is saved as `on`. The bot checks every line before replacing the list. Each code moves to another proxy on its next check. If no proxy is active, the bot fetches the public page directly. It adds a `protocol` column to the existing `proxies` table on startup and does not drop or rebuild that table.
