package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// GroupApprovalStatus holds the schema definition for the GroupApprovalStatus entity.
type GroupApprovalStatus struct {
	ent.Schema
}

// Fields of the GroupApprovalStatus.
func (GroupApprovalStatus) Fields() []ent.Field {
	return []ent.Field{
		field.String("group_id").
			Unique().
			NotEmpty().
			Comment("The group this approval status belongs to"),
		field.Bool("is_join_approval_required").
			Default(false).
			Comment("Whether join requests require approval"),
		field.Bool("is_dissolved").
			Default(false).
			Comment("Whether the group has been dissolved"),
		field.Time("created_at").
			Comment("The time this approval status event was created"),
		field.Time("updated_at").
			Default(time.Now).
			Comment("The time this approval status was last updated"),
	}
}
