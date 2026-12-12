package musicbrainz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"music-platform/internal/music"
)

func TestDoJSON_SendsExpectedRequestAndDecodesResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}

		if r.URL.Path != "/artist" {
			t.Errorf("expected path /artist, got %s", r.URL.Path)
		}

		if got := r.URL.Query().Get("query"); got != "test artist" {
			t.Errorf("expected query 'test artist', got %q", got)
		}

		if got := r.Header.Get("User-Agent"); got != userAgent {
			t.Errorf("expected User-Agent %q, got %q", userAgent, got)
		}

		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("expected Accept application/json, got %q", got)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Test Artist","id":"123"}`))
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	var result struct {
		Name string `json:"name"`
		ID   string `json:"id"`
	}

	err := client.doJSON(
		context.Background(),
		"artist",
		url.Values{"query": []string{"test artist"}},
		&result,
	)
	if err != nil {
		t.Fatalf("doJSON returned error: %v", err)
	}

	if result.Name != "Test Artist" {
		t.Errorf("expected name Test Artist, got %q", result.Name)
	}

	if result.ID != "123" {
		t.Errorf("expected ID 123, got %q", result.ID)
	}
}

func TestDoJSON_MapsHTTPStatusErrors(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantErr    error
	}{
		{
			name:       "not found",
			statusCode: http.StatusNotFound,
			wantErr:    music.ErrNotFound,
		},
		{
			name:       "bad request",
			statusCode: http.StatusBadRequest,
			wantErr:    music.ErrInvalidRequest,
		},
		{
			name:       "unprocessable entity",
			statusCode: http.StatusUnprocessableEntity,
			wantErr:    music.ErrInvalidRequest,
		},
		{
			name:       "rate limited",
			statusCode: http.StatusTooManyRequests,
			wantErr:    music.ErrRateLimited,
		},
		{
			name:       "service unavailable",
			statusCode: http.StatusServiceUnavailable,
			wantErr:    music.ErrUnavailable,
		},
		{
			name:       "internal server error",
			statusCode: http.StatusInternalServerError,
			wantErr:    music.ErrUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			client := newClient(server.Client(), server.URL)

			var result map[string]any
			err := client.doJSON(
				context.Background(),
				"test",
				nil,
				&result,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestDoJSON_ReturnsContextError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request should not reach the server")
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var result map[string]any
	err := client.doJSON(ctx, "test", nil, &result)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestDoJSON_RejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":"`))
		_, _ = w.Write(make([]byte, maxResponseSize))
		_, _ = w.Write([]byte(`"}`))
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)

	var result map[string]any
	err := client.doJSON(
		context.Background(),
		"test",
		nil,
		&result,
	)

	if err == nil {
		t.Fatal("expected oversized response error")
	}
}

func TestWaitForRateLimit_CanBeCanceled(t *testing.T) {
	client := newClient(http.DefaultClient, "http://localhost")

	client.nextRequest = time.Now().Add(time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.waitForRateLimit(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
