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
| `internal/poller` | Checks each followed code once per cycle. |
| `internal/notify` | Sends one message per follower. |

## Commands

- `/follow <code or https://testflight.apple.com/join/CODE>`
- `/unfollow <code>`
- `/listapps`
- `/check <code>`
- `/id`
- `/adduser <telegram id> <free|premium|vip> [max apps]` is admin only

A free user can follow one app. The bot only follows a user who is already in `approved_users`.

## Run locally

```bash
cp .env.example .env
go test ./...
go run ./cmd/tfybot
```

Set `BOT_TOKEN`, `ADMIN_USER_ID`, `DB_USER`, and `DB_PASS` in `.env`. The database must already contain the existing tables. This repository does not create or change them.

## Run with Docker

```bash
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
| `CHECK_EVERY` | no | How often to check. `30s` to `24h`. Default `60s`. |
| `WORKERS` | no | Pages fetched at once. `1` to `8`. Default `4`. |
| `USER_AGENT` | no | Replaces the default iPhone Safari user-agent. |
| `HEALTH_ADDR` | no | Enables `/healthz`, for example `127.0.0.1:8080`. |
| `SHUTDOWN_TIMEOUT` | no | `1s` to `2m`. Default `15s`. |

## Proxies

An admin uses two commands. `/proxylist` shows every proxy, whether it is `on` or `off`, and whether a live check says `alive` or `dead`. `/proxyset` replaces the whole list with the lines you send. `:` separates the proxy fields. `|` separates the proxy from `on` or `off`.

```text
/proxylist
http:1.2.3.4:8080 | on | alive
socks5:10.0.0.8:1080:user:pass | off | dead

/proxyset
http:1.2.3.4:8080 | on
socks5:10.0.0.8:1080:user:pass | off
```

`alive` means the proxy reached Apple. `dead` means it did not answer within 5 seconds. `on` and `off` are still your choice. Leave a proxy out to delete it. A line without `|` is saved as `on`. The bot checks every line before replacing the list. It adds a `protocol` column to the existing `proxies` table on startup and does not drop or rebuild that table.
