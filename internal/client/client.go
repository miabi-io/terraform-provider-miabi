/*
 * Copyright 2026 Jonas Kaninda
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

// Package client imports nothing from miabi/internal: the public /api/v1 HTTP API is the only contract.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var Version = "dev"

type Client struct {
	http      *http.Client
	baseURL   string // no trailing slash
	token     string
	workspace string // resolved workspace ref the API accepts (id / uid / slug)
}

type Config struct {
	Server    string
	Token     string
	Workspace string // slug, numeric id, uid, or "current" (the token's bound workspace)
}

// New calls /me to validate the token and, for an empty or "current" workspace, resolve the bound one.
func New(ctx context.Context, cfg Config) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.Server), "/")
	if base == "" {
		return nil, errors.New("miabi: server is required")
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("miabi: token is required")
	}
	c := &Client{
		http:    &http.Client{},
		baseURL: base,
		token:   strings.TrimSpace(cfg.Token),
	}

	me, err := c.Me(ctx)
	if err != nil {
		return nil, fmt.Errorf("authenticate with Miabi: %w", err)
	}

	ws := strings.TrimSpace(cfg.Workspace)
	if ws == "" || strings.EqualFold(ws, "current") {
		if me.Auth.WorkspaceID == nil || *me.Auth.WorkspaceID == 0 {
			return nil, errors.New("miabi: workspace is \"current\" but the token is not bound to a workspace; set provider.workspace to a slug or id")
		}
		c.workspace = fmt.Sprintf("%d", *me.Auth.WorkspaceID)
	} else {
		c.workspace = ws
	}
	return c, nil
}

func (c *Client) Workspace() string { return c.workspace }

type APIError struct {
	StatusCode int    `json:"status_code"`
	Code       string `json:"code"` // stable machine code, e.g. "in_use", "not_found"
	Message    string `json:"message"`
	Detail     string `json:"error"`

	Unsupported bool `json:"-"`
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = e.Detail
	}
	if e.Code != "" {
		return fmt.Sprintf("%s: %s", e.Code, msg)
	}
	return msg
}

func IsNotFound(err error) bool {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.StatusCode == http.StatusNotFound && !ae.Unsupported
	}
	return false
}

func IsInUse(err error) bool {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.StatusCode == http.StatusConflict
	}
	return false
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *APIError       `json:"error"`
}

const requestTimeout = 60 * time.Second

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	return c.doTimeout(ctx, requestTimeout, method, path, body, out)
}

// doTimeout bounds one request; calls the server holds open (deploy ?wait=) pass a longer timeout.
func (c *Client) doTimeout(ctx context.Context, timeout time.Duration, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "terraform-provider-miabi/"+Version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	var env envelope
	// Hard errors (proxies, etc.) are not always an envelope, so a decode miss falls back to the raw body.
	_ = json.Unmarshal(raw, &env)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if env.Error != nil {
			if env.Error.StatusCode == 0 {
				env.Error.StatusCode = resp.StatusCode
			}
			// An unknown endpoint must not read as a deleted resource, or a server too old for the provider empties the state.
			if env.Error.StatusCode == http.StatusNotFound && env.Error.Message == "route not found" && !strings.Contains(path, "/routes/") {
				env.Error.Unsupported = true
				env.Error.Message = fmt.Sprintf("%s %s is not served by this Miabi server; upgrade Miabi", method, strings.SplitN(path, "?", 2)[0])
			}
			return env.Error
		}
		return &APIError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
	}

	if out == nil {
		return nil
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("decode response data: %w", err)
	}
	return nil
}

func (c *Client) ws(suffix string) string {
	return "/api/v1/workspaces/" + url.PathEscape(c.workspace) + suffix
}

type Me struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Auth     struct {
		Method      string   `json:"method"`
		APIKeyID    *uint    `json:"api_key_id"`
		WorkspaceID *uint    `json:"workspace_id"`
		Scopes      []string `json:"scopes"`
	} `json:"auth"`
}

func (c *Client) Me(ctx context.Context) (*Me, error) {
	var me Me
	if err := c.do(ctx, http.MethodGet, "/api/v1/me", nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}

func Poll(ctx context.Context, interval, timeout time.Duration, check func() (bool, error)) error {
	deadline := time.After(timeout)
	for {
		done, err := check()
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return fmt.Errorf("timed out after %s", timeout)
		case <-time.After(interval):
		}
	}
}
