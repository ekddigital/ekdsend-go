// Package ekdsend provides the official Go SDK for the EKDSend API.
//
// Send emails, SMS, and voice calls with ease using the EKDSend API.
//
// Quick Start:
//
//	client := ekdsend.New("ek_live_xxxxxxxxxxxxx")
//
//	email, err := client.Emails.Send(context.Background(), &ekdsend.SendEmailParams{
//		From:    "hello@yourdomain.com",
//		To:      []string{"user@example.com"},
//		Subject: "Hello from EKDSend!",
//		HTML:    "<h1>Welcome!</h1>",
//	})
package ekdsend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

const (
	Version        = "1.1.0"
	DefaultBaseURL = "https://es.ekddigital.com/api/v1"
	DefaultTimeout = 30 * time.Second
)

// Client is the EKDSend API client
type Client struct {
	// API key for authentication
	apiKey string

	// Base URL for API requests
	baseURL string

	// HTTP client
	httpClient *http.Client

	// Rate limiter
	rateLimiter *rate.Limiter

	// Debug mode
	debug bool

	// API Resources
	Emails *EmailsAPI
	SMS    *SMSAPI
	Calls  *VoiceAPI
}

// ClientOption is a function that configures the client
type ClientOption func(*Client)

// WithBaseURL sets a custom base URL
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		c.baseURL = strings.TrimSuffix(baseURL, "/")
	}
}

// WithTimeout sets the HTTP client timeout
func WithTimeout(timeout time.Duration) ClientOption {
	return func(c *Client) {
		c.httpClient.Timeout = timeout
	}
}

// WithHTTPClient sets a custom HTTP client
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

// WithDebug enables debug logging
func WithDebug(debug bool) ClientOption {
	return func(c *Client) {
		c.debug = debug
	}
}

// WithRateLimiter sets a custom rate limiter
func WithRateLimiter(limiter *rate.Limiter) ClientOption {
	return func(c *Client) {
		c.rateLimiter = limiter
	}
}

// New creates a new EKDSend client
func New(apiKey string, opts ...ClientOption) (*Client, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	if !strings.HasPrefix(apiKey, "ek_live_") && !strings.HasPrefix(apiKey, "ek_test_") {
		return nil, fmt.Errorf("invalid API key format: must start with 'ek_live_' or 'ek_test_'")
	}

	c := &Client{
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
		httpClient: &http.Client{
			Timeout: DefaultTimeout,
		},
		rateLimiter: rate.NewLimiter(rate.Limit(100), 10), // 100 requests/second with burst of 10
	}

	for _, opt := range opts {
		opt(c)
	}

	// Initialize API resources
	c.Emails = &EmailsAPI{client: c}
	c.SMS = &SMSAPI{client: c}
	c.Calls = &VoiceAPI{client: c}

	return c, nil
}

// Request makes an HTTP request to the API
func (c *Client) Request(ctx context.Context, method, path string, body interface{}, result interface{}) error {
	// Wait for rate limiter
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return fmt.Errorf("rate limiter error: %w", err)
	}

	// Build URL
	reqURL := fmt.Sprintf("%s%s", c.baseURL, path)

	// Prepare body
	var jsonBody []byte
	if body != nil {
		var err error
		jsonBody, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}

		if c.debug {
			fmt.Printf("[EKDSend] %s %s\n", method, path)
			fmt.Printf("[EKDSend] Request: %s\n", string(jsonBody))
		}
	}

	// Execute request with retries. Reads are retried; a POST only when rate
	// limited, so that nothing is sent twice.
	var resp *http.Response
	maxRetries := 3

	for attempt := 0; ; attempt++ {
		// A new request each time: a body can only be read once
		req, err := http.NewRequestWithContext(ctx, method, reqURL, bytes.NewReader(jsonBody))
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", fmt.Sprintf("ekdsend-go/%s", Version))

		resp, err = c.httpClient.Do(req)
		retry := attempt < maxRetries
		if err != nil {
			if !retry || method != http.MethodGet {
				return fmt.Errorf("request failed: %w", err)
			}
		} else {
			retry = retry && (resp.StatusCode == 429 || (method == http.MethodGet && resp.StatusCode >= 500))
			if !retry {
				break
			}
			resp.Body.Close()
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(1<<attempt) * time.Second):
		}
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	if c.debug {
		fmt.Printf("[EKDSend] Response (%d): %s\n", resp.StatusCode, string(respBody))
	}

	// Handle error responses
	if resp.StatusCode >= 400 {
		return c.handleError(resp.StatusCode, respBody, resp.Header)
	}

	// Parse response
	if result != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("failed to parse response: %w", err)
		}
	}

	return nil
}

// handleError parses and returns the appropriate error type
func (c *Client) handleError(statusCode int, body []byte, header http.Header) error {
	requestID := header.Get("x-request-id")

	// The API answers {"error": {...}} or {"error": "text", "code": "..."}
	var raw struct {
		Error json.RawMessage `json:"error"`
		Code  string          `json:"code"`
	}
	var errResp struct {
		Error struct {
			Message string                 `json:"message"`
			Code    string                 `json:"code"`
			Details map[string]interface{} `json:"details"`
		}
	}

	if err := json.Unmarshal(body, &raw); err == nil {
		if err := json.Unmarshal(raw.Error, &errResp.Error); err != nil {
			errResp.Error.Code = raw.Code
			_ = json.Unmarshal(raw.Error, &errResp.Error.Message)
		}
	}
	if errResp.Error.Message == "" {
		errResp.Error.Message = "API request failed"
	}

	switch statusCode {
	case 400:
		return &ValidationError{
			EKDSendError: EKDSendError{
				Message:    errResp.Error.Message,
				StatusCode: 400,
				Code:       "VALIDATION_ERROR",
				RequestID:  requestID,
			},
			Errors: errResp.Error.Details,
		}
	case 401:
		return &AuthenticationError{
			EKDSendError: EKDSendError{
				Message:    errResp.Error.Message,
				StatusCode: 401,
				Code:       "AUTHENTICATION_ERROR",
				RequestID:  requestID,
			},
		}
	case 404:
		return &NotFoundError{
			EKDSendError: EKDSendError{
				Message:    errResp.Error.Message,
				StatusCode: 404,
				Code:       errResp.Error.Code,
				RequestID:  requestID,
			},
		}
	case 429:
		return &RateLimitError{
			EKDSendError: EKDSendError{
				Message:    errResp.Error.Message,
				StatusCode: 429,
				Code:       "RATE_LIMIT_EXCEEDED",
				RequestID:  requestID,
			},
			RetryAfter: retryAfter(header),
		}
	default:
		return &EKDSendError{
			Message:    errResp.Error.Message,
			StatusCode: statusCode,
			Code:       errResp.Error.Code,
			RequestID:  requestID,
		}
	}
}

// Get makes a GET request with query parameters
func (c *Client) Get(ctx context.Context, path string, params url.Values, result interface{}) error {
	if len(params) > 0 {
		path = fmt.Sprintf("%s?%s", path, params.Encode())
	}
	return c.Request(ctx, http.MethodGet, path, nil, result)
}

// Post makes a POST request
func (c *Client) Post(ctx context.Context, path string, body interface{}, result interface{}) error {
	return c.Request(ctx, http.MethodPost, path, body, result)
}

// Delete makes a DELETE request
func (c *Client) Delete(ctx context.Context, path string, result interface{}) error {
	return c.Request(ctx, http.MethodDelete, path, nil, result)
}

func retryAfter(header http.Header) int {
	seconds, err := strconv.Atoi(header.Get("Retry-After"))
	if err != nil {
		return 60
	}
	return seconds
}
