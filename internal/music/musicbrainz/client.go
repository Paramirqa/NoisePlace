package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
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

	defaultMaxAttempts = 3
	defaultRetryDelay  = 250 * time.Millisecond
	maxRetryDelay      = 2 * time.Second
)

type Client struct {
	httpClient      *http.Client
	baseURL         string
	userAgent       string
	requestInterval time.Duration

	maxAttempts    int
	retryBaseDelay time.Duration

	rateMu        sync.Mutex
	nextRequest   time.Time
	cooldownUntil time.Time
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
		maxAttempts:     defaultMaxAttempts,
		retryBaseDelay:  defaultRetryDelay,
	}
}

// waitForRateLimit ensures that requests are spaced at least the configured interval apart.
// It also observes a shared cooldown established by a provider response.
func (c *Client) waitForRateLimit(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		c.rateMu.Lock()

		now := time.Now()
		scheduled := now

		if c.nextRequest.After(scheduled) {
			scheduled = c.nextRequest
		}

		if c.cooldownUntil.After(scheduled) {
			scheduled = c.cooldownUntil
		}

		c.nextRequest = scheduled.Add(c.requestInterval)

		c.rateMu.Unlock()

		wait := time.Until(scheduled)
		if wait > 0 {
			timer := time.NewTimer(wait)

			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}

		c.rateMu.Lock()
		cooldownUntil := c.cooldownUntil
		c.rateMu.Unlock()

		// A global cooldown may have been received while this
		// request was waiting for its previously reserved slot.
		if time.Now().Before(cooldownUntil) {
			continue
		}

		return ctx.Err()
	}
}

// extendCooldown postpones all requests made by this client.
// Pending reservations are re-evaluated by waitForRateLimit.
func (c *Client) extendCooldown(delay time.Duration) {
	if delay <= 0 {
		return
	}

	until := time.Now().Add(delay)

	c.rateMu.Lock()
	defer c.rateMu.Unlock()

	if until.After(c.cooldownUntil) {
		c.cooldownUntil = until
	}

	// Do not move already reserved request slots backwards.
	if until.After(c.nextRequest) {
		c.nextRequest = until
	}
}

func (c *Client) requestTimeout() time.Duration {
	if c.httpClient != nil && c.httpClient.Timeout > 0 {
		return c.httpClient.Timeout
	}

	return requestTimeout
}

// doJSON performs a GET request, retries temporary failures and decodes the JSON response.
func (c *Client) doJSON(
	ctx context.Context,
	path string,
	query url.Values,
	result any,
) error {
	requestCtx, cancel := context.WithTimeout(ctx, c.requestTimeout())
	defer cancel()

	endpoint, err := url.Parse(
		strings.TrimRight(c.baseURL, "/") + "/" + strings.TrimLeft(path, "/"),
	)
	if err != nil {
		return fmt.Errorf("musicbrainz: parse URL: %w", err)
	}

	endpoint.RawQuery = query.Encode()

	maxAttempts := c.maxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := c.waitForRateLimit(requestCtx); err != nil {
			return c.requestContextError(ctx, err)
		}

		req, err := http.NewRequestWithContext(
			requestCtx,
			http.MethodGet,
			endpoint.String(),
			nil,
		)
		if err != nil {
			return fmt.Errorf("musicbrainz: create request: %w", err)
		}

		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")

		startedAt := time.Now()
		resp, requestErr := c.httpClient.Do(req)
		duration := time.Since(startedAt)

		if requestErr != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}

			log.Printf(
				"musicbrainz: request failed attempt=%d/%d duration=%s error_type=%T",
				attempt,
				maxAttempts,
				duration,
				requestErr,
			)

			if requestCtx.Err() != nil {
				return c.requestContextError(ctx, requestCtx.Err())
			}

			if attempt == maxAttempts {
				return fmt.Errorf(
					"%w: execute request: %w",
					music.ErrUnavailable,
					requestErr,
				)
			}

			if err := c.waitForRetry(requestCtx, c.backoffDelay(attempt)); err != nil {
				return c.requestContextError(ctx, err)
			}

			continue
		}

		log.Printf(
			"musicbrainz: request completed attempt=%d/%d status=%d duration=%s",
			attempt,
			maxAttempts,
			resp.StatusCode,
			duration,
		)

		if resp.StatusCode < http.StatusOK ||
			resp.StatusCode >= http.StatusMultipleChoices {
			statusErr := statusError(resp.StatusCode)
			retryable := isRetryableStatus(resp.StatusCode)
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())

			globalCooldown := strings.EqualFold(
				strings.TrimSpace(resp.Header.Get("x-ratelimit-who")),
				"global",
			)

			_ = resp.Body.Close()

			if retryable && retryAfter > 0 && globalCooldown {
				c.extendCooldown(retryAfter)
			}

			if retryable && attempt < maxAttempts {
				delay := c.backoffDelay(attempt)

				if retryAfter > 0 && !globalCooldown {
					delay = retryAfter
				}

				log.Printf(
					"musicbrainz: retry scheduled attempt=%d/%d status=%d delay=%s global_cooldown=%t",
					attempt+1,
					maxAttempts,
					resp.StatusCode,
					delay,
					globalCooldown,
				)

				// For a global cooldown, the next rate-limit check
				// performs the wait and reserves a new request slot.
				if !globalCooldown || retryAfter <= 0 {
					if err := c.waitForRetry(requestCtx, delay); err != nil {
						return c.requestContextError(ctx, err)
					}
				}

				continue
			}

			return statusErr
		}

		body, err := io.ReadAll(
			io.LimitReader(resp.Body, maxResponseSize+1),
		)
		closeErr := resp.Body.Close()

		if err != nil {
			log.Printf(
				"musicbrainz: response read failed attempt=%d/%d duration=%s",
				attempt,
				maxAttempts,
				time.Since(startedAt),
			)

			if requestCtx.Err() != nil {
				return c.requestContextError(ctx, requestCtx.Err())
			}

			if attempt == maxAttempts {
				return fmt.Errorf(
					"%w: read response: %w",
					music.ErrUnavailable,
					err,
				)
			}

			if retryErr := c.waitForRetry(requestCtx, c.backoffDelay(attempt)); retryErr != nil {
				return c.requestContextError(ctx, retryErr)
			}

			continue
		}

		if closeErr != nil {
			log.Printf("musicbrainz: close response body: %v", closeErr)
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

	return music.ErrUnavailable
}

func statusError(statusCode int) error {
	switch statusCode {
	case http.StatusNotFound:
		return fmt.Errorf("%w: HTTP %d", music.ErrNotFound, statusCode)

	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: HTTP %d", music.ErrInvalidRequest, statusCode)

	case http.StatusTooManyRequests:
		return fmt.Errorf("%w: HTTP %d", music.ErrRateLimited, statusCode)

	default:
		if statusCode >= http.StatusInternalServerError {
			return fmt.Errorf("%w: HTTP %d", music.ErrUnavailable, statusCode)
		}

		return fmt.Errorf("musicbrainz: unexpected HTTP status %d", statusCode)
	}
}

func isRetryableStatus(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests ||
		statusCode >= http.StatusInternalServerError
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}

	if seconds, err := time.ParseDuration(value + "s"); err == nil && seconds >= 0 {
		return seconds
	}

	retryAt, err := http.ParseTime(value)
	if err != nil {
		return 0
	}

	delay := retryAt.Sub(now)
	if delay < 0 {
		return 0
	}

	return delay
}

func (c *Client) backoffDelay(attempt int) time.Duration {
	base := c.retryBaseDelay
	if base <= 0 {
		base = defaultRetryDelay
	}

	delay := base
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= maxRetryDelay {
			delay = maxRetryDelay
			break
		}
	}

	if delay > maxRetryDelay {
		delay = maxRetryDelay
	}

	// Jitter in the range [50%, 150%] of the calculated delay.
	jitterRange := int64(delay / 2)
	if jitterRange <= 0 {
		return delay
	}

	jitter := time.Duration(rand.Int63n(jitterRange + 1))
	return delay/2 + jitter
}

func (c *Client) waitForRetry(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

func (c *Client) requestContextError(parentCtx context.Context, err error) error {
	if errors.Is(parentCtx.Err(), context.Canceled) {
		return context.Canceled
	}

	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}

	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}

	return fmt.Errorf("%w: request deadline exceeded: %w", music.ErrUnavailable, err)
}
