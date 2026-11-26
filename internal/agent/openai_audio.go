package agent

import "errors"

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
	return ChatMessage{}, errors.New("not implemented")
}
