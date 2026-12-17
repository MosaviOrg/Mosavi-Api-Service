package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// ProfileMigrationState holds the schema definition for the
// mosavi_user.profile_migration_state table - a single-row cursor that supports resuming the backfill from a checkpoint.
// It always operates on the single record with id=1.
type ProfileMigrationState struct {
	ent.Schema
}

// Annotations fixes the table name to the singular profile_migration_state (overriding ent's default pluralization).
func (ProfileMigrationState) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "profile_migration_state"},
	}
}

// Fields of the ProfileMigrationState.
func (ProfileMigrationState) Fields() []ent.Field {
	return []ent.Field{
		// Default int id; the business logic always uses the single row with id=1
		field.String("last_event_id").
			Optional().
			Comment("cursor: last processed relay.event id"),
		field.Int64("last_created_at").
			Default(0).
			Comment("cursor: last processed relay.event created_at (unix seconds)"),
		field.Int64("processed_count").
			Default(0).
			Comment("total rows processed so far"),
		field.Int64("updated_at").
			DefaultFunc(func() int64 { return time.Now().Unix() }).
			UpdateDefault(func() int64 { return time.Now().Unix() }).
			Comment("last update time (unix seconds)"),
	}
}
