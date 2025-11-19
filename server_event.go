package elevenlabs

import (
	"encoding/json"
	"errors"
	"fmt"
)

// String based Enums
type ServerEventType string
type WordType string

// String enums for ServerEventType
const (
	// TTS events
	ServerEventTypeAudio ServerEventType = "audio"
	ServerEventTypeFinal ServerEventType = "final"

	// Scribe events
	ServerEventTypeSessionStarted                    ServerEventType = "session_started"
	ServerEventTypePartialTranscript                 ServerEventType = "partial_transcript"
	ServerEventTypeCommittedTranscript               ServerEventType = "committed_transcript"
	ServerEventTypeCommittedTranscriptWithTimestamps ServerEventType = "committed_transcript_with_timestamps"
	ServerEventTypeAuthError                         ServerEventType = "auth_error"
	ServerEventTypeQuotaExceeded                     ServerEventType = "quota_exceeded"
	ServerEventTypeTranscriberError                  ServerEventType = "transcriber_error"
	ServerEventTypeInputError                        ServerEventType = "input_error"
	ServerEventTypeError                             ServerEventType = "error"
)

// String enums for WordType
const (
	WordTypeWord    WordType = "word"
	WordTypeSpacing WordType = "spacing"
)

// ServerEvent is the interface for server audio events.
type ServerEvent interface {
	ServerEventType() ServerEventType
}

// serverEventBase is an internal base type. This allows to determine the event type even if Elevenlabs doesn't
// provide one. (Info: during scribe events the event_type information is send by the server)
type serverEventBase struct {
	eventType ServerEventType
}

// ServerEventType returns the event type.
// Each concrete type (AudioOutput, FinalOutput) overrides this method to return its specific type automatically.
func (b *serverEventBase) ServerEventType() ServerEventType {
	return b.eventType
}

// NormalizedAlignment represents the normalized allignment information for the generated audio
// given the input normalized text sequence during an websocket tts audio generation.
type NormalizedAlignment struct {
	CharStartTimeMs []int    `json:"charStartTimeMs"`
	CharDurationMs  []int    `json:"charDurationMs"`
	Chars           []string `json:"chars"`
}

// Alignment represents the received server allignment information for the generated audio given the input text
// sequence during an websocket tts audio generation.
type Alignment struct {
	CharStartTimeMs []int    `json:"charStartTimeMs"`
	CharDurationMs  []int    `json:"charDurationMs"`
	Chars           []string `json:"chars"`
}

// AudioOutput represents the received server audio object during an websocket tts audio generation.
type AudioOutput struct {
	serverEventBase
	Audio               string               `json:"audio"`
	NormalizedAlignment *NormalizedAlignment `json:"normalizedAlignment,omitempty"`
	Alignment           *Alignment           `json:"alignment,omitempty"`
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

// FinalOutput is the event message that you get in a streamed websocket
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

// Word represents a single work in transcription.
type Word struct {
	Characters *[]string `json:"characters"`
	Logprob    *float64  `json:"logprob,omitempty"`
	SpeakerID  *string   `json:"speaker_id,omitempty"`
	Start      *float64  `json:"start,omitempty"`
	End        *float64  `json:"end,omitempty"`
	Text       *string   `json:"text,omitempty"`
	Type       *WordType `json:"type,omitempty"`
}

// SessionStartedConfig represents the configuration for a scribe session.
type SessionStartedConfig struct {
	SampleRate              *int     `json:"sample_rate,omitempty"`
	AudioFormat             *string  `json:"audio_format,omitempty"`
	LanguageCode            *string  `json:"language_code,omitempty"`
	CommitStrategy          *string  `json:"commit_strategy,omitempty"`
	VadSilenceThresholdSecs *float64 `json:"vad_silence_threshold_secs,omitempty"`
	VadThreshold            *float64 `json:"vad_threshold,omitempty"`
	MinSpeechDurationMs     *int     `json:"min_speech_duration_ms,omitempty"`
	MinSilenceDurationMs    *int     `json:"min_silence_duration_ms,omitempty"`
	ModelID                 *string  `json:"model_id,omitempty"`
	EnableLogging           *bool    `json:"enable_logging,omitempty"`
}

// SessionStarted represents the session_started event from the server in a scribe (Speech to Text) session.
type SessionStarted struct {
	serverEventBase
	MessageType ServerEventType       `json:"message_type"`
	SessionID   string                `json:"session_id"`
	Config      *SessionStartedConfig `json:"config,omitempty"`
}

// NewSessionStarted creates a new empty SessionStarted with the event type automatically set.
func NewSessionStarted() *SessionStarted {
	return &SessionStarted{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeSessionStarted,
		},
	}
}

// ServerEventType returns the event type for SessionStarted.
func (*SessionStarted) ServerEventType() ServerEventType {
	return ServerEventTypeSessionStarted
}

// Transcription represents a transcription from the server in a scribe (Speech to Text) session.
type Transcript struct {
	serverEventBase
	MessageType  ServerEventType `json:"message_type"`
	Text         string          `json:"text"`
	LanguageCode *string         `json:"language_code,omitempty"`
	Words        *[]Word         `json:"words,omitempty"`
}

// NewPartialTranscription creates a new empty PartialTranscript with the event type automatically set.
func NewPartialTranscript() *Transcript {
	return &Transcript{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypePartialTranscript,
		},
	}
}

// NewCommitedTranscript creates a new empty CommitedTranscript with the event type automatically set.
func NewCommitedTranscript() *Transcript {
	return &Transcript{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeCommittedTranscript,
		},
	}
}

// NewCommitedTranscriptWithTimestamps creates a new empty CommitedTranscriptWithTimestamps with the event type automatically set.
func NewCommitedTranscriptWithTimestamps() *Transcript {
	return &Transcript{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeCommittedTranscriptWithTimestamps,
		},
	}
}

// ScribeError represents an error during a scribe session.
type ScribeError struct {
	serverEventBase
	MessageType ServerEventType `json:"message_type"`
	Error       string          `json:"error"`
}

// NewScribeError creates a new empty ScribeError with the event type automatically set.
func NewScribeError() *ScribeError {
	return &ScribeError{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeError,
		},
	}
}

// NewScribeAuthError creates a new empty ScribeAuthError with the event type automatically set.
func NewScribeAuthError() *ScribeError {
	return &ScribeError{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeAuthError,
		},
	}
}

// NewScribeQuotaExceeded creates a new empty ScribeQuotaExceeded with the event type automatically set.
func NewScribeQuotaExceeded() *ScribeError {
	return &ScribeError{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeQuotaExceeded,
		},
	}
}

func NewScribeInputError() *ScribeError {
	return &ScribeError{
		serverEventBase: serverEventBase{
			eventType: ServerEventTypeInputError,
		},
	}
}

// UnmarshalServerEvent unmarshals the server event from the given JSON data.
func UnmarshalServerEvent(data []byte) (ServerEvent, error) {
	// Parse into map for fast secure field checking
	var temp map[string]any
	if err := json.Unmarshal(data, &temp); err != nil {
		return nil, err
	}

	// Check if message is from scribe
	if msg_type, ok := temp["message_type"].(string); ok && msg_type != "" { // transcription
		switch msg_type {
		case string(ServerEventTypeSessionStarted):
			sessionStarted := NewSessionStarted()
			if err := json.Unmarshal(data, sessionStarted); err != nil {
				return nil, err
			}
			return sessionStarted, nil
		case string(ServerEventTypePartialTranscript):
			partialTranscript := NewPartialTranscript()
			if err := json.Unmarshal(data, partialTranscript); err != nil {
				return nil, err
			}
			return partialTranscript, nil
		case string(ServerEventTypeCommittedTranscript):
			committedTranscript := NewCommitedTranscript()
			if err := json.Unmarshal(data, committedTranscript); err != nil {
				return nil, err
			}
			return committedTranscript, nil
		case string(ServerEventTypeCommittedTranscriptWithTimestamps):
			committedTranscriptWithTimestamps := NewCommitedTranscriptWithTimestamps()
			if err := json.Unmarshal(data, committedTranscriptWithTimestamps); err != nil {
				return nil, err
			}
			return committedTranscriptWithTimestamps, nil
		case string(ServerEventTypeError):
			scribeError := NewScribeError()
			if err := json.Unmarshal(data, scribeError); err != nil {
				return nil, err
			}
			return scribeError, nil
		case string(ServerEventTypeInputError):
			inputError := NewScribeInputError()
			if err := json.Unmarshal(data, inputError); err != nil {
				return nil, err
			}
			return inputError, nil
		case string(ServerEventTypeAuthError):
			authError := NewScribeAuthError()
			if err := json.Unmarshal(data, authError); err != nil {
				return nil, err
			}
			return authError, nil
		case string(ServerEventTypeQuotaExceeded):
			quotaExceeded := NewScribeQuotaExceeded()
			if err := json.Unmarshal(data, quotaExceeded); err != nil {
				return nil, err
			}
			return quotaExceeded, nil
		default:
			return nil, fmt.Errorf("%s: unknown scribe message type", msg_type)
		}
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
