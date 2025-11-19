package elevenlabs

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// connectWebSocketInternal establishes a WebSocket connection to the ElevenLabs API.
// This is an internal method used by ConnectWebSocket. For public API, use ConnectWebSocket instead.
func (c *Client) connectWebSocketInternal(ctx context.Context, endpointPath string, connType WebSocketConnectionType, queries ...QueryFunc) (*Conn, error) {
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
		connType: connType, // Set connection type for event validation
	}

	// Basic validation - ensure the connection object is valid
	if conn.conn == nil {
		return nil, fmt.Errorf("WebSocket connection is nil in Conn wrapper")
	}

	return conn, nil
}

// ConnectWebSocket establishes a WebSocket connection to the ElevenLabs API using a connection type enum.
//
// It takes a context.Context argument that can be used to cancel the connection attempt,
// a WebSocketConnectionType enum to specify the connection type (TextToSpeech or Scribe),
// a voiceID string (required for TextToSpeech connections, ignored for Scribe),
// and optional functional options to configure the connection.
//
// Example usage for TextToSpeech:
//
//	conn, err := client.ConnectWebSocket(
//		ctx,
//		elevenlabs.WSConnectionTTS,
//		voiceID,
//		elevenlabs.WithModelID("eleven_turbo_v2_5"),
//		elevenlabs.WithOutputFormat("pcm_24000"),
//		elevenlabs.WithSyncAlignment(true),
//		elevenlabs.WithAutoMode(false),
//		elevenlabs.WithInactivityTimeout(120),
//		elevenlabs.WithEnableLogging(false),
//	)
//
// Example usage for Scribe:
//
//	conn, err := client.ConnectWebSocket(
//		ctx,
//		elevenlabs.WSConnectionScribe,
//		"", // voiceID not needed for Scribe
//		elevenlabs.WithModelID("scribe_v1"),
//		elevenlabs.WithScribeCommitStrategy("vad"),
//		elevenlabs.WithScribeVadThreshold(0.5),
//		elevenlabs.WithScribeEnableLogging(false),
//	)
//
// It returns a Conn object that can be used to read and write WebSocket messages, or an error.
// The returned Conn can be used with NewConnHandler to set up event handlers for server events.
//
// For type-specific methods (e.g., SendText for TextToSpeech, SendAudio for Scribe),
// use ConnectTTS or ConnectScribe instead, which return type-specific connection wrappers.
//
// The connection uses the same API key and base URL configuration as the Client.
func (c *Client) ConnectWebSocket(ctx context.Context, connType WebSocketConnectionType, voiceID string, opts ...any) (*Conn, error) {
	// Build endpoint path based on connection type
	endpointPath, err := buildWebSocketEndpoint(connType, voiceID)
	if err != nil {
		return nil, err
	}

	var queries []QueryFunc

	// Process options based on connection type
	switch connType {
	case WSConnectionTTS:
		var ttsOpts TTSOptions
		for _, opt := range opts {
			// Check for incompatible Scribe options
			if _, ok := opt.(ScribeOption); ok {
				return nil, fmt.Errorf("invalid option type: %T, cannot be used with TTS connections", opt)
			}

			// Handle base options (shared by both TTS and Scribe)
			if baseOpt, ok := opt.(BaseWebSocketOption); ok {
				baseOpt(&ttsOpts.BaseWebSocketOptions)
				continue
			}
			// Handle TTS-specific options
			if ttsOpt, ok := opt.(TTSOption); ok {
				ttsOpt(&ttsOpts)
				continue
			}

			// Unknown option type
			return nil, fmt.Errorf("invalid option type: %T, cannot be used with Scribe connections", opt)
		}
		var err error
		queries, err = ttsOpts.ToQueryFuncs()
		if err != nil {
			return nil, err
		}
	case WSConnectionScribe:
		var scribeOpts ScribeOptions
		for _, opt := range opts {
			// Check for incompatible TTS options
			if _, ok := opt.(TTSOption); ok {
				return nil, fmt.Errorf("invalid option type: %T, cannot be used with Scribe connections", opt)
			}

			// Handle base options (shared by both TTS and Scribe)
			if baseOpt, ok := opt.(BaseWebSocketOption); ok {
				baseOpt(&scribeOpts.BaseWebSocketOptions)
				continue
			}
			// Handle Scribe-specific options
			if scribeOpt, ok := opt.(ScribeOption); ok {
				scribeOpt(&scribeOpts)
				continue
			}

			// Unknown option type
			return nil, fmt.Errorf("invalid option type: %T, cannot be used with Scribe connections", opt)
		}
		var err error
		queries, err = scribeOpts.ToQueryFuncs()
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported connection type: %s", connType)
	}

	// Use the internal connectWebSocketInternal method with the built endpoint and queries
	return c.connectWebSocketInternal(ctx, endpointPath, connType, queries...)
}

// ConnectTTS establishes a TextToSpeech WebSocket connection.
//
// It takes a context.Context argument that can be used to cancel the connection attempt,
// a voiceID string that represents the ID of the voice to be used,
// and optional functional options to configure the connection.
//
// Example usage:
//
//	conn, err := client.ConnectTTS(
//		ctx,
//		voiceID,
//		elevenlabs.WithModelID("eleven_turbo_v2_5"),
//		elevenlabs.WithOutputFormat("pcm_24000"),
//		elevenlabs.WithSyncAlignment(true),
//		elevenlabs.WithAutoMode(false),
//		elevenlabs.WithInactivityTimeout(120),
//		elevenlabs.WithEnableLogging(false),
//	)
//	if err != nil {
//		return err
//	}
//	defer conn.Close()
//
//	err = conn.SendText(ctx, "Hello, world!")
//
// It returns a TextToSpeechConn object that provides type-specific methods like SendText(),
// or an error. The returned connection can be used with NewConnHandler to set up event handlers.
//
// The connection uses the same API key and base URL configuration as the Client.
func (c *Client) ConnectTTS(ctx context.Context, voiceID string, opts ...any) (*TTSConn, error) {
	if voiceID == "" {
		return nil, fmt.Errorf("voiceID is required for TextToSpeech connection")
	}

	endpointPath, err := buildWebSocketEndpoint(WSConnectionTTS, voiceID)
	if err != nil {
		return nil, err
	}

	var ttsOpts TTSOptions
	for _, opt := range opts {
		// Check for incompatible Scribe options
		if _, ok := opt.(ScribeOption); ok {
			return nil, fmt.Errorf("invalid option type: %T, cannot be used with TTS connections", opt)
		}

		// Handle base options (shared by both TTS and Scribe)
		if baseOpt, ok := opt.(BaseWebSocketOption); ok {
			baseOpt(&ttsOpts.BaseWebSocketOptions)
			continue
		}
		// Handle TTS-specific options
		if ttsOpt, ok := opt.(TTSOption); ok {
			ttsOpt(&ttsOpts)
			continue
		}

		// Unknown option type
		return nil, fmt.Errorf("invalid option type: %T, cannot be used with TTS connections", opt)
	}
	queries, err := ttsOpts.ToQueryFuncs()
	if err != nil {
		return nil, err
	}

	conn, err := c.connectWebSocketInternal(ctx, endpointPath, WSConnectionTTS, queries...)
	if err != nil {
		return nil, err
	}

	return &TTSConn{Conn: conn}, nil
}

// ConnectScribe establishes a Scribe (speech-to-text) WebSocket connection.
//
// It takes a context.Context argument that can be used to cancel the connection attempt,
// and optional functional options to configure the connection.
//
// Example usage:
//
//	conn, err := client.ConnectScribe(
//		ctx,
//		elevenlabs.WithModelID("scribe_v1"),
//		elevenlabs.WithScribeCommitStrategy("vad"),
//		elevenlabs.WithScribeVadThreshold(0.5),
//		elevenlabs.WithScribeEnableLogging(false),
//	)
//	if err != nil {
//		return err
//	}
//	defer conn.Close()
//
//	// Type-specific methods are available
//	audioData := []byte{...} // PCM audio data
//	err = conn.SendAudio(ctx, audioData)
//
// It returns a ScribeConn object that provides type-specific methods like SendAudio(),
// or an error. The returned connection can be used with NewConnHandler to set up event handlers.
//
// The connection uses the same API key and base URL configuration as the Client.
func (c *Client) ConnectScribe(ctx context.Context, opts ...any) (*ScribeConn, error) {
	endpointPath, err := buildWebSocketEndpoint(WSConnectionScribe, "")
	if err != nil {
		return nil, err
	}

	var scribeOpts ScribeOptions
	for _, opt := range opts {
		// Check for incompatible TTS options
		if _, ok := opt.(TTSOption); ok {
			return nil, fmt.Errorf("invalid option type: %T, cannot be used with Scribe connections", opt)
		}

		// Handle base options (shared by both TTS and Scribe)
		if baseOpt, ok := opt.(BaseWebSocketOption); ok {
			baseOpt(&scribeOpts.BaseWebSocketOptions)
			continue
		}
		// Handle Scribe-specific options
		if scribeOpt, ok := opt.(ScribeOption); ok {
			scribeOpt(&scribeOpts)
			continue
		}

		// Unknown option type
		return nil, fmt.Errorf("invalid option type: %T, cannot be used with Scribe connections", opt)
	}
	queries, err := scribeOpts.ToQueryFuncs()
	if err != nil {
		return nil, err
	}

	conn, err := c.connectWebSocketInternal(ctx, endpointPath, WSConnectionScribe, queries...)
	if err != nil {
		return nil, err
	}

	return &ScribeConn{Conn: conn}, nil
}
