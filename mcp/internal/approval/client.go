// Package approval is a small client for the approval engine's REST API. It holds one signed-in
// user; the API decides what that user may see, so this module adds no permissions of its own.
package approval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// maxBody stops a wrong URL from filling memory.
const maxBody = 8 << 20

// ErrSignIn means the account was refused.
var ErrSignIn = errors.New("the approval engine refused the sign-in")

// APIError is an answer the API gave on purpose, such as a limit above the grade's own.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("the approval engine answered %d: %s", e.Status, e.Message)
}

// Client calls the API as one user. It is safe for concurrent use.
type Client struct {
	base, email, password string
	http                  *http.Client

	mu    sync.Mutex
	token string
}

// New returns a client for the engine at base, for example https://example.com.
func New(base, email, password string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"), email: email, password: password,
		http: &http.Client{Timeout: 30 * time.Second},
	}
}

// Base is the address of the engine, which also serves its web pages.
func (c *Client) Base() string { return c.base }

// Do sends a request and decodes the data field of the answer into out, which may be nil.
// An expired token is replaced once.
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	token, err := c.signIn(ctx, "")
	if err != nil {
		return err
	}
	err = c.send(ctx, method, path, token, body, out)
	var refused *APIError
	if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
		if token, err = c.signIn(ctx, token); err != nil {
			return err
		}
		err = c.send(ctx, method, path, token, body, out)
	}
	return err
}

// signIn returns the current token, or a new one when there is none or it equals stale.
func (c *Client) signIn(ctx context.Context, stale string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != stale {
		return c.token, nil
	}
	var login struct {
		Token string `json:"token"`
	}
	err := c.send(ctx, http.MethodPost, "/api/auth/login", "", map[string]string{"email": c.email, "password": c.password}, &login)
	var refused *APIError
	if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
		return "", ErrSignIn
	}
	if err != nil {
		return "", err
	}
	if login.Token == "" {
		return "", ErrSignIn
	}
	c.token = login.Token
	return c.token, nil
}

func (c *Client) send(ctx context.Context, method, path, token string, body, out any) error {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("the approval engine did not answer: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return fmt.Errorf("the approval engine's answer was cut off: %w", err)
	}

	var envelope struct {
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
		Error   any             `json:"error"`
	}
	bad := json.Unmarshal(raw, &envelope)
	if res.StatusCode >= 300 {
		message := envelope.Message
		if text, ok := envelope.Error.(string); ok && text != "" {
			message = strings.TrimPrefix(message+": "+text, ": ")
		}
		if message == "" {
			message = http.StatusText(res.StatusCode)
		}
		return &APIError{Status: res.StatusCode, Message: message}
	}
	if bad != nil {
		return fmt.Errorf("%s %s did not answer with JSON; is APPROVAL_URL right?", method, path)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("%s %s answered in a shape this server does not know: %w", method, path, err)
	}
	return nil
}
