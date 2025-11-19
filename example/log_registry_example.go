package elevenlabs

// Example usage of the log registry system:
//
// 1. Configure the log registry:
//
//    // Option A: Registry disabled (default)
//    // Struct logs go to console, but only ERROR and DEBUG levels
//    // INFO and WARN are filtered out
//
//    // Option B: Registry enabled
//    elevenlabs.SetLogRegistryConfig(elevenlabs.LogRegistryConfig{
//        Enabled:        true,
//        MaxSize:        1000, // Maximum logs per buffer
//        WriteToConsole: false, // If false, struct logs ONLY go to buffer (not console)
//                                // If true, struct logs go to both buffer and console
//    })
//
// 2. Create connections and handlers as usual - they will automatically
//    use BufferedLogger internally, which handles log buffering automatically.
//    You just use the logger normally - no need to care about buffers!
//
//    conn, err := client.ConnectWebSocket(ctx, endpoint, ...)
//
//    // Behavior when registry is DISABLED:
//    conn.logger.Info("Info message")   // NOT shown in console (filtered)
//    conn.logger.Warn("Warn message")   // NOT shown in console (filtered)
//    conn.logger.Error("Error message") // Shown in console (ERROR level)
//    conn.logger.Debug("Debug message") // Shown in console (DEBUG level)
//
//    // Behavior when registry is ENABLED:
//    conn.logger.Info("Info message")   // Goes to buffer (all levels logged)
//    conn.logger.Warn("Warn message")   // Goes to buffer (all levels logged)
//    conn.logger.Error("Error message") // Goes to buffer (all levels logged)
//    conn.logger.Debug("Debug message") // Goes to buffer (all levels logged)
//    // Console output depends on WriteToConsole setting
//
// 3. Retrieve logs:
//    registry := elevenlabs.GetLogRegistry()
//
//    // Get all logs from all Conn instances
//    logs := registry.GetLogsByStructType("Conn")
//
//    // Get logs from a specific instance
//    conn := // ... your connection
//    if buffer := conn.GetLogBuffer(); buffer != nil {
//        logs := buffer.GetLogs()
//    }
//
//    // Or access via the logger
//    if conn.logger != nil {
//        buffer := conn.logger.GetLogBuffer()
//        if buffer != nil {
//            logs := buffer.GetLogs()
//        }
//    }
//
//    // Get all logs from all structs
//    allLogs := registry.GetAllLogs()
//
//    // Get logs as JSON (for API/CLI)
//    jsonData, err := registry.ToJSON("Conn", "") // All Conn instances
//    jsonData, err := registry.ToJSON("Conn", "conn-123") // Specific instance
//    jsonData, err := registry.ToJSON("", "") // All logs
//
// 4. List all registered buffers:
//    buffers := registry.ListBuffers()
//    for _, info := range buffers {
//        fmt.Printf("Struct: %s, Instance: %s, Logs: %d, Enabled: %v\n",
//            info.StructType, info.InstanceID, info.Count, info.Enabled)
//    }
//
// 5. Clear logs:
//    registry.ClearLogsByStructType("Conn") // Clear all Conn logs
//    registry.ClearAllLogs() // Clear all logs
//
// 6. Enable/disable logging for specific struct types:
//    registry.EnableLoggingForStructType("Conn")
//    registry.DisableLoggingForStructType("ConnHandler")
//
// Note: The logger field in Conn and ConnHandler is now *BufferedLogger,
// which embeds *slog.Logger, so all standard slog methods work normally.
// The buffering happens automatically in the background - you don't need
// to manage it manually!
