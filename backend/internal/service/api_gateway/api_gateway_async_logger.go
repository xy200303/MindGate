package apigatewaysvc

import (
	"net/http"
	"strings"
	"time"
)

const gatewayLogQueueSize = 1024

type gatewayLogTask struct {
	requestContext  RequestContextInsight
	target          GatewayTarget
	statusCode      int
	duration        time.Duration
	errorMessage    string
	requestInsight  GatewayRequestInsight
	responseInsight ChatResponseInsight
}

type RequestContextInsight struct {
	Method        string
	Path          string
	UserAgent     string
	SourceClient  string
	ProjectName   string
	WorkspacePath string
}

func (s *APIGatewayService) startAsyncLogWorker() {
	if s.logQueue == nil {
		return
	}

	go func() {
		for task := range s.logQueue {
			s.logGatewayRequestSync(&task.target, task.requestContext.Method, task.requestContext.Path, task.statusCode, task.duration, task.errorMessage, task.requestInsight)
			s.logChatRecordSync(&task.target, task.statusCode, task.duration, task.errorMessage, task.requestInsight, task.responseInsight)
			s.logConversationDataSync(task.requestContext, &task.target, task.statusCode, task.duration, task.errorMessage, task.requestInsight, task.responseInsight)
		}
	}()
}

func (s *APIGatewayService) enqueueGatewayLog(
	requestContext RequestContextInsight,
	target *GatewayTarget,
	statusCode int,
	duration time.Duration,
	errorMessage string,
	requestInsight GatewayRequestInsight,
	responseInsight ChatResponseInsight,
) {
	if s.logQueue == nil || target == nil {
		return
	}

	task := gatewayLogTask{
		requestContext:  requestContext,
		target:          *target,
		statusCode:      statusCode,
		duration:        duration,
		errorMessage:    errorMessage,
		requestInsight:  cloneGatewayRequestInsight(requestInsight),
		responseInsight: responseInsight,
	}

	select {
	case s.logQueue <- task:
	default:
		// Drop non-critical logs rather than slowing down gateway responses when the queue is saturated.
	}
}

func buildRequestContextInsight(method string, path string, userAgent string, sourceClient string, projectName string, workspacePath string) RequestContextInsight {
	return RequestContextInsight{
		Method:        strings.TrimSpace(method),
		Path:          strings.TrimSpace(path),
		UserAgent:     strings.TrimSpace(userAgent),
		SourceClient:  strings.TrimSpace(sourceClient),
		ProjectName:   strings.TrimSpace(projectName),
		WorkspacePath: strings.TrimSpace(workspacePath),
	}
}

func detectProjectName(req *http.Request) string {
	if req == nil {
		return ""
	}
	return truncateText(firstNonEmpty(
		req.Header.Get("X-Project-Name"),
		req.Header.Get("X-Workspace-Name"),
	), 128)
}

func detectWorkspacePath(req *http.Request) string {
	if req == nil {
		return ""
	}
	return truncateText(firstNonEmpty(
		req.Header.Get("X-Workspace-Path"),
		req.Header.Get("X-Project-Path"),
	), 512)
}

func cloneGatewayRequestInsight(insight GatewayRequestInsight) GatewayRequestInsight {
	cloned := insight
	if len(insight.Messages) > 0 {
		cloned.Messages = append([]ChatMessage(nil), insight.Messages...)
	}
	return cloned
}
