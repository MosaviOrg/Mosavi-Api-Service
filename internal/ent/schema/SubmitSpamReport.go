package schema

import (
	"entgo.io/ent/schema/index"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// SubmitSpamReport holds the schema definition for the SubmitSpamReport entity.
type SubmitSpamReport struct {
	ent.Schema
}

// Fields of the SubmitSpamReport.
func (SubmitSpamReport) Fields() []ent.Field {
	return []ent.Field{
		field.Bytes("report_hex_pub_key").
			Optional().
			SchemaType(map[string]string{
				"postgres": "bytea",
			}).
			Comment("This row stores a 66-digit bytea string, such as 0x0000000000000000000000000000000000000000000000000000000000000001"),
		field.String("type").
			NotEmpty().
			Comment("contact;group;channel;moment"),
		field.String("report_id").
			Optional().
			Comment("other side id"),
		field.Int64("created_at").
			DefaultFunc(func() int64 {
				return time.Now().Unix() // returns the current Unix timestamp (seconds, 10 digits)
			}).
			Comment("The time when the SubmitSpamReport was created as a Unix timestamp"),
	}
}

// Indexes of the SubmitSpamReport.
func (SubmitSpamReport) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("report_hex_pub_key"),
		index.Fields("created_at"),
	}
}
