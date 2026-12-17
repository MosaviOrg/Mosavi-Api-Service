package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// UserFirstSeen holds the schema definition for relay user first seen times.
type UserFirstSeen struct {
	ent.Schema
}

// Fields of the UserFirstSeen.
func (UserFirstSeen) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			StorageKey("pubkey").
			NotEmpty().
			Immutable().
			Comment("User pubkey (primary key)"),
		field.Int("first_seen_at").
			NonNegative().
			Comment("First seen timestamp from relay.event.created_at"),
		field.Int64("inserted_at").
			DefaultFunc(func() int64 { return time.Now().Unix() }).
			Immutable().
			Comment("Time when this record was inserted (unix seconds)"),
	}
}
