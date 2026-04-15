package entities

import "time"

type GatewayRequest struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	UserID           uint      `gorm:"index;not null" json:"user_id"`
	UserInterfaceID  uint      `gorm:"index;not null" json:"user_interface_id"`
	ConversationID   *uint     `gorm:"index" json:"conversation_id,omitempty"`
	RequestPath      string    `gorm:"size:255;index;not null" json:"request_path"`
	SourceProtocol   string    `gorm:"size:32;index;not null" json:"source_protocol"`
	TargetProtocol   string    `gorm:"size:32;index;not null" json:"target_protocol"`
	Model            string    `gorm:"size:120;index" json:"model"`
	Stream           bool      `gorm:"index;not null;default:false" json:"stream"`
	StatusCode       int       `gorm:"index;not null" json:"status_code"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	TotalTokens      int       `json:"total_tokens"`
	LatencyMS        int64     `gorm:"not null" json:"latency_ms"`
	ErrorCode        string    `gorm:"size:64" json:"error_code"`
	ErrorMessage     string    `gorm:"size:512" json:"error_message"`
	RequestMeta      string    `gorm:"type:text" json:"request_meta"`
	ResponseMeta     string    `gorm:"type:text" json:"response_meta"`
	CreatedAt        time.Time `gorm:"index" json:"created_at"`
}
