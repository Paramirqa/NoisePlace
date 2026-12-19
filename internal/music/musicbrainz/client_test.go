package musicbrainz

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"music-platform/internal/music"
)

func newFastTestClient(httpClient *http.Client, baseURL string) *Client {
	client := newClient(httpClient, baseURL)
	client.requestInterval = time.Millisecond
	client.retryBaseDelay = time.Millisecond
	return client
}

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

	client := newFastTestClient(server.Client(), server.URL)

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

			client := newFastTestClient(server.Client(), server.URL)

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

func TestDoJSON_DoesNotRetryPermanentErrors(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client := newFastTestClient(server.Client(), server.URL)

	var result map[string]any
	err := client.doJSON(context.Background(), "test", nil, &result)

	if !errors.Is(err, music.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	if got := requests.Load(); got != 1 {
		t.Fatalf("expected exactly one request, got %d", got)
	}
}

func TestDoJSON_RetriesServiceUnavailable(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := newFastTestClient(server.Client(), server.URL)

	var result struct {
		OK bool `json:"ok"`
	}

	err := client.doJSON(context.Background(), "test", nil, &result)
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}

	if got := requests.Load(); got != 3 {
		t.Fatalf("expected 3 attempts, got %d", got)
	}

	if !result.OK {
		t.Fatal("expected decoded response to contain ok=true")
	}
}

func TestDoJSON_StopsAfterMaximumAttempts(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := newFastTestClient(server.Client(), server.URL)

	var result map[string]any
	err := client.doJSON(context.Background(), "test", nil, &result)

	if !errors.Is(err, music.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}

	if got := requests.Load(); got != defaultMaxAttempts {
		t.Fatalf("expected %d attempts, got %d", defaultMaxAttempts, got)
	}
}

func TestDoJSON_HonorsGlobalRetryAfter(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.Header().Set("x-ratelimit-who", "global")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := newFastTestClient(server.Client(), server.URL)

	startedAt := time.Now()

	var result map[string]any
	err := client.doJSON(context.Background(), "test", nil, &result)
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}

	elapsed := time.Since(startedAt)
	if elapsed < 900*time.Millisecond {
		t.Fatalf("expected Retry-After to delay retry, elapsed %s", elapsed)
	}

	if got := requests.Load(); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
}

func TestDoJSON_RetriesNetworkErrors(t *testing.T) {
	var requests atomic.Int32

	transport := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if requests.Add(1) < 3 {
			return nil, errors.New("temporary network failure")
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    r,
		}, nil
	})

	client := newFastTestClient(
		&http.Client{Transport: transport},
		"http://musicbrainz.test",
	)

	var result struct {
		OK bool `json:"ok"`
	}

	err := client.doJSON(context.Background(), "test", nil, &result)
	if err != nil {
		t.Fatalf("expected network retry to succeed, got %v", err)
	}

	if got := requests.Load(); got != 3 {
		t.Fatalf("expected 3 attempts, got %d", got)
	}

	if !result.OK {
		t.Fatal("expected decoded response to contain ok=true")
	}
}

func TestDoJSON_MapsNetworkErrorsToUnavailable(t *testing.T) {
	transport := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("network unavailable")
	})

	client := newFastTestClient(
		&http.Client{Transport: transport},
		"http://musicbrainz.test",
	)

	var result map[string]any
	err := client.doJSON(context.Background(), "test", nil, &result)

	if !errors.Is(err, music.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestDoJSON_TimeoutReturnsUnavailable(t *testing.T) {
	transport := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})

	client := newFastTestClient(
		&http.Client{
			Transport: transport,
			Timeout:   20 * time.Millisecond,
		},
		"http://musicbrainz.test",
	)

	var result map[string]any
	err := client.doJSON(context.Background(), "test", nil, &result)

	if !errors.Is(err, music.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
}

func TestDoJSON_ReturnsContextError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request should not reach the server")
	}))
	defer server.Close()

	client := newFastTestClient(server.Client(), server.URL)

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
		_, _ = w.Write([]byte(`{"data":"`))
		_, _ = w.Write(make([]byte, maxResponseSize))
		_, _ = w.Write([]byte(`"}`))
	}))
	defer server.Close()

	client := newFastTestClient(server.Client(), server.URL)

	var result map[string]any
	err := client.doJSON(context.Background(), "test", nil, &result)

	if err == nil {
		t.Fatal("expected oversized response error")
	}
}

func TestWaitForRateLimit_CanBeCanceled(t *testing.T) {
	client := newFastTestClient(http.DefaultClient, "http://localhost")
	client.nextRequest = time.Now().Add(time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.waitForRateLimit(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestWaitForRateLimit_SpacesConcurrentRequests(t *testing.T) {
	const (
		requestCount = 4
		interval     = 20 * time.Millisecond
	)

	var mu sync.Mutex
	var requestTimes []time.Time

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestTimes = append(requestTimes, time.Now())
		mu.Unlock()

		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := newClient(server.Client(), server.URL)
	client.requestInterval = interval

	var wg sync.WaitGroup
	errs := make(chan error, requestCount)

	for i := 0; i < requestCount; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			var result map[string]any
			errs <- client.doJSON(context.Background(), "test", nil, &result)
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("doJSON returned error: %v", err)
		}
	}

	if len(requestTimes) != requestCount {
		t.Fatalf("expected %d requests, got %d", requestCount, len(requestTimes))
	}

	for i := 1; i < len(requestTimes); i++ {
		elapsed := requestTimes[i].Sub(requestTimes[i-1])
		if elapsed < interval*3/4 {
			t.Fatalf(
				"requests were too close: interval between request %d and %d was %s",
				i,
				i+1,
				elapsed,
			)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, time.December, 17, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{
			name:  "seconds",
			value: "3",
			want:  3 * time.Second,
		},
		{
			name:  "http date",
			value: now.Add(5 * time.Second).Format(http.TimeFormat),
			want:  5 * time.Second,
		},
		{
			name:  "invalid",
			value: "invalid",
			want:  0,
		},
		{
			name:  "empty",
			value: "",
			want:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseRetryAfter(tt.value, now); got != tt.want {
				t.Fatalf("parseRetryAfter() = %s, want %s", got, tt.want)
			}
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
