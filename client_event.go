package elevenlabs

import (
	"encoding/json"
)

// ClientEventType specifies the events a client can send in a websocket connection
type ClientEventType string

const (
	ClientEventTypeInitializeConnection ClientEventType = "initializeConnection"
	ClientEventTypeSendText             ClientEventType = "sendText"
	ClientEventTypeCloseConnection      ClientEventType = "closeConnection"
)

// ClientEvent is the interface for client event.
type ClientEvent interface {
	ClientEventType() ClientEventType
}

// clientEventBase is an base type.
type clientEventBase struct {
	eventType ClientEventType `json:"-"` // always exlude from json: just use internal
}

// ServerEventType returns the event type.
// Each concrete type (AudioOutput, FinalOutput) overrides this method
// to return its specific type automatically.
func (b *clientEventBase) ClientEventType() ClientEventType {
	return b.eventType
}

type GenerationConfig struct {
	ChunkLengthSchedule *[]float64 `json:"chunk_length_schedule,omitempty"`
}

// InitializeConnectionEvent is the event for initializing a new connection.
// The text field must be text=" ", thats why it is privat to the struct.
type InitializeConnectionEvent struct {
	clientEventBase
	VoiceSettings                   *VoiceSettings                    `json:"voice_settings,omitempty"`
	GenerationConfig                *GenerationConfig                 `json:"generation_config,omitempty"`
	PronunciationDictionaryLocators *[]PronunciationDictionaryLocator `json:"pronunciation_dictionary_locators,omitempty"`
	XiApiKey                        *string                           `json:"xi-api-key,omitempty"`
	Authorization                   *string                           `json:"authorization,omitempty"`
}

// Option type for InitializeConnectionEvent
type InitializeConnectionOption func(*InitializeConnectionEvent)

// WithVoiceSettings let you configure the voice used to generate audio
func WithVoiceSettings(vs *VoiceSettings) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.VoiceSettings = vs
	}
}

func WithGenerationConfig(gc *GenerationConfig) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.GenerationConfig = gc
	}
}

func WithPronunciationDictionaryLocators(locators []PronunciationDictionaryLocator) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.PronunciationDictionaryLocators = &locators
	}
}

func WithXiApiKey(key string) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.XiApiKey = &key
	}
}

func WithAuthorization(auth string) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.Authorization = &auth
	}
}

// NewInitializeConnectionEvent is the constructor for the InitializeConnectionEvent
func NewInitializeConnectionEvent(opts ...InitializeConnectionOption) *InitializeConnectionEvent {
	event := &InitializeConnectionEvent{
		clientEventBase: clientEventBase{
			eventType: ClientEventTypeInitializeConnection,
		},
	}

	// Apply all options
	for _, opt := range opts {
		opt(event)
	}

	return event
}

// ClientEventType returns the string representation for the InitializeConnectionEvent
func (e InitializeConnectionEvent) ClientEventType() ClientEventType {
	return ClientEventTypeInitializeConnection
}

// MarshalJSON transforms the go event object into a JSON
func (e *InitializeConnectionEvent) MarshalJSON() ([]byte, error) {
	type Alias InitializeConnectionEvent
	return json.Marshal(&struct {
		Text string `json:"text"`
		*Alias
	}{
		Text:  " ", // Force " " without modifying e.text
		Alias: (*Alias)(e),
	})
}

// CloseConnectionEvent is the event a client can send to close a tts generation
type CloseConnectionEvent struct {
	clientEventBase
}

// ClientEventType returns the string representation for the InitializeConnectionEvent
func NewCloseConnectionEvent() *CloseConnectionEvent {
	return &CloseConnectionEvent{
		clientEventBase: clientEventBase{
			eventType: ClientEventTypeCloseConnection,
		},
	}
}

func (e CloseConnectionEvent) ClientEventType() ClientEventType {
	return ClientEventTypeCloseConnection
}

// MarshalJSON transforms the go event object into a JSON
func (e *CloseConnectionEvent) MarshalJSON() ([]byte, error) {
	return json.Marshal(&struct {
		Text string `json:"text"`
	}{
		Text: "", // Force a value ""
	})
}

// SendTextEvent sends a text for audio generation.
// In streaming mode, StreamChunk() builds full text internally while updating Text for chunk-wise sending.
// Use SetText() and ClearText() for simple mode, or ClearTextHistory() for streaming mode.
type SendTextEvent struct {
	clientEventBase
	// streamingMode enables streaming behavior where fullText is maintained separately from Text
	streamingMode bool
	// fullText maintains the complete/absolute text accumulated from all chunks (in streaming mode).
	// This is built up incrementally and can be recalled using GetFullText().
	fullText             string
	Text                 string            `json:"text,omitempty"` // The text that will be sent
	TryTriggerGeneration *bool             `json:"try_trigger_generation,omitempty"`
	VoiceSettings        *VoiceSettings    `json:"voice_settings,omitempty"`
	GenerationConfig     *GenerationConfig `json:"generation_config,omitempty"`
	Flush                *bool             `json:"flush,omitempty"`
}

type SendTextOption func(*SendTextEvent)

func WithTryTriggerGeneration(ttg bool) SendTextOption {
	return func(e *SendTextEvent) {
		e.TryTriggerGeneration = &ttg
	}
}

func WithSendTextVoiceSettings(vs *VoiceSettings) SendTextOption {
	return func(e *SendTextEvent) {
		e.VoiceSettings = vs
	}
}

func WithSendTextGenerationConfig(gc *GenerationConfig) SendTextOption {
	return func(e *SendTextEvent) {
		e.GenerationConfig = gc
	}
}

func WithFlush(flush bool) SendTextOption {
	return func(e *SendTextEvent) {
		e.Flush = &flush
	}
}

// WithStreamingMode enables streaming mode where StreamChunk() builds full text internally
// while updating Text for chunk-wise sending. In streaming mode, fullText cannot be replaced
// directly (only built via StreamChunk), and methods behave differently.
func WithStreamingMode(enabled bool) SendTextOption {
	return func(e *SendTextEvent) {
		e.streamingMode = enabled
	}
}

// WithInitialText sets the initial text for the SendTextEvent.
// This is optional - you can create an event without initial text and use StreamChunk() or SetText() instead.
func WithInitialText(text string) SendTextOption {
	return func(e *SendTextEvent) {
		e.fullText = text
		e.Text = text
	}
}

// NewSendTextEvent creates a new SendTextEvent with optional initial text.
// Use WithInitialText() to set initial text, and WithStreamingMode(true) to enable streaming mode for chunk-wise resending with StreamChunk().
func NewSendTextEvent(opts ...SendTextOption) *SendTextEvent {
	event := &SendTextEvent{
		clientEventBase: clientEventBase{
			eventType: ClientEventTypeSendText,
		},
		fullText: "",
		Text:     "",
	}

	for _, opt := range opts {
		opt(event)
	}

	return event
}

// StreamChunk sets the chunk to send and updates the full text internally.
// In streaming mode: sets Text to the chunk (for sending) and appends to fullText (for recall).
// In non-streaming mode: sets both fullText and Text to the chunk.
//
// Example (streaming mode):
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.StreamChunk("First")           // fullText="First", Text="First"
//	conn.SendMessage(ctx, event)         // Sends "First"
//	event.StreamChunk(" message")        // fullText="First message", Text=" message"
//	conn.SendMessage(ctx, event)         // Sends " message"
func (e *SendTextEvent) StreamChunk(chunk string) {
	if e.streamingMode {
		e.fullText += chunk
		e.Text = chunk // Send only the chunk, fullText maintained separately
	} else {
		e.fullText = chunk
		e.Text = chunk
	}
}

// SetText sets the text that will be sent.
// In simple mode (non-streaming): sets both Text and fullText.
// In streaming mode: only sets Text, fullText cannot be modified (use ClearTextHistory() to clear history).
//
// Example (simple mode):
//
//	event := NewSendTextEvent()
//	event.SetText("Complete text")  // Sets both Text and fullText
//	conn.SendMessage(ctx, event)
//
// Example (streaming mode - resending):
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.StreamChunk("Hello")
//	event.StreamChunk(" world")
//	conn.SendMessage(ctx, event)                    // Sends " world"
//	event.SetText("Full: " + event.GetFullText())   // Update Text for resend (fullText preserved)
//	conn.SendMessage(ctx, event)                    // Resends "Full: Hello world"
func (e *SendTextEvent) SetText(text string) {
	e.Text = text
	if !e.streamingMode {
		e.fullText = text
	}
	// In streaming mode, fullText cannot be replaced - it's only built via StreamChunk()
}

// ClearText clears the text that will be sent.
// In simple mode (non-streaming): clears both Text and fullText.
// In streaming mode: only clears Text, fullText history is preserved (use ClearTextHistory() to clear history).
//
// Example (simple mode):
//
//	event := NewSendTextEvent()
//	event.SetText("Some text")
//	event.ClearText()  // Clears both Text and fullText
//
// Example (streaming mode):
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.StreamChunk("Hello")
//	event.StreamChunk(" world")
//	event.ClearText()  // Text="", fullText="Hello world" (preserved)
//	event.SetText(event.GetFullText())  // Set Text to full text for resend
//	conn.SendMessage(ctx, event)  // Sends "Hello world"
func (e *SendTextEvent) ClearText() {
	e.Text = ""
	if !e.streamingMode {
		e.fullText = ""
	}
	// In streaming mode, fullText history is preserved
}

// ClearTextHistory clears the full text history (streaming mode only).
// This is only available in streaming mode. In simple mode, use ClearText() instead.
//
// Example:
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.StreamChunk("Hello")
//	event.StreamChunk(" world")
//	event.ClearTextHistory()  // Clears fullText history, Text unchanged
//	event.GetFullText()       // Returns ""
func (e *SendTextEvent) ClearTextHistory() {
	if e.streamingMode {
		e.fullText = ""
	}
	// In simple mode, this method has no effect - use ClearText() instead
}

// Reset clears both Text and fullText, regardless of streaming mode.
// Useful when you want to completely reset the event for a new stream.
func (e *SendTextEvent) Reset() {
	e.fullText = ""
	e.Text = ""
}

// GetFullText returns the current full/accumulated text.
// In streaming mode: returns the complete text built from all chunks.
// In non-streaming mode: returns the same as Text.
func (e *SendTextEvent) GetFullText() string {
	return e.fullText
}
