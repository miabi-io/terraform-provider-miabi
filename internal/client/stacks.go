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

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

type Stack struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	ClusterID   uint   `json:"cluster_id"`
}

type StackCreate struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
	Location    string `json:"location,omitempty"`
}

type StackUpdate struct {
	DisplayName *string `json:"display_name,omitempty"`
	Description *string `json:"description,omitempty"`
}

func (c *Client) CreateStack(ctx context.Context, in StackCreate) (*Stack, error) {
	var s Stack
	return &s, c.do(ctx, http.MethodPost, c.ws("/stacks"), in, &s)
}

func (c *Client) GetStack(ctx context.Context, id uint) (*Stack, error) {
	var s Stack
	return &s, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/stacks/%d", id)), nil, &s)
}

func (c *Client) UpdateStack(ctx context.Context, id uint, in StackUpdate) (*Stack, error) {
	var s Stack
	return &s, c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/stacks/%d", id)), in, &s)
}

// DeleteStack detaches the stack's applications and keeps them.
func (c *Client) DeleteStack(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/stacks/%d", id)), nil, nil)
}

// ListStackEnv returns the shared variables; secret values come back masked.
func (c *Client) ListStackEnv(ctx context.Context, id uint) ([]AppEnvVar, error) {
	list := []AppEnvVar{}
	return list, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/stacks/%d/env", id)), nil, &list)
}

func (c *Client) SetStackEnv(ctx context.Context, id uint, v AppEnvVar) error {
	return c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/stacks/%d/env", id)), v, nil)
}

func (c *Client) DeleteStackEnv(ctx context.Context, id uint, key string) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/stacks/%d/env/%s", id, url.PathEscape(key))), nil, nil)
}

// DeployOutdatedStack starts a deployment of each member whose running release no longer matches its settings.
func (c *Client) DeployOutdatedStack(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/stacks/%d/deploy-outdated", id)), struct{}{}, nil)
}

func (c *Client) AddStackApp(ctx context.Context, stackID, appID uint) error {
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/stacks/%d/apps/%d", stackID, appID)), struct{}{}, nil)
}

func (c *Client) RemoveStackApp(ctx context.Context, stackID, appID uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/stacks/%d/apps/%d", stackID, appID)), nil, nil)
}

type GitRepository struct {
	ID               uint   `json:"id"`
	WorkspaceID      uint   `json:"workspace_id"`
	Name             string `json:"name"`
	DisplayName      string `json:"display_name"`
	URL              string `json:"url"`
	AuthType         string `json:"auth_type"`
	Username         string `json:"username"`
	SecretRef        string `json:"secret_ref"`
	HasSecret        bool   `json:"has_secret"`
	ConnectionStatus string `json:"connection_status"`
	ConnectionError  string `json:"connection_error"`
	UsedBy           []struct {
		Kind string `json:"kind"`
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"used_by"`
}

// GitRepositoryInput is sent whole on update: the server always writes username, and a blank secret keeps the stored one.
type GitRepositoryInput struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	URL         string `json:"url"`
	AuthType    string `json:"auth_type,omitempty"`
	Username    string `json:"username"`
	Secret      string `json:"secret,omitempty"`
}

func (c *Client) CreateGitRepository(ctx context.Context, in GitRepositoryInput) (*GitRepository, error) {
	var g GitRepository
	return &g, c.do(ctx, http.MethodPost, c.ws("/git-repositories"), in, &g)
}

func (c *Client) GetGitRepository(ctx context.Context, id uint) (*GitRepository, error) {
	var g GitRepository
	return &g, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/git-repositories/%d", id)), nil, &g)
}

func (c *Client) UpdateGitRepository(ctx context.Context, id uint, in GitRepositoryInput) (*GitRepository, error) {
	var g GitRepository
	return &g, c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/git-repositories/%d", id)), in, &g)
}

func (c *Client) DeleteGitRepository(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/git-repositories/%d", id)), nil, nil)
}
