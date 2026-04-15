package apigatewayrepo

import (
	"backend/internal/models/entities"
	"strings"

	"gorm.io/gorm"
)

type ChatRecordRepository struct {
	db *gorm.DB
}

func NewChatRecordRepository(db *gorm.DB) *ChatRecordRepository {
	return &ChatRecordRepository{db: db}
}

func (r *ChatRecordRepository) Create(item *entities.ChatRecord) error {
	return r.db.Create(item).Error
}

func (r *ChatRecordRepository) ListByUserID(userID uint, interfaceID uint, keyword string, statusCode int, page int, pageSize int) ([]entities.ChatRecord, int64, error) {
	query := r.db.Model(&entities.ChatRecord{}).Where("user_id = ?", userID)

	if interfaceID > 0 {
		query = query.Where("user_interface_id = ?", interfaceID)
	}
	if statusCode > 0 {
		query = query.Where("status_code = ?", statusCode)
	}
	if trimmed := strings.TrimSpace(keyword); trimmed != "" {
		likeKeyword := "%" + trimmed + "%"
		query = query.Where(
			"chat_session_id ILIKE ? OR model ILIKE ? OR content ILIKE ? OR model_output ILIKE ? OR error_message ILIKE ?",
			likeKeyword,
			likeKeyword,
			likeKeyword,
			likeKeyword,
			likeKeyword,
		)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []entities.ChatRecord
	err := query.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error
	return items, total, err
}

func (r *ChatRecordRepository) ListRecentByUserInterface(userID uint, interfaceID uint, limit int) ([]entities.ChatRecord, error) {
	if limit <= 0 {
		limit = 200
	}

	var items []entities.ChatRecord
	err := r.db.
		Where("user_id = ? AND user_interface_id = ?", userID, interfaceID).
		Order("id desc").
		Limit(limit).
		Find(&items).Error
	if err != nil {
		return nil, err
	}

	for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
		items[left], items[right] = items[right], items[left]
	}
	return items, nil
}

func (r *ChatRecordRepository) Update(item *entities.ChatRecord) error {
	return r.db.Save(item).Error
}
