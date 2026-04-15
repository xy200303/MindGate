package apigatewaysvc

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"backend/internal/models/dto/requests"
	"backend/internal/models/dto/response"
	"backend/internal/models/entities"
	"backend/internal/pkg/config"
	"backend/internal/pkg/utils"
	apigatewayrepo "backend/internal/repository/api_gateway"
)

type APIGatewayService struct {
	cfg               *config.Config
	userInterfaceRepo *apigatewayrepo.UserInterfaceRepository
	logRepo           *apigatewayrepo.GatewayRequestLogRepository
	chatRepo          *apigatewayrepo.ChatRecordRepository
	conversationRepo  *apigatewayrepo.ConversationRepository
	messageRepo       *apigatewayrepo.ConversationMessageRepository
	requestRepo       *apigatewayrepo.GatewayRequestRepository
	httpClient        *http.Client
	logQueue          chan gatewayLogTask
}

func NewAPIGatewayService(
	cfg *config.Config,
	userInterfaceRepo *apigatewayrepo.UserInterfaceRepository,
	logRepo *apigatewayrepo.GatewayRequestLogRepository,
	chatRepo *apigatewayrepo.ChatRecordRepository,
	conversationRepo *apigatewayrepo.ConversationRepository,
	messageRepo *apigatewayrepo.ConversationMessageRepository,
	requestRepo *apigatewayrepo.GatewayRequestRepository,
) *APIGatewayService {
	service := &APIGatewayService{
		logQueue:          make(chan gatewayLogTask, gatewayLogQueueSize),
		cfg:               cfg,
		userInterfaceRepo: userInterfaceRepo,
		logRepo:           logRepo,
		chatRepo:          chatRepo,
		conversationRepo:  conversationRepo,
		messageRepo:       messageRepo,
		requestRepo:       requestRepo,
		httpClient: &http.Client{
			Timeout: time.Duration(cfg.MindGateUpstreamTimeoutSec) * time.Second,
		},
	}
	service.startAsyncLogWorker()
	return service
}

func (s *APIGatewayService) ListInterfaces(userID uint) ([]response.UserInterfaceResp, error) {
	items, err := s.userInterfaceRepo.ListByUserID(userID)
	if err != nil {
		return nil, err
	}

	resp := make([]response.UserInterfaceResp, 0, len(items))
	for _, item := range items {
		mapped, err := s.toUserInterfaceResp(item)
		if err != nil {
			return nil, err
		}
		resp = append(resp, mapped)
	}
	return resp, nil
}

func (s *APIGatewayService) CreateInterface(userID uint, req requests.CreateUserInterfaceReq) (*response.CreateUserInterfaceResp, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	interfaceType, err := normalizeInterfaceType(req.InterfaceType)
	if err != nil {
		return nil, err
	}
	targetBaseURL, err := normalizeTargetBaseURL(req.TargetBaseURL, interfaceType)
	if err != nil {
		return nil, err
	}
	targetAPIKey := strings.TrimSpace(req.TargetAPIKey)
	if targetAPIKey == "" {
		return nil, fmt.Errorf("target api key is required")
	}
	encryptedKey, err := utils.EncryptString(s.cfg.MindGateKeyEncryptionSecret, targetAPIKey)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt target api key: %w", err)
	}
	gatewayKey, gatewayKeyHash, gatewayKeyPrefix, err := utils.GenerateGatewayKey()
	if err != nil {
		return nil, fmt.Errorf("failed to generate gateway key: %w", err)
	}
	gatewayKeyEncrypted, err := utils.EncryptString(s.cfg.MindGateKeyEncryptionSecret, gatewayKey)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt gateway key: %w", err)
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	item := &entities.UserInterface{
		UserID:                userID,
		Name:                  name,
		InterfaceType:         interfaceType,
		TargetBaseURL:         targetBaseURL,
		TargetAPIKeyEncrypted: encryptedKey,
		TargetAPIKeyMask:      utils.MaskSecret(targetAPIKey),
		DefaultModel:          strings.TrimSpace(req.DefaultModel),
		Enabled:               enabled,
		GatewayKeyEncrypted:   gatewayKeyEncrypted,
		GatewayKeyHash:        gatewayKeyHash,
		GatewayKeyPrefix:      gatewayKeyPrefix,
	}
	if err := s.userInterfaceRepo.Create(item); err != nil {
		return nil, err
	}

	interfaceResp, err := s.toUserInterfaceResp(*item)
	if err != nil {
		return nil, err
	}

	return &response.CreateUserInterfaceResp{
		Interface:  interfaceResp,
		GatewayKey: gatewayKey,
	}, nil
}

func (s *APIGatewayService) UpdateInterface(userID uint, interfaceID uint, req requests.UpdateUserInterfaceReq) (*response.UserInterfaceResp, error) {
	item, err := s.userInterfaceRepo.FindByIDForUser(interfaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("interface not found")
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	interfaceType, err := normalizeInterfaceType(req.InterfaceType)
	if err != nil {
		return nil, err
	}
	targetBaseURL, err := normalizeTargetBaseURL(req.TargetBaseURL, interfaceType)
	if err != nil {
		return nil, err
	}

	item.Name = name
	item.InterfaceType = interfaceType
	item.TargetBaseURL = targetBaseURL
	item.DefaultModel = strings.TrimSpace(req.DefaultModel)
	if req.Enabled != nil {
		item.Enabled = *req.Enabled
	}

	if targetAPIKey := strings.TrimSpace(req.TargetAPIKey); targetAPIKey != "" {
		encryptedKey, err := utils.EncryptString(s.cfg.MindGateKeyEncryptionSecret, targetAPIKey)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt target api key: %w", err)
		}
		item.TargetAPIKeyEncrypted = encryptedKey
		item.TargetAPIKeyMask = utils.MaskSecret(targetAPIKey)
	}

	if err := s.userInterfaceRepo.Update(item); err != nil {
		return nil, err
	}

	resp, err := s.toUserInterfaceResp(*item)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

func (s *APIGatewayService) DeleteInterface(userID uint, interfaceID uint) error {
	if _, err := s.userInterfaceRepo.FindByIDForUser(interfaceID, userID); err != nil {
		return fmt.Errorf("interface not found")
	}
	return s.userInterfaceRepo.Delete(interfaceID, userID)
}

func (s *APIGatewayService) RegenerateInterfaceGatewayKey(userID uint, interfaceID uint) (*response.RegenerateUserInterfaceGatewayKeyResp, error) {
	item, err := s.userInterfaceRepo.FindByIDForUser(interfaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("interface not found")
	}

	gatewayKey, gatewayKeyHash, gatewayKeyPrefix, err := utils.GenerateGatewayKey()
	if err != nil {
		return nil, fmt.Errorf("failed to generate gateway key: %w", err)
	}
	gatewayKeyEncrypted, err := utils.EncryptString(s.cfg.MindGateKeyEncryptionSecret, gatewayKey)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt gateway key: %w", err)
	}

	item.GatewayKeyEncrypted = gatewayKeyEncrypted
	item.GatewayKeyHash = gatewayKeyHash
	item.GatewayKeyPrefix = gatewayKeyPrefix
	if err := s.userInterfaceRepo.Update(item); err != nil {
		return nil, err
	}

	resp, err := s.toUserInterfaceResp(*item)
	if err != nil {
		return nil, err
	}

	return &response.RegenerateUserInterfaceGatewayKeyResp{
		Interface:  resp,
		GatewayKey: gatewayKey,
	}, nil
}

func (s *APIGatewayService) toUserInterfaceResp(item entities.UserInterface) (response.UserInterfaceResp, error) {
	gatewayKey := ""
	if strings.TrimSpace(item.GatewayKeyEncrypted) != "" {
		decrypted, err := utils.DecryptString(s.cfg.MindGateKeyEncryptionSecret, item.GatewayKeyEncrypted)
		if err != nil {
			return response.UserInterfaceResp{}, fmt.Errorf("failed to decrypt gateway key: %w", err)
		}
		gatewayKey = decrypted
	}

	return response.UserInterfaceResp{
		ID:               item.ID,
		Name:             item.Name,
		InterfaceType:    item.InterfaceType,
		TargetBaseURL:    item.TargetBaseURL,
		TargetAPIKeyMask: item.TargetAPIKeyMask,
		DefaultModel:     item.DefaultModel,
		Enabled:          item.Enabled,
		GatewayKey:       gatewayKey,
		GatewayKeyPrefix: item.GatewayKeyPrefix,
		LastUsedAt:       item.LastUsedAt,
		CreatedAt:        item.CreatedAt,
		UpdatedAt:        item.UpdatedAt,
	}, nil
}

func (s *APIGatewayService) ListGatewayRequestLogs(userID uint, req requests.ListGatewayRequestLogsReq) (*response.GatewayRequestLogListResp, error) {
	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	items, total, err := s.logRepo.ListByUserID(userID, req.InterfaceID, req.Keyword, req.StatusCode, page, pageSize)
	if err != nil {
		return nil, err
	}

	list := make([]response.GatewayRequestLogResp, 0, len(items))
	for _, item := range items {
		list = append(list, response.GatewayRequestLogResp{
			ID:              item.ID,
			UserID:          item.UserID,
			UserInterfaceID: item.UserInterfaceID,
			InterfaceType:   item.InterfaceType,
			RequestMethod:   item.RequestMethod,
			RequestPath:     item.RequestPath,
			UpstreamURL:     item.UpstreamURL,
			Model:           item.Model,
			StatusCode:      item.StatusCode,
			DurationMS:      item.DurationMS,
			ErrorMessage:    item.ErrorMessage,
			CreatedAt:       item.CreatedAt.Format(time.RFC3339),
		})
	}

	return &response.GatewayRequestLogListResp{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *APIGatewayService) GetGatewayDisplayConfig() *response.GatewayDisplayConfigResp {
	return &response.GatewayDisplayConfigResp{
		GatewayBaseURL: strings.TrimRight(strings.TrimSpace(s.cfg.PublicBackendBaseURL), "/"),
	}
}

func (s *APIGatewayService) ListConversations(userID uint, req requests.ListConversationsReq) (*response.ConversationListResp, error) {
	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	items, total, err := s.conversationRepo.ListByUserID(
		userID,
		req.InterfaceID,
		req.SourceClient,
		req.ContextType,
		req.HasSummary,
		req.Keyword,
		page,
		pageSize,
	)
	if err != nil {
		return nil, err
	}

	conversationIDs := make([]uint, 0, len(items))
	for _, item := range items {
		conversationIDs = append(conversationIDs, item.ID)
	}

	messageCounts, _ := s.messageRepo.CountByConversationIDs(conversationIDs)
	requestCounts, _ := s.requestRepo.CountByConversationIDs(conversationIDs)
	latestMessages, _ := s.messageRepo.ListLatestByConversationIDs(conversationIDs)

	list := make([]response.ConversationResp, 0, len(items))
	for _, item := range items {
		lastPreview := ""
		if latestMessage, ok := latestMessages[item.ID]; ok {
			lastPreview = truncateText(strings.TrimSpace(latestMessage.Content), 160)
		}
		list = append(list, mapConversationResp(item, messageCounts[item.ID], requestCounts[item.ID], lastPreview))
	}

	sourceClients, _ := s.conversationRepo.ListSourceClientsByUserID(userID)

	return &response.ConversationListResp{
		List:          list,
		SourceClients: sourceClients,
		Total:         total,
		Page:          page,
		PageSize:      pageSize,
	}, nil
}

func (s *APIGatewayService) GetConversationDetail(userID uint, conversationID uint) (*response.ConversationDetailResp, error) {
	item, err := s.conversationRepo.FindByIDForUser(conversationID, userID)
	if err != nil {
		return nil, fmt.Errorf("conversation not found")
	}

	messageCount, _ := s.messageRepo.CountByConversation(item.ID)
	requestCount, _ := s.requestRepo.CountByConversation(item.ID)
	lastPreview := ""

	messages, err := s.messageRepo.ListByConversation(item.ID)
	if err != nil {
		return nil, err
	}
	if len(messages) > 0 {
		lastPreview = truncateText(strings.TrimSpace(messages[len(messages)-1].Content), 160)
	}

	requestsList, err := s.requestRepo.ListByConversation(item.ID)
	if err != nil {
		return nil, err
	}

	respMessages := make([]response.ConversationMessageResp, 0, len(messages))
	for _, message := range messages {
		respMessages = append(respMessages, response.ConversationMessageResp{
			ID:               message.ID,
			GatewayRequestID: message.GatewayRequestID,
			Role:             message.Role,
			Source:           message.Source,
			Content:          message.Content,
			ContentRedacted:  message.ContentRedacted,
			ContentType:      message.ContentType,
			ToolCallID:       message.ToolCallID,
			Sequence:         message.Sequence,
			Metadata:         message.Metadata,
			CreatedAt:        message.CreatedAt.Format(time.RFC3339),
		})
	}

	respRequests := make([]response.GatewayRequestResp, 0, len(requestsList))
	for _, requestItem := range requestsList {
		respRequests = append(respRequests, response.GatewayRequestResp{
			ID:               requestItem.ID,
			RequestPath:      requestItem.RequestPath,
			SourceProtocol:   requestItem.SourceProtocol,
			TargetProtocol:   requestItem.TargetProtocol,
			Model:            requestItem.Model,
			Stream:           requestItem.Stream,
			StatusCode:       requestItem.StatusCode,
			PromptTokens:     requestItem.PromptTokens,
			CompletionTokens: requestItem.CompletionTokens,
			TotalTokens:      requestItem.TotalTokens,
			LatencyMS:        requestItem.LatencyMS,
			ErrorCode:        requestItem.ErrorCode,
			ErrorMessage:     requestItem.ErrorMessage,
			RequestMeta:      requestItem.RequestMeta,
			ResponseMeta:     requestItem.ResponseMeta,
			CreatedAt:        requestItem.CreatedAt.Format(time.RFC3339),
		})
	}

	return &response.ConversationDetailResp{
		Conversation: mapConversationResp(*item, messageCount, requestCount, lastPreview),
		Messages:     respMessages,
		Requests:     respRequests,
	}, nil
}

func mapConversationResp(item entities.Conversation, messageCount int64, requestCount int64, lastPreview string) response.ConversationResp {
	return response.ConversationResp{
		ID:                 item.ID,
		UserID:             item.UserID,
		UserInterfaceID:    item.UserInterfaceID,
		Title:              item.Title,
		SourceClient:       item.SourceClient,
		SourceProtocol:     item.SourceProtocol,
		ExternalSessionID:  item.ExternalSessionID,
		ContextType:        item.ContextType,
		ProjectName:        item.ProjectName,
		WorkspacePath:      item.WorkspacePath,
		Summary:            item.Summary,
		LastMessageAt:      item.LastMessageAt.Format(time.RFC3339),
		CreatedAt:          item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          item.UpdatedAt.Format(time.RFC3339),
		MessageCount:       messageCount,
		RequestCount:       requestCount,
		LastMessagePreview: lastPreview,
	}
}

func (s *APIGatewayService) UpdateConversationTitle(userID uint, conversationID uint, req requests.UpdateConversationReq) (*response.ConversationResp, error) {
	item, err := s.conversationRepo.FindByIDForUser(conversationID, userID)
	if err != nil {
		return nil, fmt.Errorf("conversation not found")
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, fmt.Errorf("title is required")
	}

	item.Title = truncateText(title, 255)
	if err := s.conversationRepo.Update(item); err != nil {
		return nil, err
	}

	messageCount, _ := s.messageRepo.CountByConversation(item.ID)
	requestCount, _ := s.requestRepo.CountByConversation(item.ID)
	lastPreview := ""
	if messages, err := s.messageRepo.ListRecentByConversation(item.ID, 1); err == nil && len(messages) > 0 {
		lastPreview = truncateText(strings.TrimSpace(messages[0].Content), 160)
	}

	resp := mapConversationResp(*item, messageCount, requestCount, lastPreview)
	return &resp, nil
}

func (s *APIGatewayService) DeleteConversation(userID uint, conversationID uint) error {
	item, err := s.conversationRepo.FindByIDForUser(conversationID, userID)
	if err != nil {
		return fmt.Errorf("conversation not found")
	}

	if err := s.messageRepo.DeleteByConversation(item.ID); err != nil {
		return err
	}
	if err := s.requestRepo.DeleteByConversation(item.ID); err != nil {
		return err
	}
	return s.conversationRepo.Delete(item.ID, userID)
}

func (s *APIGatewayService) GenerateConversationSummary(userID uint, conversationID uint) (*response.ConversationResp, error) {
	item, err := s.conversationRepo.FindByIDForUser(conversationID, userID)
	if err != nil {
		return nil, fmt.Errorf("conversation not found")
	}

	messages, err := s.messageRepo.ListByConversation(item.ID)
	if err != nil {
		return nil, err
	}

	item.Summary = buildConversationSummary(messages)
	if err := s.conversationRepo.Update(item); err != nil {
		return nil, err
	}

	messageCount, _ := s.messageRepo.CountByConversation(item.ID)
	requestCount, _ := s.requestRepo.CountByConversation(item.ID)
	lastPreview := ""
	if len(messages) > 0 {
		lastPreview = truncateText(strings.TrimSpace(messages[len(messages)-1].Content), 160)
	}

	resp := mapConversationResp(*item, messageCount, requestCount, lastPreview)
	return &resp, nil
}
