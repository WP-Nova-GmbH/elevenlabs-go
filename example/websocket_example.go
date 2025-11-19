package elevenlabs

import (
	"context"
	"fmt"
	"time"
)

// ExampleConnectWebSocketTextToSpeech demonstrates how to create a TextToSpeech WebSocket connection
// using the typed API with base options (model_id, language_code, output_format) and TTS-specific options.
func ExampleConnectWebSocketTextToSpeech() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Create a client
	client := NewClient(ctx, "your-api-key", 30*time.Second)
	voiceID := "your-voice-id"

	// Create a TextToSpeech WebSocket connection
	// Base options (shared): WithModelID, WithLanguageCode, WithOutputFormat
	// TTS-specific options: WithSyncAlignment, WithAutoMode, WithInactivityTimeout, etc.
	conn, err := client.ConnectWebSocket(
		ctx,
		WSConnectionTextToSpeech,
		voiceID,
		// Base options (work for both TTS and Scribe)
		WithModelID("eleven_turbo_v2_5"), // model_id
		WithLanguageCode("en"),           // language_code
		WithOutputFormat("pcm_24000"),    // output_format (audio format)
		// TTS-specific options
		WithSyncAlignment(true),            // Enable timing data with audio chunks
		WithAutoMode(false),                // Disable auto mode
		WithInactivityTimeout(120),         // Set inactivity timeout to 120 seconds
		WithEnableLogging(false),           // Disable logging
		WithEnableSSMLParsing(false),       // Disable SSML parsing
		WithApplyTextNormalization("auto"), // Auto text normalization
		WithSeed(12345),                    // Set seed for deterministic sampling
	)
	if err != nil {
		fmt.Printf("Failed to connect: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Println("TextToSpeech WebSocket connection established successfully!")
	// Use conn to send/receive messages...
}

// ExampleConnectWebSocketScribe demonstrates how to create a Scribe WebSocket connection
// using the typed API with base options (model_id, language_code, output_format) and Scribe-specific options.
func ExampleConnectWebSocketScribe() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Create a client
	client := NewClient(ctx, "your-api-key", 30*time.Second)

	// Create a Scribe WebSocket connection
	// Base options (shared): WithModelID, WithLanguageCode, WithOutputFormat
	// Scribe-specific options: WithScribeCommitStrategy, WithScribeVadThreshold, etc.
	conn, err := client.ConnectWebSocket(
		ctx,
		WSConnectionScribe,
		"", // voiceID not needed for Scribe
		// Base options (work for both TTS and Scribe)
		WithModelID("scribe_v1"),      // model_id
		WithLanguageCode("en"),        // language_code
		WithOutputFormat("pcm_16000"), // output_format (input audio format for Scribe)
		// Scribe-specific options
		WithScribeCommitStrategy("vad"),        // Use VAD (Voice Activity Detection) for auto-commit
		WithScribeVadThreshold(0.5),            // VAD sensitivity (0.1 to 0.9)
		WithScribeVadSilenceThresholdSecs(2.0), // 2 seconds of silence before commit
		WithScribeMinSpeechDurationMS(100),     // Minimum 100ms speech duration
		WithScribeMaxSpeechDurationMS(5000),    // Maximum 5 seconds speech duration
		WithScribeInactivityTimeout(180),       // 180 seconds inactivity timeout
		WithScribeEnableLogging(false),         // Disable logging
	)
	if err != nil {
		fmt.Printf("Failed to connect: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Println("Scribe WebSocket connection established successfully!")
	// Use conn to send/receive messages...
}

// ExampleConnectWebSocketMinimal demonstrates minimal usage with just base options.
func ExampleConnectWebSocketMinimal() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client := NewClient(ctx, "your-api-key", 30*time.Second)
	voiceID := "your-voice-id"

	// TextToSpeech with minimal options (only base options)
	conn, err := client.ConnectWebSocket(
		ctx,
		WSConnectionTextToSpeech,
		voiceID,
		WithModelID("eleven_turbo_v2_5"),
		WithOutputFormat("pcm_24000"),
	)
	if err != nil {
		fmt.Printf("Failed to connect: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Println("Minimal TextToSpeech connection established!")
}

// ExampleConnectWebSocketScribeMinimal demonstrates minimal Scribe usage.
func ExampleConnectWebSocketScribeMinimal() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client := NewClient(ctx, "your-api-key", 30*time.Second)

	// Scribe with minimal options (only base options)
	conn, err := client.ConnectWebSocket(
		ctx,
		WSConnectionScribe,
		"",
		WithModelID("scribe_v1"),
		WithScribeCommitStrategy("manual"), // Only Scribe-specific option needed
	)
	if err != nil {
		fmt.Printf("Failed to connect: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Println("Minimal Scribe connection established!")
}
