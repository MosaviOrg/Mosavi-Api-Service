package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// DisappearingMessage holds the schema definition for the DisappearingMessage entity.
type DisappearingMessage struct {
	ent.Schema
}

// Fields of the DisappearingMessage.
func (DisappearingMessage) Fields() []ent.Field {
	return []ent.Field{
		field.String("event_id").
			Unique().
			Comment("The Nostr event ID"),
		field.Int("ttl_seconds").
			Comment("Time-to-live in seconds"),
		field.Time("expiration").
			Comment("When the message should expire"),
		field.Time("created_at").
			Default(time.Now).
			Immutable().
			Comment("When the event was created"),
	}
}

// Edges of the DisappearingMessage.
func (DisappearingMessage) Edges() []ent.Edge {
	return nil
}

// Annotations of the DisappearingMessage
func (DisappearingMessage) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{
			Table: "dismsg_messages",
		},
	}
}

// Indexes of the DisappearingMessage.
func (DisappearingMessage) Indexes() []ent.Index {
	return []ent.Index{
		// Index on event_id, used for fast lookup
		index.Fields("event_id"),
		// Index on expiration, used to clean up expired messages
		index.Fields("expiration"),
		// Index on created_at, used for time-range queries
		index.Fields("created_at"),
	}
}
