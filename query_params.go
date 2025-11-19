package elevenlabs

import (
	"fmt"
	"net/url"
)

// QueryFunc represents the type of functions that sets certain query string to
// a given or certain value.
type QueryFunc func(*url.Values)

// LatencyOptimizations returns a QueryFunc that sets the http query 'optimize_streaming_latency' to
// a certain value. It is meant to be used used with TextToSpeech and TextToSpeechStream to turn
// on latency optimization.
//
// Possible values:
// 0 - default mode (no latency optimizations).
// 1 - normal latency optimizations.
// 2 - strong latency optimizations.
// 3 - max latency optimizations.
// 4 - max latency optimizations, with text normalizer turned off (best latency, but can mispronounce things like numbers or dates).
func LatencyOptimizations(value int) QueryFunc {
	return func(q *url.Values) {
		q.Add("optimize_streaming_latency", fmt.Sprint(value))
	}
}

// OutputFormat returns a QueryFunc that sets the http query 'output_format' to a certain value.
// It is meant to be used used with TextToSpeech and TextToSpeechStream to change the output format to
// a value other than the default (mp3_44100_128).
//
// Possible values:
// mp3_22050_32 - mp3 with 22.05kHz sample rate at 32kbps.
// mp3_44100_32 - mp3 with 44.1kHz sample rate at 32kbps.
// mp3_44100_64 - mp3 with 44.1kHz sample rate at 64kbps.
// mp3_44100_96 - mp3 with 44.1kHz sample rate at 96kbps.
// mp3_44100_128 - mp3 with 44.1kHz sample rate at 128kbps (default)
// mp3_44100_192 - mp3 with 44.1kHz sample rate at 192kbps (Requires subscription of Creator tier or above).
// pcm_8000 - PCM (S16LE) with 8kHz sample rate.
// pcm_16000 - PCM (S16LE) with 16kHz sample rate.
// pcm_22050 - PCM (S16LE) with 22.05kHz sample rate.
// pcm_24000 - PCM (S16LE) with 24kHz sample rate.
// pcm_44100 - PCM (S16LE) with 44.1kHz sample rate (Requires subscription of Independent Publisher tier or above).
// pcm_48000 - PCM (S16LE) with 48kHz sample rate.
// alaw_8000 - A-law with 8kHz sample rate.
// ulaw_8000 - μ-law with 8kHz sample rate. Note that this format is commonly used for Twilio audio inputs.
// opus_48000_32 - Opus with 48kHz sample rate at 32kbps.
// opus_48000_64 - Opus with 48kHz sample rate at 64kbps.
// opus_48000_96 - Opus with 48kHz sample rate at 96kbps.
// opus_48000_128 - Opus with 48kHz sample rate at 128kbps (default).
// opus_48000_192 - Opus with 48kHz sample rate at 192kbps (Requires subscription of Independent Publisher tier or above).
func OutputFormat(value string) QueryFunc {
	return func(q *url.Values) {
		q.Add("output_format", value)
	}
}

// AudioFormat returns a QueryFunc that sets the http query 'audio_format' to a certain value.
// It is meant to be used with Scribe (speech-to-text) WebSocket connections to specify the input audio format.
//
// Possible values:
// pcm_8000 - PCM (S16LE) with 8kHz sample rate.
// pcm_16000 - PCM (S16LE) with 16kHz sample rate.
// pcm_22050 - PCM (S16LE) with 22.05kHz sample rate.
// pcm_44100 - PCM (S16LE) with 44.1kHz sample rate.
// pcm_48000 - PCM (S16LE) with 48kHz sample rate.
// ulaw_8000 - μ-law with 8kHz sample rate.
func AudioFormat(value string) QueryFunc {
	return func(q *url.Values) {
		q.Add("audio_format", value)
	}
}

// WithSettings returns a QueryFunc that sets the http query 'with_settings' to true. It is meant to be used with
// GetVoice to include Voice setting info with the Voice metadata.
func WithSettings() QueryFunc {
	return func(q *url.Values) {
		q.Add("with_settings", "true")
	}
}

// PageSize returns a QueryFunc that sets the http query 'page_size' to a given value. It is meant to be used
// with GetHistory to set the number of elements returned in the GetHistoryResponse.History slice.
func PageSize(n int) QueryFunc {
	return func(q *url.Values) {
		q.Add("page_size", fmt.Sprint(n))
	}
}

// StartAfter returns a QueryFunc that sets the http query 'start_after_history_item_id' to a given item ID.
// It is meant to be used with GetHistory to specify which history item to start with when retrieving history.
func StartAfter(id string) QueryFunc {
	return func(q *url.Values) {
		q.Add("start_after_history_item_id", id)
	}
}

// ModelID returns a QueryFunc that sets the WebSocket query 'model_id' to a given value.
// It is meant to be used with ConnectWebSocket to specify the model ID for text-to-speech generation.
func ModelID(modelID string) QueryFunc {
	return func(q *url.Values) {
		q.Add("model_id", modelID)
	}
}

// LanguageCode returns a QueryFunc that sets the WebSocket query 'language_code' to a given ISO 639-1 language code.
// It is meant to be used with ConnectWebSocket to specify the language for specific models.
func LanguageCode(code string) QueryFunc {
	return func(q *url.Values) {
		q.Add("language_code", code)
	}
}

// EnableLogging returns a QueryFunc that sets the WebSocket query 'enable_logging' to a given value.
// It is meant to be used with ConnectWebSocket to control whether logging of the request is enabled.
// Defaults to true if not specified.
func EnableLogging(enable bool) QueryFunc {
	return func(q *url.Values) {
		q.Add("enable_logging", fmt.Sprint(enable))
	}
}

// EnableSSMLParsing returns a QueryFunc that sets the WebSocket query 'enable_ssml_parsing' to a given value.
// It is meant to be used with ConnectWebSocket to control whether SSML parsing is enabled.
// Defaults to false if not specified.
func EnableSSMLParsing(enable bool) QueryFunc {
	return func(q *url.Values) {
		q.Add("enable_ssml_parsing", fmt.Sprint(enable))
	}
}

// InactivityTimeout returns a QueryFunc that sets the WebSocket query 'inactivity_timeout' to a given value in seconds.
// It is meant to be used with ConnectWebSocket to set the timeout for inactivity before the context is closed.
// Defaults to 20 seconds if not specified. Can be up to 180 seconds.
func InactivityTimeout(seconds int) QueryFunc {
	return func(q *url.Values) {
		q.Add("inactivity_timeout", fmt.Sprint(seconds))
	}
}

// SyncAlignment returns a QueryFunc that sets the WebSocket query 'sync_alignment' to a given value.
// It is meant to be used with ConnectWebSocket to control whether timing data is included with every audio chunk.
// Defaults to false if not specified.
func SyncAlignment(enable bool) QueryFunc {
	return func(q *url.Values) {
		q.Add("sync_alignment", fmt.Sprint(enable))
	}
}

// AutoMode returns a QueryFunc that sets the WebSocket query 'auto_mode' to a given value.
// It is meant to be used with ConnectWebSocket to reduce latency by disabling chunk schedule and buffers.
// Recommended for full sentences/phrases. Defaults to false if not specified.
func AutoMode(enable bool) QueryFunc {
	return func(q *url.Values) {
		q.Add("auto_mode", fmt.Sprint(enable))
	}
}

// ApplyTextNormalization returns a QueryFunc that sets the WebSocket query 'apply_text_normalization' to a given value.
// It is meant to be used with ConnectWebSocket to control text normalization with three modes: 'auto', 'on', and 'off'.
// When set to 'auto', the system will automatically decide whether to apply text normalization (e.g., spelling out numbers).
// With 'on', text normalization will always be applied, while with 'off', it will be skipped.
// Defaults to 'auto' if not specified.
func ApplyTextNormalization(mode string) QueryFunc {
	return func(q *url.Values) {
		q.Add("apply_text_normalization", mode)
	}
}

// Seed returns a QueryFunc that sets the WebSocket query 'seed' to a given value.
// It is meant to be used with ConnectWebSocket to specify a seed for deterministic sampling.
// If specified, the system will best-effort sample deterministically. Integer between 0 and 4294967295.
func Seed(seed int) QueryFunc {
	return func(q *url.Values) {
		q.Add("seed", fmt.Sprint(seed))
	}
}

// Authorization returns a QueryFunc that sets the WebSocket query 'authorization' to a given bearer token.
// It is meant to be used with ConnectWebSocket to provide an authorization bearer token.
func Authorization(token string) QueryFunc {
	return func(q *url.Values) {
		q.Add("authorization", token)
	}
}

// CommitStrategy returns a QueryFunc that sets the WebSocket query 'commit_strategy' that defines the strategy
// used by 11labs server during an active transcription session. It is used to define when the received audio is commited
// for a transcription by the llm. There are two options:
// - "manual": manual trigger transcriptions
// - "vad": use the vad audio detection of 11labs
func CommitStrategy(strategy string) QueryFunc {
	return func(q *url.Values) {
		q.Add("commit_strategy", strategy)
	}
}

// VadSilenceThresholdSecs returns a QueryFunc that sets the WebSocket query 'vad_silence_threshold_secs' to specify
// the seconds of silence before VAD commits if activated by 'commit_strategy': 'vad'.
func VadSilenceThresholdSecs(seconds float64) QueryFunc {
	return func(q *url.Values) {
		q.Add("vad_silence_threshold_secs", fmt.Sprint(seconds))
	}
}

// VadThreshold returns a QueryFunc that sets the WebSocket query 'vad_threshold' to specify the sensitivity of the VAD
// if activated by 'commit_strategy': 'vad'. Value between 0.1 and 0.9.
func VadThreshold(sensitivity float64) QueryFunc {
	return func(q *url.Values) {
		q.Add("vad_threshold", fmt.Sprint(sensitivity))
	}
}

// MinSpeechDurationMS returns a QueryFunc that sets the WebSocket query 'min_speech_duration_ms' to specify
// the minimum speech duration in milliseconds for a VAD before committing if activated by 'commit_strategy': 'vad'.
// Values between: 50 to 2000 ms.
func MinSpeechDurationMS(ms int) QueryFunc {
	return func(q *url.Values) {
		q.Add("min_speech_duration_ms", fmt.Sprint(ms))
	}
}

// MaxSpeechDurationMS returns a QueryFunc that sets the WebSocket query 'max_speech_duration_ms' to specify
// the maximum speech duration in milliseconds for a VAD before committing if activated by 'commit_strategy': 'vad'.
// Values between: 50 to 2000 ms.
func MaxSpeechDurationMS(ms int) QueryFunc {
	return func(q *url.Values) {
		q.Add("max_speech_duration_ms", fmt.Sprint(ms))
	}
}
