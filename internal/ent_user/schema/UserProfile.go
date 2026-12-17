package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// UserProfile holds the schema definition for the mosavi_user.user_profile table.
// Backfilled from Nostr kind=0 events (profile metadata); the primary key is the user pubkey.
type UserProfile struct {
	ent.Schema
}

// Annotations fixes the table name to the singular user_profile (overriding ent's default pluralization).
func (UserProfile) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "user_profile"},
	}
}

// Fields of the UserProfile.
func (UserProfile) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").
			StorageKey("pubkey").
			NotEmpty().
			Immutable().
			Comment("User pubkey (primary key, hex)"),
		// Business fields: parsed from the content JSON
		field.String("name").
			Optional().
			Comment("content.name"),
		// AlphabeticIndex precomputed columns (precomputed from the name transliteration, computed on write + synced by backfill):
		// read by the channel side through the mv_user_profile projection as a multilingual sort key (same engine as the channel's alphabetic.Convert, identical character for character).
		field.Text("name_romaji").
			Default("").
			Comment("in-group A-Z sort key of the transliterated user name (precomputed from name)"),
		field.String("name_group").
			MaxLen(8).
			Default("").
			Comment("user name group bucket code en/zh/ja/ru/th/#/? (precomputed from the script of the first character of name)"),
		field.String("avatar").
			Optional().
			Comment("content.picture"),
		field.Text("about").
			Optional().
			Comment("content.about"),
		field.String("nip05").
			Optional().
			Comment("content.nip05"),
		field.String("lud16").
			Optional().
			Comment("content.lud16 (lightning address)"),
		field.String("gender").
			Optional().
			Comment("content.gender (raw, not normalized)"),
		field.String("location").
			Optional().
			Comment("content.location"),
		field.Bool("deleted").
			Optional().
			Nillable().
			Comment("content.deleted (Mosavi soft-delete flag, nullable)"),
		// Metadata
		field.Int64("created_at").
			Comment("event.created_at (unix seconds), NOT content.createdAt"),
		field.Text("raw_content").
			Optional().
			Comment("raw kind=0 content JSON, source for backfilling future columns"),
		field.Bool("parse_ok").
			Default(true).
			Comment("whether content JSON was parsed successfully"),
		field.Int64("inserted_at").
			DefaultFunc(func() int64 { return time.Now().Unix() }).
			Comment("time when this record was inserted (unix seconds)"),
	}
}
