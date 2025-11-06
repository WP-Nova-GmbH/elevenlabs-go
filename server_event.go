package elevenlabs

import (
	"encoding/json"
	"errors"
)

type ServerEventType string

const (
	ServerEventTypeAudio ServerEventType = "audio"
	ServerEventTypeFinal ServerEventType = "final"
)

// ServerEvent is the interface for server audio events.
type ServerEvent interface {
	ServerEventType() ServerEventType
}

// serverEventBase is an internal base type.
// This allows us to determine the event type even if Elevenlabs doesn't provide one.
type serverEventBase struct {
	eventType ServerEventType
}

// ServerEventType returns the event type.
// Each concrete type (AudioOutput, FinalOutput) overrides this method
// to return its specific type automatically.
func (b *serverEventBase) ServerEventType() ServerEventType {
	return b.eventType
}

type NormalizedAlignment struct {
	CharStartTimeMs []int    `json:"charStartTimeMs"`
	CharDurationMs  []int    `json:"charDurationMs"`
	Chars           []string `json:"chars"`
}

type Alignment struct {
	CharStartTimeMs []int    `json:"charStartTimeMs"`
	CharDurationMs  []int    `json:"charDurationMs"`
	Chars           []string `json:"chars"`
}

type AudioOutput struct {
	serverEventBase
	Audio               string               `json:"audio"`
	NormalizedAlignment *NormalizedAlignment `json:"normalizedAlignment,omitempty"`
	Allignment          *Alignment           `json:"alignment,omitempty"`
}

// NewAudioOutput creates a new AudioOutput with the event type automatically set.
//
//	audio := NewAudioOutput()
//	audio.Audio = "base64data"
func NewAudioOutput() *AudioOutput {
	return &AudioOutput{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeAudio,
		},
	}
}

// ServerEventType returns the event type for AudioOutput.
func (*AudioOutput) ServerEventType() ServerEventType {
	return ServerEventTypeAudio
}

type FinalOutput struct {
	serverEventBase
	IsFinal bool `json:"isFinal"`
}

// NewFinalOutput creates a new FinalOutput with the event type automatically set.
//
//	final := NewFinalOutput()
//	final.IsFinal = true
func NewFinalOutput() *FinalOutput {
	return &FinalOutput{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeFinal,
		},
	}
}

// ServerEventType returns the event type for FinalOutput.
func (*FinalOutput) ServerEventType() ServerEventType {
	return ServerEventTypeFinal
}

// UnmarshalServerEvent unmarshals the server event from the given JSON data.
func UnmarshalServerEvent(data []byte) (ServerEvent, error) {
	// Parse into map for fast secure field checking
	var temp map[string]any
	if err := json.Unmarshal(data, &temp); err != nil {
		return nil, err
	}

	// Check which message type we have
	if audio, ok := temp["audio"].(string); ok && audio != "" { // audio message
		audioOutput := NewAudioOutput()
		if err := json.Unmarshal(data, audioOutput); err != nil {
			return nil, err
		}
		return audioOutput, nil
	}

	if isFinal, ok := temp["isFinal"].(bool); ok && isFinal { // final message
		finalOutput := NewFinalOutput()
		if err := json.Unmarshal(data, finalOutput); err != nil {
			return nil, err
		}
		return finalOutput, nil
	}

	return nil, errors.New("unable to unmarshal server event: unknown server message")
}
