package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// DisappearingMessageUserStatus holds the schema definition for the DisappearingMessageUserStatus entity.
type DisappearingMessageUserStatus struct {
	ent.Schema
}

// Fields of the DisappearingMessageUserStatus.
func (DisappearingMessageUserStatus) Fields() []ent.Field {
	return []ent.Field{
		field.String("event_id").
			Comment("The Nostr event ID"),
		field.String("user_pubkey").
			Comment("The user's public key"),
		field.Time("created_at").
			Default(time.Now).
			Immutable().
			Comment("When the message was first read"),
		field.Time("burn_at").
			Comment("When the message should be burned"),
	}
}

// Edges of the DisappearingMessageUserStatus.
func (DisappearingMessageUserStatus) Edges() []ent.Edge {
	return nil
}

// Annotations of the DisappearingMessageUserStatus
func (DisappearingMessageUserStatus) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{
			Table: "dismsg_user_status",
		},
	}
}

// Indexes of the DisappearingMessageUserStatus.
func (DisappearingMessageUserStatus) Indexes() []ent.Index {
	return []ent.Index{
		// Composite primary key index
		index.Fields("event_id", "user_pubkey").
			Unique(),
		// Index on burn_at, used to clean up expired messages
		index.Fields("burn_at"),
		// Index on created_at, used for time-range queries
		index.Fields("created_at"),
		// Index on user_pubkey, used for user queries
		index.Fields("user_pubkey"),
	}
}
