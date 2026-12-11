package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type reportTestTransport func(*http.Request) (*http.Response, error)

func (f reportTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestReportAIProviders(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-openai")
	t.Setenv("GEMINI_API_KEY", "test-gemini")
	for _, tc := range []struct {
		name, provider, body string
		status               int
		wantError            bool
	}{
		{"openai", "openai", `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"strength\":\"Mampu membaca.\",\"growth\":\"Latihan menulis.\"}"}]}]}`, 200, false},
		{"gemini", "gemini", `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"strength\":\"Mampu membaca.\",\"growth\":\"Latihan menulis.\"}"}]}}]}`, 200, false},
		{"compatible", "compatible", `{"choices":[{"finish_reason":"stop","message":{"content":"{\"strength\":\"Mampu membaca.\",\"growth\":\"Latihan menulis.\"}"}}]}`, 200, false},
		{"incomplete", "openai", `{"status":"incomplete"}`, 200, true},
		{"refusal", "openai", `{"status":"completed","output":[{"content":[{"type":"refusal"}]}]}`, 200, true},
		{"quota", "gemini", `{}`, 429, true},
		{"blocked", "gemini", `{"candidates":[{"finishReason":"SAFETY"}]}`, 200, true},
		{"wrong schema", "openai", `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"strength\":12}"}]}]}`, 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: reportTestTransport(func(r *http.Request) (*http.Response, error) {
				data, _ := io.ReadAll(r.Body)
				if tc.provider != "compatible" && !strings.Contains(string(data), "strength") {
					t.Fatal("structured schema missing")
				}
				if tc.provider == "openai" && r.Header.Get("Authorization") != "Bearer test-openai" {
					t.Fatal("wrong bearer")
				}
				if tc.provider == "gemini" && r.Header.Get("x-goog-api-key") != "test-gemini" {
					t.Fatal("wrong gemini key")
				}
				if tc.provider == "compatible" && (r.URL.String() != "https://model.example.net/v1/chat/completions" ||
					r.Header.Get("Authorization") != "Bearer test-compatible" || !strings.Contains(string(data), `"messages"`)) {
					t.Fatal("wrong Chat Completions request")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			result, err := reportGenerateAIClient(context.Background(), ReportSettings{Provider: tc.provider, Model: "test-model", Endpoint: "https://model.example.net/v1"}, "Academic evidence", client, "test-compatible")
			if (err != nil) != tc.wantError {
				t.Fatalf("result %+v err %v", result, err)
			}
			if !tc.wantError && result.Strength != "Mampu membaca." {
				t.Fatal(result)
			}
		})
	}
}

func TestReportAICompatibleSettings(t *testing.T) {
	t.Setenv("REPORT_AI_ENCRYPTION_KEY", strings.Repeat("a", 32))
	s, app, admin, class, _, _ := reportFixture(t)
	const path = "/api/rapor-sumatif/ai/settings"
	const key = "test-endpoint-api-key"
	update := func(method, token string, body interface{}, wantStatus int) string {
		t.Helper()
		res, err := makeRequest(app, method, path, token, body, "")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != wantStatus || strings.Contains(string(data), key) {
			t.Fatalf("unexpected settings status %d or exposed key", res.StatusCode)
		}
		return string(data)
	}
	payload := map[string]string{"provider": "compatible", "model": "model/test", "endpoint": "https://model.example.net/v1/", "apiKey": key}
	update("PUT", admin, payload, 200)
	var cfg ReportSettings
	if err := s.db.First(&cfg).Error; err != nil {
		t.Fatal(err)
	}
	if cfg.EncryptedAPIKey == "" || strings.Contains(cfg.EncryptedAPIKey, key) || cfg.Endpoint != "https://model.example.net/v1/chat/completions" {
		t.Fatal("key or endpoint was stored incorrectly")
	}
	if clear, err := s.reportOpenAIKey(cfg.Endpoint, cfg.EncryptedAPIKey); err != nil || clear != key {
		t.Fatal("stored key could not be reopened")
	}
	if _, err := s.reportOpenAIKey("https://other.example.net/v1/chat/completions", cfg.EncryptedAPIKey); err == nil {
		t.Fatal("credential can be replayed against a different endpoint")
	}
	delete(payload, "apiKey")
	update("PUT", admin, payload, 200)
	payload["endpoint"] = "https://other.example.net"
	update("PUT", admin, payload, 400)
	payload["endpoint"], payload["apiKey"] = "https://127.0.0.1/v1", key
	update("PUT", admin, payload, 400)
	tutor := loginRole(t, app, admin, "guru-ai-settings", "guru", class.WaliKelasID)
	update("PUT", tutor, payload, 403)
	if settings := update("GET", tutor, nil, 200); strings.Contains(settings, cfg.Endpoint) || !strings.Contains(settings, `"compatibleConfigured":true`) {
		t.Fatal("non-admin response exposed connection details or hid readiness")
	}
}
