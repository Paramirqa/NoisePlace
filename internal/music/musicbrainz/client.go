package musicbrainz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"music-platform/internal/config"
	"music-platform/internal/music"
)

const (
	apiBaseURL      = "https://musicbrainz.org/ws/2"
	userAgent       = "NoisePlace/0.1.0 (https://github.com/Paramirqa/NoisePlace)"
	requestInterval = time.Second
	requestTimeout  = 10 * time.Second
	maxResponseSize = 4 << 20 // 4 MiB
)

type Client struct {
	httpClient      *http.Client
	baseURL         string
	userAgent       string
	requestInterval time.Duration

	rateMu      sync.Mutex
	nextRequest time.Time
}

// NewClient creates a MusicBrainz API client with default settings.
func NewClient() *Client {
	return NewClientWithConfig(config.MusicBrainzConfig{})
}

// NewClientWithConfig creates a MusicBrainz API client using application configuration.
func NewClientWithConfig(cfg config.MusicBrainzConfig) *Client {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = apiBaseURL
	}

	configuredUserAgent := strings.TrimSpace(cfg.UserAgent)
	if configuredUserAgent == "" {
		configuredUserAgent = userAgent
	}

	timeout := cfg.RequestTimeout
	if timeout <= 0 {
		timeout = requestTimeout
	}

	interval := cfg.RequestInterval
	if interval <= 0 {
		interval = requestInterval
	}

	return newClientWithSettings(
		&http.Client{Timeout: timeout},
		baseURL,
		configuredUserAgent,
		interval,
	)
}

// newClient creates a client with default settings.
// It is used by tests to avoid real network requests.
func newClient(httpClient *http.Client, baseURL string) *Client {
	return newClientWithSettings(
		httpClient,
		baseURL,
		userAgent,
		requestInterval,
	)
}

func newClientWithSettings(
	httpClient *http.Client,
	baseURL string,
	configuredUserAgent string,
	interval time.Duration,
) *Client {
	return &Client{
		httpClient:      httpClient,
		baseURL:         baseURL,
		userAgent:       configuredUserAgent,
		requestInterval: interval,
	}
}

// waitForRateLimit ensures that requests are spaced at least the configured interval apart.
func (c *Client) waitForRateLimit(ctx context.Context) error {
	c.rateMu.Lock()

	now := time.Now()
	wait := time.Until(c.nextRequest)

	if wait < 0 {
		wait = 0
	}

	if wait == 0 {
		c.nextRequest = now.Add(c.requestInterval)
	} else {
		c.nextRequest = c.nextRequest.Add(c.requestInterval)
	}

	c.rateMu.Unlock()

	if wait == 0 {
		return nil
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// doJSON performs a GET request and decodes the JSON response.
func (c *Client) doJSON(
	ctx context.Context,
	path string,
	query url.Values,
	result any,
) error {
	if err := c.waitForRateLimit(ctx); err != nil {
		return fmt.Errorf("musicbrainz: wait for rate limit: %w", err)
	}

	endpoint, err := url.Parse(
		strings.TrimRight(c.baseURL, "/") + "/" + strings.TrimLeft(path, "/"),
	)
	if err != nil {
		return fmt.Errorf("musicbrainz: parse URL: %w", err)
	}

	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		endpoint.String(),
		nil,
	)
	if err != nil {
		return fmt.Errorf("musicbrainz: create request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("musicbrainz: execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK ||
		resp.StatusCode >= http.StatusMultipleChoices {
		switch resp.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: HTTP %d", music.ErrNotFound, resp.StatusCode)

		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			return fmt.Errorf("%w: HTTP %d", music.ErrInvalidRequest, resp.StatusCode)

		case http.StatusTooManyRequests:
			return fmt.Errorf("%w: HTTP %d", music.ErrRateLimited, resp.StatusCode)

		default:
			if resp.StatusCode >= http.StatusInternalServerError {
				return fmt.Errorf("%w: HTTP %d", music.ErrUnavailable, resp.StatusCode)
			}

			return fmt.Errorf("musicbrainz: unexpected HTTP status %d", resp.StatusCode)
		}
	}

	body, err := io.ReadAll(
		io.LimitReader(resp.Body, maxResponseSize+1),
	)
	if err != nil {
		return fmt.Errorf("musicbrainz: read response: %w", err)
	}

	if len(body) > maxResponseSize {
		return fmt.Errorf(
			"musicbrainz: response exceeds maximum size of %d bytes",
			maxResponseSize,
		)
	}

	if err := json.Unmarshal(body, result); err != nil {
		return fmt.Errorf("musicbrainz: decode response: %w", err)
	}

	return nil
}
