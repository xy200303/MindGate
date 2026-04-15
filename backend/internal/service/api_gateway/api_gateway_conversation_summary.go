package apigatewaysvc

import (
	"strings"

	"backend/internal/models/entities"
)

func buildConversationSummary(messages []entities.ConversationMessage) string {
	if len(messages) == 0 {
		return ""
	}

	parts := make([]string, 0, 3)
	for _, message := range messages {
		content := strings.TrimSpace(normalizeWhitespace(message.Content))
		if content == "" {
			continue
		}

		switch normalizeMessageRole(message.Role) {
		case "user":
			parts = append(parts, "User: "+truncateText(content, 80))
		case "assistant":
			parts = append(parts, "Assistant: "+truncateText(content, 100))
		}

		if len(parts) >= 3 {
			break
		}
	}

	if len(parts) == 0 {
		return ""
	}
	return truncateText(strings.Join(parts, " | "), 500)
}
