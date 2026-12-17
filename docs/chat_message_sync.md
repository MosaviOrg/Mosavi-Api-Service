# Channel message sync and history query - technical document

Two event pull endpoints used together with `/api/v1/chat/me/inbox`. **For now only events of the channel service are fetched** (`relay.event` `kind=4001`); the SQL structure leaves room for extension.

- **Endpoint 1 - message sync**: incrementally pulls all channel events the user received (after `createdAt`), capped by the server + continued by the client
- **Endpoint 2 - chat history query**: pages through the history of a **single channel** by `chatId` + direction (`before`/`after`)

> The events returned by the two endpoints overlap with the events of the inbox (expected); the client de-duplicates by `event.id`.

## 1. Common conventions

- Authentication header `pubkey` (called `myPubkey`); method **GET** + query parameters; **goes through the encryption middleware** like the other `/api/v1` endpoints (when `[Basic] MosaviServiceNsec` is set, a request with the `x-content-ek` header gets an encrypted response; a request without it gets plaintext)
- Data source: `relay.event` (`kind=4001`); `currently` channel events only
- **Scope**: the channels the user is **currently a member of** (`mosavi_channel.channel_members` `left_at IS NULL`), additionally `created_at >= joined_epoch` to exclude history from before joining
- **`since` is in 13-digit milliseconds** (same as the inbox): the server compares `since_sec = since / 1000` with the `created_at` in seconds; the response has `nextSince = created_at of the boundary event × 1000` (the client sends it back unchanged, no conversion needed)
- **Event DTO** reuses `res.ChatInboxEvent`: `{id, pubkey, created_at, kind, tags, content, sig}` (`created_at` in seconds)
- Cross-schema read of `mosavi_channel.channel_members` + `relay.event`; depends on the partial GIN index `idx_event_channel_msg ON relay.event (tagvalues) WHERE kind=4001`

### 1.1 Intervals and de-duplication (key point)

The original spec: endpoint 1 and `after` of endpoint 2 use `createdAt > since`, `before` uses `createdAt < since` (open intervals). But the server has a `LIMIT`, and **a strictly open interval loses data when "events of the same second are cut by the LIMIT"** (the next request starts from `> that second` and skips the remaining events of that second). `created_at` is in seconds and `since/1000` is in seconds as well, so events in the same second are very common.

The server therefore always uses **closed intervals** (`after` / endpoint 1 use `>= since/1000`, `before` uses `<= since/1000`): boundary events of the same second are **returned again** in adjacent pages / rounds and the client de-duplicates by `(created_at, id)` - this is exactly the client de-duplication capability the spec requires, and it **avoids gaps**. `hasMore` / `number returned < limit` can still be used to detect the boundary.

## 2. Endpoint 1 - message sync

### 2.1 Path and parameters

```
GET /api/v1/chat/me/events/sync
```

| Parameter | In | Type | Required | Description |
|---|---|---|---|---|
| `pubkey` | header | string | ✅ | Current user |
| `since` | query | int64 | ✅ | 13-digit milliseconds; the `createdAt` of the last event of the previous sync (i.e. the previous `nextSince`); `0` the first time |

### 2.2 Query logic

The `kind=4001` events of **all channels the user has joined**, `created_at >= GREATEST(since/1000, joined_epoch)`, ordered by `created_at ASC, id ASC`, **capped at 500 by the server**.

### 2.3 Response

```json
{
  "code": 200, "msg": "success",
  "data": {
    "events": [ { "id": "...", "pubkey": "...", "created_at": 1717497650, "kind": 4001, "tags": [...], "content": "...", "sig": "..." } ],
    "nextSince": 1717497650000,
    "hasMore": true
  }
}
```

| Field | Type | Description |
|---|---|---|
| `events` | event[] | <= 500, `created_at ASC` |
| `nextSince` | int64 | `created_at × 1000` of the last event (13-digit milliseconds); echoes the request `since` when empty |
| `hasMore` | bool | Whether there is more (probed with `LIMIT 501`; more than 500 means `true` and the first 500 are returned) |

Client: continue pulling with `since = nextSince` until `hasMore=false`; de-duplicate by `event.id` (overlap with the inbox).

## 3. Endpoint 2 - chat history query

### 3.1 Path and parameters

```
GET /api/v1/chat/me/messages
```

| Parameter | In | Type | Required | Description |
|---|---|---|---|---|
| `pubkey` | header | string | ✅ | Current user |
| `since` | query | int64 | ✅ | 13-digit milliseconds, reference time of the query |
| `chatId` | query | string | ✅ | Channel ID (required, single-channel query) |
| `direction` | query | string | ✅ | `before` / `after` |
| `pageSize` | query | int | ✅ | Number of items per page, **1..200** (out of range: `4602`) |

### 3.2 Query logic

Scope: the **single channel** specified by `chatId` (membership check, **empty result for non-members**). `kind=4001`, `>= joined_epoch`. Incremental sync of "all chats" uses endpoint 1.

- **`after`**: `created_at >= since/1000`, `ORDER BY created_at ASC, id ASC`, `LIMIT pageSize`. Typical use: filling gaps / new messages incrementally
- **`before`**: `created_at <= since/1000`, `ORDER BY created_at DESC, id DESC`, `LIMIT pageSize`, **the result is reversed and returned in ASC order**. Typical use: loading history when scrolling up

### 3.3 Response

```json
{
  "code": 200, "msg": "success",
  "data": {
    "events": [ /* created_at ASC */ ],
    "nextSince": 1717497650000,
    "hasMore": true
  }
}
```

| Field | Type | Description |
|---|---|---|
| `events` | event[] | `created_at ASC`, length <= `pageSize` |
| `nextSince` | int64 | Cursor for continuing in the same direction: `after` → last event (max) `×1000`; `before` → first event (min) `×1000`. Echoes the request `since` when empty |
| `hasMore` | bool | `number returned == pageSize` (`< pageSize` means the boundary of that direction is reached) |

The client de-duplicates by `(created_at, messageId)`; when continuing, `nextSince` is used as the next `since`.

## 4. SQL draft

`since_sec = since / 1000` (integer division on the Go side). CTE of the member channels:

```sql
-- endpoint 1: all joined channels. endpoint 2: always adds AND channel_id = $chatId (chatId is required), mc returns 0/1 rows
WITH mc AS (
  SELECT channel_id, EXTRACT(EPOCH FROM joined_at)::bigint AS joined_epoch
  FROM mosavi_channel.channel_members
  WHERE pubkey = $pubkey AND left_at IS NULL
  -- endpoint 2 adds: AND channel_id = $chatId
)
```

### 4.1 Endpoint 1 / endpoint 2 `after`

```sql
SELECT e.id, e.pubkey, e.created_at, e.kind, e.tags, e.content, e.sig
FROM mc
JOIN relay.event e
  ON  e.kind = 4001
  AND e.tagvalues && ARRAY[mc.channel_id]
  AND e.created_at >= GREATEST($since_sec, mc.joined_epoch)   -- closed interval + clamp to the join time
ORDER BY e.created_at ASC, e.id ASC
LIMIT $limit;   -- endpoint 1: 501 (probe for hasMore); endpoint 2: pageSize
```

### 4.2 Endpoint 2 `before`

```sql
SELECT e.id, e.pubkey, e.created_at, e.kind, e.tags, e.content, e.sig
FROM mc
JOIN relay.event e
  ON  e.kind = 4001
  AND e.tagvalues && ARRAY[mc.channel_id]
  AND e.created_at <= $since_sec
  AND e.created_at >= mc.joined_epoch
ORDER BY e.created_at DESC, e.id DESC   -- take the pageSize rows right before since
LIMIT $page_size;                        -- the application layer reverses to created_at ASC before returning
```

> ⚠️ **Cross-schema**: `mosavi_channel.channel_members` and `relay.event` are in the same instance but in different schemas; the DB user needs SELECT permission on both. `tagvalues && ARRAY[...]` hits the partial GIN (`kind=4001`).

## 5. Error codes

Existing codes are reused; the channel domain keeps using 6700-6710:

| Code | Constant | Scenario |
|---|---|---|
| 4601 | `RequestParamsFormatError` | Binding of the query parameters failed |
| 4602 | `RequestParamsValidateError` | Invalid `since`/`pageSize`, missing `chatId`, `direction` not before/after, `pageSize` outside 1..200 |
| 4604 | `InvalidRequestHeaderError` | Missing pubkey header |
| 6701 | `ChannelInboxMemberQueryFailure` | Membership check failed (`channel_members`) |
| 6702 | `ChannelInboxEventQueryFailure` | Event query failed (`relay.event`) |

## 6. Edge cases

| Scenario | Behaviour |
|---|---|
| Endpoint 1 `since=0` (first time) | Everything from `joined_epoch` of each channel, continued page by page |
| Endpoint 1 returns a full 500 | `hasMore=true`, the client continues with `since=nextSince` |
| Endpoint 2 without `chatId` | `4602` (chatId is required) |
| Endpoint 2 `chatId` is not a member channel / does not exist | `events:[]`, `hasMore=false` |
| Endpoint 2 invalid `direction` | `4602` |
| Endpoint 2 `pageSize` <= 0 or > 200 | `4602` |
| Number returned < `pageSize` / `<500` | The boundary of that direction is reached (`hasMore=false`) |
| Events of the same second are cut by the LIMIT | Closed interval + overlap between adjacent pages / rounds + client de-duplication by `(created_at,id)`, **no data is lost** |
| The user has not joined any channel | `events:[]` |
| `before` reaches the join time | `joined_epoch` clamp: messages from before joining are not returned |

## 7. Decision records

| No. | Decision |
|---|---|
| E-1 | `since`/`nextSince` are in **13-digit milliseconds** (same as the inbox; the server uses `/1000` and returns `×1000`) |
| E-2 | Endpoint 1 is **capped at 500 by the server** + the client continues by `nextSince` (the spec has no pageSize) |
| E-3 | The server uses **closed intervals** (`after`/sync `>=`, `before` `<=`) + the client de-duplicates by `(created_at,id)`, to avoid losing data when the same second is cut by the LIMIT (the original spec has open intervals) |
| E-4 | The `joined_epoch` clamp also applies to `before`: history can only be pulled back to the join time |
| E-5 | Only `kind=4001` (`currently`); the SQL leaves room for extension |
| E-6 | The Event DTO reuses `res.ChatInboxEvent`; responses uniformly use `{events, nextSince, hasMore}` |
| E-7 | `pageSize` of endpoint 2 is in the range **1..200** (out of range: 4602); endpoint 1 has a fixed limit of 500 |
| E-8 | The two endpoints are independent of the inbox |
| E-9 | `chatId` of endpoint 2 is **required** (single-channel history); the "all chats" mode is not supported, full incremental sync uses endpoint 1 (overrides "an empty chatId queries everything" of the original spec) |

## 8. Related

- Used together with `/api/v1/chat/me/inbox` (requestId session paging)
- Data: `relay.event` (`kind=4001`), `mosavi_channel.channel_members`
