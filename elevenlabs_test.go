package elevenlabs_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/WP-Nova-GmbH/elevenlabs-go"
	"github.com/WP-Nova-GmbH/elevenlabs-go/pcm"

	"github.com/charmbracelet/log"
	"github.com/faiface/beep"
	"github.com/faiface/beep/speaker"
)

const (
	mockAPIKey       = "MockAPIKey"
	mockTimeout      = 60 * time.Second
	contentTypeJSON  = "application/json"
	contentMultipart = "multipart/form-data"
)

type testServerConfig struct {
	keyOptional         bool
	expectedMethod      string
	expectedContentType string
	expectedAccept      string
	expectedQueryStr    string
	statusCode          int
	responseBody        []byte
	responseDelay       time.Duration
}

func testServer(t *testing.T, config testServerConfig) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !config.keyOptional {
			gotAPIKey := r.Header.Get("xi-api-key")
			if gotAPIKey != mockAPIKey {
				t.Errorf("Server: expected API Key %q, got %q", mockAPIKey, gotAPIKey)
			}
		}

		if r.Method != config.expectedMethod {
			t.Errorf("Server: expected HTTP Method to be %q, got %q", config.expectedMethod, r.Method)
		}

		if config.expectedContentType != "" {
			if !strings.Contains(r.Header.Get("Content-Type"), config.expectedContentType) {
				t.Errorf("Server: expected Content-Type %q to contain %q", r.Header.Get("Content-Type"), config.expectedContentType)
			}
		}

		if config.expectedAccept != "" {
			if r.Header.Get("Accept") != config.expectedAccept {
				t.Errorf("Server: expected Accept header %q, got %q", config.expectedAccept, r.Header.Get("Accept"))
			}
		}

		if config.expectedQueryStr != "" {
			gotQueryStr := r.URL.RawQuery
			if gotQueryStr != config.expectedQueryStr {
				t.Errorf("Server: expected query string %q, got %q", config.expectedQueryStr, gotQueryStr)
			}
		}

		if config.responseDelay > 0 {
			time.Sleep(config.responseDelay)
		}

		w.WriteHeader(config.statusCode)
		w.Write(config.responseBody)
	}))
}

func TestDefaultClientSetup(t *testing.T) {
	baseURL := "http://localhost:1234/"
	defaultClient := elevenlabs.MockDefaultClient(baseURL)
	elevenlabs.SetAPIKey(mockAPIKey)
	elevenlabs.SetTimeout(mockTimeout)
	expected := elevenlabs.NewMockClient(context.Background(), baseURL, mockAPIKey, mockTimeout)
	if !reflect.DeepEqual(expected, defaultClient) {
		t.Errorf("Default client set up is incorrect %+v", defaultClient)
	}
}

func TestRequestTimeout(t *testing.T) {
	t.Parallel()
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodPost,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseDelay:       500 * time.Millisecond,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, 100*time.Millisecond)
	_, err := client.TextToSpeech("TestVoiceID", elevenlabs.TextToSpeechRequest{})
	if err == nil {
		t.Fatalf("Expected context deadline exceeded error returned, got nil")
	}
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Expected context deadline exceeded error returned, got err")
	}
}
func TestAPIErrorOnBadRequestAndUnauthorized(t *testing.T) {
	for _, code := range [2]int{http.StatusBadRequest, http.StatusUnauthorized} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			server := testServer(t, testServerConfig{
				expectedMethod:      http.MethodGet,
				expectedContentType: contentTypeJSON,
				expectedAccept:      "*/*",
				statusCode:          code,
				responseBody:        testRespBodies["TestAPIErrorOnBadRequestAndUnauthorized"],
			})
			defer server.Close()
			client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
			_, err := client.GetModels()
			if err == nil {
				t.Errorf("Expected error of type %T with status code %d, got nil", &elevenlabs.APIError{}, code)
				return
			}
			if _, ok := err.(*elevenlabs.APIError); !ok {
				t.Errorf("Expected error of type %T with status code %d, got %T: %q", &elevenlabs.APIError{}, code, err, err)
			}
		})
	}
}

func TestValidationErrorOnUnprocessableEntity(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodPost,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusUnprocessableEntity,
		responseBody:        testRespBodies["TestValidationErrorOnUnprocessableEntity"],
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	_, err := client.TextToSpeech("TestVoiceID", elevenlabs.TextToSpeechRequest{})
	if err == nil {
		t.Errorf("Expected error of type %T, got nil", &elevenlabs.ValidationError{})
		return
	}
	if _, ok := err.(*elevenlabs.ValidationError); !ok {
		t.Errorf("Expected error of type %T, got %T: %q", &elevenlabs.ValidationError{}, err, err)
	}
}

func TestErrorMethods(t *testing.T) {
	testCases := []struct {
		name      string
		err       error
		expSubStr string
	}{
		{
			name: "API Error",
			err: &elevenlabs.APIError{
				Detail: elevenlabs.APIErrorDetail{
					Message: "message",
				},
			},
			expSubStr: "api error - message",
		},
		{
			name:      "Validation Error - No Details",
			err:       &elevenlabs.ValidationError{},
			expSubStr: "validation error",
		},
		{
			name: "Validation Error - With Details",
			err: &elevenlabs.ValidationError{
				Detail: &[]elevenlabs.ValidationErrorDetailItem{
					{
						Msg: "message",
					},
				},
			},
			expSubStr: "validation error - message",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			str := tc.err.Error()
			if !strings.Contains(str, tc.expSubStr) {
				t.Errorf("Expected error string %q to contain %q", str, tc.expSubStr)
			}
		})
	}
}

func TestErrorOnUnexpectedStatusCode(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodPost,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusInternalServerError,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	_, err := client.TextToSpeech("TestVoiceID", elevenlabs.TextToSpeechRequest{})
	if err == nil {
		t.Error("Expected error, got nil")
		return
	}
	want := "unexpected HTTP status"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("Expected error to contain %q, got %q", want, err)
	}
}

func TestTextToSpeech(t *testing.T) {
	testCases := []struct {
		name               string
		excludeAPIKey      bool
		queries            []elevenlabs.QueryFunc
		expQueryString     string
		testRequestBody    any
		expResponseBody    []byte
		expectedRespStatus int
	}{
		{
			name:          "No API key and no queries",
			excludeAPIKey: true,
			testRequestBody: elevenlabs.TextToSpeechRequest{
				ModelID: "model1",
				Text:    "Test text",
			},
			expResponseBody:    testRespBodies["TestTextToSpeech"],
			expectedRespStatus: http.StatusOK,
		},
		{
			name:           "With API key and latency optimizations query",
			excludeAPIKey:  false,
			queries:        []elevenlabs.QueryFunc{elevenlabs.LatencyOptimizations(2)},
			expQueryString: "optimize_streaming_latency=2",
			testRequestBody: elevenlabs.TextToSpeechRequest{
				ModelID: "model1",
				Text:    "Test text",
			},
			expResponseBody:    testRespBodies["TestTextToSpeech"],
			expectedRespStatus: http.StatusOK,
		},
		{
			name:           "With API key and output format query",
			excludeAPIKey:  false,
			queries:        []elevenlabs.QueryFunc{elevenlabs.OutputFormat("ulaw_8000")},
			expQueryString: "output_format=ulaw_8000",
			testRequestBody: elevenlabs.TextToSpeechRequest{
				ModelID: "model1",
				Text:    "Test text",
			},
			expResponseBody:    testRespBodies["TestTextToSpeech"],
			expectedRespStatus: http.StatusOK,
		},
		{
			name:           "With API key and latency optimizations and output format queries",
			excludeAPIKey:  false,
			queries:        []elevenlabs.QueryFunc{elevenlabs.LatencyOptimizations(3), elevenlabs.OutputFormat("mp3_44100_32")},
			expQueryString: "optimize_streaming_latency=3&output_format=mp3_44100_32",
			testRequestBody: elevenlabs.TextToSpeechRequest{
				ModelID: "model1",
				Text:    "Test text",
			},
			expResponseBody:    testRespBodies["TestTextToSpeech"],
			expectedRespStatus: http.StatusOK,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			requestAPIKey := mockAPIKey
			if tc.excludeAPIKey {
				requestAPIKey = ""
			}
			server := testServer(t, testServerConfig{
				keyOptional:         tc.excludeAPIKey,
				expectedMethod:      http.MethodPost,
				expectedContentType: contentTypeJSON,
				expectedQueryStr:    tc.expQueryString,
				statusCode:          tc.expectedRespStatus,
				responseBody:        tc.expResponseBody,
			})
			defer server.Close()

			client := elevenlabs.NewMockClient(context.Background(), server.URL, requestAPIKey, mockTimeout)
			respBody, err := client.TextToSpeech("voiceID", tc.testRequestBody.(elevenlabs.TextToSpeechRequest), tc.queries...)

			if err != nil {
				t.Errorf("Expected no errors, got error: %q", err)
			}

			if string(respBody) != string(tc.expResponseBody) {
				t.Errorf("Expected response %q, got %q", string(tc.expResponseBody), string(respBody))
			}
		})
	}
}

func TestTextToSpeechStream(t *testing.T) {
	testCases := []struct {
		name               string
		excludeAPIKey      bool
		queries            []elevenlabs.QueryFunc
		expQueryString     string
		testRequestBody    any
		expResponseBody    []byte
		expectedRespStatus int
	}{
		{
			name:          "No API key and no queries",
			excludeAPIKey: true,
			testRequestBody: elevenlabs.TextToSpeechRequest{
				ModelID: "model1",
				Text:    "Test text",
			},
			expResponseBody:    testRespBodies["TestTextToSpeechStream"],
			expectedRespStatus: http.StatusOK,
		},
		{
			name:          "With API key and no queries",
			excludeAPIKey: false,
			testRequestBody: elevenlabs.TextToSpeechRequest{
				ModelID: "model1",
				Text:    "Test text",
			},
			expResponseBody:    testRespBodies["TestTextToSpeechStream"],
			expectedRespStatus: http.StatusOK,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			requestAPIKey := mockAPIKey
			if tc.excludeAPIKey {
				requestAPIKey = ""
			}
			server := testServer(t, testServerConfig{
				keyOptional:         tc.excludeAPIKey,
				expectedMethod:      http.MethodPost,
				expectedContentType: contentTypeJSON,
				expectedQueryStr:    tc.expQueryString,
				statusCode:          tc.expectedRespStatus,
				responseBody:        tc.expResponseBody,
			})
			defer server.Close()

			client := elevenlabs.NewMockClient(context.Background(), server.URL, requestAPIKey, mockTimeout)
			w := bytes.Buffer{}
			err := client.TextToSpeechStream(&w, "voiceID", tc.testRequestBody.(elevenlabs.TextToSpeechRequest), tc.queries...)
			if err != nil {
				t.Errorf("Expected no errors, got error: %q", err)
			}
			respBody := w.Bytes()

			if string(respBody) != string(tc.expResponseBody) {
				t.Errorf("Expected response %q, got %q", string(tc.expResponseBody), string(respBody))
			}
		})
	}
}

func TestGetModels(t *testing.T) {
	respBody := testRespBodies["TestGetModels"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	models, err := client.GetModels()
	if err != nil {
		t.Errorf("Expected no errors from `GetModels`, got \"%T\" error: %q", err, err)
	}
	if len(models) != 1 {
		t.Fatalf("Expected unmarshalled response to contain exactly one model, got %d", len(models))
	}
	var expModels []elevenlabs.Model
	if err := json.Unmarshal(respBody, &expModels); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(expModels, models) {
		t.Errorf("Unexpected Model in response: %+v", models[0])
	}
}

func TestGetVoices(t *testing.T) {
	respBody := testRespBodies["TestGetVoices"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	voices, err := client.GetVoices()
	if err != nil {
		t.Errorf("Expected no errors from `GetVoices`, got \"%T\" error: %q", err, err)
	}
	if len(voices) != 1 {
		t.Fatalf("Expected unmarshalled response to contain exactly one model, got %d", len(voices))
	}
	var voicesResp elevenlabs.GetVoicesResponse
	if err := json.Unmarshal(respBody, &voicesResp); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(voicesResp.Voices, voices) {
		t.Errorf("Unexpected Voice in response: %+v", voices[0])
	}
}

func TestGetDefaultVoiceSettings(t *testing.T) {
	respBody := testRespBodies["TestGetDefaultVoiceSettings"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	vSettings, err := client.GetDefaultVoiceSettings()
	if err != nil {
		t.Errorf("Expected no errors from `GetDefaultVoiceSettings`, got \"%T\" error: %q", err, err)
	}
	var expSettings elevenlabs.VoiceSettings
	if err := json.Unmarshal(respBody, &expSettings); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(expSettings, vSettings) {
		t.Errorf("Unexpected VoiceSettings in response: %+v", vSettings)
	}
}

func TestGetVoiceSettings(t *testing.T) {
	respBody := testRespBodies["TestGetVoiceSettings"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	vSettings, err := client.GetVoiceSettings("TestVoiceID")
	if err != nil {
		t.Errorf("Expected no errors from `GetVoiceSettings`, got \"%T\" error: %q", err, err)
	}
	var expSettings elevenlabs.VoiceSettings
	if err := json.Unmarshal(respBody, &expSettings); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(expSettings, vSettings) {
		t.Errorf("Unexpected VoiceSettings in response: %+v", vSettings)
	}
}

func TestGetVoice(t *testing.T) {
	respBody := testRespBodies["TestGetVoice"]
	testCases := []struct {
		name           string
		queries        []elevenlabs.QueryFunc
		expQueryString string
	}{
		{
			name: "No queries",
		},
		{
			name:           "With settings query",
			queries:        []elevenlabs.QueryFunc{elevenlabs.WithSettings()},
			expQueryString: "with_settings=true",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := testServer(t, testServerConfig{
				expectedMethod:      http.MethodGet,
				expectedContentType: contentTypeJSON,
				expectedAccept:      "*/*",
				statusCode:          http.StatusOK,
				responseBody:        []byte(respBody),
			})
			defer server.Close()
			client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
			voice, err := client.GetVoice("TestVoiceID", tc.queries...)
			if err != nil {
				t.Errorf("Expected no errors from `GetVoice`, got \"%T\" error: %q", err, err)
			}
			var expVoice elevenlabs.Voice
			if err := json.Unmarshal([]byte(respBody), &expVoice); err != nil {
				t.Fatalf("Failed to unmarshal test respBody: %s", err)
			}
			if !reflect.DeepEqual(expVoice, voice) {
				t.Errorf("Unexpected Voice in response: %+v", voice)
			}
		})
	}
}

func TestDeleteVoice(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodDelete,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	err := client.DeleteVoice("TestVoiceID")
	if err != nil {
		t.Errorf("Expected no errors from `DeleteVoice`, got \"%T\" error: %q", err, err)
	}
}

func TestEditVoiceSettings(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodPost,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	err := client.EditVoiceSettings("TestVoiceID", elevenlabs.VoiceSettings{Stability: 0.2, SimilarityBoost: 0.7, Style: 0.3, SpeakerBoost: false})
	if err != nil {
		t.Errorf("Expected no errors, got error: %q", err)
	}
}

func TestAddVoice(t *testing.T) {
	testCases := []struct {
		name        string
		paths       []string
		expRespBody []byte
		expError    bool
	}{
		{
			name:        "with existing sample file",
			paths:       []string{"testdata/fake.mp3"},
			expRespBody: []byte(`{"voice_id":"TestVoiceId"}`),
			expError:    false,
		},
		{
			name:        "with non-existent sample file",
			paths:       []string{"testdata/not-there.mp3"},
			expRespBody: []byte("{}"),
			expError:    true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			request := elevenlabs.AddEditVoiceRequest{
				Name:        "NewTestVoiceName",
				FilePaths:   tc.paths,
				Description: "New voice description here",
				Labels:      map[string]string{"accent": "australian", "foo": "bar"},
			}
			server := testServer(t, testServerConfig{
				expectedMethod:      http.MethodPost,
				expectedContentType: contentMultipart,
				expectedAccept:      "*/*",
				statusCode:          http.StatusOK,
				responseBody:        tc.expRespBody,
			})
			defer server.Close()
			client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
			id, err := client.AddVoice(request)
			if err != nil {
				if !tc.expError {
					t.Errorf("Expected no errors, got error: %q", err)
				}
				return
			}
			if tc.expError {
				t.Error("Expected an error, got nil")
				return
			}

			if id != "TestVoiceId" {
				t.Errorf("Expected AddVoice to return voice ID %q, got %q", "TestVoiceId", id)
			}

		})
	}
}

func TestEditVoice(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodPost,
		expectedContentType: contentMultipart,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	err := client.EditVoice("TestVoiceID", elevenlabs.AddEditVoiceRequest{Name: "TestVoice"})
	if err != nil {
		t.Errorf("Expected no errors, got error: %q", err)
	}
}

func TestDeleteSample(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodDelete,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	err := client.DeleteSample("TestVoiceID", "TestSampleID")
	if err != nil {
		t.Errorf("Expected no errors from `DeleteSample`, got \"%T\" error: %q", err, err)
	}
}

func TestGetSampleAudio(t *testing.T) {
	expRespBody := testRespBodies["TestGetSampleAudio"]

	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        []byte(expRespBody),
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	respBody, err := client.GetSampleAudio("TestVoiceID", "TestSampleID")
	if err != nil {
		t.Errorf("Expected no errors from `GetSampleAudio`, got \"%T\" error: %q", err, err)
	}
	if string(respBody) != string(expRespBody) {
		t.Errorf("Expected response %q, got %q", string(expRespBody), string(respBody))
	}
}

func TestGetHistory(t *testing.T) {
	testCases := []struct {
		name           string
		queries        []elevenlabs.QueryFunc
		expQueryString string
		expStatus      int
		respBody       []byte
		expNextFunc    bool
	}{
		{
			name:           "setting relevant queries",
			queries:        []elevenlabs.QueryFunc{elevenlabs.PageSize(50), elevenlabs.StartAfter("fake-history-id")},
			expQueryString: "page_size=50&start_after_history_item_id=fake-history-id",
			respBody:       []byte("{}"),
		},
		{
			name:        "return nil for next page function when has_more is false",
			respBody:    testRespBodies["TestGetHistory-NoMore"],
			expNextFunc: false,
		},
		{
			name:        "return next page function when has_more is true",
			respBody:    testRespBodies["TestGetHistory-HasMore"],
			expNextFunc: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// mockResponse := testRespBodies["TestGetHistory"]
			config := testServerConfig{
				keyOptional:         false,
				expectedMethod:      "GET",
				expectedContentType: "application/json",
				expectedAccept:      "*/*",
				expectedQueryStr:    tc.expQueryString,
				statusCode:          http.StatusOK,
				responseBody:        tc.respBody,
				responseDelay:       0,
			}
			server := testServer(t, config)
			defer server.Close()
			client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)

			resp, nextPageFunc, err := client.GetHistory(tc.queries...)
			if err != nil {
				t.Fatalf("Expected GetHistory to return no error, got %q", err)
			}

			expectedResp := elevenlabs.GetHistoryResponse{}
			err = json.Unmarshal(tc.respBody, &expectedResp)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(resp, expectedResp) {
				t.Errorf("Expected GetHistory to return response %+v, got %+v", expectedResp, resp)
			}

			if !tc.expNextFunc {
				if nextPageFunc != nil {
					t.Error("Expected GetHistory to return a nil next page function, but it didn't")
				}
				return
			}

			nextResp, _, err := nextPageFunc(elevenlabs.PageSize(99))
			if err != nil {
				t.Fatalf("Expected GetHistory to return no error, got %q", err)
			}

			expectedNextResp := elevenlabs.GetHistoryResponse{}
			err = json.Unmarshal(tc.respBody, &expectedNextResp)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(nextResp, expectedNextResp) {
				t.Errorf("Expected calling next function to return response %+v, got %+v", expectedNextResp, nextResp)
			}
		})
	}
}

func TestGetHistoryItem(t *testing.T) {
	respBody := testRespBodies["TestGetHistoryItem"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	historyItem, err := client.GetHistoryItem("TestHistoryItemID")
	if err != nil {
		t.Errorf("Expected no errors from `GetHistoryItem`, got \"%T\" error: %q", err, err)
	}
	var expItem elevenlabs.HistoryItem
	if err := json.Unmarshal(respBody, &expItem); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(expItem, historyItem) {
		t.Errorf("Unexpected HistoryItem in response: %+v", historyItem)
	}
}

func TestDeleteHistoryItem(t *testing.T) {
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodDelete,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	err := client.DeleteHistoryItem("TestHistoryItemID")
	if err != nil {
		t.Errorf("Expected no errors from `DeleteHistoryItem`, got \"%T\" error: %q", err, err)
	}
}

func TestGetHistoryItemAudio(t *testing.T) {
	expRespBody := testRespBodies["TestGetHistoryItemAudio"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        []byte(expRespBody),
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	respBody, err := client.GetHistoryItemAudio("TestHistoryItemID")
	if err != nil {
		t.Errorf("Expected no errors from `GetHistoryItemAudio`, got \"%T\" error: %q", err, err)
	}
	if string(respBody) != string(expRespBody) {
		t.Errorf("Expected response %q, got %q", string(expRespBody), string(respBody))
	}
}

func TestDownloadHistoryAudio(t *testing.T) {
	expResponseBody := testRespBodies["TestDownloadHistoryAudio"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodPost,
		expectedContentType: contentTypeJSON,
		statusCode:          http.StatusOK,
		responseBody:        expResponseBody,
	})
	defer server.Close()

	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	respBody, err := client.DownloadHistoryAudio(elevenlabs.DownloadHistoryRequest{HistoryItemIds: []string{"TestHistoryItemID"}})

	if err != nil {
		t.Errorf("Expected no errors, got error: %q", err)
	}

	if string(respBody) != string(expResponseBody) {
		t.Errorf("Expected response %q, got %q", string(expResponseBody), string(respBody))
	}
}

func TestGetSubscription(t *testing.T) {
	respBody := testRespBodies["TestGetSubscription"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	subscription, err := client.GetSubscription()
	if err != nil {
		t.Errorf("Expected no errors from `GetSubscription`, got \"%T\" error: %q", err, err)
	}
	var expSub elevenlabs.Subscription
	if err := json.Unmarshal(respBody, &expSub); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(expSub, subscription) {
		t.Errorf("Unexpected Subscription in response: %+v", subscription)
	}
}

func TestGetUser(t *testing.T) {
	respBody := testRespBodies["TestGetUser"]
	server := testServer(t, testServerConfig{
		expectedMethod:      http.MethodGet,
		expectedContentType: contentTypeJSON,
		expectedAccept:      "*/*",
		statusCode:          http.StatusOK,
		responseBody:        respBody,
	})
	defer server.Close()
	client := elevenlabs.NewMockClient(context.Background(), server.URL, mockAPIKey, mockTimeout)
	user, err := client.GetUser()
	if err != nil {
		t.Errorf("Expected no errors from `GetUser`, got \"%T\" error: %q", err, err)
	}
	var expUser elevenlabs.User
	if err := json.Unmarshal(respBody, &expUser); err != nil {
		t.Fatalf("Failed to unmarshal test respBody: %s", err)
	}
	if !reflect.DeepEqual(expUser, user) {
		t.Errorf("Unexpected User in response: %+v", user)
	}
}

func TestIntegrationSpeechToText(t *testing.T) {
	apiKey := os.Getenv("ELEVENLABS_API_KEY")
	if apiKey == "" {
		t.Skip("skipping integration test: ELEVENLABS_API_KEY is not set")
	}

	ctx := context.Background()
	client := elevenlabs.NewClient(ctx, apiKey, 30*time.Second)

	audioFilePath := "testdata/common_voice_de_2.mp3"
	audioFile, err := os.Open(audioFilePath)
	if err != nil {
		t.Fatalf("failed to open audio file: %v", err)
	}
	defer audioFile.Close()

	req := elevenlabs.SpeechToTextRequest{
		ModelID:  "scribe_v1",
		FileName: "test_voice.mp3",
		Audio:    audioFile,
	}

	response, err := client.SpeechToText(req)
	if err != nil {
		t.Errorf("SpeechToText failed: %v", err)
	}
	if len(response) == 0 {
		t.Errorf("SpeechToText returned empty response")
	} else {
		t.Logf("SpeechToText returned response: %s", string(response))
	}
}

func TestTextToSpeechWS(t *testing.T) {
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
	conn, err := client.ConnectWebSocket(
		ctx,
		fmt.Sprintf("text-to-speech/%s/stream-input", voiceID),
		elevenlabs.ModelID("eleven_turbo_v2_5"),
		// elevenlabs.LanguageCode("de"),
		elevenlabs.OutputFormat("pcm_24000"),
		elevenlabs.SyncAlignment(true),
		elevenlabs.AutoMode(false),
		elevenlabs.InactivityTimeout(120),
		elevenlabs.EnableLogging(false),
	)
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
					"hasAlignment", msg.Allignment != nil,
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

	if err := conn.SendMessage(ctx, initEvent); err != nil {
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

			textEvent.StreamChunk(chunk)

			if enableDebug {
				log.Debug("Sending text chunk", "chunk", chunk, "index", i)
			}
			err := conn.SendMessage(ctx, textEvent)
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
		textEvent.StreamChunk(llmText)

		if enableDebug {
			log.Debug("Sending text event")
		}
		err := conn.SendMessage(ctx, textEvent)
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
			err := conn.SendMessage(ctx, closeEvent)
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
