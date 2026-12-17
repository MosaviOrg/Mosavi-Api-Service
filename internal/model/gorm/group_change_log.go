package gorm

import "gorm.io/datatypes"

// GroupChangeLog group change log table (sharded)
type GroupChangeLog struct {
	ID      uint   `gorm:"primaryKey;autoIncrement" json:"id"`                         // primary key id, auto-increment
	TraceID string `gorm:"column:trace_id;type:varchar(255);not null" json:"trace_id"` // change ID

	GroupID string `gorm:"column:group_id;type:varchar(255);not null" json:"group_id"` // group ID
	Ver     int64  `gorm:"column:ver;type:bigint;not null" json:"ver"`                 // version

	ChangeType  string `gorm:"column:change_type;type:varchar(50);not null" json:"change_type"`    // change type
	ActorPubkey string `gorm:"column:actor_pubkey;type:varchar(255);not null" json:"actor_pubkey"` // actor

	GenPubkey           *string `gorm:"column:gen_pubkey;type:varchar(255)" json:"gen_pubkey"`
	MemberEncryptPubkey *string `gorm:"column:member_encrypt_pubkey;type:varchar(255)" json:"member_encrypt_pubkey"`

	Payload datatypes.JSON `gorm:"column:payload;type:jsonb" json:"payload"`

	InsertedAt int64 `gorm:"column:inserted_at;type:bigint;not null" json:"inserted_at"` // millisecond timestamp
}

// TableName specifies the table name (used on demand in sharding scenarios)
func (GroupChangeLog) TableName() string {
	return "group_change_log"
}
