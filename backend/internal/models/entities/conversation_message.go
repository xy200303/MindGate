package entities

import "time"

type ConversationMessage struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	ConversationID   uint      `gorm:"index;not null" json:"conversation_id"`
	UserID           uint      `gorm:"index;not null" json:"user_id"`
	GatewayRequestID *uint     `gorm:"index" json:"gateway_request_id,omitempty"`
	Role             string    `gorm:"size:32;index;not null" json:"role"`
	Source           string    `gorm:"size:32;index;not null;default:'request'" json:"source"`
	Content          string    `gorm:"type:text" json:"content"`
	ContentRedacted  string    `gorm:"type:text" json:"content_redacted"`
	ContentType      string    `gorm:"size:32;index;not null;default:'text'" json:"content_type"`
	ToolCallID       string    `gorm:"size:128;index" json:"tool_call_id"`
	Sequence         int64     `gorm:"index;not null" json:"sequence"`
	Metadata         string    `gorm:"type:text" json:"metadata"`
	CreatedAt        time.Time `gorm:"index" json:"created_at"`
}
