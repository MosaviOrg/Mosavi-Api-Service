# Aggregated pull of channel messages (Inbox) - technical document

## 1. Overview

On "cold start / switching between foreground and background" the client **uploads `{chatId, lastReadAt}` of all channels in one go** together with the global cursor `since`. The first `channels` may also be **left empty**, which enters **full enumeration mode**: the server itself takes all channels the user has joined and treats `lastReadAt` of every channel as 0 (everything unread). The server stores the request temporarily in Redis, generates a `requestId` and returns, **paged by channel** (N channels per page, N defaults to 100 and is configurable), the unread count of each channel + the latest 100 events per channel; **channels with no unread and no new events are removed before paging**, so every page is filled with non-empty channels (except the last one) and empty channels never take up a page slot. For the following pages the client **only sends `{requestId, page}`** and does not have to send the whole channel list again. This replaces the multi-round serial pull of "one nostr `REQ` per channel".

- Owning service: **Mosavi-Api-Service** (it already has the permission and the raw SQL pattern to read `relay.event` across schemas)
- Channel member data: cross-schema read of `mosavi_channel.channel_members` of **Mosavi-Channel-Service**
- Carrier of channel messages: nostr `relay.event`, `kind = 4001`
- `requestId` stores the larger first request body temporarily in Redis so that paging requests do not have to send all channel cursors again

> ⚠️ **Functional boundary**: this endpoint is an "**inbox**" - only the latest 100 events per channel are returned and **pulling the complete history is not guaranteed**. Complete event backfill is not a goal of this endpoint; clients that need the full history should use another mechanism such as nostr `REQ` (see D-19).

### 1.1 Cursors and session

| Name | Scope | Purpose | Form / unit |
|---|---|---|---|
| `lastReadAt` | **Per channel** | Only for computing `unreadCount` | Seconds (10 digits) |
| `since` | **Global** | Lower bound of `eventList` of every channel (incremental) | **Milliseconds (13 digits)**, the server divides by `/1000` |
| `requestId` + `page` | One round of pulling | **Session for paging by channel**: first upload all channels → stored temporarily in Redis → paging | UUID + integer (from 1) |

The way `unreadCount` is computed is unchanged; `since` only determines the lower bound of events; `requestId`/`page` are only responsible for paging over channels.

## 2. Terms and data sources

| Data | Source | Description |
|---|---|---|
| Channels the user has joined | `mosavi_channel.channel_members` | `left_at IS NULL` means currently a member (membership check) |
| Join / leave time | `channel_members.joined_at` / `left_at` | `timestamptz`; `joined_at` guards against history from before joining |
| Channel messages | `relay.event` (`kind=4001`) | Linked to the channel through the `p` tag |
| Distinguishing chat / system messages | The `msg_type` tag in `relay.event.tags` | `1` = chat, `10` = system gray notice; other types exist as well |
| Last read time per channel | Request parameter `lastReadAt` (**seconds**) | Used **only** as the `unreadCount` cursor |
| Global lower bound of events | Request parameter `since` (**milliseconds**) | The maximum `event.created_at` of the previous pull, used **only** as the lower bound of `eventList`; `0` the first time |

### 2.1 `channel_members` columns (Mosavi-Channel-Service, schema `mosavi_channel`)

| Field | Type | Description |
|---|---|---|
| `pubkey` | varchar | Member public key (note: **not** `user_pubkey`) |
| `channel_id` | varchar | Channel ID |
| `joined_at` | timestamptz | Join time |
| `left_at` | timestamptz, nullable | Leave time, `NULL` = currently a member |

Unique index `uk_channel_members_channel_pubkey (channel_id, pubkey)`.

### 2.2 `relay.event` (nostr relay, schema `relay`)

Columns used by this endpoint: `id, pubkey, created_at, kind, tags, content, sig, tagvalues`.

- `created_at`: unix timestamp in **seconds** (nostr convention)
- `pubkey`: public key of the event author, used to exclude "my own messages" from the unread count
- `tags`: jsonb, nostr tag array (array of arrays)
- `tagvalues`: flat array of the tag values; it has a GIN index and can be matched with `&&`

> ⚠️ **Split units (on purpose)**: event-level timestamps (`created_at`, `lastEventAt`) are always in **seconds**; sync cursors (request `since`, response `nextSince`) are always in **milliseconds (13 digits)**. Before comparing, the server converts with `since/1000` to seconds; when returning `nextSince` it converts with `created_at×1000` to milliseconds. The client simply puts `nextSince` back into `since` unchanged.

### 2.3 `msg_type` convention of `kind=4001`

| `msg_type` | Meaning | Counted in `unreadCount` | In `eventList` |
|---|---|---|---|
| `1` | Channel chat message | ✅ (except my own) | ✅ |
| `10` | System gray notice (added to the channel / renamed / admin appointed / disbanded, ...) | ✅ (except my own) | ✅ |
| Other | Other channel event types | ✅ (except my own) | ✅ |

- `unreadCount` **counts all msg_type values** and only **excludes events sent by the user** (`pubkey == myPubkey`);
- `eventList` **returns all msg_type values** (not limited to `1`/`10`), **including the user's own**.

Example of the tag form: `[["p", channelId], ["msg_type", "1"], ["nonce", "..."]]`

## 3. API definition

### 3.1 Path and method

```
POST /api/v1/chat/me/inbox
```

> The path contains the `chat` segment, which groups the channel-related endpoints. **It goes through the encryption middleware**: when the client sends the `x-content-ek` header, the request body / response body are encrypted and decrypted with hybrid AES (the same as the other encrypted endpoints of the project); without it, plaintext. The input is an object, so `POST` is used.

### 3.2 Request

The authentication header provides the `pubkey` of the current user (called `myPubkey`). The body has **two forms**, distinguished by whether `requestId` is present:

**First request** (no `requestId`) - uploads all channels:

```json
{
  "since": 1717497650123,
  "channels": [
    { "chatId": "abc123...", "lastReadAt": 1717497650 },
    { "chatId": "def456...", "lastReadAt": 0 }
  ]
}
```

**Paging request** (with `requestId`) - carries only the session cursor:

```json
{ "requestId": "b1c2...uuid", "page": 2 }
```

| Field | Type | Required | Description |
|---|---|---|---|
| `pubkey` (header) | string | ✅ | `myPubkey` of the current user |
| `since` | int64 | first ✅ | Lower bound of events, **13-digit milliseconds**; the `nextSince` of the previous sync, `0` the first time. Ignored when paging (taken from the session) |
| `channels` | array | first | Cursors of **all** channels; at most 2000 in total; **empty = full enumeration** (the server itself takes the joined channels and treats `lastReadAt` as 0). Ignored when paging |
| `channels[].chatId` | string | ✅ | Local channel ID |
| `channels[].lastReadAt` | int64 | ✅ | Last read timestamp of the channel, in **seconds**; `0` if never read |
| `requestId` | string | paging ✅ | Session ID returned by the first response; sending it enters paging mode |
| `page` | int | paging ✅ | Channel page number (from 1). The first request returns page 1 by default |

Constraints (violating any of them is handled as `4602`):

- First request: total number of `channels` <= 2000 (**may be empty = full enumeration**); when not empty, `chatId` must be non-empty and unique and `lastReadAt` non-negative; `since` non-negative
- Paging: `requestId` non-empty, `page >= 1`
- When `requestId` is present the request is treated as paging mode (`channels`/`since` are ignored)

### 3.3 Response

```json
{
  "code": 200,
  "msg": "success",
  "data": {
    "requestId": "b1c2...uuid",
    "page": 1,
    "totalPages": 5,
    "hasMore": true,
    "nextSince": 1717497826000,
    "list": [
      {
        "chatId": "abc123...",
        "unreadCount": 12,
        "lastEventAt": 1717497826,
        "lastEventId": "ev_id_hex...",
        "eventList": [
          {
            "id": "ev_id_hex...",
            "pubkey": "sender_pubkey_hex...",
            "created_at": 1717497826,
            "kind": 4001,
            "tags": [["p", "abc123..."], ["msg_type", "1"], ["nonce", "..."]],
            "content": "hello",
            "sig": "schnorr_sig_hex..."
          }
        ]
      }
    ]
  }
}
```

| Field | Type | Description |
|---|---|---|
| `data.requestId` | string | Session ID of this round; sent back unchanged when paging |
| `data.page` | int | Current page number |
| `data.totalPages` | int | Total pages = `⌈number of non-empty channels / N⌉` (N defaults to 100; known from the first request; number of non-empty channels = number of member channels after removing the empty ones) |
| `data.hasMore` | bool | `page < totalPages` |
| `data.nextSince` | int64 | `max(created_at) × 1000` of the events in this response (13-digit milliseconds); echoes the session `since` when there are no events. Across pages the client takes the **global maximum** as the `since` of the next round |
| `data.list` | array | The channels of this page (N per page, default 100), member channels only; non-member channels and **channels with no unread and no events are removed before paging in the first request**, so every page is filled with non-empty channels (except the last one) |
| `data.list[].chatId` | string | Channel ID |
| `data.list[].unreadCount` | int | All msg_type values, excluding `pubkey==myPubkey`, **open interval** `> lastReadAt`, real count without an upper limit. `0` when there are no new messages |
| `data.list[].lastEventAt` | int64 | `eventList[0].created_at` (seconds, the latest one); `0` when empty |
| `data.list[].lastEventId` | string | `eventList[0].id`; empty string when empty |
| `data.list[].eventList` | event[] | The **latest, at most 100,** events of the channel since `since`; **closed interval** `created_at >= since/1000`, all msg_type values, `created_at DESC`; `[]` when there are none |

> ⚠️ The closed interval across rounds makes events of the "boundary second" be returned again; the client de-duplicates by `event.id`.

### 3.4 requestId session and paging

- **First request**: the server checks the membership of all `channels` (one `channel_id = ANY()`) and keeps the member channels with their `joined_epoch` and `lastReadAt` (when `channels` is empty it switches to **full enumeration**: `ANY()` is skipped, all channels of `myPubkey` with `left_at IS NULL` are taken directly, `lastReadAt` is set to 0, ordered by `updated_at DESC`); then, **before paging, one lightweight `EXISTS` query removes the empty channels** (no unread and no events, with the same criteria as the real queries); only the **non-empty member channels** together with `pubkey` and `since` are stored temporarily in Redis under the key `requestId` (UUID) (**TTL 10 minutes, bound to the pubkey**), and `requestId` + `totalPages` + the data of page 1 are returned.
- **Paging request**: fetch the session by `requestId` → check that `pubkey` matches → slice out the batch `members[(page-1)*N : page*N]` → query `relay.event` (unread + latest 100 events) → return. Every paging request may also renew the TTL so that the session does not expire while paging.
- **Session invalid**: `requestId` does not exist / expired / `pubkey` does not match → `6703` is returned and the client **sends the whole body again** to start a new round.
- What is stored in Redis are **the request parameters, already checked and with empty channels removed** (non-empty member channels + `joined_epoch` + `lastReadAt` + `since`), not a computed result; every page queries live data. Membership and the empty-channel decision are made only once, in the first request (a snapshot for the duration of the session; if a channel has become empty by the time of paging, it is still removed by the fallback when the page is built).

## 4. Core logic

### 4.1 Membership check and clamping to the join time (no history from before joining)

The first request checks all `channels` with `myPubkey` (`left_at IS NULL`); non-member channels are removed and do not enter the session; member channels are stored in the session together with `joined_epoch` (when `channels` is empty it switches to **full enumeration**: all channels with `left_at IS NULL`, each with `lastReadAt=0`). Both kinds of query additionally clamp to the join time:

```
joined_epoch(seconds) = EXTRACT(EPOCH FROM joined_at)::bigint
unreadCount counts: created_at > lastReadAt       AND created_at >= joined_epoch
eventList includes: created_at >= since/1000      AND created_at >= joined_epoch
                  = created_at >= GREATEST(since/1000, joined_epoch)
```

- Just joined (`since=0` or `since/1000 < joined_epoch`): eventList automatically starts from `joined_epoch`
- Membership is frozen within the session at the time of the first check (a channel quit within the TTL may still be returned, which is acceptable)

### 4.2 Unread count (unreadCount)

- Counts **all msg_type values**, only **excludes the user's own** (`pubkey <> myPubkey`), **open interval** `> lastReadAt`, additionally `>= joined_epoch`
- **Real count without an upper limit** (plain `count(*)`)

### 4.3 Fetching events (eventList) - unchanged

- **No filtering by `msg_type`, the user's own events are not excluded**; **closed interval** `created_at >= since/1000`, additionally `>= joined_epoch`
- Ordered by `created_at DESC`, **capped at `LIMIT 100` per channel** (only the latest are returned; older ones are not sent later, full history backfill is not a goal of this endpoint)
- `lastEventAt/lastEventId = eventList[0]`

### 4.4 Paging and increments

- **Channel paging**: `totalPages = ⌈number of members/100⌉`; `page` is the page number within the member list of the session (the order submitted by the client is kept); `hasMore = page < totalPages`.
- **Event increment (`since`)**: `since` does not change within a session; after going through all pages the client takes `max(created_at)` of all events of this round as the `since` of the next round.
- **`nextSince`**: every response returns `max(created_at)×1000` of the events of the page (echoing the session `since` when there are no events); the client takes the global maximum across pages. **Must be 13-digit milliseconds**.
- **De-duplication**: the closed interval `>= since/1000` makes events of the boundary second overlap across rounds; the client de-duplicates by `event.id`.

## 5. SQL draft

`since_sec = since / 1000` (integer division on the Go side).

### 5.1 Step 1 - membership check in the first request (failure: 6701)

All channels submitted by the client are checked at once and `joined_epoch` is fetched; non-member channels are not returned:

```sql
SELECT channel_id, EXTRACT(EPOCH FROM joined_at)::bigint AS joined_epoch
FROM mosavi_channel.channel_members
WHERE pubkey = $1
  AND channel_id = ANY($2)
  AND left_at IS NULL;
```

When `channels` is empty, **full enumeration** is used instead (`repo.QueryAllJoinedChannels`): no filtering by `ANY()`; all channels `myPubkey` has joined are taken, ordered by `updated_at DESC` (recently active first), and `last_read_at` of every channel is set to 0 in the application layer:

```sql
SELECT channel_id, EXTRACT(EPOCH FROM joined_at)::bigint AS joined_epoch
FROM mosavi_channel.channel_members
WHERE pubkey = $1
  AND left_at IS NULL
ORDER BY updated_at DESC, channel_id;
```

After the membership check and before writing the session, one more lightweight `EXISTS` query removes the empty channels (no unread and no events); only the non-empty member channels (with `joined_epoch`, their respective `last_read_at`, and `since`) are written to the Redis session:

```sql
WITH req AS (
  SELECT u.chat_id, u.last_read_at, u.joined_epoch, u.ord
  FROM unnest($1::text[], $2::bigint[], $3::bigint[])
       WITH ORDINALITY AS u(chat_id, last_read_at, joined_epoch, ord)
)
SELECT r.chat_id
FROM req r
WHERE EXISTS (                                        -- has unread (same criteria as unread_count)
    SELECT 1 FROM relay.event
    WHERE kind = 4001 AND tagvalues && ARRAY[r.chat_id]
      AND created_at > r.last_read_at AND created_at >= r.joined_epoch
      AND pubkey <> $4
  ) OR EXISTS (                                        -- or has events (same criteria as event_list)
    SELECT 1 FROM relay.event
    WHERE kind = 4001 AND tagvalues && ARRAY[r.chat_id]
      AND created_at >= GREATEST($5, r.joined_epoch)
  )
ORDER BY r.ord;
```

### 5.2 Step 2 - unread + latest events per page (failure: 6702)

By `page`, at most 100 member channels are sliced out of the session and split into the parallel arrays `$chat_ids / $last_read_ats / $joined_epochs`:

```sql
WITH req AS (
  SELECT u.chat_id, u.last_read_at, u.joined_epoch, u.ord
  FROM unnest($1::text[], $2::bigint[], $3::bigint[])
       WITH ORDINALITY AS u(chat_id, last_read_at, joined_epoch, ord)
)
SELECT r.chat_id, cnt.unread_count, evs.event_list
FROM req r
CROSS JOIN LATERAL (
  -- unread: all msg_type values, excluding the user's own, open interval, real count without an upper limit
  SELECT count(*) AS unread_count
  FROM relay.event
  WHERE kind = 4001
    AND tagvalues && ARRAY[r.chat_id]
    AND created_at >  r.last_read_at
    AND created_at >= r.joined_epoch
    AND pubkey <> $4
) cnt
CROSS JOIN LATERAL (
  -- events: all msg_type values, including the user's own, closed interval >= since, DESC, capped at 100 per channel
  SELECT json_agg(row_to_json(e.*) ORDER BY e.created_at DESC) AS event_list
  FROM (
    SELECT id, pubkey, created_at, kind, tags, content, sig
    FROM relay.event
    WHERE kind = 4001
      AND tagvalues && ARRAY[r.chat_id]
      AND created_at >= GREATEST($5, r.joined_epoch)
    ORDER BY created_at DESC
    LIMIT 100
  ) e
) evs
ORDER BY r.ord;
```

### 5.3 Notes

- Application layer: an `event_list` of `NULL` is normalized to `[]`; `lastEventAt/lastEventId` are filled from `event_list[0]`; `nextSince = max(created_at)×1000 of the events in this response` (echoing `since` when there are no events).
- **Empty channels are removed before paging**: the first request uses `repo.FilterNonEmptyChannels` (two `EXISTS` clauses, same criteria as the real unread / event queries) to remove the channels with `no unread and no events`; only non-empty channels enter the session and are paged, so that non-empty channels move up from later pages and every page is filled. Building each page still keeps the fallback removal for `unread_count==0 && event_list is empty`, which handles channels turning from non-empty to empty during the session.
- After the first check only member channels are stored in the session; paging only queries `relay.event` and no longer queries `channel_members`.
- ⚠️ **Cross-schema**: `mosavi_channel.channel_members` and `relay.event` are in the same instance but in different schemas; the DB user needs SELECT permission on both.

## 6. Required DDL

```sql
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_event_channel_msg
  ON relay.event USING GIN (tagvalues)
  WHERE kind = 4001;
```

Reasons:

- The GIN index on `tagvalues` over the whole table covers all kinds and is diluted by high-cardinality kinds such as the `1059` gift-wrap
- A separate partial GIN for `4001` is small, stays in `shared_buffers` easily and matches precisely
- It follows the style of the existing `event_kind1059_*` family of partial indexes

Compare `EXPLAIN ANALYZE` of the §5.2 query before and after creating the index and confirm that the planner switches to `idx_event_channel_msg`.

## 7. Request, session and limits

- The first `channels` has a **limit of 2000 in total** (more → `4602`); the client uploads all channels at once; **empty = full enumeration mode** (the server itself takes all joined channels and treats `lastReadAt` as 0)
- **N channels per page** (`config.Basic.ChatInboxPageSize`, default 100); `totalPages` is returned at this granularity by the first request; the client pages through by `page`
- **Channels with no unread and no events are removed before paging**; only non-empty channels take part in paging, so every page is filled with non-empty channels (except the last one); `totalPages` is computed from the **number of non-empty channels**
- The `requestId` session is stored in Redis, **TTL 10 minutes** (paging can renew it); when invalid → `6703`, the client sends the whole body again
- `eventList` of every channel has a **fixed limit of 100** (latest first); full history backfill is not a goal of this endpoint
- `unreadCount` is the **real count, without an upper limit**

## 8. Response codes

The existing Mosavi-Api-Service conventions are followed: responses uniformly use `res.Result[T]{Code, Msg, Data}`; error codes are collected in `internal/model/xerror/error.go`, with the range 6700-6710 for the channel domain; the success code is uniformly `200`.

### 8.1 Reused common codes

| Code | Constant | Scenario |
|---|---|---|
| 200 | `Success` | Success |
| 4601 | `RequestParamsFormatError` | JSON binding of the body failed |
| 4602 | `RequestParamsValidateError` | More than 2000 `channels` in the first request, empty / duplicate `chatId`, negative `since`/`lastReadAt`/`page`, missing `requestId` when paging (empty `channels` = full enumeration, which is valid) |
| 4604 | `InvalidRequestHeaderError` | Missing pubkey header |

### 8.2 Channel-domain error codes (6700-6710)

| Code | Constant | Scenario | Client handling |
|---|---|---|---|
| 6701 | `ChannelInboxMemberQueryFailure` | Membership check failed (`mosavi_channel.channel_members`) | Retry |
| 6702 | `ChannelInboxEventQueryFailure` | Querying channel messages failed (`relay.event`) | Retry |
| 6703 | `ChannelInboxSessionExpired` | `requestId` does not exist / expired / pubkey does not match | **Send the whole body again** and start a new round |

```go
var (
    // channel message aggregation / Inbox (6700-6710) - channel domain
    ChannelInboxMemberQueryFailure = &Error{Code: 6701, Msg: "Failed to query joined channels"}
    ChannelInboxEventQueryFailure  = &Error{Code: 6702, Msg: "Failed to query channel messages"}
    ChannelInboxSessionExpired     = &Error{Code: 6703, Msg: "inbox session expired, please retry with full body"}
)
```

### 8.3 Swagger annotations of the handler

```go
// @Success 200 {object} res.Result[res.ChatInboxResponse]
// @Failure 4601 {object} xerror.Error "request params format error"
// @Failure 4602 {object} xerror.Error "invalid parameters / more than 2000 channels / missing requestId when paging"
// @Failure 4604 {object} xerror.Error "missing pubkey header"
// @Failure 6701 {object} xerror.Error "membership check query failed"
// @Failure 6702 {object} xerror.Error "channel message query failed"
// @Failure 6703 {object} xerror.Error "session expired, the whole body must be sent again"
// @Router /api/v1/chat/me/inbox [post]
```

## 9. Edge cases

| Scenario | Behaviour |
|---|---|
| None of the first `channels` is a member channel | `list:[]`, `totalPages=0`, `hasMore=false`, `requestId` is still returned, `nextSince=` the request `since` |
| A channel is not a member channel / has been quit | The channel is removed from the result and does not enter the session (no error) |
| Paging with an expired / unknown `requestId` / mismatching pubkey | `6703`, the client sends the whole body again |
| Paging with `page > totalPages` | `list:[]`, `hasMore=false` (no error) |
| The first `channels` is empty / missing | **Full enumeration mode**: the server takes all joined channels (`lastReadAt=0`) and returns them paged; with no joined channels `list:[]`, `totalPages=0`, still with `requestId` |
| More than 2000 `channels` in the first request | `4602` |
| A channel has new chat messages | `unreadCount>=1`, the events are in `eventList` |
| A channel only has new gray notices / other msg_type values | `unreadCount>=1` (all msg_type values are counted), the events are in `eventList` |
| A channel has unread messages but no new events on this page | An entry is still returned: `eventList=[]`, `unreadCount>=1` |
| A channel has no unread and no new events | **No entry** (removed before paging in the first request, takes no page slot) |
| A page would have contained empty channels | Empty channels are removed before paging and non-empty channels **move up** from the next page, so the page is filled (except the last one) |
| Only the user sent new messages | `unreadCount=0`, the events are in `eventList` |
| A channel has more than 100 new events since `since` | Only the latest 100 are returned; older ones are not sent later (D-19) |
| An event with `created_at == since/1000` | In `eventList` (closed interval); the client de-duplicates by `id` |
| 100 or more new chat messages | `unreadCount` is the real count (may exceed 100) |

## 10. Decision records

| No. | Decision | Status |
|---|---|---|
| D-1 | The endpoint belongs to **Mosavi-Api-Service** (cross-schema read of `mosavi_channel.channel_members`) | ✅ decided |
| D-2 | ~~System gray notices (`msg_type=10`) are not counted in `unreadCount`~~ → **all msg_type values are counted** in `unreadCount` (only the user's own are excluded) (changed) | ✅ decided |
| D-3 | ~~Member channels without new events also get an entry~~ → **channels with no unread and no events are not put into `list`** (an entry only when `unreadCount>0` or there are events) (changed) | ✅ decided |
| D-4 | `lastReadAt` is in **seconds** and **only** drives `unreadCount` | ✅ decided |
| D-5 | ~~No server-side paging~~ ~~page offset enumeration by channel~~ → **requestId session paging** (the first request uploads all channels and stores them in Redis, paging sends `{requestId,page}`) (changed) | ✅ decided |
| D-6 | The server keeps the **membership check + `joined_at` clamp** | ✅ decided |
| D-7 | Method `POST`, path `/api/v1/chat/me/inbox`; ~~not encrypted~~ → **goes through the encryption middleware** (hybrid AES encryption / decryption with `x-content-ek`, otherwise plaintext) (changed) | ✅ decided |
| D-8 | `created_at`/`lastReadAt`/`lastEventAt` in **seconds**; `since`/`nextSince` in **milliseconds**, the server uses `/1000` and returns `×1000` | ✅ decided |
| D-9 | `unreadCount` is the real count without an upper limit; `eventList` holds the latest 100 per channel with the lower bound `since` | ✅ decided |
| D-10 | `event.pubkey == myPubkey` is **not counted** in `unreadCount` but is still in `eventList` | ✅ decided |
| D-11 | `unreadCount` uses the open interval `> lastReadAt`; `eventList` the closed interval `>= since/1000` | ✅ decided |
| D-12 | New global lower bound of events `since` (13-digit ms), used **only** as the lower bound of `eventList`; `0` the first time | ✅ decided |
| D-13 | Paging uses a **requestId session**: the larger first body is stored temporarily in Redis, afterwards only `{requestId,page}` is sent; at most N channels per page; TTL 10 minutes, on expiry `6703` and resend (changed) | ✅ decided |
| D-14 | `eventList` returns **all msg_type values**; `unreadCount` also **counts all msg_type values** (only the user's own are excluded) (changed) | ✅ decided |
| D-15 | `eventList` per channel: `created_at DESC`, closed interval `>= since/1000`, capped at 100; de-duplicated by `id` across rounds | ✅ decided |
| D-16 | The response is grouped per channel `list:[{chatId, unreadCount, lastEventAt, lastEventId, eventList}]`; `lastEvent* = eventList[0]` | ✅ decided |
| D-17 | Two forms of the request body (first `{since, channels:[all]}` / paging `{requestId, page}`); response `{requestId, page, totalPages, hasMore, nextSince, list}` (changed) | ✅ decided |
| D-18 | ~~Full enumeration mode removed; the first `channels` is required and non-empty~~ → **an empty `channels` is full enumeration mode again**; when not empty the uploaded list is still checked, at most 2000 in total (changed, see D-24) | ✅ decided |
| D-19 | `eventList` of every channel is capped at the **latest 100**; **complete event history backfill is not a goal of this endpoint** | ✅ decided |
| D-20 | The `requestId` session stores the **checked request parameters** (member channels + `joined_epoch` + `lastReadAt` + `since`), not a computed snapshot; membership is checked only once; new session-invalid code 6703 | ✅ decided |
| D-21 | The number of channels per page N becomes **configurable** (`config.Basic.ChatInboxPageSize`, default 100), which makes integration testing easier | ✅ decided |
| D-22 | **Channels with no unread and no events are not put into `list`** (an entry only when `unreadCount>0` or there are events), to reduce the response size | ✅ decided |
| D-23 | The removal of empty channels **moves before paging**: the first request removes empty channels with a lightweight `EXISTS` (`repo.FilterNonEmptyChannels`), and only non-empty channels enter the session and are paged, so that non-empty channels **move up** from later pages and every page is filled; `totalPages` is computed from the **number of non-empty channels**; building each page keeps the fallback removal for channels that become empty during the session | ✅ decided |
| D-24 | An empty first `channels` **= full enumeration mode**: the server takes all channels `myPubkey` has joined (`left_at IS NULL`, `updated_at DESC`), treats `lastReadAt` of every channel as 0 (all events after joining that are not the user's own count as unread), then applies the removal of empty channels before paging + paging; with no joined channels an empty `list` is returned (still with `requestId`). New `repo.QueryAllJoinedChannels` | ✅ decided |

## 11. Acceptance criteria

### 11.1 Functionality

- [ ] The first request returns `requestId` + `totalPages` + page 1; paging with `{requestId, page}` returns the corresponding page
- [ ] Paging does not need `channels`/`since` to be sent again (taken from the session)
- [ ] `requestId` expired / pubkey mismatch → `6703`; sending the whole body again recovers
- [ ] `page > totalPages` → `list:[]`, `hasMore=false` (no error)
- [ ] Non-member / quit channels are removed from the result and do not enter the session
- [ ] `unreadCount`: all msg_type values, excluding the user's own, open interval `> lastReadAt`, real count without an upper limit
- [ ] `eventList`: all msg_type values, `created_at DESC`, `>= since/1000`, length <= 100; with more than 100 new events only the latest 100 are returned
- [ ] After going through all pages the client uses the global `max(created_at)` of the events of this round as the `since` of the next round; de-duplication by `id` across rounds leaves no duplicates
- [ ] More than 2000 `channels` in the first request / empty or duplicate `chatId` / negative `since`, `lastReadAt`, `page` → `4602`
- [ ] Empty `channels` in the first request → full enumeration (the server takes all joined channels, `lastReadAt=0`); no joined channels → `list:[]`, `totalPages=0`, still with `requestId`

### 11.2 Performance

- [ ] A request for one page of 100 channels / none with new events: p95 < 200 ms
- [ ] A request for one page of 100 channels / 20 of them with new events: p95 < 300 ms
- [ ] With the partial GIN in place, `EXPLAIN` of §5.2 hits `idx_event_channel_msg`

### 11.3 Monitoring

- [ ] Dashboard for request volume / error rate / latency / rate of `6703` session invalidations
- [ ] Average / p95 number of channels in first requests, average number of pages, number of Redis sessions

## 12. Implementation order

1. Apply the DDL (§6) and confirm with `EXPLAIN` that the planner chooses the new index
2. Confirm the cross-schema SELECT permissions (`mosavi_channel.channel_members` + `relay.event`)
3. Redis session storage (`infra`): `set/get/del` + TTL, value=`{pubkey, since, members:[{chatId,lastReadAt,joinedEpoch}]}`
4. Request / response DTOs: request body `{since, channels, requestId, page}`, response `ChatInboxResponse{requestId, page, totalPages, hasMore, nextSince, list}`; new error code 6703
5. service: the two branches first request (membership check / **full enumeration when `channels` is empty** → **remove empty channels before paging** → store the session → page 1) / paging (read the session → slice → query); `computeNextSince`
6. repo: step 1 membership check (unchanged) + step 1a `QueryAllJoinedChannels` (full enumeration of the joined channels when `channels` is empty) + step 1.5 `FilterNonEmptyChannels` (two `EXISTS` clauses remove empty channels) + step 2 unread + latest 100 events per page (`GREATEST(since_sec, joined)`, `DESC LIMIT 100`)
7. Unit tests (the edge cases of §9, in particular session invalidation 6703, page out of range, the cut at 100 per channel, de-duplication across rounds) + integration tests
8. Integration with the clients (full upload and paging on cold start, no new events when switching between foreground and background)

## 13. Related

- Channel service: Mosavi-Channel-Service (`mosavi_channel.channel_members`, the definition of the `kind=4001` gray notices; clients obtain the channel list through `GET /api/v1/me/channels`)
