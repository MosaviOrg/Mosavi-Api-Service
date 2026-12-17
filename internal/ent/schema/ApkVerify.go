package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ApkVerify holds the schema definition for APK verification records.
// Fields are aligned with service.ApkRecord; the cron mode incrementally syncs them from Redis into the table,
// and when the verify endpoint hits in Redis it also asynchronously triggers ingestion as a fallback.
type ApkVerify struct {
	ent.Schema
}

func (ApkVerify) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{
			Table: "apk_verify",
		},
	}
}

func (ApkVerify) Fields() []ent.Field {
	return []ent.Field{
		field.String("package_name").
			NotEmpty().
			Comment("Android package name"),
		field.String("cert_sha256").
			MaxLen(64).
			Comment("X.509 certificate SHA256 (hex lower)"),
		field.String("apk_sha256").
			MaxLen(64).
			Comment("APK file SHA256 (hex lower)"),
		field.String("apk_filename").
			NotEmpty(),
		field.String("signed_at").
			NotEmpty().
			Comment("Human-readable timestamp, JST YYYYMMDDHHMMSS"),
		field.Int64("signed_at_epoch").
			Comment("Unix seconds"),
		field.String("cert_filename").
			NotEmpty().
			Comment("mosavi_<ts>.jks"),
		field.String("scheme").
			Optional().
			MaxLen(128).
			Comment("Source of the Mosavi App own-protocol scheme allow-list (checked by POST /api/v1/qrcode/preview). Written directly by the signing service; existing rows may be empty"),
		field.Int64("apk_size").
			Comment("APK byte size (column name avoids ent size() method clash)"),
		field.Int64("created_at").
			DefaultFunc(func() int64 { return time.Now().Unix() }).
			Immutable(),
		field.Int64("updated_at").
			DefaultFunc(func() int64 { return time.Now().Unix() }).
			UpdateDefault(func() int64 { return time.Now().Unix() }),
	}
}

func (ApkVerify) Indexes() []ent.Index {
	return []ent.Index{
		// upsert key: (package_name, cert_sha256)
		index.Fields("package_name", "cert_sha256").Unique(),
		// query / audit by time
		index.Fields("signed_at_epoch"),
		// POST /api/v1/qrcode/preview looks up allow-list existence by scheme (non-unique: one scheme maps to many APK records)
		index.Fields("scheme"),
	}
}
