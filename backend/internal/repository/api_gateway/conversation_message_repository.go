package apigatewayrepo

import (
	"backend/internal/models/entities"

	"gorm.io/gorm"
)

type ConversationMessageRepository struct {
	db *gorm.DB
}

func NewConversationMessageRepository(db *gorm.DB) *ConversationMessageRepository {
	return &ConversationMessageRepository{db: db}
}

func (r *ConversationMessageRepository) Create(item *entities.ConversationMessage) error {
	return r.db.Create(item).Error
}

func (r *ConversationMessageRepository) CreateBatch(items []entities.ConversationMessage) error {
	if len(items) == 0 {
		return nil
	}
	return r.db.Create(&items).Error
}

func (r *ConversationMessageRepository) CountByConversation(conversationID uint) (int64, error) {
	var total int64
	err := r.db.Model(&entities.ConversationMessage{}).Where("conversation_id = ?", conversationID).Count(&total).Error
	return total, err
}

func (r *ConversationMessageRepository) ListRecentByConversation(conversationID uint, limit int) ([]entities.ConversationMessage, error) {
	if limit <= 0 {
		limit = 200
	}

	var items []entities.ConversationMessage
	err := r.db.
		Where("conversation_id = ?", conversationID).
		Order("sequence desc").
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

func (r *ConversationMessageRepository) ListByConversation(conversationID uint) ([]entities.ConversationMessage, error) {
	var items []entities.ConversationMessage
	err := r.db.
		Where("conversation_id = ?", conversationID).
		Order("sequence asc, id asc").
		Find(&items).Error
	return items, err
}

func (r *ConversationMessageRepository) DeleteByConversation(conversationID uint) error {
	return r.db.Where("conversation_id = ?", conversationID).Delete(&entities.ConversationMessage{}).Error
}

func (r *ConversationMessageRepository) CountByConversationIDs(conversationIDs []uint) (map[uint]int64, error) {
	result := make(map[uint]int64)
	if len(conversationIDs) == 0 {
		return result, nil
	}

	type row struct {
		ConversationID uint
		Total          int64
	}

	var rows []row
	err := r.db.
		Model(&entities.ConversationMessage{}).
		Select("conversation_id, COUNT(*) AS total").
		Where("conversation_id IN ?", conversationIDs).
		Group("conversation_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	for _, item := range rows {
		result[item.ConversationID] = item.Total
	}
	return result, nil
}

func (r *ConversationMessageRepository) ListLatestByConversationIDs(conversationIDs []uint) (map[uint]entities.ConversationMessage, error) {
	result := make(map[uint]entities.ConversationMessage)
	if len(conversationIDs) == 0 {
		return result, nil
	}

	subQuery := r.db.
		Model(&entities.ConversationMessage{}).
		Select("conversation_id, MAX(sequence) AS max_sequence").
		Where("conversation_id IN ?", conversationIDs).
		Group("conversation_id")

	var items []entities.ConversationMessage
	err := r.db.
		Table("(?) AS latest_messages", subQuery).
		Joins("JOIN conversation_messages ON conversation_messages.conversation_id = latest_messages.conversation_id AND conversation_messages.sequence = latest_messages.max_sequence").
		Select("conversation_messages.*").
		Scan(&items).Error
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		result[item.ConversationID] = item
	}
	return result, nil
}
