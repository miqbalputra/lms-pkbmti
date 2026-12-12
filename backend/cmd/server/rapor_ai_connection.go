package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func (s *Server) reportAITestConnection(c *fiber.Ctx) error {
	if c.Locals("role") != "admin" {
		return fiber.ErrForbidden
	}
	var in struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Endpoint string `json:"endpoint"`
		APIKey   string `json:"apiKey"`
	}
	if c.BodyParser(&in) != nil {
		return fiber.ErrBadRequest
	}
	if in.Provider != "gemini" && in.Provider != "openai" && in.Provider != "compatible" {
		return fiber.NewError(400, "Pilih penyedia AI yang valid untuk diuji")
	}
	if in.Model == "" || len(in.Model) > 100 || strings.ContainsAny(in.Model, " \t\r\n?#\\") || in.Provider != "compatible" && strings.Contains(in.Model, "/") {
		return fiber.NewError(400, "ID model AI tidak valid")
	}

	settings := ReportSettings{Provider: in.Provider, Model: in.Model}
	key := strings.TrimSpace(in.APIKey)
	if in.Provider == "compatible" {
		endpoint, err := reportCompatibleEndpoint(in.Endpoint)
		if err != nil {
			return err
		}
		settings.Endpoint = endpoint
		if len(key) > 4096 || strings.ContainsAny(key, "\r\n") {
			return fiber.NewError(400, "API key tidak valid")
		}
		if key == "" {
			var saved ReportSettings
			if err := s.db.First(&saved).Error; err != nil && err != gorm.ErrRecordNotFound {
				return err
			}
			if saved.Endpoint != endpoint || saved.EncryptedAPIKey == "" {
				return fiber.NewError(400, "Masukkan API key untuk menguji endpoint ini")
			}
			key, err = s.reportOpenAIKey(endpoint, saved.EncryptedAPIKey)
			if err != nil {
				return fiber.NewError(503, "Admin perlu menyimpan ulang API key")
			}
		}
	}

	if err := reportProbeAI(c.UserContext(), settings, key); err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"ok": true, "message": "Koneksi berhasil. Model AI merespons permintaan uji."})
}

func reportProbeAI(parent context.Context, settings ReportSettings, compatibleKey string) error {
	client := &http.Client{
		Timeout: 25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if settings.Provider == "compatible" {
		client.Transport = reportCompatibleTransport()
		defer client.CloseIdleConnections()
	}

	endpoint := ""
	key := ""
	var body any
	switch settings.Provider {
	case "openai":
		key = os.Getenv("OPENAI_API_KEY")
		endpoint = "https://api.openai.com/v1/responses"
		body = fiber.Map{"model": settings.Model, "store": false, "max_output_tokens": 16, "input": "Reply with the single word OK."}
	case "gemini":
		key = os.Getenv("GEMINI_API_KEY")
		endpoint = "https://generativelanguage.googleapis.com/v1beta/models/" + settings.Model + ":generateContent"
		body = fiber.Map{"contents": []fiber.Map{{"parts": []fiber.Map{{"text": "Reply with the single word OK."}}}}, "generationConfig": fiber.Map{"maxOutputTokens": 16}}
	case "compatible":
		var err error
		endpoint, err = reportCompatibleEndpoint(settings.Endpoint)
		if err != nil {
			return err
		}
		key = compatibleKey
		body = fiber.Map{"model": settings.Model, "messages": []fiber.Map{{"role": "user", "content": "Reply with the single word OK."}}, "max_tokens": 16}
	default:
		return fiber.NewError(400, "Pilih penyedia AI yang valid untuk diuji")
	}
	if key == "" {
		return fiber.NewError(503, "API key penyedia belum dikonfigurasi di server")
	}

	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if settings.Provider == "gemini" {
		req.Header.Set("x-goog-api-key", key)
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	res, err := client.Do(req)
	if err != nil {
		return fiber.NewError(502, "Layanan AI belum merespons; periksa koneksi server dan URL endpoint")
	}
	defer res.Body.Close()
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return fiber.NewError(502, fmt.Sprintf("Layanan AI gagal (%d); periksa kuota, API key, ID model, dan endpoint", res.StatusCode))
	}
	response, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return fiber.NewError(502, "Respons layanan AI tidak dapat dibaca")
	}
	if !reportAIProbeHasText(settings.Provider, response) {
		return fiber.NewError(502, "Endpoint membalas, tetapi format respons AI tidak dikenali; periksa penyedia, endpoint, dan model")
	}
	return nil
}

func reportAIProbeHasText(provider string, data []byte) bool {
	switch provider {
	case "openai":
		var response struct {
			Status string `json:"status"`
			Output []struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if json.Unmarshal(data, &response) != nil || response.Status != "completed" {
			return false
		}
		for _, item := range response.Output {
			for _, content := range item.Content {
				if content.Type == "output_text" && strings.TrimSpace(content.Text) != "" {
					return true
				}
			}
		}
	case "gemini":
		var response struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if json.Unmarshal(data, &response) != nil || len(response.Candidates) == 0 {
			return false
		}
		for _, part := range response.Candidates[0].Content.Parts {
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		}
	case "compatible":
		var response struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if json.Unmarshal(data, &response) != nil || len(response.Choices) == 0 {
			return false
		}
		return strings.TrimSpace(response.Choices[0].Message.Content) != ""
	}
	return false
}
