package executor

import (
	"encoding/json"
	"net/http"
	"strings"

)

const antigravityPromptFeedbackMessageLimit = 2048

// antigravityPromptFeedbackError turns Gemini's HTTP 200 policy rejection into
// a non-retryable client error. The upstream returns promptFeedback without a
// candidate for these requests, which otherwise looks like a successful empty
// response to downstream clients.
func antigravityPromptFeedbackError(payload []byte) (statusErr, bool) {
	if len(payload) == 0 {
		return statusErr{}, false
	}
	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return statusErr{}, false
	}
	if wrapped, ok := raw["response"].(map[string]any); ok {
		raw = wrapped
	}
	if candidates, ok := raw["candidates"].([]any); ok && len(candidates) > 0 {
		return statusErr{}, false
	}

	feedback, _ := raw["promptFeedback"].(map[string]any)
	reason, _ := feedback["blockReason"].(string)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return statusErr{}, false
	}
	message, _ := feedback["blockReasonMessage"].(string)
	message = strings.TrimSpace(message)
	if message == "" {
		message = "The upstream provider rejected the prompt. Review the text and attached media, then try again."
	}
	if len(message) > antigravityPromptFeedbackMessageLimit {
		message = message[:antigravityPromptFeedbackMessageLimit]
	}

	body, marshalErr := json.Marshal(map[string]any{
		"error": map[string]any{
			"code":    http.StatusBadRequest,
			"message": "Upstream prompt blocked (" + reason + "): " + message,
			"status":  "INVALID_ARGUMENT",
			"details": []map[string]string{{"reason": reason}},
		},
	})
	if marshalErr != nil {
		return statusErr{code: http.StatusBadRequest, msg: "upstream prompt blocked: " + reason}, true
	}
	return statusErr{code: http.StatusBadRequest, msg: string(body)}, true
}
