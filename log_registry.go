package elevenlabs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// LogEntry represents a single log entry with metadata
type LogEntry struct {
	Timestamp  time.Time      `json:"timestamp"`
	Level      slog.Level     `json:"level"`
	Message    string         `json:"message"`
	Fields     map[string]any `json:"fields,omitempty"`
	StructType string         `json:"struct_type"`
	InstanceID string         `json:"instance_id,omitempty"`
}

// String returns a formatted string representation of the log entry
func (e LogEntry) String() string {
	var parts []string

	// Add timestamp
	parts = append(parts, fmt.Sprintf("[%s]", e.Timestamp.Format("2006-01-02 15:04:05.000")))

	// Add level
	levelStr := e.Level.String()
	parts = append(parts, fmt.Sprintf("[%s]", strings.ToUpper(levelStr)))

	// Add struct type and instance ID if available
	if e.StructType != "" {
		if e.InstanceID != "" {
			parts = append(parts, fmt.Sprintf("[%s:%s]", e.StructType, e.InstanceID))
		} else {
			parts = append(parts, fmt.Sprintf("[%s]", e.StructType))
		}
	}

	// Add message
	parts = append(parts, e.Message)

	// Add fields if present
	if len(e.Fields) > 0 {
		var fieldParts []string
		for k, v := range e.Fields {
			fieldParts = append(fieldParts, fmt.Sprintf("%s=%v", k, v))
		}
		if len(fieldParts) > 0 {
			parts = append(parts, fmt.Sprintf("fields=[%s]", strings.Join(fieldParts, ", ")))
		}
	}

	return strings.Join(parts, " ")
}

// LogBuffer holds logs for a specific struct instance
type LogBuffer struct {
	mu         sync.RWMutex
	maxSize    int
	logs       []LogEntry
	structType string
	instanceID string
	enabled    bool
}

// NewLogBuffer creates a new log buffer
func NewLogBuffer(structType, instanceID string, maxSize int, enabled bool) *LogBuffer {
	return &LogBuffer{
		maxSize:    maxSize,
		logs:       make([]LogEntry, 0, maxSize),
		structType: structType,
		instanceID: instanceID,
		enabled:    enabled,
	}
}

// Add adds a log entry to the buffer
// Safe to call on nil receiver - no-op if buffer is nil
// The registry parameter is optional - if nil, the global registry will be used
func (lb *LogBuffer) Add(level slog.Level, message string, fields map[string]any) {
	lb.AddWithRegistry(level, message, fields, nil)
}

// AddWithRegistry adds a log entry to the buffer and optionally broadcasts to a registry
// If registry is nil, uses the global registry
func (lb *LogBuffer) AddWithRegistry(level slog.Level, message string, fields map[string]any, registry *LogRegistry) {
	if lb == nil {
		return
	}
	if !lb.enabled {
		return
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()

	entry := LogEntry{
		Timestamp:  time.Now(),
		Level:      level,
		Message:    message,
		Fields:     fields,
		StructType: lb.structType,
		InstanceID: lb.instanceID,
	}

	// If buffer is full, remove oldest entry
	if len(lb.logs) >= lb.maxSize {
		lb.logs = lb.logs[1:]
	}

	lb.logs = append(lb.logs, entry)

	// Broadcast to streaming subscribers if enabled
	// Use provided registry or fall back to global
	if registry == nil {
		registry = GetLogRegistry()
	}
	registry.broadcastLog(entry)
}

// GetLogs returns all logs in the buffer
// Safe to call on nil receiver - returns nil if buffer is nil
func (lb *LogBuffer) GetLogs() []LogEntry {
	if lb == nil {
		return nil
	}

	lb.mu.RLock()
	defer lb.mu.RUnlock()

	if len(lb.logs) == 0 {
		return nil
	}

	// Return a copy to prevent external modification
	logs := make([]LogEntry, len(lb.logs))
	copy(logs, lb.logs)
	return logs
}

// GetLogsSince returns logs since a specific time
// Safe to call on nil receiver - returns nil if buffer is nil
func (lb *LogBuffer) GetLogsSince(since time.Time) []LogEntry {
	if lb == nil {
		return nil
	}

	lb.mu.RLock()
	defer lb.mu.RUnlock()

	var logs []LogEntry
	for _, entry := range lb.logs {
		if entry.Timestamp.After(since) || entry.Timestamp.Equal(since) {
			logs = append(logs, entry)
		}
	}
	return logs
}

// GetLogsByLevel returns logs filtered by level
// Safe to call on nil receiver - returns nil if buffer is nil
func (lb *LogBuffer) GetLogsByLevel(level slog.Level) []LogEntry {
	if lb == nil {
		return nil
	}

	lb.mu.RLock()
	defer lb.mu.RUnlock()

	var logs []LogEntry
	for _, entry := range lb.logs {
		if entry.Level >= level {
			logs = append(logs, entry)
		}
	}
	return logs
}

// Clear clears all logs from the buffer
// Safe to call on nil receiver - no-op if buffer is nil
func (lb *LogBuffer) Clear() {
	if lb == nil {
		return
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.logs = lb.logs[:0]
}

// Count returns the number of logs in the buffer
// Safe to call on nil receiver - returns 0 if buffer is nil
func (lb *LogBuffer) Count() int {
	if lb == nil {
		return 0
	}

	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return len(lb.logs)
}

// StructType returns the struct type this buffer is for
// Safe to call on nil receiver - returns empty string if buffer is nil
func (lb *LogBuffer) StructType() string {
	if lb == nil {
		return ""
	}
	return lb.structType
}

// InstanceID returns the instance ID
// Safe to call on nil receiver - returns empty string if buffer is nil
func (lb *LogBuffer) InstanceID() string {
	if lb == nil {
		return ""
	}
	return lb.instanceID
}

// Enable enables logging to this buffer
// Safe to call on nil receiver - no-op if buffer is nil
func (lb *LogBuffer) Enable() {
	if lb == nil {
		return
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.enabled = true
}

// Disable disables logging to this buffer
// Safe to call on nil receiver - no-op if buffer is nil
func (lb *LogBuffer) Disable() {
	if lb == nil {
		return
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.enabled = false
}

// IsEnabled returns whether logging is enabled
// Safe to call on nil receiver - returns false if buffer is nil
func (lb *LogBuffer) IsEnabled() bool {
	if lb == nil {
		return false
	}

	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return lb.enabled
}

// ConsumeLogs returns all logs and clears the buffer atomically
// Safe to call on nil receiver - returns nil if buffer is nil
// This prevents duplicate logging in streaming scenarios
func (lb *LogBuffer) ConsumeLogs() []LogEntry {
	if lb == nil {
		return nil
	}

	lb.mu.Lock()
	defer lb.mu.Unlock()

	if len(lb.logs) == 0 {
		return nil
	}

	// Return a copy and clear the buffer
	logs := make([]LogEntry, len(lb.logs))
	copy(logs, lb.logs)
	lb.logs = lb.logs[:0]
	return logs
}

// makeKey creates a registry key from struct type and instance ID
func makeKey(structType, instanceID string) string {
	return structType + ":" + instanceID
}

// matchesStructType checks if a key matches a struct type (handles prefix matching safely)
func matchesStructType(key, structType string) bool {
	if structType == "" {
		return false
	}
	prefix := structType + ":"
	return len(key) > len(prefix) && key[:len(prefix)] == prefix
}

// LogRegistry is a global registry that tracks all log buffers
type LogRegistry struct {
	mu         sync.RWMutex
	buffers    map[string]*LogBuffer // key: structType:instanceID
	streamSubs []chan LogEntry       // Subscribers to the log stream
	streamMu   sync.RWMutex          // Protects streamSubs
	streaming  bool                  // Whether streaming is enabled
}

var (
	globalRegistry *LogRegistry
	registryOnce   sync.Once
)

// GetLogRegistry returns the global log registry (singleton)
func GetLogRegistry() *LogRegistry {
	registryOnce.Do(func() {
		globalRegistry = &LogRegistry{
			buffers:    make(map[string]*LogBuffer),
			streamSubs: make([]chan LogEntry, 0),
			streaming:  false,
		}
	})
	return globalRegistry
}

// Register registers a log buffer in the global registry
func (lr *LogRegistry) Register(buffer *LogBuffer) {
	if buffer == nil {
		return
	}
	lr.mu.Lock()
	defer lr.mu.Unlock()
	key := makeKey(buffer.structType, buffer.instanceID)
	lr.buffers[key] = buffer
}

// Unregister removes a log buffer from the registry
func (lr *LogRegistry) Unregister(structType, instanceID string) {
	lr.mu.Lock()
	defer lr.mu.Unlock()
	key := makeKey(structType, instanceID)
	delete(lr.buffers, key)
}

// GetLogsByStructType returns all logs from all instances of a specific struct type
func (lr *LogRegistry) GetLogsByStructType(structType string) []LogEntry {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	var allLogs []LogEntry
	for key, buffer := range lr.buffers {
		if matchesStructType(key, structType) {
			logs := buffer.GetLogs()
			allLogs = append(allLogs, logs...)
		}
	}
	return allLogs
}

// GetLogsByInstance returns logs from a specific instance
func (lr *LogRegistry) GetLogsByInstance(structType, instanceID string) []LogEntry {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	key := makeKey(structType, instanceID)
	if buffer, ok := lr.buffers[key]; ok {
		return buffer.GetLogs()
	}
	return nil
}

// GetAllLogs returns all logs from all registered buffers
func (lr *LogRegistry) GetAllLogs() []LogEntry {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	var allLogs []LogEntry
	for _, buffer := range lr.buffers {
		logs := buffer.GetLogs()
		allLogs = append(allLogs, logs...)
	}
	return allLogs
}

// GetLogsByStructTypeSince returns logs from a struct type since a specific time
func (lr *LogRegistry) GetLogsByStructTypeSince(structType string, since time.Time) []LogEntry {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	var allLogs []LogEntry
	for key, buffer := range lr.buffers {
		if matchesStructType(key, structType) {
			logs := buffer.GetLogsSince(since)
			allLogs = append(allLogs, logs...)
		}
	}
	return allLogs
}

// GetLogsByLevel returns all logs filtered by level
func (lr *LogRegistry) GetLogsByLevel(level slog.Level) []LogEntry {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	var allLogs []LogEntry
	for _, buffer := range lr.buffers {
		logs := buffer.GetLogsByLevel(level)
		allLogs = append(allLogs, logs...)
	}
	return allLogs
}

// ListBuffers returns information about all registered buffers
func (lr *LogRegistry) ListBuffers() []BufferInfo {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	var infos []BufferInfo
	for _, buffer := range lr.buffers {
		infos = append(infos, BufferInfo{
			StructType: buffer.structType,
			InstanceID: buffer.instanceID,
			Count:      buffer.Count(),
			Enabled:    buffer.IsEnabled(),
		})
	}
	return infos
}

// BufferInfo contains information about a log buffer
type BufferInfo struct {
	StructType string `json:"struct_type"`
	InstanceID string `json:"instance_id"`
	Count      int    `json:"count"`
	Enabled    bool   `json:"enabled"`
}

// ClearLogsByStructType clears logs from all instances of a struct type
func (lr *LogRegistry) ClearLogsByStructType(structType string) {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	for key, buffer := range lr.buffers {
		if matchesStructType(key, structType) {
			buffer.Clear()
		}
	}
}

// ClearAllLogs clears all logs from all buffers
func (lr *LogRegistry) ClearAllLogs() {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	for _, buffer := range lr.buffers {
		buffer.Clear()
	}
}

// EnableLoggingForStructType enables logging for all instances of a struct type
func (lr *LogRegistry) EnableLoggingForStructType(structType string) {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	for key, buffer := range lr.buffers {
		if matchesStructType(key, structType) {
			buffer.Enable()
		}
	}
}

// DisableLoggingForStructType disables logging for all instances of a struct type
func (lr *LogRegistry) DisableLoggingForStructType(structType string) {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	for key, buffer := range lr.buffers {
		if matchesStructType(key, structType) {
			buffer.Disable()
		}
	}
}

// ToJSON returns logs as JSON
func (lr *LogRegistry) ToJSON(structType string, instanceID string) ([]byte, error) {
	var logs []LogEntry
	if instanceID != "" {
		logs = lr.GetLogsByInstance(structType, instanceID)
	} else if structType != "" {
		logs = lr.GetLogsByStructType(structType)
	} else {
		logs = lr.GetAllLogs()
	}
	return json.Marshal(logs)
}

// ConsumeLogsByStructType consumes (gets and removes) all logs from all instances of a struct type
// Returns logs and removes them from buffers to prevent duplicate logging
func (lr *LogRegistry) ConsumeLogsByStructType(structType string) []LogEntry {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	var allLogs []LogEntry
	for key, buffer := range lr.buffers {
		if matchesStructType(key, structType) {
			logs := buffer.ConsumeLogs()
			allLogs = append(allLogs, logs...)
		}
	}
	return allLogs
}

// ConsumeLogsByInstance consumes (gets and removes) logs from a specific instance
func (lr *LogRegistry) ConsumeLogsByInstance(structType, instanceID string) []LogEntry {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	key := makeKey(structType, instanceID)
	if buffer, ok := lr.buffers[key]; ok {
		return buffer.ConsumeLogs()
	}
	return nil
}

// ConsumeAllLogs consumes (gets and removes) all logs from all registered buffers
func (lr *LogRegistry) ConsumeAllLogs() []LogEntry {
	lr.mu.Lock()
	defer lr.mu.Unlock()

	var allLogs []LogEntry
	for _, buffer := range lr.buffers {
		logs := buffer.ConsumeLogs()
		allLogs = append(allLogs, logs...)
	}
	return allLogs
}

// StartStreaming enables log streaming and returns a channel that receives logs as they are added
// The channel is buffered with the specified capacity (default 100 if <= 0)
// Call StopStreaming() to stop streaming and close the channel
func (lr *LogRegistry) StartStreaming(bufferSize int) <-chan LogEntry {
	lr.streamMu.Lock()
	defer lr.streamMu.Unlock()

	if bufferSize <= 0 {
		bufferSize = 100
	}

	ch := make(chan LogEntry, bufferSize)
	lr.streamSubs = append(lr.streamSubs, ch)
	lr.streaming = true

	return ch
}

// StopStreaming stops streaming and closes all subscriber channels
func (lr *LogRegistry) StopStreaming() {
	lr.streamMu.Lock()
	defer lr.streamMu.Unlock()

	for _, ch := range lr.streamSubs {
		close(ch)
	}
	lr.streamSubs = make([]chan LogEntry, 0)
	lr.streaming = false
}

// Unsubscribe removes a specific channel from streaming subscribers
// The channel will be closed automatically when unsubscribed
func (lr *LogRegistry) Unsubscribe(ch <-chan LogEntry) {
	lr.streamMu.Lock()
	defer lr.streamMu.Unlock()

	// Find and remove the channel
	for i, sub := range lr.streamSubs {
		// Compare channel addresses using type assertion
		if sub == ch {
			// Close the channel before removing
			close(sub)
			lr.streamSubs = append(lr.streamSubs[:i], lr.streamSubs[i+1:]...)
			break
		}
	}

	if len(lr.streamSubs) == 0 {
		lr.streaming = false
	}
}

// broadcastLog sends a log entry to all streaming subscribers (non-blocking)
func (lr *LogRegistry) broadcastLog(entry LogEntry) {
	lr.streamMu.RLock()
	defer lr.streamMu.RUnlock()

	if !lr.streaming || len(lr.streamSubs) == 0 {
		return
	}

	// Send to all subscribers, skip if channel is full (non-blocking)
	for _, ch := range lr.streamSubs {
		select {
		case ch <- entry:
		default:
			// Channel full, skip this subscriber
		}
	}
}

// LogRegistryConfig configures the log registry behavior
type LogRegistryConfig struct {
	Enabled        bool // Enable log registry globally
	MaxSize        int  // Maximum number of logs per buffer (default: 1000)
	WriteToConsole bool // If true, struct logs also go to console. If false (default), struct logs only go to buffer
}

var (
	defaultConfig = LogRegistryConfig{
		Enabled:        false, // Disabled by default
		MaxSize:        1000,
		WriteToConsole: false, // When registry enabled, struct logs only go to buffer by default
	}
	registryConfig   = defaultConfig
	registryConfigMu sync.RWMutex // Protects registryConfig
)

// SetLogRegistryConfig sets the global log registry configuration
func SetLogRegistryConfig(config LogRegistryConfig) {
	registryConfigMu.Lock()
	defer registryConfigMu.Unlock()

	registryConfig = config
	if config.MaxSize <= 0 {
		registryConfig.MaxSize = 1000
	}
}

// GetLogRegistryConfig returns the current log registry configuration
func GetLogRegistryConfig() LogRegistryConfig {
	registryConfigMu.RLock()
	defer registryConfigMu.RUnlock()
	return registryConfig
}

// BufferedLogger is a logger that wraps slog.Logger and automatically buffers logs
type BufferedLogger struct {
	*slog.Logger
	buffer     *LogBuffer
	structType string
	instanceID string
}

// NewBufferedLogger creates a new buffered logger
func NewBufferedLogger(structType, instanceID string, baseLogger *slog.Logger) *BufferedLogger {
	config := GetLogRegistryConfig()

	bl := &BufferedLogger{
		Logger:     baseLogger,
		structType: structType,
		instanceID: instanceID,
	}

	// Always wrap the handler to filter console output
	var buffer *LogBuffer
	if config.Enabled {
		// Create log buffer if registry is enabled
		buffer = NewLogBuffer(structType, instanceID, config.MaxSize, true)
		GetLogRegistry().Register(buffer)
		bl.buffer = buffer
	}

	// Wrap the handler - filters console output and optionally buffers
	handler := &bufferLoggerHandler{
		original: baseLogger.Handler(),
		buffer:   buffer,
	}
	bl.Logger = slog.New(handler)

	return bl
}

// GetLogBuffer returns the log buffer (if enabled)
func (bl *BufferedLogger) GetLogBuffer() *LogBuffer {
	return bl.buffer
}

// GetStructType returns the struct type this logger is for
func (bl *BufferedLogger) GetStructType() string {
	return bl.structType
}

// GetInstanceID returns the instance ID
func (bl *BufferedLogger) GetInstanceID() string {
	return bl.instanceID
}

// Unregister removes this logger's buffer from the registry
func (bl *BufferedLogger) Unregister() {
	if bl.buffer != nil {
		GetLogRegistry().Unregister(bl.structType, bl.instanceID)
	}
}

// bufferLoggerHandler is a slog.Handler that writes to both an original handler and a log buffer
type bufferLoggerHandler struct {
	original slog.Handler
	buffer   *LogBuffer
}

func (h *bufferLoggerHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.original.Enabled(ctx, level)
}

func (h *bufferLoggerHandler) Handle(ctx context.Context, record slog.Record) error {
	var err error

	// Get config safely
	config := GetLogRegistryConfig()

	// If buffer exists, write all levels to buffer
	if h.buffer != nil && h.buffer.IsEnabled() {
		fields := make(map[string]any)
		record.Attrs(func(a slog.Attr) bool {
			fields[a.Key] = a.Value.Any()
			return true
		})
		// Use Add() which will use global registry
		h.buffer.Add(record.Level, record.Message, fields)

		// If WriteToConsole is enabled, also write to console
		if config.WriteToConsole {
			err = h.original.Handle(ctx, record)
		}
	} else {
		// No buffer: only write ERROR and DEBUG to console
		// ERROR = slog.LevelError (8), DEBUG = slog.LevelDebug (-4)
		// INFO (0) and WARN (4) are filtered out
		if record.Level == slog.LevelError || record.Level == slog.LevelDebug {
			err = h.original.Handle(ctx, record)
		}
		// INFO and WARN are silently dropped (not written to console)
	}

	return err
}

func (h *bufferLoggerHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &bufferLoggerHandler{
		original: h.original.WithAttrs(attrs),
		buffer:   h.buffer,
	}
}

func (h *bufferLoggerHandler) WithGroup(name string) slog.Handler {
	return &bufferLoggerHandler{
		original: h.original.WithGroup(name),
		buffer:   h.buffer,
	}
}
