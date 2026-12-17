package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// GroupMembership holds the schema definition for the GroupMembership entity.
type GroupMembership struct {
	ent.Schema
}

// Fields of the GroupMembership.
func (GroupMembership) Fields() []ent.Field {
	return []ent.Field{
		field.String("event_id").
			NotEmpty().
			Comment("The unique event ID associated with this membership record"),
		field.String("group_id").
			NotEmpty().
			Comment("The group this membership belongs to"),
		field.String("member_pubkey").
			NotEmpty().
			Comment("The public key of the group member"),
		field.String("encrypted_session_key").
			NotEmpty().
			Comment("The encrypted session key for the member"),
		field.String("admin_pubkey").
			NotEmpty().
			Comment("The public key of the admin who encrypted the session key"),
		field.String("gen_pubkey").
			NotEmpty().
			Default("default_value").
			Comment("The generation public key of the group"),
		field.String("pre_gen_pubkey").
			Optional().
			Nillable().
			Comment("The previous generation public key, if applicable"),
		field.Bool("latest").
			Default(false).
			Comment("Whether this record is the latest for this group and member"),
		field.Int("decrypt_type").
			Default(0).
			Comment("Indicates the type of decryption; 0 for admin-generated, 1 for QR-based"),
		field.Time("created_at").
			Default(time.Now).
			Comment("The time this session key was created"),
		field.Time("inserted_at").
			Default(time.Now).
			Comment("The time this record was inserted"),
	}
}

func (GroupMembership) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("event_id", "group_id", "member_pubkey").
			Unique(),
		// Add a covering index for session keys query optimization
		index.Fields("member_pubkey", "group_id", "created_at", "admin_pubkey", "encrypted_session_key", "decrypt_type").
			StorageKey("idx_group_membership_query"),
		index.Fields("group_id", "latest", "member_pubkey").
			StorageKey("idx_group_id_latest_member_pubkey"),
	}
}
