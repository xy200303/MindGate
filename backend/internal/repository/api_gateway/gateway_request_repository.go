package apigatewayrepo

import (
	"backend/internal/models/entities"

	"gorm.io/gorm"
)

type GatewayRequestRepository struct {
	db *gorm.DB
}

func NewGatewayRequestRepository(db *gorm.DB) *GatewayRequestRepository {
	return &GatewayRequestRepository{db: db}
}

func (r *GatewayRequestRepository) Create(item *entities.GatewayRequest) error {
	return r.db.Create(item).Error
}

func (r *GatewayRequestRepository) Update(item *entities.GatewayRequest) error {
	return r.db.Save(item).Error
}

func (r *GatewayRequestRepository) CountByConversation(conversationID uint) (int64, error) {
	var total int64
	err := r.db.Model(&entities.GatewayRequest{}).Where("conversation_id = ?", conversationID).Count(&total).Error
	return total, err
}

func (r *GatewayRequestRepository) ListByConversation(conversationID uint) ([]entities.GatewayRequest, error) {
	var items []entities.GatewayRequest
	err := r.db.
		Where("conversation_id = ?", conversationID).
		Order("id asc").
		Find(&items).Error
	return items, err
}

func (r *GatewayRequestRepository) DeleteByConversation(conversationID uint) error {
	return r.db.Where("conversation_id = ?", conversationID).Delete(&entities.GatewayRequest{}).Error
}

func (r *GatewayRequestRepository) CountByConversationIDs(conversationIDs []uint) (map[uint]int64, error) {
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
		Model(&entities.GatewayRequest{}).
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
