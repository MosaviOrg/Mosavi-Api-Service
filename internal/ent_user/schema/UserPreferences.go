package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// UserPreferences holds the schema definition for the mosavi_user.user_preferences table.
// User-level preferences (phase 1: only require_approval); the primary key is the user pubkey.
// Source of truth: the table definition document (moved from the channel database mosavi_channel, structure unchanged).
type UserPreferences struct {
	ent.Schema
}

// Annotations fixes the table name to the singular user_preferences (overriding ent's default pluralization).
func (UserPreferences) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "user_preferences"},
	}
}

// Fields of the UserPreferences.
func (UserPreferences) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			StorageKey("pubkey").
			SchemaType(map[string]string{dialect.Postgres: "char(64)"}).
			NotEmpty().
			Immutable().
			Comment("User pubkey (primary key, hex char(64))"),
		field.Bool("require_approval").
			Default(false).
			Comment("Requires my permission when pulling me into a channel (default false)"),
		field.Time("created_at").
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}).
			Default(time.Now).
			Immutable().
			Annotations(entsql.DefaultExpr("now()")).
			Comment("Time of first write"),
		field.Time("updated_at").
			SchemaType(map[string]string{dialect.Postgres: "timestamptz"}).
			Default(time.Now).
			Annotations(entsql.DefaultExpr("now()")).
			Comment("Preference changes are assigned now explicitly by the write path (does not rely on ent autoUpdate, consistent with the channel-side upsert timing)"),
	}
}
