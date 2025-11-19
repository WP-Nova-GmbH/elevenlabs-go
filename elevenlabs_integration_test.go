//go:build integration

package elevenlabs_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/WP-Nova-GmbH/elevenlabs-go"
	"github.com/WP-Nova-GmbH/elevenlabs-go/pcm"

	"github.com/charmbracelet/log"
	"github.com/faiface/beep"
	"github.com/faiface/beep/speaker"
)

var (
	audioFilePCM16_24kHz = "testdata/audio_vali_PCM16_24kHz.wav"
)

// TestIntegrationSpeechToText tests the REST API SpeechToText endpoint
func TestIntegrationSTT(t *testing.T) {
	ctx := context.Background()

	apiKey := os.Getenv("ELEVENLABS_API_KEY")
	if apiKey == "" {
		t.Skip("skipping integration test: ELEVENLABS_API_KEY is not set")
	}

	// Convert test mp3 to PCM
	// audioFilePath := "testdata/common_voice_de_2.mp3"
	// audioFile, err := os.Open(audioFilePath)
	// if err != nil {
	// 	t.Fatalf("failed to open audio file: %v", err)
	// }
	// defer audioFile.Close()
	audioFile, err := os.Open(audioFilePCM16_24kHz)
	if err != nil {
		t.Fatalf("Failed to open audio file: %v", err)
	}
	defer audioFile.Close()

	// converter := elevenlabs.NewAudioConverter(16000)
	// pcmData, err := converter.ConvertReader(ctx, audioFile)
	// if err != nil {
	// 	t.Fatalf("failed to convert audio file: %v", err)
	// }

	log.Info("=== Starting WebSocket SpeechToText Test ===")
	log.Info("Test Configuration", "apiKey", apiKey != "")

	// Enable log registry to capture ConnHandler logs
	// This must be done BEFORE creating the ConnHandler
	elevenlabs.SetLogRegistryConfig(elevenlabs.LogRegistryConfig{
		Enabled:        true,  // Enable log registry globally
		MaxSize:        1000,  // Maximum logs per buffer
		WriteToConsole: false, // If false, logs ONLY go to buffer (not console)
		// If true, logs go to both buffer and console
	})

	client := elevenlabs.NewClient(ctx, apiKey, 30*time.Second)

	// Create Client with timeout
	wsCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	// conn, err := client.ConnectScribe(ctx,
	conn, err := client.ConnectScribe(wsCtx,
		elevenlabs.WithModelID("scribe_v2_realtime"),
		elevenlabs.WithLanguageCode("de"),
		elevenlabs.WithAudioFormat("pcm_24000"),
		elevenlabs.WithScribeCommitStrategy("vad"),
		elevenlabs.WithScribeEnableLogging(false),
	)
	if err != nil {
		t.Fatalf("failed to connect to Scribe: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(3)

	sessionReady := make(chan struct{})

	debugHanlder := func(ctx context.Context, event elevenlabs.ServerEvent) {
		defer wg.Done()
		eType := event.ServerEventType()

		log.Info("Received event", "type", event.ServerEventType())
		log.Info("Event details", "event", fmt.Sprintf("%+v", event))

		if eType == elevenlabs.ServerEventTypeSessionStarted {
			close(sessionReady) // trigger signal
		}

		if eType == elevenlabs.ServerEventTypeCommittedTranscript {
			defer conn.Close()
			return
		}
	}

	connHandler := elevenlabs.NewConnHandler(ctx, conn, debugHanlder)

	// Log registr
	registry := elevenlabs.GetLogRegistry()
	logStream := registry.StartStreaming(100) // Buffered channel with capacity 100

	go func() {
		defer wg.Done()
		log.Info("Starting log stream reader")
		for logEntry := range logStream {
			log.Info(logEntry.String())
		}
		log.Info("Log stream reader stopped")
		// Unsubscribe when done (channel will be closed by StopStreaming or when registry is stopped)
		registry.Unsubscribe(logStream)
	}()

	connHandler.Start()
	log.Info("Scribe connection established successfully")

	time.Sleep(100 * time.Millisecond)

	// Streaming Audio chunks with delay to simulate real-time
	go func() {
		defer wg.Done()
		inputAudioChunkEvent, err := elevenlabs.NewInputAudioChunkEvent(
			elevenlabs.WithSampleRate(24000),
			elevenlabs.WithCommit(false),
		)
		if err != nil {
			log.Error("Failed to create InputAudioChunkEvent", "error", err)
			return
		}

		buf := make([]byte, 1024)

		<-sessionReady // wait for session to be ready
		log.Info("Start sending audio")
		for {
			n, err := audioFile.Read(buf)
			if err == io.EOF {
				break
			}
			b64 := base64.StdEncoding.EncodeToString(buf[:n])
			inputAudioChunkEvent.SetAudioChunk(b64)
			if err := conn.SendEvent(ctx, inputAudioChunkEvent); err != nil {
				wg.Done()
				log.Errorf("Failed to send audio chunk: %v", err)
				return
			}
		}
		// Sending silence
		silenceDuration := 1000 * time.Millisecond

		// Calculate how many samples that is
		sampleRate := 24000
		numSamples := int(float64(sampleRate) * silenceDuration.Seconds())

		// Each sample is 16-bit (2 bytes)
		silence := make([]byte, numSamples*2) // automatically zeroed

		b64 := base64.StdEncoding.EncodeToString(silence)
		inputAudioChunkEvent.SetAudioChunk(b64)
		inputAudioChunkEvent.SetCommit(true)
		if err := conn.SendEvent(ctx, inputAudioChunkEvent); err != nil {
			wg.Done()
			log.Errorf("Failed to send audio chunk: %v", err)
			return
		}

		log.Info("Finished sending audio")
	}()

	wg.Wait()
	log.Info("== Test finished ==")
}

// TestIntegrationTextToSpeechWS tests the WebSocket API for Text-to-Speech streaming
func TestIntegrationTTSWS(t *testing.T) {
	// Check environment variable for debug logging
	enableDebug := os.Getenv("TEST_DEBUG") == "true" || os.Getenv("TEST_DEBUG") == "1"
	testTextToSpeechWS(t, enableDebug)
}

// testTextToSpeechWS is the internal test function that accepts a debug flag
func testTextToSpeechWS(t *testing.T, enableDebug bool) {
	// Enable debug logging with charmbracelet/log if requested
	if enableDebug {
		log.SetLevel(log.DebugLevel)
		log.SetReportTimestamp(true)
		log.SetReportCaller(true)
	}

	apiKey := os.Getenv("ELEVENLABS_API_KEY")
	voiceID := os.Getenv("VOICE_ID")
	if apiKey == "" || voiceID == "" {
		t.Skip("skipping integration test: ENV variables not set: ELEVENLABS_API_KEY,VOICE_ID")
	}

	log.Info("=== Starting WebSocket Test ===")
	log.Info("Test Configuration", "apiKey", apiKey != "", "voiceID", voiceID)

	// Create Client with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if enableDebug {
		log.Debug("Creating client", "timeout", "60s")
	}
	client := elevenlabs.NewClient(ctx, apiKey, 30*time.Second)
	if enableDebug {
		log.Debug("Client created successfully")
	}

	// Create ws connection
	if enableDebug {
		log.Debug("Starting WebSocket connection", "endpoint", fmt.Sprintf("text-to-speech/%s/stream-input", voiceID))
	}
	conn, err := client.ConnectTTS(ctx, voiceID,
		elevenlabs.ModelID("eleven_turbo_v2_5"),
		elevenlabs.LanguageCode("de"),
		elevenlabs.OutputFormat("pcm_24000"),
		elevenlabs.SyncAlignment(true),
		elevenlabs.AutoMode(false),
		elevenlabs.InactivityTimeout(120),
		elevenlabs.EnableLogging(false),
	)

	if err != nil {
		log.Error("Failed to connect TTS WebSocket", "error", err)
		t.Fatal(err)
	}
	if err != nil {
		log.Error("Failed to connect WebSocket", "error", err)
		t.Fatal(err)
	}
	defer func() {
		if enableDebug {
			log.Debug("Closing WebSocket connection")
		}
		if err := conn.Close(); err != nil {
			if enableDebug {
				log.Debug("Error closing connection", "error", err)
			}
		}
	}()

	if enableDebug {
		log.Debug("WebSocket connection established successfully")
	}

	// Check response
	if resp := conn.Response(); resp != nil {
		if enableDebug {
			log.Debug("WebSocket response received", "statusCode", resp.StatusCode, "status", resp.Status)
			log.Debug("Response headers", "headers", resp.Header)
		}
	} else {
		if enableDebug {
			log.Debug("No response object available")
		}
	}

	// Init speaker with proper error handling
	if enableDebug {
		log.Debug("Initializing audio speaker")
	}
	if err := speaker.Init(24000, 24000/10); err != nil {
		log.Error("Failed to initialize speaker", "error", err)
		t.Fatal(err)
	}

	// Use a sync mechanism to ensure audio is properly closed
	audioClosed := make(chan struct{})
	playDone := make(chan struct{})
	defer func() {
		if enableDebug {
			log.Debug("Closing audio speaker")
		}
		close(audioClosed)
		// Wait for audio playback goroutine to finish
		select {
		case <-playDone:
			if enableDebug {
				log.Debug("Audio playback goroutine finished")
			}
		case <-time.After(500 * time.Millisecond):
			if enableDebug {
				log.Debug("Timeout waiting for audio playback goroutine")
			}
		}
		// Wait a bit more for any ongoing audio operations to complete
		time.Sleep(100 * time.Millisecond)
		speaker.Close()
		if enableDebug {
			log.Debug("Audio speaker closed")
		}
	}()

	streamers := make(chan *pcm.PCMStream, 100)
	datas := make(chan []byte, 100)
	audioReceived := 0
	finalReceived := false

	// Create handlers with debug logging
	responseAudioDeltaHandler := func(ctx context.Context, event elevenlabs.ServerEvent) {
		eType := event.ServerEventType()
		if enableDebug {
			log.Debug("Handler called", "eventType", eType)
		}

		if eType == elevenlabs.ServerEventTypeAudio {
			audioReceived++
			if enableDebug {
				log.Debug("Received audio chunk", "chunkNumber", audioReceived)
			}

			msg, ok := event.(*elevenlabs.AudioOutput)
			if !ok {
				log.Error("Failed to cast event to AudioOutput", "eventType", eType)
				t.Fatal("Failed to cast event to AudioOutput")
			}

			if enableDebug {
				log.Debug("Audio chunk details",
					"audioLength", len(msg.Audio),
					"hasNormalizedAlignment", msg.NormalizedAlignment != nil,
					"hasAlignment", msg.Alignment != nil,
				)
			}

			data, err := base64.StdEncoding.DecodeString(msg.Audio)
			if err != nil {
				log.Error("Failed to decode audio", "error", err)
				t.Fatal(err)
			}

			if enableDebug {
				log.Debug("Audio decoded successfully", "decodedLength", len(data))
			}
			datas <- data
		} else {
			if enableDebug {
				log.Debug("Received non-audio event", "eventType", eType)
			}
		}
	}

	responseAudioFinalHandler := func(ctx context.Context, event elevenlabs.ServerEvent) {
		eType := event.ServerEventType()
		if enableDebug {
			log.Debug("Final handler called", "eventType", eType)
		}

		if eType == elevenlabs.ServerEventTypeFinal {
			finalReceived = true
			if enableDebug {
				log.Debug("Final event received", "totalAudioChunks", audioReceived)
			}

			msg, ok := event.(*elevenlabs.FinalOutput)
			if ok && enableDebug {
				log.Debug("Final output details", "isFinal", msg.IsFinal)
			}

			// Close the audio channel and create streamer
			if enableDebug {
				log.Debug("Final audio received. Closing data channel.")
			}
			fulldata := []byte{}
			close(datas)
			for data := range datas {
				fulldata = append(fulldata, data...)
			}

			streamer := pcm.NewPCMStream(
				fulldata,
				beep.Format{
					SampleRate:  beep.SampleRate(24000),
					NumChannels: 1,
					Precision:   2, // 16-bit PCM
				},
			)
			datas = make(chan []byte, 100)
			streamers <- streamer
		}
	}

	// Start connection handler
	if enableDebug {
		log.Debug("Starting connection handler")
	}
	connHandler := elevenlabs.NewConnHandler(ctx, conn, responseAudioDeltaHandler, responseAudioFinalHandler)
	connHandler.Start()
	if enableDebug {
		log.Debug("Connection handler started")
	}

	// Wait a bit for the connection handler to be ready before sending messages
	// This helps avoid race conditions where the connection might close before we send
	time.Sleep(100 * time.Millisecond)

	// Check if connection is still open before sending
	if conn.IsClosed() {
		log.Error("Connection is closed before sending initialization")
		t.Fatal("Connection is closed")
	}

	// Play received sound
	go func() {
		defer close(playDone)
		for {
			select {
			case <-ctx.Done():
				if enableDebug {
					log.Debug("Audio playback goroutine: context done")
				}
				return
			case <-audioClosed:
				if enableDebug {
					log.Debug("Audio playback goroutine: audio closed")
				}
				return
			case streamer := <-streamers:
				if streamer == nil {
					return
				}
				if enableDebug {
					log.Debug("Playing audio stream")
				}
				done := make(chan bool, 1)
				speaker.Play(beep.Seq(streamer, beep.Callback(func() {
					done <- true
				})))
				<-done // wait for done
				if enableDebug {
					log.Debug("Audio stream playback completed")
				}
			}
		}
	}()

	// Send initialization event
	initEvent := elevenlabs.NewInitializeConnectionEvent(
		elevenlabs.WithVoiceSettings(
			&elevenlabs.VoiceSettings{
				Stability:       0.7,
				SimilarityBoost: 0.6,
			},
		),
	)

	if err := conn.SendEvent(ctx, initEvent); err != nil {
		log.Error("Failed to send initialization event", "error", err)
		t.Fatal(err)
	}
	if enableDebug {
		log.Debug("Initialization event sent successfully")
	}

	// Simulate llm text stream with debug logging
	go func() {
		defer func() {
			if enableDebug {
				log.Debug("Text streaming goroutine finished")
			}
		}()

		llmText := "Hallo, dies ist ein Test der Eleven Labs WebSocket Schnittstelle. Ich hoffe, dass alles gut funktioniert."
		if enableDebug {
			log.Debug("Starting text streaming", "textLength", len(llmText), "text", llmText)
		}

		// Create text event with streaming mode
		textEvent := elevenlabs.NewSendTextEvent(elevenlabs.WithStreamingMode(true))
		if enableDebug {
			log.Debug("Created text event with streaming mode")
		}

		// Send text chunk by chunk
		// Split text into words for realistic LLM-like streaming
		words := strings.Fields(llmText)
		if enableDebug {
			log.Debug("Split text into words", "wordCount", len(words))
		}

		log.Info("Streaming text chunks", "wordCount", len(words))
		for i, word := range words {
			// Check if connection is still open before sending
			if conn.IsClosed() {
				log.Error("Connection closed during text streaming", "wordIndex", i)
				return
			}

			// Add space before word (except for first word)
			chunk := word
			if i > 0 {
				chunk = " " + word
			}

			textEvent.SetTextChunk(chunk)

			if enableDebug {
				log.Debug("Sending text chunk", "chunk", chunk, "index", i)
			}
			err := conn.SendEvent(ctx, textEvent)
			if err != nil {
				log.Error("Failed to send text chunk", "error", err, "chunk", chunk)
				// Don't fail the test, just log the error
				return
			}
			if enableDebug {
				log.Debug("Text chunk sent successfully", "chunk", chunk)
			}

			// Simulate realistic LLM API delay
			delay := 25 + (i%3)*25
			if enableDebug {
				log.Debug("Waiting before next chunk", "delay", delay, "ms")
			}
			time.Sleep(time.Duration(delay) * time.Millisecond)
		}

		if enableDebug {
			log.Debug("Finished streaming all text chunks", "totalChunks", len(words))
		}

		// Send full text
		log.Info("Sending full text", "textLength", len(llmText))
		textEvent.SetTextChunk(llmText)

		if enableDebug {
			log.Debug("Sending text event")
		}
		err := conn.SendEvent(ctx, textEvent)
		if err != nil {
			log.Error("Failed to send text event", "error", err)
			// Don't fail the test, just log the error
			return
		}
		if enableDebug {
			log.Debug("Text event sent successfully")
		}

		// Wait for last audio to finish
		if enableDebug {
			log.Debug("Waiting for audio to finish", "delay", "500ms")
		}
		time.Sleep(500 * time.Millisecond)

		// Check if connection is still open before sending close
		if !conn.IsClosed() {
			if enableDebug {
				log.Debug("Sending close connection event")
			}
			closeEvent := elevenlabs.NewCloseConnectionEvent()
			err := conn.SendEvent(ctx, closeEvent)
			if err != nil {
				log.Error("Failed to send close event", "error", err)
			} else if enableDebug {
				log.Debug("Close event sent successfully")
			}
		} else {
			if enableDebug {
				log.Debug("Connection already closed, skipping close event")
			}
		}
	}()

	// Wait for completion or timeout
	if enableDebug {
		log.Debug("Waiting for test completion...")
	}
	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-timeout:
			if enableDebug {
				log.Debug("Test timeout reached")
			}
			log.Info("Test Summary",
				"audioChunksReceived", audioReceived,
				"finalReceived", finalReceived,
				"audioChunksInChannel", len(datas),
			)
			return
		case <-ticker.C:
			if enableDebug {
				log.Debug("Status update",
					"audioChunksReceived", audioReceived,
					"finalReceived", finalReceived,
					"audioChunksInChannel", len(datas),
				)
			}
		case <-ctx.Done():
			if enableDebug {
				log.Debug("Context cancelled")
			}
			log.Info("Final Summary",
				"audioChunksReceived", audioReceived,
				"finalReceived", finalReceived,
				"audioChunksInChannel", len(datas),
			)
			return
		}
	}
}
