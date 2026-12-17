package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// GroupCurrentMember holds the schema definition for the GroupCurrentMember entity.
type GroupCurrentMember struct {
	ent.Schema
}

// Fields of the GroupCurrentMember.
func (GroupCurrentMember) Fields() []ent.Field {
	return []ent.Field{
		field.String("group_id").
			NotEmpty().
			Comment("The group this membership snapshot belongs to"),
		field.String("member_pubkey").
			NotEmpty().
			Comment("The public key of the member currently considered in the group"),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now).
			Comment("Last time the membership snapshot was refreshed"),
		field.Time("created_at").
			Default(time.Now).
			Comment("The time this membership snapshot was created"),
	}
}

// Indexes of the GroupCurrentMember.
func (GroupCurrentMember) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("group_id", "member_pubkey").
			Unique(),
		index.Fields("group_id"),
		index.Fields("member_pubkey"),
	}
}
