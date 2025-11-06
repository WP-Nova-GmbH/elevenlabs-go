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

// Conn is a ws connection to the 11labs API.
type Conn struct {
	logger   *BufferedLogger
	conn     *websocket.Conn
	response *http.Response // HTTP response from the WebSocket handshake
	readMu   sync.Mutex     // Mutex to prevent concurrent reads from WebSocket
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
			c.logger.Error("WebSocket read timed out due to inactivity.")
			// Timeout is temporary - could retry
			return nil, err
		}

		// ? Unexpected ws closure: We terminate the session.
		if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
			c.logger.Warn("Unexpected WebSocket close error. Terminating session.", "error", err)
			// Unexpected closure is permanent - don't retry
			return nil, NewPermanentError(err)
		}
		// Normal closure is permanent - connection is done
		c.logger.Info("WebSocket connection closed normally.")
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

// SendMessage sends a client event to the server.
func (c *Conn) SendMessage(ctx context.Context, msg ClientEvent) error {
	// Check if connection is closed before attempting to send
	if c.conn == nil {
		return websocket.ErrCloseSent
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
func NewConnHandler(ctx context.Context, conn *Conn, handlers ...ServerEventHandler) *ConnHandler {
	baseLogger := slog.With("component", "ConnHandler")
	instanceID := fmt.Sprintf("connhandler-%d", time.Now().UnixNano())
	bufferedLogger := NewBufferedLogger("ConnHandler", instanceID, baseLogger)

	return &ConnHandler{
		ctx:      ctx,
		conn:     conn,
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
	for {
		c.logger.Info("Start run loop to read server messages")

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
			c.conn.logger.Warn("read message temporary error", "error", err)
			continue
		}

		for _, handler := range c.handlers {
			c.logger.Info("Calling server event handler", "eventType", msg.ServerEventType())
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
