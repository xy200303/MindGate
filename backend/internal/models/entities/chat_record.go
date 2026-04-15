package entities

import "time"

type ChatRecord struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	UserID          uint      `gorm:"index;not null" json:"user_id"`
	UserInterfaceID uint      `gorm:"index;not null" json:"user_interface_id"`
	InterfaceType   string    `gorm:"size:32;index;not null" json:"interface_type"`
	ChatSessionID   string    `gorm:"size:128;index" json:"chat_session_id"`
	Model           string    `gorm:"size:120" json:"model"`
	Role            string    `gorm:"size:32;index;not null;default:'user'" json:"role"`
	Source          string    `gorm:"size:32;index;not null;default:'request'" json:"source"`
	Content         string    `gorm:"type:text" json:"content"`
	ModelOutput     string    `gorm:"type:text" json:"model_output"`
	StatusCode      int       `gorm:"index;not null" json:"status_code"`
	DurationMS      int64     `gorm:"not null" json:"duration_ms"`
	ErrorMessage    string    `gorm:"size:512" json:"error_message"`
	CreatedAt       time.Time `gorm:"index" json:"created_at"`
}
