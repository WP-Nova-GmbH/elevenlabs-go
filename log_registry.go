package elevenlabs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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
func (lb *LogBuffer) Add(level slog.Level, message string, fields map[string]any) {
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
}

// GetLogs returns all logs in the buffer
func (lb *LogBuffer) GetLogs() []LogEntry {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	// Return a copy to prevent external modification
	logs := make([]LogEntry, len(lb.logs))
	copy(logs, lb.logs)
	return logs
}

// GetLogsSince returns logs since a specific time
func (lb *LogBuffer) GetLogsSince(since time.Time) []LogEntry {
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
func (lb *LogBuffer) GetLogsByLevel(level slog.Level) []LogEntry {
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
func (lb *LogBuffer) Clear() {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.logs = lb.logs[:0]
}

// Count returns the number of logs in the buffer
func (lb *LogBuffer) Count() int {
	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return len(lb.logs)
}

// StructType returns the struct type this buffer is for
func (lb *LogBuffer) StructType() string {
	return lb.structType
}

// InstanceID returns the instance ID
func (lb *LogBuffer) InstanceID() string {
	return lb.instanceID
}

// Enable enables logging to this buffer
func (lb *LogBuffer) Enable() {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.enabled = true
}

// Disable disables logging to this buffer
func (lb *LogBuffer) Disable() {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.enabled = false
}

// IsEnabled returns whether logging is enabled
func (lb *LogBuffer) IsEnabled() bool {
	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return lb.enabled
}

// LogRegistry is a global registry that tracks all log buffers
type LogRegistry struct {
	mu      sync.RWMutex
	buffers map[string]*LogBuffer // key: structType:instanceID
}

var (
	globalRegistry *LogRegistry
	registryOnce   sync.Once
)

// GetLogRegistry returns the global log registry (singleton)
func GetLogRegistry() *LogRegistry {
	registryOnce.Do(func() {
		globalRegistry = &LogRegistry{
			buffers: make(map[string]*LogBuffer),
		}
	})
	return globalRegistry
}

// Register registers a log buffer in the global registry
func (lr *LogRegistry) Register(buffer *LogBuffer) {
	lr.mu.Lock()
	defer lr.mu.Unlock()
	key := fmt.Sprintf("%s:%s", buffer.structType, buffer.instanceID)
	lr.buffers[key] = buffer
}

// Unregister removes a log buffer from the registry
func (lr *LogRegistry) Unregister(structType, instanceID string) {
	lr.mu.Lock()
	defer lr.mu.Unlock()
	key := fmt.Sprintf("%s:%s", structType, instanceID)
	delete(lr.buffers, key)
}

// GetLogsByStructType returns all logs from all instances of a specific struct type
func (lr *LogRegistry) GetLogsByStructType(structType string) []LogEntry {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	var allLogs []LogEntry
	for key, buffer := range lr.buffers {
		if len(key) > len(structType) && key[:len(structType)] == structType {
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

	key := fmt.Sprintf("%s:%s", structType, instanceID)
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
		if len(key) > len(structType) && key[:len(structType)] == structType {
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
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	for key, buffer := range lr.buffers {
		if len(key) > len(structType) && key[:len(structType)] == structType {
			buffer.Clear()
		}
	}
}

// ClearAllLogs clears all logs from all buffers
func (lr *LogRegistry) ClearAllLogs() {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	for _, buffer := range lr.buffers {
		buffer.Clear()
	}
}

// EnableLoggingForStructType enables logging for all instances of a struct type
func (lr *LogRegistry) EnableLoggingForStructType(structType string) {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	for key, buffer := range lr.buffers {
		if len(key) > len(structType) && key[:len(structType)] == structType {
			buffer.Enable()
		}
	}
}

// DisableLoggingForStructType disables logging for all instances of a struct type
func (lr *LogRegistry) DisableLoggingForStructType(structType string) {
	lr.mu.RLock()
	defer lr.mu.RUnlock()

	for key, buffer := range lr.buffers {
		if len(key) > len(structType) && key[:len(structType)] == structType {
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

// LogRegistryConfig configures the log registry behavior
type LogRegistryConfig struct {
	Enabled        bool // Enable log registry globally
	MaxSize        int  // Maximum number of logs per buffer (default: 1000)
	WriteToConsole bool // If true, struct logs also go to console. If false (default), struct logs only go to buffer
}

var defaultConfig = LogRegistryConfig{
	Enabled:        false, // Disabled by default
	MaxSize:        1000,
	WriteToConsole: false, // When registry enabled, struct logs only go to buffer by default
}

var registryConfig = defaultConfig

// SetLogRegistryConfig sets the global log registry configuration
func SetLogRegistryConfig(config LogRegistryConfig) {
	registryConfig = config
	if config.MaxSize <= 0 {
		registryConfig.MaxSize = 1000
	}
}

// GetLogRegistryConfig returns the current log registry configuration
func GetLogRegistryConfig() LogRegistryConfig {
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
	bl := &BufferedLogger{
		Logger:     baseLogger,
		structType: structType,
		instanceID: instanceID,
	}

	// Always wrap the handler to filter console output
	var buffer *LogBuffer
	if registryConfig.Enabled {
		// Create log buffer if registry is enabled
		buffer = NewLogBuffer(structType, instanceID, registryConfig.MaxSize, true)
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

	// If buffer exists, write all levels to buffer
	if h.buffer != nil && h.buffer.IsEnabled() {
		fields := make(map[string]any)
		record.Attrs(func(a slog.Attr) bool {
			fields[a.Key] = a.Value.Any()
			return true
		})
		h.buffer.Add(record.Level, record.Message, fields)

		// If WriteToConsole is enabled, also write to console
		if registryConfig.WriteToConsole {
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
