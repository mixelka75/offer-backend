package openrouter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"offer-backend/internal/coach/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

func TestUnknownCostTimeoutAndPriceControls(t *testing.T) {
	t.Parallel()

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer fake.Close()

	c := NewClient(Config{APIKey: "test", Model: "m", BaseURL: fake.URL, Timeout: 10 * time.Millisecond}).(*client)
	prompt := domain.Prompt{System: "test", Context: map[string]any{}, MaxTokens: domain.MaxTokensInteractive}

	completion, err := c.Complete(context.Background(), prompt)
	if !errors.Is(err, shareddomain.ErrUnavailable) || completion.CostKnown {
		t.Fatalf("timeout: err %v, completion %+v", err, completion)
	}

	raw, err := c.payload(prompt)
	if err != nil {
		t.Fatal(err)
	}

	var payload struct {
		MaxTokens int `json:"max_tokens"`
		Provider  struct {
			RequireParameters bool               `json:"require_parameters"`
			DataCollection    string             `json:"data_collection"`
			MaxPrice          map[string]float64 `json:"max_price"`
		} `json:"provider"`
	}

	if err = json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}

	p := payload.Provider
	if p.MaxPrice["prompt"] != 0.15 || p.MaxPrice["completion"] != 0.40 || p.MaxPrice["request"] != 0 ||
		!p.RequireParameters || p.DataCollection != "deny" || payload.MaxTokens != domain.MaxTokensInteractive {
		t.Fatalf("price controls: %+v", payload)
	}
}

func TestCompleteParsesStrictReport(t *testing.T) {
	t.Parallel()

	content := `{"summary":"S","findings":[],"steps":[],"questions":[],"recommendations":[],` +
		`"message":"M","outcome":""}`
	respond := func(content, finish string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{"message": map[string]string{"content": content}, "finish_reason": finish}},
				"usage":   map[string]any{"cost": 0.0002},
			})
		}
	}

	cases := []struct {
		name, content, finish string
		ok                    bool
	}{
		{"valid", content, "stop", true},
		{"cut by length", content, "length", false},
		{"missing field", `{"summary":"S"}`, "stop", false},
		{"unknown field", content[:len(content)-1] + `,"extra":1}`, "stop", false},
		{"not json", "hello", "stop", false},
	}

	for _, tc := range cases {
		fake := httptest.NewServer(respond(tc.content, tc.finish))
		c := NewClient(Config{APIKey: "test", BaseURL: fake.URL, Timeout: time.Second})

		completion, err := c.Complete(context.Background(), domain.Prompt{Context: map[string]any{}})
		fake.Close()

		if (err == nil) != tc.ok {
			t.Errorf("%s: err %v", tc.name, err)
		}

		// Стоимость известна и при ошибке разбора: её нужно списать, а не весь резерв.
		if !completion.CostKnown || completion.CostUSD != 0.0002 {
			t.Errorf("%s: cost not reported: %+v", tc.name, completion)
		}

		if tc.ok && completion.Report.Message != "M" {
			t.Errorf("%s: report %+v", tc.name, completion.Report)
		}
	}
}
