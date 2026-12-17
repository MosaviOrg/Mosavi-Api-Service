# Mosavi-Api-Service

The main HTTP API service of the Mosavi backend: user profile, chat inbox / message sync, disappearing messages,
proxies to other services (channel service, wallet, relay), plus a `cron` mode for one-off jobs.
Built with Gin, ent ORM, PostgreSQL and Redis.

API documentation: the running service serves Swagger UI at `/swagger/api/v1/index.html`.

Architecture notes:

- [Chat inbox](docs/chat_inbox.md)
- [Chat message sync](docs/chat_message_sync.md)
- [Disappearing messages](docs/disappearing_message.md)
- [Table definitions](docs/design/table-definitions.md)

## Configuration

The service reads `env.toml` from the working directory. Start from the example file and replace
every placeholder with your own values:

```bash
cp env.example.toml env.toml
```

`env.example.toml` follows the structs in `internal/config/config.go`. Notes:

- The three database connections (`[Sql]`, `[MosaviGroupDB]`, `[MosaviUserDB]`) are all required at start-up.
  `[MosaviUserDB]` points at the `mosavi_user` schema, which must be created (empty) beforehand.
- `[Redis]` is used by the service as well.
- Logging: `[Basic] LogLevel` (`debug` / `info` / `warn` / `error`) and `LogFormat` (`json` / `console`). Left empty,
  they are `info` + `json` when `Env = "release"` and `debug` + `console` otherwise. The environment variable
  `LOG_LEVEL` overrides `LogLevel`. Client mistakes and refused requests are logged at DEBUG / INFO; ERROR lines are
  server-side faults.
- As an alternative to the file, the same structure can be provided as a JSON document in the
  `ENV_CONTENTS` environment variable (it takes precedence over `env.toml`).

## Build and run locally

- Generate the database access code (only needed after changing the ent schema)

    ```shell
    go generate ./internal/ent
    go generate ./internal/ent_user
    ```

- Generate the API documentation (only needed after changing the swag annotations)

    ```bash
    swag init -g ./internal/server/http/create.go -o ./docs
    ```

- Run

    ```bash
    go mod tidy
    go run .
    ```

- Run the unit tests

    ```bash
    go test ./...
    ```

  `go test ./...` needs no configuration file or external service. The repository tests in
  `internal/repo/relay_integration_test.go` need `-tags=integration` and `TEST_POSTGRES_DSN`, and the integration
  tests under `ita/` need Docker (`go test -tags=ita ./ita/...`).

## One-off jobs (cron mode)

```bash
go build -o moss_api_server .
# user_profile_backfill (one-off backfill + Redis warm-up)
./moss_api_server -mode=cron -job=user_profile_backfill -dry-run=true       # verify counts / parsing first
./moss_api_server -mode=cron -job=user_profile_backfill -batch-size=1000    # full run
# A re-run after an interruption resumes from the checkpoint; add -reset to clear the checkpoint and start over
```

## Use with the Mosavi backend

- Create the PostgreSQL schemas `moss_api` and `mosavi_user` before the first start; the tables are created at
  startup. Set `[Sql] Path = "moss_api"`.
- The service also reads tables owned by other services in the same database: `relay.event` (created by the
  relay), `mosavi_channel.*`, `mosavi_group.*` and the gateway's statistics table.
- It also keeps the gateway's statistics table (`user_daily_identity_first_stats` in `[Sql] GatewayPath`, one row
  per user and day) from growing without bound: `[GatewayStats] RetentionDays` (default `150`, `0` = off) is how
  many days are kept. Rows whose date (`record_date`, a UTC+9 date) is older are deleted in batches shortly after
  start-up and then every day at 04:30 UTC+9; with several instances one of them does it (PostgreSQL advisory lock).
  Each run logs one INFO summary, a failure one ERROR line.
- `[Relays] MossRelays` must contain a reachable relay: profile changes are published there and fail otherwise.
- `[ChannelService] BaseUrl` must point at Mosavi-Channel-Service (used by `/api/v1/me/channels` and the search
  endpoints).
- `[Basic] GroupBotPubkey` must be the public key of your own group chat bot. When it is empty, `/api/v1/group/bot`
  returns a built-in placeholder key that belongs to no running bot.
- The legacy group endpoints check the caller (the `Pubkey` header): `GET /api/v1/group/members` answers only current
  members of the group, `GET /api/v1/group/user_groups?pubkey=` answers only for the caller's own pubkey, and the
  group-service routes `GET /api/v1/ephemeral/internal/group/:chat_id` (legacy) and
  `GET /api/v1/internal/ephemeral/group/:chat_id` answer only trusted services; other callers get `4709`.
  Trusted backend services are `[Relays] MossApiRequestPubkey` plus the public keys in `[Basic] TrustedServicePubkeys`.
  Services that call these endpoints for their users must be listed there: Mosavi-Call-Service signs its group member
  and burn-after-reading lookups with its `[moss] apiRequestPubkey`, and Mosavi-Group-Service signs its
  burn-after-reading lookup on `/api/v1/ephemeral/internal/group` with its `MossApiRequestPubkey`. Without that, group
  calls and those lookups fail (call records are then published without a burn-after-reading timer).
- `POST /api/v1/ephemeral` (disappearing-message setting of a conversation) checks the caller: for `type=dm` the
  request must carry `peerPubkey` (the other participant, 64 hexadecimal characters; otherwise `5003`) and `chatId`
  must be the direct-chat id of the caller and that peer (hex SHA-256 of the two lowercase hex public keys concatenated
  in ascending order; otherwise `5004`). For a legacy group only the owner may write. The client version
  (`User-Agent`) is not consulted.
- `GET /api/v1/ephemeral/:type/:chat_id` (read that setting) answers only participants and trusted services: for
  `type=dm` the query parameter `peerPubkey` must name the other participant (otherwise `5003`) and `chat_id` must be
  the direct-chat id of the caller and that peer; for `type=group` the caller must be a current member. Anyone else
  gets `5006` (`ephemeral config not found`), the same answer as a conversation without a setting, so the endpoint does
  not reveal whether two other users have a direct chat with a timer or what another group has set. Trusted services
  (for example Mosavi-Call-Service, which looks up the setting of the conversation a call belongs to) need no
  `peerPubkey` and may read any conversation.
- `GET /api/v1/group/join` (legacy QR-code join) takes the new member from the `Pubkey` header (an optional `pubkey`
  query parameter must match it when present), rejects QR codes whose `createdAt` is more than 10 minutes ahead of
  the server clock, and limits each pubkey to a number of distinct groups per hour (code `-16`), counted in `[Redis]`:

  | Setting (`[Basic]`) | Default | Meaning |
  |---|---|---|
  | `JoinRateLimitPerPubkeyHourly` | `0` = 10 | distinct groups one pubkey may try to join per hour; negative = unlimited |
  | `JoinRateLimitDisabled` | `false` | `true` turns the limit off |

  When Redis is unavailable the join is allowed (the limit is an additional safeguard).
- Account deactivation (`POST /api/v1/UserAccountDeactivate`) depends on a wallet service that is not published.
  Before publishing the deletion event it calls `GET` on `[Wallet] WalletBaseUrl` (its `%s` replaced by
  `v1/agreement/wallet`) with the caller's request headers, and expects `{"code": 0, "data": {"walletStatus": "inactive"}}`
  (or code `5143`, wallet already terminated) to allow the deactivation; `"active"` returns `5905`, anything else
  (including an unreachable service) fails with the generic deletion error. Without a compatible service, account
  deactivation does not work.
- The PostHog part of the internal statistics (`/internal/v1/stats`, `[PostHog]`) is optional and specific to the
  product analytics setup of the original deployment. Leave the three `[PostHog]` values empty to disable it: new /
  cumulative user counts then stay 0. When all three are set, a failed PostHog query aborts the daily refresh and
  `/internal/v1/stats` returns an error for dates that are not stored yet.
- This service does not authenticate requests; it trusts the `pubkey` header. Run it behind Mosavi-Gateway-Service and
  keep its port on a private network.

A complete walk-through for all services is in [Running the Mosavi backend yourself](https://github.com/MosaviOrg/Mosavi-Gateway-Service/blob/main/docs/SELF_HOSTING.md).

## Trademarks

"Mosavi" and the Mosavi logo are trademarks and are not licensed under the AGPL. If you distribute a
modified version or run it as a public service, use your own name and logo so that it cannot be confused with the
official Mosavi service.

## License

Copyright (C) 2026 Mosavi

Mosavi-Api-Service is licensed under the [GNU Affero General Public License v3.0](LICENSE).
