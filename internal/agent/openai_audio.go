package agent

import (
	"encoding/base64"
	"strings"
)

// AudioInput holds a raw uploaded audio clip and its format (e.g., "wav", "mp3").
type AudioInput struct {
	Data   []byte
	Format string
}

// InputAudioPayload is the wire representation of an OpenAI input_audio content part.
type InputAudioPayload struct {
	Data   string `json:"data"`
	Format string `json:"format"`
}

// ContentPart is a multimodal content item inside a ChatMessage.
type ContentPart struct {
	Type       string             `json:"type"`
	Text       string             `json:"text,omitempty"`
	InputAudio *InputAudioPayload `json:"input_audio,omitempty"`
}

// BuildAudioUserMessage encodes an audio clip into an OpenAI-compatible user ChatMessage
// when supportsAudio is true, or returns a clear error for text-only models.
func BuildAudioUserMessage(supportsAudio bool, text string, audio AudioInput) (ChatMessage, error) {
	if !supportsAudio {
		return ChatMessage{}, &AgentError{
			Kind:    ErrorProtocol,
			Message: "selected model does not support audio input",
		}
	}
	if len(audio.Data) == 0 {
		return ChatMessage{}, &AgentError{
			Kind:    ErrorProtocol,
			Message: "audio input data is empty",
		}
	}
	format := normalizeAudioFormat(audio.Format)
	if format == "" {
		return ChatMessage{}, &AgentError{
			Kind:    ErrorProtocol,
			Message: "invalid or missing audio format",
		}
	}

	parts := make([]ContentPart, 0, 2)
	if text != "" {
		parts = append(parts, ContentPart{
			Type: "text",
			Text: text,
		})
	}
	parts = append(parts, ContentPart{
		Type: "input_audio",
		InputAudio: &InputAudioPayload{
			Data:   base64.StdEncoding.EncodeToString(audio.Data),
			Format: format,
		},
	})

	return ChatMessage{
		Role:    "user",
		Content: parts,
	}, nil
}

func normalizeAudioFormat(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, ".")
	if idx := strings.IndexByte(s, ';'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	switch s {
	case "audio/wav", "audio/x-wav", "audio/wave":
		return "wav"
	case "audio/mpeg", "audio/mp3":
		return "mp3"
	case "audio/ogg":
		return "ogg"
	case "audio/flac":
		return "flac"
	case "audio/webm":
		return "webm"
	case "audio/mp4", "audio/m4a", "audio/x-m4a":
		return "m4a"
	case "audio/aac":
		return "aac"
	case "audio/pcm", "audio/l16":
		return "pcm"
	}
	if s == "" {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return ""
		}
	}
	return s
}

func messagesContainAudio(messages []ChatMessage) bool {
	for _, msg := range messages {
		switch content := msg.Content.(type) {
		case []ContentPart:
			for _, part := range content {
				if part.Type == "input_audio" || part.InputAudio != nil {
					return true
				}
			}
		case ContentPart:
			if content.Type == "input_audio" || content.InputAudio != nil {
				return true
			}
		case *ContentPart:
			if content != nil && (content.Type == "input_audio" || content.InputAudio != nil) {
				return true
			}
		case []any:
			for _, item := range content {
				switch part := item.(type) {
				case ContentPart:
					if part.Type == "input_audio" || part.InputAudio != nil {
						return true
					}
				case *ContentPart:
					if part != nil && (part.Type == "input_audio" || part.InputAudio != nil) {
						return true
					}
				case map[string]any:
					if t, _ := part["type"].(string); t == "input_audio" {
						return true
					}
				}
			}
		}
	}
	return false
}
