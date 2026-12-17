package infra

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/go-redis/redis"
)

const (
	inboxSessionPrefix = "chat_inbox:session:"
	// InboxSessionTTL is the lifetime of the channel inbox paging session
	InboxSessionTTL = 10 * time.Minute
)

// InboxSessionMember is a member channel within the session (already passed the membership check).
type InboxSessionMember struct {
	ChatID      string `json:"chatId"`
	LastReadAt  int64  `json:"lastReadAt"`
	JoinedEpoch int64  `json:"joinedEpoch"`
}

// InboxSession is the channel inbox paging session.
// The first request stages the validated input (member channels + since) in Redis, and paging queries slice it by page;
// what is stored is the input rather than computed results, so each page queries live data.
type InboxSession struct {
	Pubkey  string               `json:"pubkey"`
	Since   int64                `json:"since"`
	Members []InboxSessionMember `json:"members"`
}

// SetInboxSession writes the session (requestID is the key).
func (r *Redis) SetInboxSession(requestID string, session InboxSession, ttl time.Duration) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return r.Client.Set(inboxSessionPrefix+requestID, data, ttl).Err()
}

// GetInboxSession reads the session. A missing / expired key returns (nil, nil) (the caller treats it as an invalid session);
// any other Redis error returns (nil, err).
func (r *Redis) GetInboxSession(requestID string) (*InboxSession, error) {
	data, err := r.Client.Get(inboxSessionPrefix + requestID).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s InboxSession
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// ExtendInboxSessionTTL renews the TTL while paging so that it does not expire midway (best-effort).
func (r *Redis) ExtendInboxSessionTTL(requestID string, ttl time.Duration) error {
	return r.Client.Expire(inboxSessionPrefix+requestID, ttl).Err()
}
