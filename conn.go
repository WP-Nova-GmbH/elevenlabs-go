package elevenlabs

import (
	// Default Libs
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	// External Libs
	"github.com/gorilla/websocket"
)

// ServerEventHandler is a handler for server events from the server.
type ServerEventHandler func(ctx context.Context, event ServerEvent)

// Connection is an interface that represents a WebSocket connection.
// Both Conn and the type-specific wrappers (TTSConn, ScribeConn) implement this interface.
type Connection interface {
	// GetConn returns the underlying *Conn for use with ConnHandler.
	// This allows type-specific connections to work with NewConnHandler.
	GetConn() *Conn
}

// Conn is a ws connection to the 11labs API.
type Conn struct {
	logger   *BufferedLogger
	conn     *websocket.Conn
	response *http.Response          // HTTP response from the WebSocket handshake
	readMu   sync.Mutex              // Mutex to prevent concurrent reads from WebSocket
	connType WebSocketConnectionType // Connection type (TTS or Scribe) for event validation
}

// GetConn returns the Conn itself, implementing the Connection interface.
func (c *Conn) GetConn() *Conn {
	return c
}

// ReadMessageRaw reads a raw message from the server.
// This method is thread-safe and prevents concurrent reads from the WebSocket connection.
func (c *Conn) ReadMessageRaw() ([]byte, error) {
	// Lock to prevent concurrent reads (gorilla/websocket doesn't support concurrent ReadMessage calls)
	c.readMu.Lock()
	defer c.readMu.Unlock()

	// Blocking read from websocket connection
	messageType, payload, err := c.conn.ReadMessage()
	if err != nil { // error happened during read
		// ? ws timeout: We fail the session and go back to idle and waiting for new transcription session create.
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			if c.logger != nil {
				c.logger.Error("WebSocket read timed out due to inactivity.")
			}
			// Timeout is temporary - could retry
			return nil, err
		}

		// ? Unexpected ws closure: We terminate the session.
		if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
			if c.logger != nil {
				c.logger.Warn("Unexpected WebSocket close error. Terminating session.", "error", err)
			}
			// Unexpected closure is permanent - don't retry
			return nil, NewPermanentError(err)
		}
		// Normal closure is permanent - connection is done
		if c.logger != nil {
			c.logger.Info("WebSocket connection closed normally.")
		}
		return nil, NewPermanentError(err)
	}

	// Check if the message is a text message
	if messageType != websocket.TextMessage {
		// Unsupported frame type is permanent - protocol violation
		return nil, NewPermanentError(fmt.Errorf("unsupported frame: expected text frame, received opcode %d", messageType))
	}

	return payload, nil
}

func (c *Conn) ReadServerMsg() (ServerEvent, error) {
	data, err := c.ReadMessageRaw()
	if err != nil {
		return nil, err
	}

	event, err := UnmarshalServerEvent(data)
	if err != nil {
		return nil, err
	}

	return event, nil
}

// IsClosed checks if the WebSocket connection is closed.
// This is a simple check - it returns true if the connection is nil.
// For a more accurate check, try to write and check the error.
func (c *Conn) IsClosed() bool {
	return c.conn == nil
}

// WriteJSON writes raw JSON bytes to the WebSocket connection.
// It takes a []byte containing valid JSON and writes it directly without re-encoding.
// Returns an error if the provided data is not valid JSON or if the connection is closed.
func (c *Conn) WriteJSON(jsonData []byte) error {
	// Guard against writing to a closed or nil connection
	if c.conn == nil {
		return websocket.ErrCloseSent
	}

	// Check if connection is closed
	if c.IsClosed() {
		return websocket.ErrCloseSent
	}

	// Validate that the data is valid JSON
	if !json.Valid(jsonData) {
		return fmt.Errorf("invalid JSON: %w", errors.New("provided data is not valid JSON"))
	}

	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteMessage(websocket.TextMessage, jsonData)
	if err != nil {
		// Check if the error indicates the connection is closed
		if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
			return websocket.ErrCloseSent
		}
		return err
	}
	return nil
}

// SendEvent sends a client event to the server with validation.
// It validates that the event type is allowed for the connection type.
// Returns an error if the event type doesn't match the connection type.
//
// Example:
//
//	event := NewSendTextEvent(WithInitialText("Hello"))
//	err := conn.SendEvent(ctx, event)
func (c *Conn) SendEvent(ctx context.Context, msg ClientEvent) error {
	// Check if connection is closed before attempting to send
	if c.conn == nil {
		return websocket.ErrCloseSent
	}

	// Validate event type matches connection type
	if err := c.validateEvent(msg); err != nil {
		return fmt.Errorf("event validation failed: %w", err)
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	err = c.WriteJSON(data)
	if err != nil {
		return err
	}

	return nil
}

// validateEvent performs lenient validation: it warns about obvious mistakes
// but allows unknown event types to pass through for future-proofing.
// The 11labs server is the final authority on what events are valid.
func (c *Conn) validateEvent(msg ClientEvent) error {
	if c.connType == "" {
		// No type set - allow all (backward compatibility or manual connections)
		return nil
	}

	eventType := msg.ClientEventType()

	// Known event types that are clearly wrong for each connection type
	switch c.connType {
	case WSConnectionTTS:
		// Check for clearly invalid events for TTS connections but allow unknown events
		if eventType == "" || STTClientEvents[eventType] {
			return fmt.Errorf("event type '%s' is not valid for Text-To-Speech connection (use Initialize, SendText or CloseConnection)", eventType)
		}

		// Allow all - server will validate. Wrapper methods provide type safety.
		return nil

	case WSConnectionScribe:
		// Check for clearly invalid events for Scribe connections but allow unknown events
		if eventType == "" || TTSClientEvents[eventType] {
			return fmt.Errorf("event type '%s' is not valid for a Scribe connection (use SendAudio for audio data)", eventType)
		}

		// Check for invalid 'input_audio_chunk' events
		if eventType == ClientEventTypeInputAudioChunk {
			data, ok := msg.(*InputAudioChunkEvent)
			if !ok {
				return errors.New("event type is not matching event body")
			}
			if !SupportedSTTSampleRates[data.SampleRate] {
				return fmt.Errorf("SampleRate: %d not supported for 'input_audio_chunk' event.", data.SampleRate)
			}
		}

		// Allow all other events - server will validate
		return nil

	default:
		// Unknown connection type - allow all for flexibility
		return nil
	}
}

// WriteControl locks the connection, sets a write deadline, and writes a control message.
func (c *Conn) WriteControl(messageType int, data []byte, deadline time.Time) error {
	// Guard against writing to a closed or nil connection
	if c.conn == nil {
		return websocket.ErrCloseSent
	}

	c.conn.SetWriteDeadline(deadline)
	return c.conn.WriteControl(messageType, data, deadline)
}

// Close sends a close message and closes the underlying connection.
func (c *Conn) Close() error {
	// Unregister log buffer when connection closes
	if c.logger != nil {
		c.logger.Unregister()
	}

	if c.conn == nil {
		return nil
	}

	return c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
}

// SetReadDeadline is a pass-through to the underlying connection's SetReadDeadline.
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

// SetPongHandler is a pass-through to the underlying connection's SetPongHandler.
func (c *Conn) SetPongHandler(h func(string) error) {
	c.conn.SetPongHandler(h)
}

// Response returns the *http.Response of the WebSocket connection.
// Commonly used to get response headers.
// Returns nil if the response is not available.
func (c *Conn) Response() *http.Response {
	return c.response
}

// Ping sends a ping message to the WebSocket connection.
// It won't be blocked until the pong message is received.
func (c *Conn) Ping(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if ok {
		_ = c.conn.SetWriteDeadline(deadline)
	}

	return c.conn.WriteControl(websocket.PingMessage, []byte{}, deadline)
}

// GetLogBuffer returns the log buffer for this connection (if enabled)
func (c *Conn) GetLogBuffer() *LogBuffer {
	if c.logger != nil {
		return c.logger.GetLogBuffer()
	}
	return nil
}

// GetInstanceID returns the instance ID for this connection
func (c *Conn) GetInstanceID() string {
	if c.logger != nil {
		return c.logger.GetInstanceID()
	}
	return ""
}

// TTSConn is a type-specific wrapper for TextToSpeech WebSocket connections.
// It provides TextToSpeech-specific send methods while maintaining access to all base Conn methods.
type TTSConn struct {
	*Conn
}

// GetConn returns the underlying *Conn, implementing the Connection interface.
func (c *TTSConn) GetConn() *Conn {
	return c.Conn
}

// SendText sends a text event for audio generation.
// This is a convenience method that creates and sends a SendTextEvent.
//
// Example:
//
//	err := conn.SendText(ctx, "Hello, world!")
//
// For more control, use SendEvent with a NewSendTextEvent:
//
//	event := NewSendTextEvent(WithStreamingMode(true))
//	event.StreamChunk("Hello")
//	conn.SendEvent(ctx, event)
func (c *TTSConn) SendText(ctx context.Context, text string) error {
	event := NewSendTextEvent(WithInitialText(text))
	return c.SendEvent(ctx, event)
}

// SendTextEvent sends a SendTextEvent to the server.
// This method provides direct access to SendTextEvent functionality.
//
// Example:
//
//	event := NewSendTextEvent(
//		WithInitialText("Hello"),
//		WithStreamingMode(true),
//		WithTryTriggerGeneration(true),
//	)
//	err := conn.SendTextEvent(ctx, event)
func (c *TTSConn) SendTextEvent(ctx context.Context, event *SendTextEvent) error {
	return c.SendEvent(ctx, event)
}

// Initialize sends an initialization event to the server.
// This is a convenience method for initializing the TextToSpeech connection.
//
// Example:
//
//	err := conn.Initialize(ctx, NewInitializeConnectionEvent(
//		WithVoiceSettings(&VoiceSettings{Stability: 0.5}),
//	))
func (c *TTSConn) Initialize(ctx context.Context, event *InitializeConnectionEvent) error {
	return c.SendEvent(ctx, event)
}

// CloseConnection sends a close connection event to the server.
// This is a convenience method for closing the TextToSpeech generation.
//
// Example:
//
//	err := conn.CloseConnection(ctx)
func (c *TTSConn) CloseConnection(ctx context.Context) error {
	return c.SendEvent(ctx, NewCloseConnectionEvent())
}

// ScribeConn is a type-specific wrapper for Scribe (speech-to-text) WebSocket connections.
// It provides Scribe-specific send methods while maintaining access to all base Conn methods.
type ScribeConn struct {
	*Conn
}

// GetConn returns the underlying *Conn, implementing the Connection interface.
func (c *ScribeConn) GetConn() *Conn {
	return c.Conn
}

// SendAudio sends audio data to the Scribe connection for transcription.
// The audio data should be in the format specified by the output_format parameter
// used when establishing the connection (e.g., "pcm_16000").
//
// Example:
//
//	audioData := []byte{...} // PCM audio data
//	err := conn.SendAudio(ctx, audioData)
func (c *ScribeConn) SendAudio(ctx context.Context, audioData []byte) error {
	// Scribe connections typically send audio as binary WebSocket messages
	if c.conn == nil {
		return websocket.ErrCloseSent
	}

	if c.IsClosed() {
		return websocket.ErrCloseSent
	}

	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := c.conn.WriteMessage(websocket.BinaryMessage, audioData)
	if err != nil {
		if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
			return websocket.ErrCloseSent
		}
		return err
	}
	return nil
}

// Initialize sends an initialization event to the server.
// This is a convenience method for initializing the Scribe connection.
//
// Example:
//
//	err := conn.Initialize(ctx, NewInitializeConnectionEvent())
func (c *ScribeConn) Initialize(ctx context.Context, event *InitializeConnectionEvent) error {
	return c.SendEvent(ctx, event)
}

// CloseConnection sends a close connection event to the server.
// This is a convenience method for closing the Scribe connection.
//
// Example:
//
//	err := conn.CloseConnection(ctx)
func (c *ScribeConn) CloseConnection(ctx context.Context) error {
	return c.SendEvent(ctx, NewCloseConnectionEvent())
}

// ConnHandler is a handler for a connection to the 11Labs WS API.
// It reads messages from the server in a standalone goroutine and calls the registered handlers.
// It is the responsibility of the caller to call Start and Stop.
// The handlers are called in the order they are registered.
// Users should not call ReadMessage directly when using ConnHandler.
type ConnHandler struct {
	ctx      context.Context
	conn     *Conn
	handlers []ServerEventHandler
	errCh    chan error
	logger   *BufferedLogger
}

// NewConnHandler creates a new ConnHandler with the given context and connection.
// It accepts either a *Conn or a type-specific connection (TTSConn, ScribeConn).
func NewConnHandler(ctx context.Context, conn Connection, handlers ...ServerEventHandler) *ConnHandler {
	baseLogger := slog.With("component", "ConnHandler")
	instanceID := fmt.Sprintf("connhandler-%d", time.Now().UnixNano())
	bufferedLogger := NewBufferedLogger("ConnHandler", instanceID, baseLogger)

	return &ConnHandler{
		ctx:      ctx,
		conn:     conn.GetConn(),
		handlers: handlers,
		errCh:    make(chan error, 1),
		logger:   bufferedLogger,
	}
}

// Start starts the ConnHandler.
func (c *ConnHandler) Start() {
	go func() {
		err := c.run()
		if err != nil {
			c.errCh <- err
		}
		close(c.errCh)
	}()
}

// Err returns a channel that receives errors from the ConnHandler.
// This could be used to wait for the goroutine to exit.
// If you don't need to wait for the goroutine to exit, there's no need to call this.
// This must be called after the connection is closed, otherwise it will block indefinitely.
func (c *ConnHandler) Err() <-chan error {
	return c.errCh
}

func (c *ConnHandler) run() error {
	if c.logger != nil {
		c.logger.Info("Start run loop to read server messages")
	}

	for {
		select {
		case <-c.ctx.Done():
			return c.ctx.Err()
		default:
		}

		// Get the server event
		msg, err := c.conn.ReadServerMsg()

		if err != nil {
			var permanentErr PermanentErr
			if errors.As(err, &permanentErr) {
				return err
			}
			if c.conn != nil && c.conn.logger != nil {
				c.conn.logger.Warn("read message temporary error", "error", err)
			}
			continue
		}

		for _, handler := range c.handlers {
			if c.logger != nil {
				c.logger.Info("Calling server event handler", "eventType", msg.ServerEventType())
			}
			handler(c.ctx, msg)
		}
	}
}

// GetLogBuffer returns the log buffer for this handler (if enabled)
func (c *ConnHandler) GetLogBuffer() *LogBuffer {
	if c.logger != nil {
		return c.logger.GetLogBuffer()
	}
	return nil
}

// GetInstanceID returns the instance ID for this handler
func (c *ConnHandler) GetInstanceID() string {
	if c.logger != nil {
		return c.logger.GetInstanceID()
	}
	return ""
}
