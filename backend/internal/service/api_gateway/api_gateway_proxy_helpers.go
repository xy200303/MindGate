package apigatewaysvc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"backend/internal/pkg/utils"
)

type GatewayTarget struct {
	InterfaceType string
	TargetURL     string
	TargetAPIKey  string
	DefaultModel  string
	UserID        uint
	InterfaceID   uint
}

func extractGatewayKey(req *http.Request) string {
	if token := strings.TrimSpace(extractBearerToken(req.Header.Get("Authorization"))); token != "" {
		return token
	}
	if token := strings.TrimSpace(req.Header.Get("x-api-key")); token != "" {
		return token
	}
	if token := strings.TrimSpace(req.Header.Get("x-goog-api-key")); token != "" {
		return token
	}
	if token := strings.TrimSpace(req.URL.Query().Get("key")); token != "" {
		return token
	}
	return ""
}

func extractBearerToken(headerValue string) string {
	parts := strings.Fields(strings.TrimSpace(headerValue))
	if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
		return parts[1]
	}
	return ""
}

func buildProxyTargetURL(storedTargetBaseURL string, interfaceType string, requestPath string, rawQuery string) (string, error) {
	parsed, err := url.Parse(storedTargetBaseURL)
	if err != nil {
		return "", utils.NewAppError(http.StatusBadGateway, utils.ErrCodeInternal, "invalid stored target base url")
	}

	switch interfaceType {
	case "gemini":
		geminiPath := strings.TrimPrefix(requestPath, "/gemini")
		if !strings.HasPrefix(geminiPath, "/v1beta/models/") && !strings.HasPrefix(geminiPath, "/v1/models/") {
			return "", utils.NewAppError(http.StatusBadRequest, utils.ErrCodeInvalidRequest, "invalid gemini request path")
		}
		parsed.Path = geminiPath
	default:
	}

	query := parsed.Query()
	incomingQuery, err := url.ParseQuery(rawQuery)
	if err == nil {
		for key, values := range incomingQuery {
			if interfaceType == "gemini" && strings.EqualFold(key, "key") {
				continue
			}
			query.Del(key)
			for _, value := range values {
				query.Add(key, value)
			}
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func copyForwardHeaders(dst http.Header, src http.Header) {
	for key, values := range src {
		if shouldSkipRequestHeader(key) {
			continue
		}
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func shouldSkipRequestHeader(key string) bool {
	switch strings.ToLower(key) {
	case "authorization", "x-api-key", "x-goog-api-key", "host", "content-length", "connection", "proxy-connection", "keep-alive", "te", "trailer", "transfer-encoding", "upgrade":
		return true
	default:
		return false
	}
}

func applyTargetAuthorization(req *http.Request, interfaceType string, targetAPIKey string) {
	switch interfaceType {
	case "claude":
		req.Header.Set("x-api-key", targetAPIKey)
	case "gemini":
		req.Header.Set("x-goog-api-key", targetAPIKey)
	default:
		req.Header.Set("Authorization", "Bearer "+targetAPIKey)
	}
}

func copyResponseHeaders(dst http.Header, src http.Header) {
	for key, values := range src {
		if shouldSkipResponseHeader(key) {
			continue
		}
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func shouldSkipResponseHeader(key string) bool {
	switch strings.ToLower(key) {
	case "connection", "proxy-connection", "keep-alive", "te", "trailer", "transfer-encoding", "upgrade":
		return true
	default:
		return false
	}
}

func prepareForwardBody(req *http.Request, interfaceType string, defaultModel string) (io.Reader, int64, error) {
	if req.Body == nil {
		return nil, 0, nil
	}

	rawBody, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read request body: %w", err)
	}
	req.Body.Close()
	req.Body = io.NopCloser(bytes.NewReader(rawBody))

	if strings.TrimSpace(defaultModel) == "" || len(rawBody) == 0 || !strings.Contains(strings.ToLower(req.Header.Get("Content-Type")), "application/json") {
		return bytes.NewReader(rawBody), int64(len(rawBody)), nil
	}

	nextBody, changed, err := injectDefaultModel(rawBody, interfaceType, defaultModel)
	if err != nil {
		return nil, 0, err
	}
	if !changed {
		return bytes.NewReader(rawBody), int64(len(rawBody)), nil
	}
	return bytes.NewReader(nextBody), int64(len(nextBody)), nil
}

func injectDefaultModel(rawBody []byte, interfaceType string, defaultModel string) ([]byte, bool, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return rawBody, false, nil
	}

	switch interfaceType {
	case "openai_api", "openai_response", "claude":
	default:
		return rawBody, false, nil
	}

	if current, ok := payload["model"]; ok {
		if text, ok := current.(string); ok && strings.TrimSpace(text) != "" {
			return rawBody, false, nil
		}
	}

	payload["model"] = defaultModel
	nextBody, err := json.Marshal(payload)
	if err != nil {
		return nil, false, fmt.Errorf("failed to encode request body: %w", err)
	}
	return nextBody, true, nil
}

func buildConnectivityTestPayload(interfaceType string, defaultModel string) ([]byte, string, error) {
	var payload map[string]interface{}

	switch interfaceType {
	case "openai_api":
		payload = map[string]interface{}{
			"model":      defaultModel,
			"messages":   []map[string]string{{"role": "user", "content": "ping"}},
			"max_tokens": 1,
		}
	case "openai_response":
		payload = map[string]interface{}{
			"model":             defaultModel,
			"input":             "ping",
			"max_output_tokens": 1,
		}
	case "claude":
		payload = map[string]interface{}{
			"model":      defaultModel,
			"messages":   []map[string]string{{"role": "user", "content": "ping"}},
			"max_tokens": 1,
		}
	case "gemini":
		payload = map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"parts": []map[string]string{{"text": "ping"}},
				},
			},
			"generationConfig": map[string]int{
				"maxOutputTokens": 1,
			},
		}
	default:
		return nil, "", fmt.Errorf("unsupported interface type")
	}

	rawBody, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("failed to encode test payload: %w", err)
	}
	return rawBody, "application/json", nil
}

func truncateText(value string, maxLen int) string {
	if maxLen <= 0 || len(value) <= maxLen {
		return value
	}
	return value[:maxLen]
}

type ChatMessage struct {
	Role    string
	Source  string
	Content string
}

type GatewayRequestInsight struct {
	Model         string
	ChatSessionID string
	Messages      []ChatMessage
	Stream        bool
}

type ChatResponseInsight struct {
	Model            string
	Output           string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

func extractGatewayRequestInsight(rawBody []byte, interfaceType string, fallbackModel string) GatewayRequestInsight {
	insight := GatewayRequestInsight{
		Model: strings.TrimSpace(fallbackModel),
	}
	if len(rawBody) == 0 {
		return insight
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return insight
	}

	if model, ok := payload["model"].(string); ok && strings.TrimSpace(model) != "" {
		insight.Model = strings.TrimSpace(model)
	}

	insight.ChatSessionID = extractChatSessionID(payload)
	insight.Messages = collectPayloadMessages(payload, interfaceType)
	insight.Stream = extractStreamFlag(payload)
	return insight
}

func extractStreamFlag(payload map[string]interface{}) bool {
	if payload == nil {
		return false
	}

	if value, ok := payload["stream"].(bool); ok {
		return value
	}
	if generationConfig, ok := payload["generationConfig"].(map[string]interface{}); ok {
		if value, ok := generationConfig["stream"].(bool); ok {
			return value
		}
	}
	return false
}

func extractChatSessionID(payload map[string]interface{}) string {
	candidateKeys := []string{
		"chat_session_id",
		"session_id",
		"conversation_id",
		"chat_id",
		"thread_id",
		"parent_id",
	}

	for _, key := range candidateKeys {
		if value, ok := payload[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	if metadata, ok := payload["metadata"].(map[string]interface{}); ok {
		for _, key := range candidateKeys {
			if value, ok := metadata[key].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}

	return ""
}

func collectPayloadMessages(payload map[string]interface{}, interfaceType string) []ChatMessage {
	var messages []ChatMessage

	appendMessage := func(role string, source string, value string) {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			messages = append(messages, ChatMessage{
				Role:    normalizeMessageRole(role),
				Source:  normalizeMessageSource(source),
				Content: trimmed,
			})
		}
	}

	switch interfaceType {
	case "openai_api", "claude":
		if messages, ok := payload["messages"].([]interface{}); ok {
			for _, message := range messages {
				if msgMap, ok := message.(map[string]interface{}); ok {
					role, _ := msgMap["role"].(string)
					appendMessage(role, "request", extractTextFromContent(msgMap["content"]))
				}
			}
		}
	case "openai_response":
		appendOpenAIResponseMessages(&messages, payload["input"])
	case "gemini":
		if contents, ok := payload["contents"].([]interface{}); ok {
			for _, content := range contents {
				if contentMap, ok := content.(map[string]interface{}); ok {
					role, _ := contentMap["role"].(string)
					appendMessage(role, "request", extractTextFromContent(contentMap["parts"]))
				}
			}
		}
	}

	return messages
}

func appendOpenAIResponseMessages(messages *[]ChatMessage, raw interface{}) {
	appendMessage := func(role string, value string) {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			*messages = append(*messages, ChatMessage{
				Role:    normalizeMessageRole(role),
				Source:  "request",
				Content: trimmed,
			})
		}
	}

	switch typed := raw.(type) {
	case string:
		appendMessage("user", typed)
	case []interface{}:
		for _, item := range typed {
			switch itemMap := item.(type) {
			case map[string]interface{}:
				role, _ := itemMap["role"].(string)
				if role == "" {
					role = "user"
				}
				appendMessage(role, extractTextFromContent(itemMap["content"]))
				if text, ok := itemMap["text"].(string); ok {
					appendMessage(role, text)
				}
			case string:
				appendMessage("user", itemMap)
			}
		}
	}
}

func normalizeMessageRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "system", "user", "assistant", "tool":
		return strings.ToLower(strings.TrimSpace(role))
	default:
		return "user"
	}
}

func normalizeMessageSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "request", "model", "import":
		return strings.ToLower(strings.TrimSpace(source))
	default:
		return "request"
	}
}

func extractTextFromContent(raw interface{}) string {
	switch value := raw.(type) {
	case string:
		return value
	case []interface{}:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			switch typed := item.(type) {
			case string:
				if strings.TrimSpace(typed) != "" {
					parts = append(parts, typed)
				}
			case map[string]interface{}:
				if text, ok := typed["text"].(string); ok && strings.TrimSpace(text) != "" {
					parts = append(parts, text)
				}
				if inputText, ok := typed["input_text"].(string); ok && strings.TrimSpace(inputText) != "" {
					parts = append(parts, inputText)
				}
				if outputText, ok := typed["output_text"].(string); ok && strings.TrimSpace(outputText) != "" {
					parts = append(parts, outputText)
				}
				if inner, ok := typed["content"]; ok {
					if extracted := extractTextFromContent(inner); strings.TrimSpace(extracted) != "" {
						parts = append(parts, extracted)
					}
				}
				if delta, ok := typed["delta"]; ok {
					if extracted := extractTextFromContent(delta); strings.TrimSpace(extracted) != "" {
						parts = append(parts, extracted)
					}
				}
				if part, ok := typed["part"]; ok {
					if extracted := extractTextFromContent(part); strings.TrimSpace(extracted) != "" {
						parts = append(parts, extracted)
					}
				}
				if contentBlock, ok := typed["content_block"]; ok {
					if extracted := extractTextFromContent(contentBlock); strings.TrimSpace(extracted) != "" {
						parts = append(parts, extracted)
					}
				}
			}
		}
		return strings.Join(parts, " ")
	case map[string]interface{}:
		if text, ok := value["text"].(string); ok {
			return text
		}
		if outputText, ok := value["output_text"].(string); ok {
			return outputText
		}
		if delta, ok := value["delta"]; ok {
			if extracted := extractTextFromContent(delta); strings.TrimSpace(extracted) != "" {
				return extracted
			}
		}
		if part, ok := value["part"]; ok {
			if extracted := extractTextFromContent(part); strings.TrimSpace(extracted) != "" {
				return extracted
			}
		}
		if contentBlock, ok := value["content_block"]; ok {
			if extracted := extractTextFromContent(contentBlock); strings.TrimSpace(extracted) != "" {
				return extracted
			}
		}
		if item, ok := value["item"]; ok {
			if extracted := extractTextFromContent(item); strings.TrimSpace(extracted) != "" {
				return extracted
			}
		}
		if output, ok := value["output"]; ok {
			if extracted := extractTextFromContent(output); strings.TrimSpace(extracted) != "" {
				return extracted
			}
		}
		if input, ok := value["input"]; ok {
			if extracted := extractTextFromContent(input); strings.TrimSpace(extracted) != "" {
				return extracted
			}
		}
		if content, ok := value["content"]; ok {
			return extractTextFromContent(content)
		}
	}
	return ""
}

func normalizeWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func inspectResponseBody(rawBody []byte, contentType string, interfaceType string) ChatResponseInsight {
	trimmedBody := bytes.TrimSpace(rawBody)
	if len(trimmedBody) == 0 {
		return ChatResponseInsight{}
	}

	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		return extractStreamingResponseInsight(trimmedBody, interfaceType)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(trimmedBody, &payload); err != nil {
		return ChatResponseInsight{}
	}

	return extractResponseInsightFromPayload(payload, interfaceType)
}

func extractStreamingResponseInsight(rawBody []byte, interfaceType string) ChatResponseInsight {
	combined := ChatResponseInsight{}
	var outputs []string

	for _, line := range strings.Split(string(rawBody), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}

		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			continue
		}
		item := extractStreamingPayloadInsight(payload, interfaceType)
		if combined.Model == "" && item.Model != "" {
			combined.Model = item.Model
		}
		if item.Output != "" {
			outputs = append(outputs, item.Output)
		}
	}

	if combined.Model == "" && len(outputs) == 0 {
		return ChatResponseInsight{}
	}

	combined.Output = normalizeWhitespace(strings.Join(outputs, " "))
	return combined
}

func extractStreamingPayloadInsight(payload map[string]interface{}, interfaceType string) ChatResponseInsight {
	switch interfaceType {
	case "claude":
		return extractClaudeStreamingOutput(payload)
	case "openai_response":
		return extractOpenAIResponsesStreamingOutput(payload)
	default:
		insight := extractResponseInsightFromPayload(payload, interfaceType)
		if strings.TrimSpace(insight.Output) == "" {
			insight.Output = extractGenericStreamingOutput(payload)
		}
		return insight
	}
}

func extractResponseInsightFromPayload(payload map[string]interface{}, interfaceType string) ChatResponseInsight {
	insight := ChatResponseInsight{}

	insight.Model = extractModelFromPayload(payload)
	insight.PromptTokens, insight.CompletionTokens, insight.TotalTokens = extractUsageFromPayload(payload)

	switch interfaceType {
	case "openai_api":
		insight.Output = extractOpenAIChatOutput(payload)
	case "openai_response":
		insight.Output = extractOpenAIResponseOutput(payload)
	case "claude":
		insight.Output = extractClaudeOutput(payload)
	case "gemini":
		insight.Output = extractGeminiOutput(payload)
	}

	return insight
}

func extractUsageFromPayload(payload map[string]interface{}) (int, int, int) {
	if payload == nil {
		return 0, 0, 0
	}

	usage, ok := payload["usage"].(map[string]interface{})
	if !ok {
		if responseObj, ok := payload["response"].(map[string]interface{}); ok {
			return extractUsageFromPayload(responseObj)
		}
		return 0, 0, 0
	}

	prompt := firstPositiveInt(
		usage["prompt_tokens"],
		usage["input_tokens"],
	)
	completion := firstPositiveInt(
		usage["completion_tokens"],
		usage["output_tokens"],
	)
	total := firstPositiveInt(
		usage["total_tokens"],
	)
	if total == 0 && (prompt > 0 || completion > 0) {
		total = prompt + completion
	}
	return prompt, completion, total
}

func firstPositiveInt(values ...interface{}) int {
	for _, value := range values {
		switch typed := value.(type) {
		case float64:
			if typed > 0 {
				return int(typed)
			}
		case int:
			if typed > 0 {
				return typed
			}
		case int64:
			if typed > 0 {
				return int(typed)
			}
		}
	}
	return 0
}

func extractOpenAIChatOutput(payload map[string]interface{}) string {
	choices, ok := payload["choices"].([]interface{})
	if !ok {
		return ""
	}

	var parts []string
	for _, choice := range choices {
		choiceMap, ok := choice.(map[string]interface{})
		if !ok {
			continue
		}
		if message, ok := choiceMap["message"].(map[string]interface{}); ok {
			if text := extractTextFromContent(message["content"]); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		if delta, ok := choiceMap["delta"].(map[string]interface{}); ok {
			if text := extractTextFromContent(delta["content"]); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func extractOpenAIResponseOutput(payload map[string]interface{}) string {
	if outputText, ok := payload["output_text"].(string); ok && strings.TrimSpace(outputText) != "" {
		return strings.TrimSpace(outputText)
	}
	if output, ok := payload["output"].([]interface{}); ok {
		var parts []string
		for _, item := range output {
			itemMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			if text := extractTextFromContent(itemMap["content"]); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		return strings.TrimSpace(strings.Join(parts, " "))
	}
	return ""
}

func extractClaudeOutput(payload map[string]interface{}) string {
	return extractTextFromContent(payload["content"])
}

func extractClaudeStreamingOutput(payload map[string]interface{}) ChatResponseInsight {
	insight := ChatResponseInsight{}

	if message, ok := payload["message"].(map[string]interface{}); ok {
		if model := extractModelFromPayload(message); strings.TrimSpace(model) != "" {
			insight.Model = model
		}
		if content := extractTextFromContent(message["content"]); strings.TrimSpace(content) != "" {
			insight.Output = content
			return insight
		}
	}

	if model := extractModelFromPayload(payload); strings.TrimSpace(model) != "" {
		insight.Model = model
	}

	if delta, ok := payload["delta"].(map[string]interface{}); ok {
		if text, ok := delta["text"].(string); ok && strings.TrimSpace(text) != "" {
			insight.Output = text
			return insight
		}
	}

	if contentBlock, ok := payload["content_block"].(map[string]interface{}); ok {
		if text := extractTextFromContent(contentBlock); strings.TrimSpace(text) != "" {
			insight.Output = text
			return insight
		}
	}

	if content := extractTextFromContent(payload["content"]); strings.TrimSpace(content) != "" {
		insight.Output = content
		return insight
	}

	if text := extractGenericStreamingOutput(payload); strings.TrimSpace(text) != "" {
		insight.Output = text
	}
	return insight
}

func extractOpenAIResponsesStreamingOutput(payload map[string]interface{}) ChatResponseInsight {
	insight := ChatResponseInsight{}

	if model := extractModelFromPayload(payload); strings.TrimSpace(model) != "" {
		insight.Model = model
	}

	if delta, ok := payload["delta"].(string); ok && strings.TrimSpace(delta) != "" {
		insight.Output = delta
		return insight
	}
	if text, ok := payload["text"].(string); ok && strings.TrimSpace(text) != "" {
		insight.Output = text
		return insight
	}

	if part, ok := payload["part"].(map[string]interface{}); ok {
		if text := extractTextFromContent(part); strings.TrimSpace(text) != "" {
			insight.Output = text
			return insight
		}
	}

	if item, ok := payload["item"].(map[string]interface{}); ok {
		if text := extractTextFromContent(item); strings.TrimSpace(text) != "" {
			insight.Output = text
			return insight
		}
	}

	if responseObj, ok := payload["response"].(map[string]interface{}); ok {
		if text := extractTextFromContent(responseObj["output"]); strings.TrimSpace(text) != "" {
			insight.Output = text
			return insight
		}
		if text, ok := responseObj["output_text"].(string); ok && strings.TrimSpace(text) != "" {
			insight.Output = strings.TrimSpace(text)
			return insight
		}
	}

	if text := extractGenericStreamingOutput(payload); strings.TrimSpace(text) != "" {
		insight.Output = text
		return insight
	}

	return extractResponseInsightFromPayload(payload, "openai_response")
}

func extractGenericStreamingOutput(payload map[string]interface{}) string {
	candidates := []interface{}{
		payload["delta"],
		payload["text"],
		payload["content"],
		payload["part"],
		payload["item"],
		payload["message"],
		payload["content_block"],
		payload["response"],
	}

	for _, candidate := range candidates {
		if text := extractTextFromContent(candidate); strings.TrimSpace(text) != "" {
			return text
		}
	}

	return ""
}

func extractModelFromPayload(payload map[string]interface{}) string {
	if payload == nil {
		return ""
	}

	if model, ok := payload["model"].(string); ok && strings.TrimSpace(model) != "" {
		return strings.TrimSpace(model)
	}

	candidates := []string{"response", "message", "item", "part"}
	for _, key := range candidates {
		if nested, ok := payload[key].(map[string]interface{}); ok {
			if model := extractModelFromPayload(nested); strings.TrimSpace(model) != "" {
				return model
			}
		}
	}

	return ""
}

func extractGeminiOutput(payload map[string]interface{}) string {
	candidates, ok := payload["candidates"].([]interface{})
	if !ok {
		return ""
	}

	var parts []string
	for _, candidate := range candidates {
		candidateMap, ok := candidate.(map[string]interface{})
		if !ok {
			continue
		}
		if content, ok := candidateMap["content"].(map[string]interface{}); ok {
			if text := extractTextFromContent(content["parts"]); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
