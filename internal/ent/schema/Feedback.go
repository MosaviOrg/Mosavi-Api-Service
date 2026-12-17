package schema

import (
	"time"

	"entgo.io/ent/schema/index"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// Feedback holds the schema definition for the Feedback entity.
type Feedback struct {
	ent.Schema
}

// Fields of the Feedback.
func (Feedback) Fields() []ent.Field {
	return []ent.Field{
		field.Bytes("hex_pub_key").
			Optional().
			SchemaType(map[string]string{
				"postgres": "bytea",
			}).
			Comment("This row stores a 66-digit bytea string, such as 0x0000000000000000000000000000000000000000000000000000000000000001"),
		field.String("content").
			NotEmpty().
			Comment("The feedback content provided by the user"),
		field.Strings("media_urls").
			Optional().
			Comment("A list of URLs for media attachments"),
		field.String("log_url").
			Optional().
			Comment("log url"),
		field.JSON("extra", map[string]interface{}{}).
			Optional().
			Comment("Additional data associated with the feedback in JSON format"),
		field.String("feedback_type").
			Default("bug").
			Comment("The type of feedback (e.g., bug, suggestion, etc)"),
		field.String("process").
			Default("pending").
			Comment("Processing status of the feedback"),
		field.Text("remark").
			Optional().
			Comment("Additional remarks or notes from admin/operator"),
		field.Int64("created_at").
			DefaultFunc(func() int64 {
				return time.Now().Unix() // returns the current Unix timestamp (seconds, 10 digits)
			}).
			Comment("The time when the feedback was created as a Unix timestamp"),
	}
}

// Indexes of the Feedback.
func (Feedback) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("hex_pub_key"),
		index.Fields("created_at"),
	}
}
