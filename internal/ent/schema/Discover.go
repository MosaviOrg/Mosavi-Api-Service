package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Discover holds the schema definition for the Discover entity.
type Discover struct {
	ent.Schema
}

// Fields of the Discover.
func (Discover) Fields() []ent.Field {
	return []ent.Field{
		field.String("discover_id").
			NotEmpty().
			Comment("Identifier for the discover item (same ID for different languages)"),
		field.String("language").
			NotEmpty().
			Comment("Language code (zh, jp, en, ru)"),
		field.String("icon").
			NotEmpty().
			Comment("URL for the icon image"),
		field.String("dark_mode_icon").
			NotEmpty().
			Comment("URL for the dark mode icon image"),
		field.String("title").
			NotEmpty().
			Comment("Title in the specified language"),
		field.String("url").
			NotEmpty().
			Comment("URL for the specified language"),
		field.String("method").
			Default("web").
			Comment("Method type (e.g., web, app)"),
		field.String("type").
			Default("ad").
			Comment("Type of discover item (e.g., ad, feature)"),
		field.Bool("is_active").
			Default(true).
			Comment("Whether this discover item is active"),
		field.Int("sort_order").
			Default(0).
			Comment("Sort order for displaying items"),
		field.Int64("created_at").
			DefaultFunc(func() int64 {
				return time.Now().Unix()
			}).
			Comment("The time when the item was created as a Unix timestamp"),
		field.Int64("updated_at").
			DefaultFunc(func() int64 {
				return time.Now().Unix()
			}).
			UpdateDefault(func() int64 {
				return time.Now().Unix()
			}).
			Comment("The time when the item was last updated as a Unix timestamp"),
	}
}

// Indexes of the Discover.
func (Discover) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("discover_id", "language").Unique(),
		index.Fields("is_active"),
		index.Fields("sort_order"),
		index.Fields("language"),
	}
}
