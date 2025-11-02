package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/company/provider-generic/internal/config"
	"github.com/pkg/errors"
)

const (
	defaultTimeout       = 30 * time.Second
	defaultRetryAttempts = 3
	defaultRetryDelay    = 1 * time.Second
)

// APIClient handles HTTP communication with the REST API
type APIClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
	config     *config.ResourceConfig
}

// NewAPIClient creates a new API client
func NewAPIClient(baseURL, token string, cfg *config.ResourceConfig) *APIClient {
	return &APIClient{
		baseURL: baseURL,
		token:   token,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		config: cfg,
	}
}

// CreateResource creates a new resource via the API
func (c *APIClient) CreateResource(ctx context.Context, resourceType string, params map[string]interface{}) (map[string]interface{}, error) {
	schema, err := c.config.GetResourceSchema(resourceType)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get resource schema")
	}

	endpoint := c.baseURL + schema.Endpoint
	method := schema.Method
	if method == "" {
		method = http.MethodPost
	}

	body, err := json.Marshal(params)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal request body")
	}

	resp, err := c.doRequestWithRetry(ctx, method, endpoint, body)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create resource")
	}

	return resp, nil
}

// GetResource retrieves a resource from the API
func (c *APIClient) GetResource(ctx context.Context, resourceType, resourceID string) (map[string]interface{}, error) {
	schema, err := c.config.GetResourceSchema(resourceType)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get resource schema")
	}

	endpoint := c.baseURL + schema.GetEndpoint
	if endpoint == c.baseURL {
		// If no specific GET endpoint, use the main endpoint with ID
		endpoint = c.baseURL + schema.Endpoint + "/" + resourceID
	} else {
		// Replace {id} placeholder
		endpoint = strings.ReplaceAll(endpoint, "{id}", resourceID)
		endpoint = c.baseURL + endpoint
	}

	resp, err := c.doRequestWithRetry(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get resource")
	}

	return resp, nil
}

// UpdateResource updates an existing resource
func (c *APIClient) UpdateResource(ctx context.Context, resourceType, resourceID string, params map[string]interface{}) (map[string]interface{}, error) {
	schema, err := c.config.GetResourceSchema(resourceType)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get resource schema")
	}

	endpoint := c.baseURL + schema.UpdateEndpoint
	if endpoint == c.baseURL {
		// If no specific UPDATE endpoint, use the main endpoint with ID
		endpoint = c.baseURL + schema.Endpoint + "/" + resourceID
	} else {
		// Replace {id} placeholder
		endpoint = strings.ReplaceAll(endpoint, "{id}", resourceID)
		endpoint = c.baseURL + endpoint
	}

	body, err := json.Marshal(params)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal request body")
	}

	// Try PUT first, fall back to PATCH
	method := http.MethodPut
	resp, err := c.doRequestWithRetry(ctx, method, endpoint, body)
	if err != nil {
		// Try PATCH if PUT fails
		method = http.MethodPatch
		resp, err = c.doRequestWithRetry(ctx, method, endpoint, body)
		if err != nil {
			return nil, errors.Wrap(err, "failed to update resource")
		}
	}

	return resp, nil
}

// DeleteResource deletes a resource
func (c *APIClient) DeleteResource(ctx context.Context, resourceType, resourceID string) error {
	schema, err := c.config.GetResourceSchema(resourceType)
	if err != nil {
		return errors.Wrap(err, "failed to get resource schema")
	}

	endpoint := c.baseURL + schema.DeleteEndpoint
	if endpoint == c.baseURL {
		// If no specific DELETE endpoint, use the main endpoint with ID
		endpoint = c.baseURL + schema.Endpoint + "/" + resourceID
	} else {
		// Replace {id} placeholder
		endpoint = strings.ReplaceAll(endpoint, "{id}", resourceID)
		endpoint = c.baseURL + endpoint
	}

	_, err = c.doRequestWithRetry(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return errors.Wrap(err, "failed to delete resource")
	}

	return nil
}

// doRequestWithRetry performs an HTTP request with retry logic
func (c *APIClient) doRequestWithRetry(ctx context.Context, method, url string, body []byte) (map[string]interface{}, error) {
	var lastErr error
	var resp map[string]interface{}

	for attempt := 0; attempt < defaultRetryAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(defaultRetryDelay * time.Duration(attempt)):
			}
		}

		resp, lastErr = c.doRequest(ctx, method, url, body)
		if lastErr == nil {
			return resp, nil
		}

		// Don't retry on client errors (4xx)
		if httpErr, ok := lastErr.(*HTTPError); ok && httpErr.StatusCode >= 400 && httpErr.StatusCode < 500 {
			return nil, lastErr
		}
	}

	return nil, errors.Wrapf(lastErr, "request failed after %d attempts", defaultRetryAttempts)
}

// HTTPError represents an HTTP error
type HTTPError struct {
	StatusCode int
	Status     string
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("HTTP %d: %s - %s", e.StatusCode, e.Status, e.Body)
}

// doRequest performs a single HTTP request
func (c *APIClient) doRequest(ctx context.Context, method, url string, body []byte) (map[string]interface{}, error) {
	var reqBody io.Reader
	if body != nil {
		reqBody = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create request")
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, errors.Wrap(err, "failed to execute request")
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read response body")
	}

	// Check status code
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       string(respBody),
		}
	}

	// For DELETE requests, empty response is acceptable
	if method == http.MethodDelete && len(respBody) == 0 {
		return map[string]interface{}{"success": true}, nil
	}

	// Parse response
	var result map[string]interface{}
	if len(respBody) > 0 {
		if err := json.Unmarshal(respBody, &result); err != nil {
			return nil, errors.Wrap(err, "failed to unmarshal response")
		}
	} else {
		result = map[string]interface{}{"success": true}
	}

	return result, nil
}

// ExtractField extracts a field from a nested map using dot notation
func ExtractField(data map[string]interface{}, fieldPath string) (interface{}, bool) {
	parts := strings.Split(fieldPath, ".")
	current := data

	for i, part := range parts {
		value, exists := current[part]
		if !exists {
			return nil, false
		}

		// If this is the last part, return the value
		if i == len(parts)-1 {
			return value, true
		}

		// Otherwise, continue navigating
		if nextMap, ok := value.(map[string]interface{}); ok {
			current = nextMap
		} else {
			return nil, false
		}
	}

	return nil, false
}

// ExtractFieldAsString extracts a field and converts it to string
func ExtractFieldAsString(data map[string]interface{}, fieldPath string) (string, bool) {
	value, exists := ExtractField(data, fieldPath)
	if !exists {
		return "", false
	}

	switch v := value.(type) {
	case string:
		return v, true
	case int, int32, int64, float32, float64:
		return fmt.Sprintf("%v", v), true
	default:
		// Try JSON marshaling as fallback
		if bytes, err := json.Marshal(v); err == nil {
			return string(bytes), true
		}
		return "", false
	}
}

// SetToken updates the authentication token
func (c *APIClient) SetToken(token string) {
	c.token = token
}

// GetToken returns the current authentication token
func (c *APIClient) GetToken() string {
	return c.token
}
