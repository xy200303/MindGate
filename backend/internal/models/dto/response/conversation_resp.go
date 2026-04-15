package response

type ConversationResp struct {
	ID                 uint   `json:"id"`
	UserID             uint   `json:"user_id"`
	UserInterfaceID    uint   `json:"user_interface_id"`
	Title              string `json:"title"`
	SourceClient       string `json:"source_client"`
	SourceProtocol     string `json:"source_protocol"`
	ExternalSessionID  string `json:"external_session_id"`
	ContextType        string `json:"context_type"`
	ProjectName        string `json:"project_name"`
	WorkspacePath      string `json:"workspace_path"`
	Summary            string `json:"summary"`
	LastMessageAt      string `json:"last_message_at"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
	MessageCount       int64  `json:"message_count"`
	RequestCount       int64  `json:"request_count"`
	LastMessagePreview string `json:"last_message_preview"`
}

type ConversationListResp struct {
	List          []ConversationResp `json:"list"`
	SourceClients []string           `json:"source_clients"`
	Total         int64              `json:"total"`
	Page          int                `json:"page"`
	PageSize      int                `json:"page_size"`
}

type ConversationMessageResp struct {
	ID               uint   `json:"id"`
	GatewayRequestID *uint  `json:"gateway_request_id,omitempty"`
	Role             string `json:"role"`
	Source           string `json:"source"`
	Content          string `json:"content"`
	ContentRedacted  string `json:"content_redacted"`
	ContentType      string `json:"content_type"`
	ToolCallID       string `json:"tool_call_id"`
	Sequence         int64  `json:"sequence"`
	Metadata         string `json:"metadata"`
	CreatedAt        string `json:"created_at"`
}

type GatewayRequestResp struct {
	ID               uint   `json:"id"`
	RequestPath      string `json:"request_path"`
	SourceProtocol   string `json:"source_protocol"`
	TargetProtocol   string `json:"target_protocol"`
	Model            string `json:"model"`
	Stream           bool   `json:"stream"`
	StatusCode       int    `json:"status_code"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	TotalTokens      int    `json:"total_tokens"`
	LatencyMS        int64  `json:"latency_ms"`
	ErrorCode        string `json:"error_code"`
	ErrorMessage     string `json:"error_message"`
	RequestMeta      string `json:"request_meta"`
	ResponseMeta     string `json:"response_meta"`
	CreatedAt        string `json:"created_at"`
}

type ConversationDetailResp struct {
	Conversation ConversationResp          `json:"conversation"`
	Messages     []ConversationMessageResp `json:"messages"`
	Requests     []GatewayRequestResp      `json:"requests"`
}
