package schema

import (
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ChatEphemeralConfig holds the schema definition for ephemeral message settings.
type ChatEphemeralConfig struct {
	ent.Schema
}

func (ChatEphemeralConfig) Fields() []ent.Field {
	return []ent.Field{
		field.String("type").
			NotEmpty().
			Comment(`Type of conversation, e.g., "group" or "dm"`),
		field.String("chat_id").
			NotEmpty().
			Comment("Key identifying the conversation. For group: group_id; for dm: sha256(sorted(pubkeyA + pubkeyB))"),
		field.Bool("enabled").
			Default(false).
			Comment("Whether ephemeral mode is enabled"),
		field.Int64("ttl_secs").
			Default(0).
			Comment("Time to live for messages in seconds"),
		field.Int64("created_at").
			DefaultFunc(func() int64 { return time.Now().UnixMilli() }).
			Comment("Creation timestamp"),
		field.Int64("updated_at").
			UpdateDefault(func() int64 { return time.Now().UnixMilli() }).
			DefaultFunc(func() int64 { return time.Now().UnixMilli() }).
			Comment("Last updated timestamp"),
	}
}

// Edges of the ChatEphemeralConfig.
func (ChatEphemeralConfig) Edges() []ent.Edge {
	return nil
}

// Annotations of the ChatEphemeralConfig
func (ChatEphemeralConfig) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{
			Table: "chat_ephemeral_configs",
		},
	}
}

func (ChatEphemeralConfig) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("chat_id").
			Unique(),
	}
}
