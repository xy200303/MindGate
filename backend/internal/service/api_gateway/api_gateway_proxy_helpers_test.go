package apigatewaysvc

import "testing"

func TestInspectResponseBodyOpenAIChatStreaming(t *testing.T) {
	raw := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"，世界\"}}]}\n\ndata: [DONE]\n")

	insight := inspectResponseBody(raw, "text/event-stream", "openai_api")

	if insight.Output != "你好 ，世界" {
		t.Fatalf("expected parsed output, got %q", insight.Output)
	}
}

func TestInspectResponseBodyOpenAIResponsesStreaming(t *testing.T) {
	raw := []byte("data: {\"type\":\"response.created\",\"response\":{\"model\":\"gpt-5\"}}\n\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Hello\"}\n\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\" world\"}\n\ndata: [DONE]\n")

	insight := inspectResponseBody(raw, "text/event-stream; charset=utf-8", "openai_response")

	if insight.Model != "gpt-5" {
		t.Fatalf("expected model gpt-5, got %q", insight.Model)
	}
	if insight.Output != "Hello world" {
		t.Fatalf("expected parsed output, got %q", insight.Output)
	}
}

func TestInspectResponseBodyClaudeStreaming(t *testing.T) {
	raw := []byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"model\":\"claude-sonnet-4-20250514\"}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"你好\"}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"，Claude\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n")

	insight := inspectResponseBody(raw, "text/event-stream", "claude")

	if insight.Model != "claude-sonnet-4-20250514" {
		t.Fatalf("expected model to be parsed, got %q", insight.Model)
	}
	if insight.Output != "你好 ，Claude" {
		t.Fatalf("expected parsed output, got %q", insight.Output)
	}
}
