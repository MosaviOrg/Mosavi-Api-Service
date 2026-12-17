package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AdminKey holds the schema definition for the AdminKey entity.
type AdminKey struct {
	ent.Schema
}

// Fields of the AdminKey.
func (AdminKey) Fields() []ent.Field {
	return []ent.Field{
		field.String("event_id").
			NotEmpty().
			Comment("The unique event ID associated with this membership record"),
		field.String("group_id").
			NotEmpty().
			Comment("The group this private key belongs to"),
		field.String("owner_pubkey").
			NotEmpty().
			Comment("The public key of the owner"),
		field.String("user_pubkey").
			NotEmpty().
			Comment("The public key of each group admins"),
		field.String("encrypted_private_key").
			NotEmpty().
			Comment("The encrypted private key of the admin"),
		field.Bool("latest").
			Default(false).
			Comment("Whether this record is the latest for this group and admin"),
		field.Time("created_at").
			Default(time.Now).
			Comment("The time this private key was created"),
		field.Time("inserted_at").
			Default(time.Now).
			Comment("The time this record was inserted"),
	}
}

func (AdminKey) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("event_id", "group_id", "user_pubkey").
			Unique(),
	}
}
