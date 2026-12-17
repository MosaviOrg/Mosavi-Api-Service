# Table definitions (mosavi_user schema)

## Change impact

This document is the source of truth for the **user-domain data tables** in the `mosavi_user` schema: it maps the field semantics of the API contract to concrete column definitions (type, constraints, default values, indexes).

**Naming style difference:** this document uses `snake_case` (data-layer convention) while the API layer uses `camelCase`; the two are mapped by DTOs in the code.

## Summary

Conventions (following the Mosavi data-layer conventions):

- Naming: `snake_case`; bool columns use the `is_*` / `*_enabled` prefix; timestamps use the `_at` suffix.
- HEX columns (`pubkey` etc.): fixed-length `CHAR(64)` is **recommended**; business times: `TIMESTAMPTZ` is **recommended**.
  - ⚠️ The existing tables `user_profile` / `profile_migration_state` use `VARCHAR` / `BIGINT` (unix seconds) for historical reasons, which differs from the recommendation above - this grew historically, each has its own source of truth and is currently correct; see "Notes on type conventions" at the end.
- **Schema ownership**: all tables of this document are in `mosavi_user` and managed by the `internal/ent_user/` package of Mosavi-Api-Service (search_path is set, tables are created automatically at startup); the empty schema is created in advance by operations and the code is not responsible for `CREATE SCHEMA`.

## DDL

```sql
-- =============================================================================
-- user_preferences - user-level preferences (only require_approval in phase 1)
-- =============================================================================
CREATE TABLE user_preferences (
    pubkey            CHAR(64)     PRIMARY KEY,
    require_approval  BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
COMMENT ON TABLE  user_preferences                  IS 'User-level preferences (only require_approval in phase 1)';
COMMENT ON COLUMN user_preferences.require_approval IS 'My approval is required before I am pulled into a channel (default false)';
COMMENT ON COLUMN user_preferences.created_at       IS 'Time of the first write';
COMMENT ON COLUMN user_preferences.updated_at       IS 'Set explicitly to now by the write path when a preference changes';
```

> Migrated from the channel database with the structure unchanged; only the owning schema changes from `mosavi_channel` to `mosavi_user`. `created_at` is only written the first time; `updated_at` is set explicitly to now by the write path of `PUT /api/v1/me/preferences` (it does not rely on ORM autoUpdate, consistent with the timing behaviour of the former channel side).

```sql
-- =============================================================================
-- user_profile - user profile (backfilled from Nostr kind=0 metadata)
-- source of truth: internal/ent_user/schema/UserProfile.go (the following reflects what ent currently generates)
-- =============================================================================
CREATE TABLE user_profile (
    pubkey       VARCHAR      PRIMARY KEY,            -- user pubkey (hex; this table uses varchar, not char(64), see the notes on type conventions)
    name         VARCHAR,                             -- content.name
    name_romaji  TEXT         NOT NULL DEFAULT '',    -- precomputed transliteration of name (sort key within an AlphabeticIndex group)
    name_group   VARCHAR(8)   NOT NULL DEFAULT '',    -- precomputed from the writing system of the first character of name (group buckets en/zh/ja/ru/th/#/?)
    avatar       VARCHAR,                             -- content.picture
    about        TEXT,                                -- content.about
    nip05        VARCHAR,                             -- content.nip05
    lud16        VARCHAR,                             -- content.lud16 (lightning address)
    gender       VARCHAR,                             -- content.gender (stored as is)
    location     VARCHAR,                             -- content.location
    deleted      BOOLEAN,                             -- content.deleted (nullable; soft-delete flag, missing / null = not deleted)
    created_at   BIGINT       NOT NULL,               -- event.created_at (unix seconds)
    raw_content  TEXT,                                -- raw content JSON of kind=0
    parse_ok     BOOLEAN      NOT NULL DEFAULT TRUE,  -- whether parsing the content succeeded
    inserted_at  BIGINT       NOT NULL                -- time of the write (unix seconds)
);
COMMENT ON TABLE user_profile IS 'User profile (backfilled from Nostr kind=0 metadata)';

-- =============================================================================
-- profile_migration_state - checkpoint cursor of the user_profile backfill (single row id=1)
-- source of truth: internal/ent_user/schema/ProfileMigrationState.go
-- =============================================================================
CREATE TABLE profile_migration_state (
    id               BIGINT   GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,  -- default auto-increment int id of ent; the business uses a fixed single row id=1
    last_event_id    VARCHAR,                          -- checkpoint: id of the last relay.event processed (nullable)
    last_created_at  BIGINT   NOT NULL DEFAULT 0,      -- checkpoint: created_at of the last event processed (unix seconds)
    processed_count  BIGINT   NOT NULL DEFAULT 0,      -- cumulative number processed
    updated_at       BIGINT   NOT NULL                 -- time of the last update (unix seconds)
);
COMMENT ON TABLE profile_migration_state IS 'Checkpoint cursor of the user_profile backfill (single row id=1)';
```

> `user_profile` / `profile_migration_state` are **existing tables**; this document **only documents the current state of the `ent_user` entities** and changes no fields (documentation only, no DDL / migration).

## Scope

- This document covers **all 3 tables** of the `mosavi_user` schema: `user_preferences`, `user_profile` / `profile_migration_state` (existing, documented from the current state of the ent entities).
- The tables of the main Mosavi-Api-Service schema (`moss_api`) are managed by the ent codegen in `internal/ent/`; their source of truth is the ent schema and they are **not in this document**.

## Notes on type conventions (historical differences, not unified)

Two historical conventions exist in the same schema, **each with its own source of truth and each currently working correctly; they are not unified here**:

| Dimension | user_preferences | user_profile / profile_migration_state |
| --- | --- | --- |
| pubkey | `CHAR(64)` | `VARCHAR` (user_profile) |
| Business time | `TIMESTAMPTZ` | `BIGINT` (unix seconds) |

- **Cause**: user_profile / profile_migration_state follow the unix int semantics + varchar of `relay.event`; user_preferences was moved in following the table definitions of the channel service (timestamptz + char(64)).
- **Compatibility**: both pubkey types actually store 64-hex, so they are compatible at runtime; the time semantics are the same (both are points in time).
- **Whether to unify is an open item**: unifying requires changing the entities + migrating the existing data + the read / write code, with a large impact; if unification is wanted it **needs a separate evaluation**.
