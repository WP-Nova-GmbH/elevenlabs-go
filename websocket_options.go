package elevenlabs

import (
	"fmt"
)

// WebSocketConnectionType represents the type of WebSocket connection to establish.
type WebSocketConnectionType string

const (
	// WSConnectionTTS represents a text-to-speech streaming input connection.
	// Endpoint: text-to-speech/{voiceId}/stream-input
	WSConnectionTTS WebSocketConnectionType = "text-to-speech"

	// WSConnectionScribe represents a speech-to-text transcription connection.
	// Endpoint: scribe/stream
	WSConnectionScribe WebSocketConnectionType = "scribe"
)

// BaseWebSocketOptions contains common optional parameters shared by all WebSocket connection types.
type BaseWebSocketOptions struct {
	// ModelID specifies the model ID (e.g., "eleven_turbo_v2_5" for TTS, "scribe_v1" for Scribe).
	ModelID *string

	// LanguageCode specifies the ISO 639-1 language code for specific models.
	LanguageCode *string
	// Note: Audio format is NOT in base options - use OutputFormat for TTS, AudioFormat for Scribe
}

// ToQueryFuncs converts BaseWebSocketOptions to a slice of QueryFunc.
func (opts *BaseWebSocketOptions) ToQueryFuncs() []QueryFunc {
	var funcs []QueryFunc

	if opts.ModelID != nil {
		funcs = append(funcs, ModelID(*opts.ModelID))
	}
	if opts.LanguageCode != nil {
		funcs = append(funcs, LanguageCode(*opts.LanguageCode))
	}

	return funcs
}

// TTSOptions contains optional parameters for text-to-speech stream input connections.
type TTSOptions struct {
	BaseWebSocketOptions // Embed common options

	// OutputFormat specifies the audio output format (e.g., "pcm_24000", "mp3_44100_128").
	// This sets the 'output_format' query parameter.
	OutputFormat *string

	// SyncAlignment enables timing data inclusion with every audio chunk.
	SyncAlignment *bool

	// AutoMode reduces latency by disabling chunk schedule and buffers.
	// Recommended for full sentences/phrases.
	AutoMode *bool

	// InactivityTimeout sets the timeout in seconds for inactivity before the context is closed.
	// Defaults to 20 seconds. Can be up to 180 seconds.
	InactivityTimeout *int

	// EnableLogging controls whether logging of the request is enabled.
	// Defaults to true if not specified.
	EnableLogging *bool

	// EnableSSMLParsing controls whether SSML parsing is enabled.
	// Defaults to false if not specified.
	EnableSSMLParsing *bool

	// ApplyTextNormalization controls text normalization with three modes: 'auto', 'on', and 'off'.
	// When set to 'auto', the system will automatically decide whether to apply text normalization.
	// With 'on', text normalization will always be applied, while with 'off', it will be skipped.
	// Defaults to 'auto' if not specified.
	ApplyTextNormalization *string

	// Seed specifies a seed for deterministic sampling.
	// If specified, the system will best-effort sample deterministically.
	// Integer between 0 and 4294967295.
	Seed *int
}

// ToQueryFuncs converts TextToSpeechOptions to a slice of QueryFunc.
// It validates the options before converting them.
func (opts *TTSOptions) ToQueryFuncs() ([]QueryFunc, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("invalid TTS options: %w", err)
	}

	// Start with base options
	funcs := opts.BaseWebSocketOptions.ToQueryFuncs()

	// Add TTS-specific options
	if opts.OutputFormat != nil {
		funcs = append(funcs, OutputFormat(*opts.OutputFormat))
	}
	if opts.SyncAlignment != nil {
		funcs = append(funcs, SyncAlignment(*opts.SyncAlignment))
	}
	if opts.AutoMode != nil {
		funcs = append(funcs, AutoMode(*opts.AutoMode))
	}
	if opts.InactivityTimeout != nil {
		funcs = append(funcs, InactivityTimeout(*opts.InactivityTimeout))
	}
	if opts.EnableLogging != nil {
		funcs = append(funcs, EnableLogging(*opts.EnableLogging))
	}
	if opts.EnableSSMLParsing != nil {
		funcs = append(funcs, EnableSSMLParsing(*opts.EnableSSMLParsing))
	}
	if opts.ApplyTextNormalization != nil {
		funcs = append(funcs, ApplyTextNormalization(*opts.ApplyTextNormalization))
	}
	if opts.Seed != nil {
		funcs = append(funcs, Seed(*opts.Seed))
	}

	return funcs, nil
}

// TTSOption is a functional option for configuring TTSOptions.
type TTSOption func(*TTSOptions)

// BaseWebSocketOption is a functional option for configuring BaseWebSocketOptions.
// These options can be used with both TextToSpeech and Scribe connections.
type BaseWebSocketOption func(*BaseWebSocketOptions)

// WithModelID sets the model ID (works for both TextToSpeech and Scribe).
func WithModelID(modelID string) BaseWebSocketOption {
	return func(opts *BaseWebSocketOptions) {
		opts.ModelID = &modelID
	}
}

// WithLanguageCode sets the ISO 639-1 language code (works for both TextToSpeech and Scribe).
func WithLanguageCode(code string) BaseWebSocketOption {
	return func(opts *BaseWebSocketOptions) {
		opts.LanguageCode = &code
	}
}

// WithSyncAlignment enables or disables timing data inclusion with every audio chunk.
func WithSyncAlignment(enable bool) TTSOption {
	return func(opts *TTSOptions) {
		opts.SyncAlignment = &enable
	}
}

// WithAutoMode enables or disables auto mode for reduced latency.
func WithAutoMode(enable bool) TTSOption {
	return func(opts *TTSOptions) {
		opts.AutoMode = &enable
	}
}

// WithInactivityTimeout sets the inactivity timeout in seconds.
func WithInactivityTimeout(seconds int) TTSOption {
	return func(opts *TTSOptions) {
		opts.InactivityTimeout = &seconds
	}
}

// WithEnableLogging enables or disables request logging.
func WithEnableLogging(enable bool) TTSOption {
	return func(opts *TTSOptions) {
		opts.EnableLogging = &enable
	}
}

// WithEnableSSMLParsing enables or disables SSML parsing.
func WithEnableSSMLParsing(enable bool) TTSOption {
	return func(opts *TTSOptions) {
		opts.EnableSSMLParsing = &enable
	}
}

// WithApplyTextNormalization sets the text normalization mode ('auto', 'on', or 'off').
func WithApplyTextNormalization(mode string) TTSOption {
	return func(opts *TTSOptions) {
		opts.ApplyTextNormalization = &mode
	}
}

// WithSeed sets the seed for deterministic sampling.
func WithSeed(seed int) TTSOption {
	return func(opts *TTSOptions) {
		opts.Seed = &seed
	}
}

// WithOutputFormat sets the audio output format for TTS connections.
// This sets the 'output_format' query parameter.
func WithOutputFormat(format string) TTSOption {
	return func(opts *TTSOptions) {
		opts.OutputFormat = &format
	}
}

// Validate validates the TTSOptions and returns an error if any parameter is invalid.
func (opts *TTSOptions) Validate() error {
	// Validate OutputFormat if provided
	if opts.OutputFormat != nil {
		audioType := AudioType(*opts.OutputFormat)
		if !SupportedTTSAudioFormats[audioType] {
			return fmt.Errorf("invalid output format %q: not supported for TTS connections. Supported formats: %v", *opts.OutputFormat, getSupportedTTSFormats())
		}
	}

	// Validate InactivityTimeout (0-180 seconds)
	if opts.InactivityTimeout != nil {
		timeout := *opts.InactivityTimeout
		if timeout < 0 || timeout > 180 {
			return fmt.Errorf("invalid inactivity timeout %d: must be between 0 and 180 seconds", timeout)
		}
	}

	// Validate Seed (0-4294967295)
	if opts.Seed != nil {
		seed := *opts.Seed
		if seed < 0 || seed > 4294967295 {
			return fmt.Errorf("invalid seed %d: must be between 0 and 4294967295", seed)
		}
	}

	// Validate ApplyTextNormalization
	if opts.ApplyTextNormalization != nil {
		mode := *opts.ApplyTextNormalization
		if mode != "auto" && mode != "on" && mode != "off" {
			return fmt.Errorf("invalid apply_text_normalization mode %q: must be 'auto', 'on', or 'off'", mode)
		}
	}

	return nil
}

// ScribeOptions contains optional parameters for Scribe (speech-to-text) connections.
type ScribeOptions struct {
	BaseWebSocketOptions // Embed common options

	// AudioFormat specifies the input audio format (e.g., "pcm_16000", "pcm_8000").
	// This sets the 'audio_format' query parameter.
	AudioFormat *string

	// EnableLogging controls whether logging of the request is enabled.
	// Defaults to true if not specified.
	EnableLogging *bool

	// InactivityTimeout sets the timeout in seconds for inactivity before the context is closed.
	// Defaults to 20 seconds. Can be up to 180 seconds.
	InactivityTimeout *int

	// CommitStrategy defines the strategy used by 11labs server during an active transcription session.
	// It defines when the received audio is committed for a transcription by the LLM.
	// Options: "manual" (manual trigger transcriptions) or "vad" (use the VAD audio detection of 11labs).
	CommitStrategy *string

	// VadSilenceThresholdSecs specifies the seconds of silence before VAD commits if activated by 'commit_strategy': 'vad'.
	VadSilenceThresholdSecs *float64

	// VadThreshold specifies the sensitivity of the VAD if activated by 'commit_strategy': 'vad'.
	// Value between 0.1 and 0.9.
	VadThreshold *float64

	// MinSpeechDurationMS specifies the minimum speech duration in milliseconds for a VAD before committing
	// if activated by 'commit_strategy': 'vad'. Values between: 50 to 2000 ms.
	MinSpeechDurationMS *int

	// MaxSpeechDurationMS specifies the maximum speech duration in milliseconds for a VAD before committing
	// if activated by 'commit_strategy': 'vad'. Values between: 50 to 2000 ms.
	MaxSpeechDurationMS *int
}

// ToQueryFuncs converts ScribeOptions to a slice of QueryFunc.
// It validates the options before converting them.
func (opts *ScribeOptions) ToQueryFuncs() ([]QueryFunc, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("invalid Scribe options: %w", err)
	}

	// Start with base options
	funcs := opts.BaseWebSocketOptions.ToQueryFuncs()

	// Add Scribe-specific options
	if opts.AudioFormat != nil {
		funcs = append(funcs, AudioFormat(*opts.AudioFormat))
	}
	if opts.EnableLogging != nil {
		funcs = append(funcs, EnableLogging(*opts.EnableLogging))
	}
	if opts.InactivityTimeout != nil {
		funcs = append(funcs, InactivityTimeout(*opts.InactivityTimeout))
	}
	if opts.CommitStrategy != nil {
		funcs = append(funcs, CommitStrategy(*opts.CommitStrategy))
	}
	if opts.VadSilenceThresholdSecs != nil {
		funcs = append(funcs, VadSilenceThresholdSecs(*opts.VadSilenceThresholdSecs))
	}
	if opts.VadThreshold != nil {
		funcs = append(funcs, VadThreshold(*opts.VadThreshold))
	}
	if opts.MinSpeechDurationMS != nil {
		funcs = append(funcs, MinSpeechDurationMS(*opts.MinSpeechDurationMS))
	}
	if opts.MaxSpeechDurationMS != nil {
		funcs = append(funcs, MaxSpeechDurationMS(*opts.MaxSpeechDurationMS))
	}

	return funcs, nil
}

// ScribeOption is a functional option for configuring ScribeOptions.
type ScribeOption func(*ScribeOptions)

// WithScribeEnableLogging enables or disables request logging.
func WithScribeEnableLogging(enable bool) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.EnableLogging = &enable
	}
}

// WithScribeInactivityTimeout sets the inactivity timeout in seconds.
func WithScribeInactivityTimeout(seconds int) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.InactivityTimeout = &seconds
	}
}

// WithScribeCommitStrategy sets the commit strategy for transcription.
func WithScribeCommitStrategy(strategy string) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.CommitStrategy = &strategy
	}
}

// WithScribeVadSilenceThresholdSecs sets the VAD silence threshold in seconds.
func WithScribeVadSilenceThresholdSecs(seconds float64) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.VadSilenceThresholdSecs = &seconds
	}
}

// WithScribeVadThreshold sets the VAD threshold sensitivity.
func WithScribeVadThreshold(sensitivity float64) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.VadThreshold = &sensitivity
	}
}

// WithScribeMinSpeechDurationMS sets the minimum speech duration in milliseconds.
func WithScribeMinSpeechDurationMS(ms int) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.MinSpeechDurationMS = &ms
	}
}

// WithScribeMaxSpeechDurationMS sets the maximum speech duration in milliseconds.
func WithScribeMaxSpeechDurationMS(ms int) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.MaxSpeechDurationMS = &ms
	}
}

// WithAudioFormat sets the input audio format for Scribe connections.
// This sets the 'audio_format' query parameter.
func WithAudioFormat(format string) ScribeOption {
	return func(opts *ScribeOptions) {
		opts.AudioFormat = &format
	}
}

// Validate validates the ScribeOptions and returns an error if any parameter is invalid.
func (opts *ScribeOptions) Validate() error {
	// Validate AudioFormat if provided
	if opts.AudioFormat != nil {
		audioType := AudioType(*opts.AudioFormat)
		if !SupportedSTTAudioFormats[audioType] {
			return fmt.Errorf("invalid audio format %q: not supported for Scribe connections. Supported formats: %v", *opts.AudioFormat, getSupportedSTTFormats())
		}
	}

	// Validate InactivityTimeout (0-180 seconds)
	if opts.InactivityTimeout != nil {
		timeout := *opts.InactivityTimeout
		if timeout < 0 || timeout > 180 {
			return fmt.Errorf("invalid inactivity timeout %d: must be between 0 and 180 seconds", timeout)
		}
	}

	// Validate CommitStrategy
	if opts.CommitStrategy != nil {
		strategy := *opts.CommitStrategy
		if strategy != "manual" && strategy != "vad" {
			return fmt.Errorf("invalid commit_strategy %q: must be 'manual' or 'vad'", strategy)
		}
	}

	// Validate VadThreshold (0.1-0.9)
	if opts.VadThreshold != nil {
		threshold := *opts.VadThreshold
		if threshold < 0.1 || threshold > 0.9 {
			return fmt.Errorf("invalid vad_threshold %f: must be between 0.1 and 0.9", threshold)
		}
	}

	// Validate VadSilenceThresholdSecs (must be positive)
	if opts.VadSilenceThresholdSecs != nil {
		threshold := *opts.VadSilenceThresholdSecs
		if threshold < 0 {
			return fmt.Errorf("invalid vad_silence_threshold_secs %f: must be non-negative", threshold)
		}
	}

	// Validate MinSpeechDurationMS (50-2000 ms)
	if opts.MinSpeechDurationMS != nil {
		duration := *opts.MinSpeechDurationMS
		if duration < 50 || duration > 2000 {
			return fmt.Errorf("invalid min_speech_duration_ms %d: must be between 50 and 2000 milliseconds", duration)
		}
	}

	// Validate MaxSpeechDurationMS (50-2000 ms)
	if opts.MaxSpeechDurationMS != nil {
		duration := *opts.MaxSpeechDurationMS
		if duration < 50 || duration > 2000 {
			return fmt.Errorf("invalid max_speech_duration_ms %d: must be between 50 and 2000 milliseconds", duration)
		}
	}

	// Validate that MaxSpeechDurationMS >= MinSpeechDurationMS if both are set
	if opts.MinSpeechDurationMS != nil && opts.MaxSpeechDurationMS != nil {
		min := *opts.MinSpeechDurationMS
		max := *opts.MaxSpeechDurationMS
		if max < min {
			return fmt.Errorf("invalid speech duration range: max_speech_duration_ms (%d) must be >= min_speech_duration_ms (%d)", max, min)
		}
	}

	return nil
}

// getSupportedTTSFormats returns a slice of supported TTS audio format strings.
func getSupportedTTSFormats() []string {
	formats := make([]string, 0, len(SupportedTTSAudioFormats))
	for format := range SupportedTTSAudioFormats {
		formats = append(formats, string(format))
	}
	return formats
}

// getSupportedSTTFormats returns a slice of supported STT audio format strings.
func getSupportedSTTFormats() []string {
	formats := make([]string, 0, len(SupportedSTTAudioFormats))
	for format := range SupportedSTTAudioFormats {
		formats = append(formats, string(format))
	}
	return formats
}

// WebSocketOptions is an interface for WebSocket connection options.
type WebSocketOptions interface {
	ToQueryFuncs() ([]QueryFunc, error) // Changed to return error
	Validate() error
}

// buildWebSocketEndpoint builds the endpoint path based on the connection type and required parameters.
func buildWebSocketEndpoint(connType WebSocketConnectionType, voiceID string) (string, error) {
	switch connType {
	case WSConnectionTTS:
		if voiceID == "" {
			return "", fmt.Errorf("voiceID is required for %s connection type", connType)
		}
		return fmt.Sprintf("text-to-speech/%s/stream-input", voiceID), nil
	case WSConnectionScribe:
		return "speech-to-text/realtime", nil
	default:
		return "", fmt.Errorf("unknown WebSocket connection type: %s", connType)
	}
}
