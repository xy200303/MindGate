package entities

import "time"

type Conversation struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	UserID            uint      `gorm:"index;not null" json:"user_id"`
	UserInterfaceID   uint      `gorm:"index;not null" json:"user_interface_id"`
	Title             string    `gorm:"size:255" json:"title"`
	SourceClient      string    `gorm:"size:64;index" json:"source_client"`
	SourceProtocol    string    `gorm:"size:32;index;not null" json:"source_protocol"`
	ExternalSessionID string    `gorm:"size:128;index" json:"external_session_id"`
	ContextType       string    `gorm:"size:32;index;not null;default:'general'" json:"context_type"`
	ProjectName       string    `gorm:"size:128" json:"project_name"`
	WorkspacePath     string    `gorm:"size:512" json:"workspace_path"`
	Summary           string    `gorm:"type:text" json:"summary"`
	LastMessageAt     time.Time `gorm:"index" json:"last_message_at"`
	CreatedAt         time.Time `gorm:"index" json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
