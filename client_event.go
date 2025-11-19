package elevenlabs

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// ClientEventType specifies the events a client can send in a websocket connection.
type ClientEventType string

// AudioType specifies the audio format type.
type AudioType string

// SupportedSTTSampleRates specifies the supported sample rates for an audio chunk in Hz
// in a realtime spech-to-text 11labs scribe session.
var SupportedSTTSampleRates = map[int]bool{
	8000:  true,
	16000: true,
	22050: true,
	24000: true,
	44100: true,
	48000: true,
}

// SupportedSTTAudioFormats specifies the supported audio formats for an audio chunk in a
// realtime spech-to-text 11labs scribe session.
var SupportedSTTAudioFormats = map[AudioType]bool{
	AudioTypePCM_8000:  true,
	AudioTypePCM_16000: true,
	AudioTypePCM_22050: true,
	AudioTypePCM_24000: true,
	AudioTypePCM_44100: true,
	AudioTypePCM_48000: true,
	AudioTypeULAW_8000: true,
}

// SupportedTTSAudioFormats specifies the supported audio formats for an audio chunk in a
// realtime text-to-speech 11labs session.
var SupportedTTSAudioFormats = map[AudioType]bool{
	AudioTypePCM_8000:       true,
	AudioTypePCM_16000:      true,
	AudioTypePCM_22050:      true,
	AudioTypePCM_44100:      true,
	AudioTypePCM_48000:      true,
	AudioTypeMP3_22050_32:   true,
	AudioTypeMP3_44100_32:   true,
	AudioTypeMP3_44100_64:   true,
	AudioTypeMP3_44100_96:   true,
	AudioTypeMP3_44100_128:  true,
	AudioTypeMP3_44100_192:  true,
	AudioTypeULAW_8000:      true,
	AudioTypeALWA_8000:      true,
	AudioTypeOpus_48000_32:  true,
	AudioTypeOpus_48000_64:  true,
	AudioTypeOpus_48000_96:  true,
	AudioTypeOpus_48000_128: true,
	AudioTypeOpus_48000_192: true,
}

// Audio formats for supported by 11lab clients
const (
	AudioTypePCM_8000       AudioType = "pcm_8000"
	AudioTypePCM_16000      AudioType = "pcm_16000"
	AudioTypePCM_22050      AudioType = "pcm_22050"
	AudioTypePCM_24000      AudioType = "pcm_24000"
	AudioTypePCM_44100      AudioType = "pcm_44100"
	AudioTypePCM_48000      AudioType = "pcm_48000"
	AudioTypeMP3_22050_32   AudioType = "mp3_22050_32"
	AudioTypeMP3_44100_32   AudioType = "mp3_44100_32"
	AudioTypeMP3_44100_64   AudioType = "mp3_44100_64"
	AudioTypeMP3_44100_96   AudioType = "mp3_44100_96"
	AudioTypeMP3_44100_128  AudioType = "mp3_44100_128"
	AudioTypeMP3_44100_192  AudioType = "mp3_44100_192"
	AudioTypeULAW_8000      AudioType = "ulaw_8000"
	AudioTypeALWA_8000      AudioType = "alaw_8000"
	AudioTypeOpus_48000_32  AudioType = "opus_48000_32"
	AudioTypeOpus_48000_64  AudioType = "opus_48000_64"
	AudioTypeOpus_48000_96  AudioType = "opus_48000_96"
	AudioTypeOpus_48000_128 AudioType = "opus_48000_128"
	AudioTypeOpus_48000_192 AudioType = "opus_48000_192"
)

var TTSClientEvents = map[ClientEventType]bool{
	ClientEventTypeInitializeConnection: true,
	ClientEventTypeSendText:             true,
	ClientEventTypeCloseConnection:      true,
}

var STTClientEvents = map[ClientEventType]bool{
	ClientEventTypeInputAudioChunk: true,
}

// Event definitions for 11lab clients
const (
	// TTS events
	ClientEventTypeInitializeConnection ClientEventType = "initializeConnection"
	ClientEventTypeSendText             ClientEventType = "sendText"
	ClientEventTypeCloseConnection      ClientEventType = "closeConnection"

	// Scribe events
	ClientEventTypeInputAudioChunk ClientEventType = "input_audio_chunk"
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

// GenerationConfig is the configuration for audio generation on 11labs server during tts.
// It mainly holds the 'chunk_length_schedule' that is simple scheduler that defines the
// exact timing when text is commited for an audio generation to the llm.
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

// WithGenerationConfig sets the configuration that specifies how text is commited to
// 11labs llm to generate audio.
func WithGenerationConfig(gc *GenerationConfig) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.GenerationConfig = gc
	}
}

// WithPronunciationDictionaryLocators sets the configuration for the pronunciation dictionaries
// used during audio generation
func WithPronunciationDictionaryLocators(locators []PronunciationDictionaryLocator) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.PronunciationDictionaryLocators = &locators
	}
}

// WithXiApiKey sets the xi-api-key used for authentication
func WithXiApiKey(key string) InitializeConnectionOption {
	return func(e *InitializeConnectionEvent) {
		e.XiApiKey = &key
	}
}

// WithAuthorization sets the authorization token used for authentication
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

// ClientEventType returns the client event of this object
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
	streamingMode bool
	// fullText maintains the complete text accumulated from all chunks during streaming
	fullText string
	// The text that will be sent.
	Text                 string            `json:"text,omitempty"`
	TryTriggerGeneration *bool             `json:"try_trigger_generation,omitempty"`
	VoiceSettings        *VoiceSettings    `json:"voice_settings,omitempty"`
	GenerationConfig     *GenerationConfig `json:"generation_config,omitempty"`
	Flush                *bool             `json:"flush,omitempty"`
}

type SendTextOption func(*SendTextEvent)

// WithTryTriggerGeneration sets whether to try triggering generation on the server with
// this text event.
func WithTryTriggerGeneration(ttg bool) SendTextOption {
	return func(e *SendTextEvent) {
		e.TryTriggerGeneration = &ttg
	}
}

// WithSendTextVoiceSettings sets the configuration for the used voice in stt.
func WithSendTextVoiceSettings(vs *VoiceSettings) SendTextOption {
	return func(e *SendTextEvent) {
		e.VoiceSettings = vs
	}
}

// WithSendTextGenerationConfig sets the generation configuration for audio generation.
func WithSendTextGenerationConfig(gc *GenerationConfig) SendTextOption {
	return func(e *SendTextEvent) {
		e.GenerationConfig = gc
	}
}

// WithFlush sets wether to flush the current text buffer on the server with this event.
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

// ClientEventType returns the client event of this object
func (e *SendTextEvent) ClientEventType() ClientEventType {
	return ClientEventTypeSendText
}

// SetTextChunk sets the text for the next chunk beiing sent on a conn.SendEvent() call.
// In streamingMode: appends the chunk to an internal fullText (for recalls).
// In none-streamingMode: sets both fullText and Text to the chunk.
//
// Example (streaming mode):
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.SetTextChunk("First")		// fullText="First", Text="First"
//	conn.SendEvent(ctx, event)		// Sends "First"
//	event.SetTextChunk(" message")		// fullText="First message", Text=" message"
//	conn.SendEvent(ctx, event)		// Sends " message"
func (e *SendTextEvent) SetTextChunk(chunk string) {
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
//	conn.SendEvent(ctx, event)
//
// Example (streaming mode - resending):
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.StreamChunk("Hello")
//	event.StreamChunk(" world")
//	conn.SendEvent(ctx, event)                      // Sends " world"
//	event.SetText("Full: " + event.GetFullText())   // Update Text for resend (fullText preserved)
//	conn.SendEvent(ctx, event)                      // Resends "Full: Hello world"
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
//	conn.SendEvent(ctx, event)  // Sends "Hello world"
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

// InputAudioChunkEvent is the event object for sending audio chunks to the server for realtime
// transcription.
type InputAudioChunkEvent struct {
	clientEventBase
	MessageType string `json:"message_type"` // should always be "input_audio_chunk"
	AudioBase64 string `json:"audio_base_64"`
	Commit      bool   `json:"commit"`
	SampleRate  int    `json:"sample_rate"`
}

type InputAudioChunkOption func(*InputAudioChunkEvent) error

// WithCommit triggers a transcription event after the audio chunk is received.
func WithCommit(commit bool) InputAudioChunkOption {
	return func(e *InputAudioChunkEvent) error {
		e.Commit = commit

		return nil
	}
}

// WithSampleRate sets the sample rate of the audio in Hz.
func WithSampleRate(sampleRate int) InputAudioChunkOption {
	return func(e *InputAudioChunkEvent) error {
		e.SampleRate = sampleRate

		return nil
	}
}

// WithAudioBase64 sets an initial base64 encoded audio chunk when event is created
func WithAudioBase64(audioBase64 string) InputAudioChunkOption {
	return func(e *InputAudioChunkEvent) error {
		if audioBase64 == "" {
			return errors.New("audioBase64 cannot be empty if explicit set")
		}

		// Validate base64 audio chunk
		_, err := base64.StdEncoding.DecodeString(audioBase64)
		if err != nil {
			return fmt.Errorf("invalid base64 data: %w", err)
		}

		e.AudioBase64 = audioBase64
		return nil
	}
}

// NewInputAudioChunkEvent creates a new 11labs conform 'input_audio_chunk' event object
// for a realtime transcription session
func NewInputAudioChunkEvent(opts ...InputAudioChunkOption) (*InputAudioChunkEvent, error) {
	event := &InputAudioChunkEvent{
		clientEventBase: clientEventBase{
			eventType: ClientEventTypeInputAudioChunk,
		},
		MessageType: string(ClientEventTypeInputAudioChunk),
		AudioBase64: "",
		Commit:      false,
		SampleRate:  0,
	}

	for _, opt := range opts {
		if err := opt(event); err != nil {
			return nil, err
		}
	}

	return event, nil
}

// ClientEventType returns the client event of this object
func (e *InputAudioChunkEvent) ClientEventType() ClientEventType {
	return ClientEventTypeInputAudioChunk
}

// SetAudioChunk sets the base64 encoded audio chunk beiing sent on a conn.SendEvent() call.
func (e *InputAudioChunkEvent) SetAudioChunk(audioBase64 string) error {
	if audioBase64 == "" {
		return errors.New("audioBase64 cannot be empty if explicit set")
	}

	// Validate base64 audio chunk
	_, err := base64.StdEncoding.DecodeString(audioBase64)
	if err != nil {
		return fmt.Errorf("invalid base64 data: %w", err)
	}

	e.AudioBase64 = audioBase64
	return nil
}

// SetSampleRate sets the sample rate of the audio chunk being sent.
func (e *InputAudioChunkEvent) SetSampleRate(sampleRate int) error {
	if !SupportedSTTSampleRates[sampleRate] {
		return errors.New("unsupported sample rate for stt audio chunk")
	}

	e.SampleRate = sampleRate
	return nil
}

// SetCommit sets whether to commit the audio chunk for transcription.
func (e *InputAudioChunkEvent) SetCommit(commit bool) error {
	e.Commit = commit
	return nil
}
