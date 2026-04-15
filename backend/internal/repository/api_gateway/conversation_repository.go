package apigatewayrepo

import (
	"backend/internal/models/entities"
	"strings"
	"time"

	"gorm.io/gorm"
)

type ConversationRepository struct {
	db *gorm.DB
}

func NewConversationRepository(db *gorm.DB) *ConversationRepository {
	return &ConversationRepository{db: db}
}

func (r *ConversationRepository) Create(item *entities.Conversation) error {
	return r.db.Create(item).Error
}

func (r *ConversationRepository) Update(item *entities.Conversation) error {
	return r.db.Save(item).Error
}

func (r *ConversationRepository) FindByExternalSession(userID uint, interfaceID uint, sourceProtocol string, externalSessionID string) (*entities.Conversation, error) {
	var item entities.Conversation
	err := r.db.
		Where("user_id = ? AND user_interface_id = ? AND source_protocol = ? AND external_session_id = ?", userID, interfaceID, sourceProtocol, externalSessionID).
		Order("id desc").
		First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ConversationRepository) FindRecentForContext(userID uint, interfaceID uint, sourceProtocol string, sourceClient string, since time.Time) (*entities.Conversation, error) {
	var item entities.Conversation
	query := r.db.
		Where("user_id = ? AND user_interface_id = ? AND source_protocol = ? AND last_message_at >= ?", userID, interfaceID, sourceProtocol, since)

	if sourceClient != "" {
		query = query.Where("source_client = ?", sourceClient)
	}

	err := query.Order("last_message_at desc").First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ConversationRepository) ListByUserID(
	userID uint,
	interfaceID uint,
	sourceClient string,
	contextType string,
	hasSummary *bool,
	keyword string,
	page int,
	pageSize int,
) ([]entities.Conversation, int64, error) {
	query := r.db.Model(&entities.Conversation{}).Where("user_id = ?", userID)

	if interfaceID > 0 {
		query = query.Where("user_interface_id = ?", interfaceID)
	}
	if trimmed := strings.TrimSpace(sourceClient); trimmed != "" {
		query = query.Where("source_client = ?", trimmed)
	}
	if trimmed := strings.TrimSpace(contextType); trimmed != "" {
		query = query.Where("context_type = ?", trimmed)
	}
	if hasSummary != nil {
		if *hasSummary {
			query = query.Where("summary IS NOT NULL AND BTRIM(summary) <> ''")
		} else {
			query = query.Where("summary IS NULL OR BTRIM(summary) = ''")
		}
	}
	if trimmed := strings.TrimSpace(keyword); trimmed != "" {
		likeKeyword := "%" + trimmed + "%"
		query = query.Where(
			"title ILIKE ? OR project_name ILIKE ? OR workspace_path ILIKE ? OR external_session_id ILIKE ? OR summary ILIKE ?",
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

	var items []entities.Conversation
	err := query.Order("last_message_at desc, id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error
	return items, total, err
}

func (r *ConversationRepository) FindByIDForUser(id uint, userID uint) (*entities.Conversation, error) {
	var item entities.Conversation
	err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *ConversationRepository) Delete(id uint, userID uint) error {
	return r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&entities.Conversation{}).Error
}

func (r *ConversationRepository) ListSourceClientsByUserID(userID uint) ([]string, error) {
	var items []string
	err := r.db.
		Model(&entities.Conversation{}).
		Where("user_id = ? AND source_client IS NOT NULL AND BTRIM(source_client) <> ''", userID).
		Distinct().
		Order("source_client asc").
		Pluck("source_client", &items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}
