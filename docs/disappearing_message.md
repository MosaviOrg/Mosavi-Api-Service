# Disappearing Message - business logic specification

## 1. Overview

The "Disappearing Message" feature module, implemented on top of the Nostr protocol. A message has a validity period (TTL); once a user opens it, an independent burn timer is set. When the timer expires the message enters the `expired` state and can no longer be viewed.

## 2. Data model

### 2.1 DisappearingMessage (table: `dismsg_messages`)

Stores the information of the message itself.

| Field | Type | Constraints | Description |
|---|---|---|---|
| `id` | int | PK, auto | Auto-increment primary key |
| `event_id` | string | Unique, Index | Nostr event ID |
| `ttl_seconds` | int | - | Lifetime of the message (seconds) |
| `expiration` | time | Index | Absolute expiry time of the message |
| `created_at` | time | Immutable, Index | Record creation time |

### 2.2 DisappearingMessageUserStatus (table: `dismsg_user_status`)

Stores the opened state of a message for each user.

| Field | Type | Constraints | Description |
|---|---|---|---|
| `id` | int | PK, auto | Auto-increment primary key |
| `event_id` | string | Unique(event_id, user_pubkey) | Nostr event ID |
| `user_pubkey` | string | Index | User public key |
| `created_at` | time | Immutable, Index | Time of opening |
| `burn_at` | time | Index | Scheduled destruction time of the message |

**Composite unique index**: `(event_id, user_pubkey)` - prevents more than one open record of the same user for the same message.

## 3. Message state (State)

A message is in one of the following three states:

| State | Value | Description |
|---|---|---|
| Unread | `unread` | The message exists and is within its validity period, but this user has not opened it yet |
| Read | `read` | The user has opened it and the burn timer has not expired yet |
| Expired | `expired` | The message does not exist, is past its validity period, or the burn timer has expired |

### 3.1 State transition diagram

```mermaid
stateDiagram-v2
    [*] --> expired : message does not exist

    unread --> read : open (UpdateStatus)\nburnAt <= expiration
    unread --> expired : expiration reached\nor burnAt > expiration
    read --> expired : burn_at reached\nor expiration reached

    expired --> [*]

    note right of unread : message exists and is within its validity period\nnot opened by the user yet
    note right of read : opened by the user\nburn timer not expired
    note right of expired : final state, cannot be restored
```

**Important**: state transitions are one-way. A message that has become `expired` cannot be restored.

## 4. API endpoints

### 4.1 `POST /api/v1/dismsg/status` - get message states

#### 4.1.1 Request

**Header:**

| Header | Required | Description |
|---|---|---|
| `Pubkey` | Yes | User public key |

**Body:**
```json
{
  "events": ["event_id_1", "event_id_2"]
}
```

| Field | Type | Validation | Description |
|---|---|---|---|
| `events` | `[]string` | required, every element required as well | List of event IDs whose state is queried |

#### 4.1.2 Response

```json
{
  "code": 0,
  "msg": "getDisappearingMessageStatusSuccess",
  "data": {
    "results": [
      { "id": "event_id_1", "state": "unread" },
      { "id": "event_id_2", "state": "read", "burnAt": 1700000000 },
      { "id": "event_id_3", "state": "expired" }
    ]
  }
}
```

| Field | Type | Description |
|---|---|---|
| `id` | string | Event ID |
| `state` | string | `unread` / `read` / `expired` |
| `burnAt` | int64 (optional) | UNIX timestamp of the scheduled destruction. Only returned in the `read` state; omitted for `unread`/`expired` |

#### 4.1.3 Sequence diagram

```mermaid
sequenceDiagram
    actor Client as Client
    participant Ctrl as Controller
    participant Svc as Service
    participant Repo as Repo
    participant MsgDB as dismsg_messages
    participant StatusDB as dismsg_user_status

    Client->>Ctrl: POST /dismsg/status<br/>Header: Pubkey<br/>Body: { events: [...] }

    Ctrl->>Ctrl: validate the request body
    alt validation failed
        Ctrl-->>Client: RequestParamsFormatError
    end

    Ctrl->>Ctrl: if events has more than 100 items, keep the first 100
    Ctrl->>Ctrl: check the Pubkey header
    alt Pubkey is empty
        Ctrl-->>Client: InvalidRequestHeaderError
    end

    Ctrl->>Svc: GetStatus(userPubkey, events)
    Svc->>Svc: de-duplicate the event IDs (keeping the order)

    Svc->>Repo: GetMessagesStatus(userPubkey, uniqueEventIDs)

    par parallel queries
        Repo->>MsgDB: SELECT WHERE event_id IN (...)
        MsgDB-->>Repo: messages[]
    and
        Repo->>StatusDB: SELECT WHERE user_pubkey = ? AND event_id IN (...)
        StatusDB-->>Repo: userStatuses[]
    end

    Repo->>Repo: build statusMap[event_id] = userStatus

    loop for every message
        alt UserStatus exists (opened)
            alt expiration > now AND burn_at > now
                Repo->>Repo: state = "read", set burnAt
            else
                Repo->>Repo: state = "expired"
            end
        else UserStatus does not exist (not opened)
            alt expiration > now
                Repo->>Repo: state = "unread"
            else
                Repo->>Repo: state = "expired"
            end
        end
    end

    loop for every requested event ID that is not in the DB
        Repo->>Repo: state = "expired"
    end

    Repo-->>Svc: map[eventID] → statusResult
    Svc->>Svc: Map → Array conversion (keeping the de-duplicated order)
    Svc-->>Ctrl: []MessageStatusResult

    Ctrl-->>Client: 200 OK { results: [...] }
```

#### 4.1.4 Business logic in detail

```
1. Validate the format of the request body
2. If events has more than 100 items, keep the first 100
3. Check that the Pubkey header is present (error if empty)
4. De-duplicate the list of event IDs (keeping the order of appearance)
5. Batch query the dismsg_messages table by event_id
6. Batch query the dismsg_user_status table by (user_pubkey, event_id)
7. Determine the state of every message by the following rules:

   a. A UserStatus record exists (= opened):
      - message.expiration > now AND userStatus.burn_at > now
        → state = "read", burnAt is returned
      - Otherwise → state = "expired"

   b. No UserStatus record exists (= not opened):
      - message.expiration > now
        → state = "unread" (burnAt is not returned)
      - message.expiration <= now
        → state = "expired"

   c. The record does not exist in dismsg_messages:
      → state = "expired"

8. Build and return the response in the order of the de-duplicated event IDs
```

---

### 4.2 `POST /api/v1/dismsg/open` - open messages (state update)

#### 4.2.1 Request

**Header:**

| Header | Required | Description |
|---|---|---|
| `Pubkey` | Yes | User public key |

**Body:**
```json
{
  "events": [
    { "id": "event_id_1", "burnAt": 1700000000 },
    { "id": "event_id_2", "burnAt": 1700003600 }
  ]
}
```

| Field | Type | Description |
|---|---|---|
| `events[].id` | string | ID of the event to open |
| `events[].burnAt` | int64 | Scheduled destruction time specified by the client (UNIX timestamp) |

#### 4.2.2 Response

```json
{
  "code": 0,
  "msg": "updateDisappearingMessageStatusSuccess",
  "data": {
    "results": [
      { "id": "event_id_1", "state": "read", "burnAt": 1700000000 },
      { "id": "event_id_2", "state": "expired" }
    ]
  }
}
```

#### 4.2.3 Sequence diagram

```mermaid
sequenceDiagram
    actor Client as Client
    participant Ctrl as Controller
    participant Svc as Service
    participant Repo as Repo
    participant MsgDB as dismsg_messages
    participant StatusDB as dismsg_user_status

    Client->>Ctrl: POST /dismsg/open<br/>Header: Pubkey<br/>Body: { events: [{id, burnAt}, ...] }

    Ctrl->>Ctrl: validate the request body
    alt validation failed
        Ctrl-->>Client: RequestParamsFormatError
    end

    Ctrl->>Ctrl: if events has more than 100 items, keep the first 100
    Ctrl->>Ctrl: check the Pubkey header
    alt Pubkey is empty
        Ctrl-->>Client: InvalidRequestHeaderError
    end

    Ctrl->>Svc: UpdateStatus(userPubkey, events)
    Svc->>Svc: de-duplicate the events (first occurrence of each ID wins)

    Svc->>Repo: UpdateMessagesStatus(userPubkey, uniqueEvents)

    par parallel queries
        Repo->>MsgDB: SELECT WHERE event_id IN (...)
        MsgDB-->>Repo: messages[]
    and
        Repo->>StatusDB: SELECT WHERE user_pubkey = ? AND event_id IN (...)
        StatusDB-->>Repo: existingStatuses[]
    end

    Repo->>Repo: build statusMap[event_id] = existingStatus

    Note over Repo: handle messages that already have a UserStatus (idempotency)
    loop for every existingStatus
        alt burn_at > now
            Repo->>Repo: state = "read", return the existing burnAt
        else burn_at <= now
            Repo->>Repo: state = "expired"
        end
    end

    Note over Repo: handle messages without a UserStatus (newly opened)
    loop for every message (skipping those that already have a status)
        alt message.expiration <= now
            Repo->>Repo: state = "expired", skip
        else request.burnAt > message.expiration
            Repo->>Repo: state = "expired", skip
        else normal case
            Repo->>Repo: add to the bulk create list<br/>state = "read", burnAt = request.burnAt
        end
    end

    opt there are new records to create
        Repo->>StatusDB: Bulk INSERT of the new UserStatus records
        StatusDB-->>Repo: OK
    end

    loop for every requested event ID that is not in the DB
        Repo->>Repo: state = "expired"
    end

    Repo-->>Svc: map[eventID] → statusResult
    Svc->>Svc: Map → Array conversion (keeping the de-duplicated order)
    Svc-->>Ctrl: []MessageStatusResult

    Ctrl-->>Client: 200 OK { results: [...] }
```

#### 4.2.4 Business logic in detail

```
1. Validate the format of the request body
2. If events has more than 100 items, keep the first 100
3. Check the Pubkey header
4. De-duplicate the event list (when the same ID appears several times, the first occurrence is used)
5. Batch query the dismsg_messages table by event_id
6. Batch query the dismsg_user_status table by (user_pubkey, event_id)

7. When a UserStatus record already exists (= opened):
   → no update (guarantees idempotency)
   - userStatus.burn_at > now → state = "read", the existing burnAt is returned
   - userStatus.burn_at <= now → state = "expired"

8. When there is no UserStatus record, decide as follows:

   a. message.expiration <= now (the message itself has expired):
      → state = "expired", no record is created

   b. request.burnAt > message.expiration (the specified burnAt is beyond the validity period of the message):
      → state = "expired", no record is created

   c. Otherwise (normal case):
      → create a new record in dismsg_user_status
        - event_id = message.event_id
        - user_pubkey = the Pubkey of the request header
        - burn_at = request.burnAt
      → state = "read", burnAt is returned

9. The newly created records are saved in one go with a bulk insert
10. Event IDs that do not exist in dismsg_messages → state = "expired"
11. Build and return the response in the order of the de-duplicated events
```

## 5. Common specifications

### 5.1 Request limit

- At most **100** event IDs are processed per request
- Beyond 100, only the first 100 are processed (no error)

### 5.2 De-duplication

- Duplicate event IDs within the same request are de-duplicated automatically
- De-duplication keeps the order of appearance (the first occurrence is used)
- The response contains only the unique event IDs after de-duplication

### 5.3 Handling of messages that do not exist

- For event IDs that do not exist in the `dismsg_messages` table, `state = "expired"` is always returned
- No error is raised; it is returned as a normal response

### 5.4 Independence between users

- The opened state of a message is managed independently per user
- User A opening a message does not affect the state of the same message for user B
- Every user has an independent `burn_at` timer

### 5.5 Idempotency of opening

- When an open request is sent again for a message that is already opened:
  - No new record is created
  - The original `burn_at` stays unchanged (it is not overwritten)
  - The current state is returned (`read` or `expired`)

## 6. Error handling

| Error condition | Error code | Description |
|---|---|---|
| Request body parse error | `RequestParamsFormatError` | The JSON is malformed or a required field is missing |
| Missing Pubkey header | `InvalidRequestHeaderError` | The `Pubkey` header is empty or not set |
| Database error | Service error | Database access errors are returned directly |

## 7. Architecture

### 7.1 Layers

```mermaid
graph TD
    Client[Client] --> Ctrl[Controller<br/>disappearing_message.go]
    Ctrl --> Svc[Service<br/>disappearing_message.go]
    Svc --> Repo[Repo<br/>disappearing_message.go]
    Repo --> DB[(MossDBClient)]

    subgraph Controller responsibilities
        C1[Request parameter validation]
        C2[Truncation at the limit of 100]
        C3[Pubkey header check]
        C4[Building the response]
    end

    subgraph Service responsibilities
        S1[De-duplication of event IDs / events]
        S2[Map → Array conversion<br/>keeping the order]
    end

    subgraph Repo responsibilities
        R1[Batch database queries]
        R2[State decision logic]
        R3[Bulk insert of new records]
        R4[expired handling of<br/>non-existent messages]
    end
```

### 7.2 Dependency injection (DI)

```mermaid
graph LR
    FX[uber/fx DI Container] --> Ctrl[Controller]
    FX --> Svc[Service]
    FX --> Repo[Repo]
    FX --> DB[MossDBClient]

    Ctrl -->|depends on| Svc
    Svc -->|depends on| Repo
    Repo -->|depends on| DB
```

## 8. Test cases

| Test case | What is verified |
|---|---|
| Unread valid message | An unopened message within its validity period returns `unread`; after opening it returns `read` + `burnAt` |
| Expired message | A message past its validity period always returns `expired` |
| Read, not expired | An opened message whose burn timer has not expired returns `read` + the original `burnAt`; opening again does not change the value |
| Read, burn_at expired | An opened message whose burn timer has expired returns `expired` |
| burnAt > expiration | `expired` is returned when burnAt is beyond the validity period of the message |
| Independence between users | User A opening a message does not affect the state for user B |
| Duplicate event IDs | Duplicate IDs are removed automatically, the first occurrence is used |
| Invalid update of an existing valid state | An existing valid burn_at is not overwritten by an invalid burnAt |
| Short-TTL message | Verifies the `read` → `expired` transition before and after burn_at |
| Non-existent message | An event ID that does not exist in the database returns `expired` |
| Limit of 100 | A request with 101 items is truncated to 100 |
| Missing Pubkey | A request without the header returns an error |
