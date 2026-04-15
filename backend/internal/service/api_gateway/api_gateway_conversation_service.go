package apigatewaysvc

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"backend/internal/models/entities"
	"gorm.io/gorm"
)

const conversationReuseWindow = 30 * time.Minute

func (s *APIGatewayService) logConversationDataSync(
	requestContext RequestContextInsight,
	target *GatewayTarget,
	statusCode int,
	duration time.Duration,
	errorMessage string,
	requestInsight GatewayRequestInsight,
	responseInsight ChatResponseInsight,
) {
	if s.conversationRepo == nil || s.messageRepo == nil || s.requestRepo == nil || target == nil {
		return
	}

	if len(requestInsight.Messages) == 0 && strings.TrimSpace(responseInsight.Output) == "" && strings.TrimSpace(errorMessage) == "" {
		return
	}

	conversation, err := s.ensureConversation(requestContext, target, requestInsight)
	if err != nil {
		return
	}

	gatewayRequest := &entities.GatewayRequest{
		UserID:           target.UserID,
		UserInterfaceID:  target.InterfaceID,
		ConversationID:   &conversation.ID,
		RequestPath:      requestContext.Path,
		SourceProtocol:   target.InterfaceType,
		TargetProtocol:   target.InterfaceType,
		Model:            firstNonEmpty(requestInsight.Model, responseInsight.Model, target.DefaultModel),
		Stream:           requestInsight.Stream,
		StatusCode:       statusCode,
		PromptTokens:     responseInsight.PromptTokens,
		CompletionTokens: responseInsight.CompletionTokens,
		TotalTokens:      responseInsight.TotalTokens,
		LatencyMS:        duration.Milliseconds(),
		ErrorMessage:     truncateText(errorMessage, 512),
		RequestMeta:      buildGatewayRequestMeta(requestContext, requestInsight),
		ResponseMeta:     buildGatewayResponseMeta(responseInsight),
	}
	if err := s.requestRepo.Create(gatewayRequest); err != nil {
		return
	}

	if err := s.appendConversationMessages(conversation.ID, target.UserID, gatewayRequest.ID, requestInsight, responseInsight); err != nil {
		return
	}

	lastMessageAt := time.Now()
	if conversation.LastMessageAt.Before(lastMessageAt) {
		conversation.LastMessageAt = lastMessageAt
	}
	if strings.TrimSpace(conversation.Title) == "" {
		conversation.Title = buildConversationTitle(requestInsight.Messages)
	}
	_ = s.conversationRepo.Update(conversation)
}

func (s *APIGatewayService) ensureConversation(requestContext RequestContextInsight, target *GatewayTarget, requestInsight GatewayRequestInsight) (*entities.Conversation, error) {
	sourceClient := strings.TrimSpace(requestContext.SourceClient)
	sourceProtocol := target.InterfaceType
	externalSessionID := strings.TrimSpace(requestInsight.ChatSessionID)

	if externalSessionID != "" {
		item, err := s.conversationRepo.FindByExternalSession(target.UserID, target.InterfaceID, sourceProtocol, externalSessionID)
		if err == nil {
			if item.SourceClient == "" && sourceClient != "" {
				item.SourceClient = sourceClient
			}
			return item, nil
		}
		if err != nil && err != gorm.ErrRecordNotFound {
			return nil, err
		}
	}

	recent, err := s.conversationRepo.FindRecentForContext(
		target.UserID,
		target.InterfaceID,
		sourceProtocol,
		sourceClient,
		time.Now().Add(-conversationReuseWindow),
	)
	if err == nil && externalSessionID == "" {
		return recent, nil
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	item := &entities.Conversation{
		UserID:            target.UserID,
		UserInterfaceID:   target.InterfaceID,
		Title:             buildConversationTitle(requestInsight.Messages),
		SourceClient:      sourceClient,
		SourceProtocol:    sourceProtocol,
		ExternalSessionID: externalSessionID,
		ContextType:       detectConversationContextTypeFromContext(requestContext),
		ProjectName:       truncateText(requestContext.ProjectName, 128),
		WorkspacePath:     truncateText(requestContext.WorkspacePath, 512),
		LastMessageAt:     time.Now(),
	}
	if err := s.conversationRepo.Create(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *APIGatewayService) appendConversationMessages(
	conversationID uint,
	userID uint,
	gatewayRequestID uint,
	requestInsight GatewayRequestInsight,
	responseInsight ChatResponseInsight,
) error {
	existingMessages, err := s.messageRepo.ListRecentByConversation(conversationID, 500)
	if err != nil {
		return err
	}

	existingSequence := reconstructConversationSequence(existingMessages)
	overlap := countChatMessagePrefixOverlap(existingSequence, requestInsight.Messages)
	newRequestMessages := requestInsight.Messages[overlap:]

	total, err := s.messageRepo.CountByConversation(conversationID)
	if err != nil {
		return err
	}

	sequence := total + 1
	requestID := gatewayRequestID
	items := make([]entities.ConversationMessage, 0, len(newRequestMessages)+1)
	for _, message := range newRequestMessages {
		items = append(items, entities.ConversationMessage{
			ConversationID:   conversationID,
			UserID:           userID,
			GatewayRequestID: &requestID,
			Role:             normalizeMessageRole(message.Role),
			Source:           normalizeMessageSource(message.Source),
			Content:          truncateText(normalizeWhitespace(message.Content), 20000),
			ContentType:      "text",
			Sequence:         sequence,
			CreatedAt:        time.Now(),
		})
		sequence++
	}

	if trimmed := strings.TrimSpace(responseInsight.Output); trimmed != "" {
		items = append(items, entities.ConversationMessage{
			ConversationID:   conversationID,
			UserID:           userID,
			GatewayRequestID: &requestID,
			Role:             "assistant",
			Source:           "model",
			Content:          truncateText(normalizeWhitespace(trimmed), 40000),
			ContentType:      "text",
			Sequence:         sequence,
			Metadata:         buildAssistantMessageMeta(responseInsight),
			CreatedAt:        time.Now(),
		})
	}

	return s.messageRepo.CreateBatch(items)
}

func reconstructConversationSequence(records []entities.ConversationMessage) []ChatMessage {
	sequence := make([]ChatMessage, 0, len(records))
	for _, record := range records {
		if strings.TrimSpace(record.Content) == "" {
			continue
		}
		sequence = append(sequence, ChatMessage{
			Role:    normalizeMessageRole(record.Role),
			Source:  normalizeMessageSource(record.Source),
			Content: normalizeWhitespace(record.Content),
		})
	}
	return sequence
}

func buildConversationTitle(messages []ChatMessage) string {
	for _, message := range messages {
		if normalizeMessageRole(message.Role) != "user" {
			continue
		}
		content := truncateText(strings.TrimSpace(normalizeWhitespace(message.Content)), 80)
		if content != "" {
			return content
		}
	}
	return "New Conversation"
}

func detectSourceClient(req *http.Request) string {
	if req == nil {
		return ""
	}

	headerCandidates := []string{
		req.Header.Get("X-Source-Client"),
		req.Header.Get("X-Client-Name"),
		req.Header.Get("X-App-Name"),
	}
	for _, candidate := range headerCandidates {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return truncateText(trimmed, 64)
		}
	}

	userAgent := strings.ToLower(strings.TrimSpace(req.UserAgent()))
	switch {
	case strings.Contains(userAgent, "codex"):
		return "codex"
	case strings.Contains(userAgent, "claude"):
		return "claude"
	case strings.Contains(userAgent, "openai"):
		return "openai"
	case strings.Contains(userAgent, "cursor"):
		return "cursor"
	default:
		return truncateText(req.UserAgent(), 64)
	}
}

func detectConversationContextTypeFromContext(requestContext RequestContextInsight) string {
	if strings.TrimSpace(requestContext.ProjectName) != "" || strings.TrimSpace(requestContext.WorkspacePath) != "" {
		return "project"
	}
	return "general"
}

func buildGatewayRequestMeta(requestContext RequestContextInsight, insight GatewayRequestInsight) string {
	meta := map[string]interface{}{
		"method":           requestContext.Method,
		"path":             requestContext.Path,
		"user_agent":       truncateText(requestContext.UserAgent, 256),
		"source_client":    truncateText(requestContext.SourceClient, 64),
		"project_name":     truncateText(requestContext.ProjectName, 128),
		"workspace_path":   truncateText(requestContext.WorkspacePath, 512),
		"external_session": insight.ChatSessionID != "",
		"message_count":    len(insight.Messages),
		"stream":           insight.Stream,
	}
	return marshalMeta(meta)
}

func buildGatewayResponseMeta(insight ChatResponseInsight) string {
	meta := map[string]interface{}{
		"has_output":        strings.TrimSpace(insight.Output) != "",
		"prompt_tokens":     insight.PromptTokens,
		"completion_tokens": insight.CompletionTokens,
		"total_tokens":      insight.TotalTokens,
	}
	return marshalMeta(meta)
}

func buildAssistantMessageMeta(insight ChatResponseInsight) string {
	meta := map[string]interface{}{
		"model":             insight.Model,
		"prompt_tokens":     insight.PromptTokens,
		"completion_tokens": insight.CompletionTokens,
		"total_tokens":      insight.TotalTokens,
	}
	return marshalMeta(meta)
}

func marshalMeta(payload map[string]interface{}) string {
	if len(payload) == 0 {
		return ""
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(raw)
}
