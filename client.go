//go:generate go run cmd/codegen/main.go

// Package elevenlabs provide an interface to interact with the Elevenlabs voice generation API in Go.
package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	elevenlabsBaseURL = "https://api.elevenlabs.io/v1"
	defaultTimeout    = 30 * time.Second
	contentTypeJSON   = "application/json"
)

var (
	once          sync.Once
	defaultClient *Client
)

// QueryFunc represents the type of functions that sets certain query string to
// a given or certain value.
type QueryFunc func(*url.Values)

// Client represents an API client that can be used to make calls to the Elevenlabs API.
// The NewClient function should be used when instantiating a new Client.
//
// This library also includes a default client instance that can be used when it's more convenient or when
// only a single instance of Client will ever be used by the program. The default client's API key and timeout
// (which defaults to 30 seconds) can be modified with SetAPIKey and SetTimeout respectively, but the parent
// context is fixed and is set to context.Background().
type Client struct {
	baseURL    string
	wsBaseURL  string // WebSocket base URL (if empty, will be derived from baseURL by converting https:// to wss://)
	apiKey     string
	httpClient *http.Client
	ctx        context.Context
	mu         sync.RWMutex
}

func getDefaultClient() *Client {
	once.Do(func() {
		defaultClient = NewClient(context.Background(), "", defaultTimeout)
	})
	return defaultClient
}

// SetAPIKey sets the API key for the default client.
//
// It should be called before making any API calls with the default client if
// authentication is needed.
// The function takes a string argument which is the API key to be set.
func SetAPIKey(apiKey string) {
	client := getDefaultClient()
	client.mu.Lock()
	defer client.mu.Unlock()
	client.apiKey = apiKey
}

// SetTimeout sets the timeout duration for the default client.
//
// It can be called if a custom timeout settings are required for API calls.
// The function takes a time.Duration argument which is the timeout to be set.
func SetTimeout(timeout time.Duration) {
	client := getDefaultClient()
	client.mu.Lock()
	defer client.mu.Unlock()
	// Create a new http.Client to avoid a race condition on the Timeout field.
	// We preserve the old transport to reuse existing connections.
	transport := client.httpClient.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.httpClient = &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

// NewClient creates and returns a new Client object with provided settings.
//
// It should be used to instantiate a new client with a specific API key, request timeout, and context.
//
// It takes a context.Context argument which act as the parent context to be used for requests made by this
// client, a string argument that represents the API key to be used for authenticated requests and
// a time.Duration argument that represents the timeout duration for the client's requests.
//
// It returns a pointer to a newly created Client.
func NewClient(ctx context.Context, apiKey string, reqTimeout time.Duration) *Client {
	return &Client{
		baseURL:   elevenlabsBaseURL,
		wsBaseURL: "", // Will be auto-derived from baseURL if not set
		apiKey:    apiKey,
		httpClient: &http.Client{
			Timeout: reqTimeout,
		},
		ctx: ctx,
	}
}

// SetWebSocketBaseURL sets the WebSocket base URL for the client.
// If not set, the WebSocket base URL will be automatically derived from the HTTP base URL
// by converting https:// to wss://.
//
// This is useful when the WebSocket endpoint will be later moved to a different base URL than the HTTP API.
func (c *Client) SetWebSocketBaseURL(wsBaseURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.wsBaseURL = wsBaseURL
}

func (c *Client) doRequest(ctx context.Context, RespBodyWriter io.Writer, method, url string, bodyBuf io.Reader, contentType string, queries ...QueryFunc) error {
	c.mu.RLock()
	apiKey := c.apiKey
	httpClient := c.httpClient
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, method, url, bodyBuf)
	if err != nil {
		return err
	}

	req.Header.Add("Accept", "*/*")
	if contentType != "" {
		req.Header.Add("Content-Type", contentType)
	}
	if apiKey != "" {
		req.Header.Add("xi-api-key", apiKey)
	}

	q := req.URL.Query()
	for _, qf := range queries {
		qf(&q)
	}
	req.URL.RawQuery = q.Encode()

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		switch resp.StatusCode {
		case http.StatusBadRequest, http.StatusUnauthorized:
			apiErr := &APIError{}
			if err := json.Unmarshal(respBody, apiErr); err != nil {
				return err
			}
			return apiErr
		case http.StatusUnprocessableEntity:
			valErr := &ValidationError{}
			if err := json.Unmarshal(respBody, valErr); err != nil {
				return err
			}
			return valErr
		default:
			return fmt.Errorf("unexpected HTTP status \"%d %s\" returned from server", resp.StatusCode, http.StatusText(resp.StatusCode))
		}
	}

	_, err = io.Copy(RespBodyWriter, resp.Body)
	return err
}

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

// TextToSpeech converts and returns a given text to speech audio using a certain voice.
//
// It takes a string argument that represents the ID of the voice to be used for the text to speech conversion,
// a TextToSpeechRequest argument that contain the text to be used to generate the audio alongside other settings
// and an optional list of QueryFunc 'queries' to modify the request. The QueryFunc functions relevant for this method
// are LatencyOptimizations and OutputFormat
//
// It returns a byte slice that contains mpeg encoded audio data in case of success, or an error.
func (c *Client) TextToSpeech(voiceID string, ttsReq TextToSpeechRequest, queries ...QueryFunc) ([]byte, error) {
	reqBody, err := json.Marshal(ttsReq)
	if err != nil {
		return nil, err
	}
	b := bytes.Buffer{}
	err = c.doRequest(c.ctx, &b, http.MethodPost, fmt.Sprintf("%s/text-to-speech/%s", c.baseURL, voiceID), bytes.NewBuffer(reqBody), contentTypeJSON, queries...)
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// TextToSpeechStream converts and streams a given text to speech audio using a certain voice.
//
// It takes an io.Writer argument to which the streamed audio will be copied, a string argument that represents the
// ID of the voice to be used for the text to speech conversion, a TextToSpeechRequest argument that contain the text
// to be used to generate the audio alongside other settings and an optional list of QueryFunc 'queries' to modify the
// request. The QueryFunc functions relevant for this method are LatencyOptimizations and OutputFormat.
//
// It is important to set the timeout of the client to a duration large enough to maintain the desired streaming period.
//
// It returns nil if successful or an error otherwise.
func (c *Client) TextToSpeechStream(streamWriter io.Writer, voiceID string, ttsReq TextToSpeechRequest, queries ...QueryFunc) error {
	reqBody, err := json.Marshal(ttsReq)
	if err != nil {
		return err
	}

	return c.doRequest(c.ctx, streamWriter, http.MethodPost, fmt.Sprintf("%s/text-to-speech/%s/stream", c.baseURL, voiceID), bytes.NewBuffer(reqBody), contentTypeJSON, queries...)
}

// TextToSpeechStreamWithTimestamps converts a given text to speech audio with character-level timestamps.
//
// It takes an io.Writer argument to which the streamed response will be copied, a string argument that represents the
// ID of the voice to be used for the text to speech conversion, a TextToSpeechRequest argument that contains the text
// to be used to generate the audio alongside other settings and an optional list of QueryFunc 'queries' to modify the
// request. The QueryFunc functions relevant for this method are LatencyOptimizations and OutputFormat.
//
// The response stream contains JSON data with base64 encoded audio and timestamp information for each character
// in the original and normalized text.
//
// It is important to set the timeout of the client to a duration large enough to maintain the desired streaming period.
//
// It returns nil if successful or an error otherwise.
func (c *Client) TextToSpeechStreamWithTimestamps(streamWriter io.Writer, voiceID string, ttsReq TextToSpeechRequest, queries ...QueryFunc) error {
	reqBody, err := json.Marshal(ttsReq)
	if err != nil {
		return err
	}

	return c.doRequest(c.ctx, streamWriter, http.MethodPost, fmt.Sprintf("%s/text-to-speech/%s/stream/with-timestamps", c.baseURL, voiceID), bytes.NewBuffer(reqBody), contentTypeJSON, queries...)
}

// SpeechToText converts a given audio file to text.
//
// It takes a SpeechToTextRequest argument that contains the audio file to be converted and an optional list of QueryFunc 'queries' to modify the request.
//
// It returns the JSON response byte slice containing the transcription as text property in case of success or an error.
func (c *Client) SpeechToText(sttReq SpeechToTextRequest, queries ...QueryFunc) ([]byte, error) {
	reqBodyBuf, contentType, err := sttReq.buildRequestBody()
	if err != nil {
		return nil, err
	}

	b := bytes.Buffer{}
	err = c.doRequest(c.ctx, &b, http.MethodPost, fmt.Sprintf("%s/speech-to-text", c.baseURL), reqBodyBuf, contentType, queries...)
	if err != nil {
		return nil, err
	}

	return b.Bytes(), nil
}

// GetModels retrieves the list of all available models.
//
// It returns a slice of Model objects or an error.
func (c *Client) GetModels() ([]Model, error) {
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/models", c.baseURL), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return nil, err
	}

	var models []Model
	if err := json.Unmarshal(b.Bytes(), &models); err != nil {
		return nil, err
	}

	return models, nil
}

// GetVoices retrieves the list of all voices available for use.
//
// It returns a slice of Voice objects or an error.
func (c *Client) GetVoices() ([]Voice, error) {
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/voices", c.baseURL), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return nil, err
	}

	var voiceResp GetVoicesResponse
	if err := json.Unmarshal(b.Bytes(), &voiceResp); err != nil {
		return nil, err
	}

	return voiceResp.Voices, nil
}

// GetDefaultVoiceSettings retrieves the default settings for voices
//
// It returns a VoiceSettings object or an error.
func (c *Client) GetDefaultVoiceSettings() (VoiceSettings, error) {
	var voiceSettings VoiceSettings
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/voices/settings/default", c.baseURL), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return VoiceSettings{}, err
	}

	if err := json.Unmarshal(b.Bytes(), &voiceSettings); err != nil {
		return VoiceSettings{}, err
	}

	return voiceSettings, nil
}

// GetVoiceSettings retrieves the settings for a specific voice.
//
// It takes a string argument that represents the ID of the voice for which the settings are retrieved.
//
// It returns a VoiceSettings object or an error.
func (c *Client) GetVoiceSettings(voiceId string) (VoiceSettings, error) {
	var voiceSettings VoiceSettings
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/voices/%s/settings", c.baseURL, voiceId), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return VoiceSettings{}, err
	}

	if err := json.Unmarshal(b.Bytes(), &voiceSettings); err != nil {
		return VoiceSettings{}, err
	}

	return voiceSettings, nil
}

// GetVoice retrieves metadata about a certain voice.
//
// It takes a string argument that represents the ID of the voice for which the metadata are retrieved
// and an optional list of QueryFunc 'queries' to modify the request. The QueryFunc relevant for this
// function is WithSettings.
//
// It returns a Voice object or an error.
func (c *Client) GetVoice(voiceId string, queries ...QueryFunc) (Voice, error) {
	var voice Voice
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/voices/%s", c.baseURL, voiceId), &bytes.Buffer{}, contentTypeJSON, queries...)
	if err != nil {
		return Voice{}, err
	}

	if err := json.Unmarshal(b.Bytes(), &voice); err != nil {
		return Voice{}, err
	}

	return voice, nil
}

// DeleteVoice deletes a voice.
//
// It takes a string argument that represents the ID of the voice to be deleted.
//
// It returns a nil if successful, or an error.
func (c *Client) DeleteVoice(voiceId string) error {
	return c.doRequest(c.ctx, &bytes.Buffer{}, http.MethodDelete, fmt.Sprintf("%s/voices/%s", c.baseURL, voiceId), &bytes.Buffer{}, contentTypeJSON)
}

// EditVoiceSettings updates the settings for a specific voice.
//
// It takes a string argument that represents the ID of the voice to which the settings to be
// updated belong, and a VoiceSettings argument that contains the new settings to be applied.
//
// It returns nil if successful or an error otherwise.
func (c *Client) EditVoiceSettings(voiceId string, settings VoiceSettings) error {
	reqBody, err := json.Marshal(settings)
	if err != nil {
		return err
	}

	return c.doRequest(c.ctx, &bytes.Buffer{}, http.MethodPost, fmt.Sprintf("%s/voices/%s/settings/edit", c.baseURL, voiceId), bytes.NewBuffer(reqBody), contentTypeJSON)
}

// AddVoice adds a new voice to the user's VoiceLab.
//
// It takes an AddEditVoiceRequest argument that contains the information of the voice to be added.
//
// It returns the ID of the newly added voice, or an error.
func (c *Client) AddVoice(voiceReq AddEditVoiceRequest) (string, error) {
	reqBodyBuf, contentType, err := voiceReq.buildRequestBody()
	if err != nil {
		return "", err
	}
	b := bytes.Buffer{}
	err = c.doRequest(c.ctx, &b, http.MethodPost, fmt.Sprintf("%s/voices/add", c.baseURL), reqBodyBuf, contentType)
	if err != nil {
		return "", err
	}
	var voiceResp AddVoiceResponse
	if err := json.Unmarshal(b.Bytes(), &voiceResp); err != nil {
		return "", err
	}
	return voiceResp.VoiceId, nil
}

// EditVoice updates an existing voice belonging to the user.
//
// It takes a string argument that represents the ID of the voice to update,
// and an AddEditVoiceRequest argument 'voiceReq' that contains the updated information for the voice.
//
// It returns nil if successful or an error otherwise.
func (c *Client) EditVoice(voiceId string, voiceReq AddEditVoiceRequest) error {
	reqBodyBuf, contentType, err := voiceReq.buildRequestBody()
	if err != nil {
		return err
	}
	return c.doRequest(c.ctx, &bytes.Buffer{}, http.MethodPost, fmt.Sprintf("%s/voices/%s/edit", c.baseURL, voiceId), reqBodyBuf, contentType)
}

// DeleteSample deletes a sample associated with a specific voice.
//
// It takes two string arguments representing the ID of the voice to which the sample belongs
// and the ID of the sample to be deleted respectively.
//
// It returns nil if successful or an error otherwise.
func (c *Client) DeleteSample(voiceId, sampleId string) error {
	return c.doRequest(c.ctx, &bytes.Buffer{}, http.MethodDelete, fmt.Sprintf("%s/voices/%s/samples/%s", c.baseURL, voiceId, sampleId), &bytes.Buffer{}, contentTypeJSON)
}

// GetSampleAudio retrieves the audio data for a specific sample associated with a voice.
//
// It takes two string arguments representing the IDs of the voice and sample respectively.
//
// It returns a byte slice containing the audio data in case of success or an error.
func (c *Client) GetSampleAudio(voiceId, sampleId string) ([]byte, error) {
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/voices/%s/samples/%s/audio", c.baseURL, voiceId, sampleId), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// NextHistoryPageFunc represent functions that can be used to access subsequent history pages. It is
// returned by the GetHistory client method.
//
// A NextHistoryPageFunc function wraps a call to GetHistory which will subsequently return another
// NextHistoryPageFunc until all history pages are retrieved in which case nil will be returned in its place.
//
// As such, a "while"-style for loop or recursive calls to the returned NextHistoryPageFunc can be employed
// to retrieve all history in a paginated way if needed.
type NextHistoryPageFunc func(...QueryFunc) (GetHistoryResponse, NextHistoryPageFunc, error)

// GetHistory retrieves the history of all created audio and their metadata
//
// It accepts an optional list of QueryFunc 'queries' to modify the request. The QueryFunc functions
// relevant for this function are PageSize and StartAfter.
//
// It returns a GetHistoryResponse object containing the history data, a function of type NextHistoryPageFunc
// to retrieve the next page of history, and an error.
func (c *Client) GetHistory(queries ...QueryFunc) (GetHistoryResponse, NextHistoryPageFunc, error) {
	var historyResp GetHistoryResponse
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/history", c.baseURL), &bytes.Buffer{}, contentTypeJSON, queries...)
	if err != nil {
		return GetHistoryResponse{}, nil, err
	}

	if err := json.Unmarshal(b.Bytes(), &historyResp); err != nil {
		return GetHistoryResponse{}, nil, err
	}

	if !historyResp.HasMore {
		return historyResp, nil, nil
	}

	nextPageFunc := func(qf ...QueryFunc) (GetHistoryResponse, NextHistoryPageFunc, error) {
		// Copy queries to a new slice to avoid unexpected issues if query changes after few calls.
		queriesCopy := make([]QueryFunc, len(queries))
		copy(queriesCopy, queries)
		qf = append(queriesCopy, append(qf, StartAfter(historyResp.LastHistoryItemId))...)
		return c.GetHistory(qf...)
	}
	return historyResp, nextPageFunc, nil
}

// GetHistoryItem retrieves a specific history item by its ID.
//
// It takes a string argument 'representing the ID of the history item to be retrieved.
//
// It returns a HistoryItem object representing the retrieved history item, or an error.
func (c *Client) GetHistoryItem(itemId string) (HistoryItem, error) {
	var historyItem HistoryItem
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/history/%s", c.baseURL, itemId), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return HistoryItem{}, err
	}

	if err := json.Unmarshal(b.Bytes(), &historyItem); err != nil {
		return HistoryItem{}, err
	}

	return historyItem, nil
}

// DeleteHistoryItem deletes a specific history item by its ID.
//
// It takes a string argument representing the ID of the history item to be deleted.
//
// It returns nil if successful or an error otherwise.
func (c *Client) DeleteHistoryItem(itemId string) error {
	return c.doRequest(c.ctx, &bytes.Buffer{}, http.MethodDelete, fmt.Sprintf("%s/history/%s", c.baseURL, itemId), &bytes.Buffer{}, contentTypeJSON)
}

// GetHistoryItemAudio retrieves the audio data for a specific history item by its ID.
//
// It takes a string argument representing the ID of the history item for which the audio
// data is retrieved.
//
// It returns a byte slice containing the audio data or an error.
func (c *Client) GetHistoryItemAudio(itemId string) ([]byte, error) {
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/history/%s/audio", c.baseURL, itemId), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// DownloadHistoryAudio downloads the audio data for a one or more history items.
//
// It takes a DownloadHistoryRequest argument that specifies the history item(s) to download.
//
// It returns a byte slice containing the downloaded audio data. If one history item ID was provided
// the byte slice is a mpeg encoded audio file. If multiple item IDs where provided, the byte slice
// is a zip file packing the history items' audio files.
func (c *Client) DownloadHistoryAudio(dlReq DownloadHistoryRequest) ([]byte, error) {
	reqBody, err := json.Marshal(dlReq)
	if err != nil {
		return nil, err
	}

	b := bytes.Buffer{}
	err = c.doRequest(c.ctx, &b, http.MethodPost, fmt.Sprintf("%s/history/download", c.baseURL), bytes.NewBuffer(reqBody), contentTypeJSON)
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// GetSubscription retrieves the subscription details for the user.
//
// It returns a Subscription object representing the subscription details, or an error.
func (c *Client) GetSubscription() (Subscription, error) {
	sub := Subscription{}
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/user/subscription", c.baseURL), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return sub, err
	}

	if err := json.Unmarshal(b.Bytes(), &sub); err != nil {
		return sub, err
	}

	return sub, nil
}

// GetUser retrieves the user information.
//
// It returns a User object representing the user details, or an error.
//
// The Subscription object returned with User will not have the invoicing details populated.
// Use GetSubscription to retrieve the user's full subscription details.
func (c *Client) GetUser() (User, error) {
	user := User{}
	b := bytes.Buffer{}
	err := c.doRequest(c.ctx, &b, http.MethodGet, fmt.Sprintf("%s/user", c.baseURL), &bytes.Buffer{}, contentTypeJSON)
	if err != nil {
		return user, err
	}

	if err := json.Unmarshal(b.Bytes(), &user); err != nil {
		return user, err
	}

	return user, nil
}

// ConnectWebSocket establishes a WebSocket connection to the ElevenLabs API.
//
// It takes a context.Context argument that can be used to cancel the connection attempt,
// and a string argument representing the WebSocket endpoint path or full URL.
// If the endpointPath starts with "wss://" or "ws://", it will be used as a full URL.
// Otherwise, it will be treated as a relative path (e.g., "/text-to-speech/{voiceId}/stream-input")
// and appended to the WebSocket base URL.
//
// It accepts an optional list of QueryFunc 'queries' to modify the request with query parameters
// such as model_id, language_code, output_format, etc. See the WebSocket query parameter functions
// (ModelID, LanguageCode, OutputFormat, etc.) for available options.
//
// It returns a Conn object that can be used to read and write WebSocket messages, or an error.
// The returned Conn can be used with NewConnHandler to set up event handlers for server events.
//
// The connection uses the same API key and base URL configuration as the Client.
func (c *Client) ConnectWebSocket(ctx context.Context, endpointPath string, queries ...QueryFunc) (*Conn, error) {
	c.mu.RLock()
	apiKey := c.apiKey
	baseURL := c.baseURL
	wsBaseURL := c.wsBaseURL
	c.mu.RUnlock()

	var wsURL string

	// Check if endpointPath is already a full URL
	if strings.HasPrefix(endpointPath, "wss://") || strings.HasPrefix(endpointPath, "ws://") {
		wsURL = endpointPath
	} else {
		// Use WebSocket base URL if set, otherwise derive from HTTP base URL
		if wsBaseURL == "" {
			// Convert https:// to wss:// for WebSocket URL
			wsURL = strings.Replace(baseURL, "https://", "wss://", 1)
		} else {
			wsURL = wsBaseURL
		}

		// Ensure endpoint path starts with /
		if !strings.HasPrefix(endpointPath, "/") {
			wsURL += "/"
		}
		wsURL += endpointPath
	}

	// Parse URL to add query parameters
	u, err := url.Parse(wsURL)
	if err != nil {
		return nil, fmt.Errorf("invalid WebSocket URL: %w", err)
	}

	// Apply query functions
	q := u.Query()
	for _, qf := range queries {
		qf(&q)
	}
	u.RawQuery = q.Encode()
	wsURL = u.String()

	// Set up request headers with authentication
	headers := http.Header{}
	if apiKey != "" {
		headers.Set("xi-api-key", apiKey)
	}

	// Create WebSocket dialer
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}

	// Establish WebSocket connection
	wsConn, resp, err := dialer.DialContext(ctx, wsURL, headers)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, fmt.Errorf("failed to establish WebSocket connection: %w", err)
	}

	// Validate that we actually got a connection
	if wsConn == nil {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, fmt.Errorf("WebSocket connection is nil after establishment")
	}

	statusCode := 0
	if resp != nil {
		statusCode = resp.StatusCode
		// Check if the status code indicates an error
		// Status code 101 (Switching Protocols) is the expected response for WebSocket upgrades
		// Accept 101 and 2xx status codes as success
		if statusCode != 101 && (statusCode < 200 || statusCode >= 300) {
			wsConn.Close()
			resp.Body.Close()
			return nil, fmt.Errorf("WebSocket handshake failed with status code %d", statusCode)
		}
	}

	// Create and return Conn wrapper
	baseLogger := slog.With("component", "Conn")
	instanceID := fmt.Sprintf("conn-%d", time.Now().UnixNano())
	bufferedLogger := NewBufferedLogger("Conn", instanceID, baseLogger)

	conn := &Conn{
		logger:   bufferedLogger,
		conn:     wsConn,
		response: resp,
	}

	// Basic validation - ensure the connection object is valid
	if conn.conn == nil {
		return nil, fmt.Errorf("WebSocket connection is nil in Conn wrapper")
	}

	return conn, nil
}
