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
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Volume has no UPDATE endpoint, so every settable field is ForceNew in the schema.
type Volume struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	DockerName  string `json:"docker_name"`
	ServerID    uint   `json:"server_id"`
	Node        string `json:"node"`
	SizeBytes   int64  `json:"size_bytes"`
	Driver      string `json:"driver"`
	AccessMode  string `json:"access_mode"`
	InUse       bool   `json:"in_use"`
}

type VolumeCreate struct {
	Name       string            `json:"name"`
	ServerID   uint              `json:"server_id,omitempty"`
	Location   string            `json:"location,omitempty"`
	Node       string            `json:"node,omitempty"`
	SizeMB     int               `json:"size_mb,omitempty"`
	Driver     string            `json:"driver,omitempty"`
	DriverOpts map[string]string `json:"driver_opts,omitempty"`
}

func (c *Client) CreateVolume(ctx context.Context, in VolumeCreate) (*Volume, error) {
	var v Volume
	if err := c.do(ctx, http.MethodPost, c.ws("/volumes"), in, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (c *Client) GetVolume(ctx context.Context, id uint) (*Volume, error) {
	var v Volume
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/volumes/%d", id)), nil, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (c *Client) ExpandVolume(ctx context.Context, id uint, sizeMB int) error {
	body := map[string]int{"size_mb": sizeMB}
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/volumes/%d/expand", id)), body, nil)
}

func (c *Client) DeleteVolume(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/volumes/%d", id)), nil, nil)
}

// Secret never carries the value; Version bumps on every rotation and is the drift signal.
type Secret struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     int    `json:"version"`
	Managed     bool   `json:"managed"`
}

type SecretCreate struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type SecretUpdate struct {
	Value       string `json:"value,omitempty"` // blank = keep stored value
	Description string `json:"description"`
}

func (c *Client) CreateSecret(ctx context.Context, in SecretCreate) (*Secret, error) {
	var s Secret
	if err := c.do(ctx, http.MethodPost, c.ws("/secrets"), in, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (c *Client) UpdateSecret(ctx context.Context, id uint, in SecretUpdate) (*Secret, error) {
	var s Secret
	if err := c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/secrets/%d", id)), in, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (c *Client) DeleteSecret(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/secrets/%d", id)), nil, nil)
}

// GetSecret pages the list endpoint (there is no GET-one) and returns a 404 APIError when the secret is absent.
func (c *Client) GetSecret(ctx context.Context, id uint) (*Secret, error) {
	const size = 100
	for page := 0; page < 1000; page++ {
		var list []Secret
		path := c.ws(fmt.Sprintf("/secrets?page=%d&size=%d", page, size))
		if err := c.do(ctx, http.MethodGet, path, nil, &list); err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].ID == id {
				return &list[i], nil
			}
		}
		if len(list) < size {
			break
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "secret not found"}
}

// Registry never carries the secret, so rotation is driven by the resource's secret_wo_version, not drift.
type Registry struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	Server      string `json:"server"`
	Username    string `json:"username"`
	HasSecret   bool   `json:"has_secret"`
}

type RegistryCreate struct {
	Name     string `json:"name"`
	Server   string `json:"server,omitempty"`
	Username string `json:"username,omitempty"`
	Secret   string `json:"secret"`
}

type RegistryUpdate struct {
	Name     string `json:"name,omitempty"`
	Server   string `json:"server,omitempty"`
	Username string `json:"username,omitempty"`
	Secret   string `json:"secret,omitempty"` // blank = keep the stored secret
}

func (c *Client) CreateRegistry(ctx context.Context, in RegistryCreate) (*Registry, error) {
	var r Registry
	if err := c.do(ctx, http.MethodPost, c.ws("/registries"), in, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) GetRegistry(ctx context.Context, id uint) (*Registry, error) {
	var r Registry
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/registries/%d", id)), nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) UpdateRegistry(ctx context.Context, id uint, in RegistryUpdate) (*Registry, error) {
	var r Registry
	if err := c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/registries/%d", id)), in, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) DeleteRegistry(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/registries/%d", id)), nil, nil)
}

// DatabaseInstance has no UPDATE endpoint, so name, engine, version and placement are ForceNew.
type DatabaseInstance struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	Engine      string `json:"engine"`
	Version     string `json:"version"`
	Status      string `json:"status"`
	ServerID    uint   `json:"server_id"`
	Node        string `json:"node"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	AdminUser   string `json:"admin_user"`
	Upgrade     *struct {
		ToVersion string `json:"to_version"`
		Phase     string `json:"phase"`
		Error     string `json:"error"`
	} `json:"upgrade"`
}

type DatabaseInstanceCreate struct {
	Name     string `json:"name"`
	Engine   string `json:"engine"`
	Version  string `json:"version,omitempty"`
	ServerID uint   `json:"server_id,omitempty"`
	Location string `json:"location,omitempty"`
	Node     string `json:"node,omitempty"`
	SizeMB   int    `json:"size_mb,omitempty"`
}

func (c *Client) CreateDatabaseInstance(ctx context.Context, in DatabaseInstanceCreate) (*DatabaseInstance, error) {
	var d DatabaseInstance
	if err := c.do(ctx, http.MethodPost, c.ws("/databases"), in, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) GetDatabaseInstance(ctx context.Context, id uint) (*DatabaseInstance, error) {
	var d DatabaseInstance
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/databases/%d", id)), nil, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) StopDatabaseInstance(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/databases/%d/stop", id)), nil, nil)
}

func (c *Client) UpgradeDatabaseInstance(ctx context.Context, id uint, version string) error {
	body := map[string]any{"version": version, "stop_apps": false}
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/databases/%d/upgrade", id)), body, nil)
}

func (c *Client) DeleteDatabaseInstance(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/databases/%d", id)), nil, nil)
}

// Database has no GET-one or UPDATE endpoint, so reads page the list and all fields are ForceNew.
type Database struct {
	ID            uint   `json:"id"`
	UID           string `json:"uid"`
	WorkspaceID   uint   `json:"workspace_id"`
	InstanceID    uint   `json:"instance_id"`
	Name          string `json:"name"`
	Username      string `json:"username"`
	Status        string `json:"status"`
	ApplicationID *uint  `json:"application_id,omitempty"`
	EnvPrefix     string `json:"env_prefix,omitempty"`
}

type DatabaseCreate struct {
	Name          string `json:"name"`
	ApplicationID *uint  `json:"application_id,omitempty"`
}

func (c *Client) CreateDatabase(ctx context.Context, instanceID uint, in DatabaseCreate) (*Database, error) {
	var out struct {
		Database Database `json:"database"`
	}
	if err := c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/databases/%d/databases", instanceID)), in, &out); err != nil {
		return nil, err
	}
	return &out.Database, nil
}

func (c *Client) GetDatabase(ctx context.Context, instanceID, id uint) (*Database, error) {
	var list []Database
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/databases/%d/databases", instanceID)), nil, &list); err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "database not found"}
}

func (c *Client) DeleteDatabase(ctx context.Context, instanceID, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/databases/%d/databases/%d", instanceID, id)), nil, nil)
}

// AppDatabase.ID is the instance's own id when Kind is "instance" (a whole linked instance such as Redis).
type AppDatabase struct {
	ID         uint              `json:"id"`
	Kind       string            `json:"kind"`
	InstanceID uint              `json:"instance_id"`
	EnvPrefix  string            `json:"env_prefix,omitempty"`
	EnvMap     map[string]string `json:"env_map,omitempty"`
	EnvVars    []string          `json:"env_vars,omitempty"`
}

type DatabaseLink struct {
	EnvPrefix string            `json:"env_prefix"`
	EnvMap    map[string]string `json:"env_map,omitempty"`
}

func (c *Client) AppDatabases(ctx context.Context, appID uint) ([]AppDatabase, error) {
	var list []AppDatabase
	return list, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/apps/%d/databases", appID)), nil, &list)
}

// LinkDatabase links the whole instance (Redis) when databaseID is 0; re-linking updates the env vars.
func (c *Client) LinkDatabase(ctx context.Context, appID, instanceID, databaseID uint, in DatabaseLink) error {
	return c.do(ctx, http.MethodPut, c.ws(linkPath(appID, instanceID, databaseID)), in, nil)
}

func (c *Client) UnlinkDatabase(ctx context.Context, appID, instanceID, databaseID uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(linkPath(appID, instanceID, databaseID)), nil, nil)
}

func linkPath(appID, instanceID, databaseID uint) string {
	if databaseID == 0 {
		return fmt.Sprintf("/apps/%d/database-instances/%d", appID, instanceID)
	}
	return fmt.Sprintf("/apps/%d/databases/%d", appID, databaseID)
}

type Application struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	WorkspaceID uint   `json:"workspace_id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	SourceType  string `json:"source_type"`
	Image       string `json:"image"`
	Tag         string `json:"tag"`
	GitRepo     string `json:"git_repo"`
	GitRef      string `json:"git_ref"`
	BuildMethod string `json:"build_method"`
	// Builder, Buildpacks and BuildEnv are not managed; they are read so a source change can carry them over.
	GitRepositoryID *uint             `json:"git_repository_id"`
	Builder         string            `json:"builder"`
	Buildpacks      []string          `json:"buildpacks"`
	BuildEnv        map[string]string `json:"build_env"`
	SourcePath      string            `json:"source_path"`
	Dockerfile      string            `json:"dockerfile"`
	BuildTarget     string            `json:"build_target"`
	BuildArgs       map[string]string `json:"build_args"`
	Command         []string          `json:"command"`
	Entrypoint      []string          `json:"entrypoint"`
	MiabiEnvOff     bool              `json:"miabi_env_disabled"`
	MemoryBytes     int64             `json:"memory_bytes"`
	NanoCPUs        int64             `json:"nano_cpus"`
	GPUCount        int64             `json:"gpu_count"`
	GPUKind         string            `json:"gpu_kind"`
	GPUCaps         []string          `json:"gpu_capabilities"`
	RunAsUser       string            `json:"run_as_user"`
	RestartPolicy   string            `json:"restart_policy"`
	RuntimeKind     string            `json:"runtime_kind"`
	Replicas        int64             `json:"replicas"`
	Port            int64             `json:"port"`
	Ports           []AppPort         `json:"ports"`
	Status          string            `json:"status"`
	ServerID        uint              `json:"server_id"`
	Node            string            `json:"node"`
	ExternalLabel   string            `json:"external_label"`
	RegistryID      *uint             `json:"registry_id"`
	StackID         *uint             `json:"stack_id"`
	Mounts          []AppMount        `json:"mounts"`
	Warnings        []string          `json:"warnings"`
}

type AppMount struct {
	VolumeID   uint   `json:"volume_id"`
	DockerName string `json:"docker_name"`
	Path       string `json:"path"`
}

type AppPort struct {
	ContainerPort int64  `json:"container_port"`
	Protocol      string `json:"protocol,omitempty"`
	Scheme        string `json:"scheme,omitempty"`
	Name          string `json:"name,omitempty"`
}

type AppCreate struct {
	DisplayName     string            `json:"display_name"`
	Name            string            `json:"name"`
	SourceType      string            `json:"source_type,omitempty"`
	Image           string            `json:"image,omitempty"`
	Tag             string            `json:"tag,omitempty"`
	GitRepo         string            `json:"git_repo,omitempty"`
	GitRef          string            `json:"git_ref,omitempty"`
	BuildMethod     string            `json:"build_method,omitempty"`
	SourcePath      string            `json:"source_path,omitempty"`
	Dockerfile      string            `json:"dockerfile,omitempty"`
	BuildTarget     string            `json:"build_target,omitempty"`
	BuildArgs       map[string]string `json:"build_args,omitempty"`
	ServerID        uint              `json:"server_id,omitempty"`
	Location        string            `json:"location,omitempty"`
	Node            string            `json:"node,omitempty"`
	Command         []string          `json:"command,omitempty"`
	Entrypoint      []string          `json:"entrypoint,omitempty"`
	MemoryBytes     int64             `json:"memory_bytes,omitempty"`
	NanoCPUs        int64             `json:"nano_cpus,omitempty"`
	GPUCount        int64             `json:"gpu_count,omitempty"`
	GPUKind         string            `json:"gpu_kind,omitempty"`
	GPUCaps         []string          `json:"gpu_capabilities,omitempty"`
	RunAsUser       string            `json:"run_as_user,omitempty"`
	RestartPolicy   string            `json:"restart_policy,omitempty"`
	RuntimeKind     string            `json:"runtime_kind,omitempty"`
	Replicas        int64             `json:"replicas,omitempty"`
	Ports           []AppPort         `json:"ports,omitempty"`
	Port            int64             `json:"port,omitempty"`
	RegistryID      *uint             `json:"registry_id,omitempty"`
	StackID         *uint             `json:"stack_id,omitempty"`
	GitRepositoryID *uint             `json:"git_repository_id,omitempty"`
}

// AppUpdate is a PATCH: the server changes only the keys sent, so omitempty means "leave alone".
type AppUpdate struct {
	DisplayName string    `json:"display_name,omitempty"`
	Image       string    `json:"image,omitempty"`
	Tag         string    `json:"tag,omitempty"`
	Command     *[]string `json:"command,omitempty"`
	// An empty list restores the image's ENTRYPOINT; [""] clears it.
	Entrypoint  *[]string          `json:"entrypoint,omitempty"`
	MiabiEnv    *bool              `json:"miabi_env,omitempty"`
	SourcePath  *string            `json:"source_path,omitempty"`
	Dockerfile  *string            `json:"dockerfile,omitempty"`
	BuildTarget *string            `json:"build_target,omitempty"`
	BuildArgs   *map[string]string `json:"build_args,omitempty"`
	MemoryBytes int64              `json:"memory_bytes"`
	NanoCPUs    int64              `json:"nano_cpus"`
	GPUCount    int64              `json:"gpu_count"`
	GPUKind     string             `json:"gpu_kind"`
	GPUCaps     []string           `json:"gpu_capabilities"`
	// Sent empty on purpose: "" restores the image's own user.
	RunAsUser     string `json:"run_as_user"`
	RestartPolicy string `json:"restart_policy,omitempty"`
	Replicas      int64  `json:"replicas,omitempty"`
	// The server assigns registry_id unconditionally, so a null must be sent to clear it.
	RegistryID *uint      `json:"registry_id"`
	Node       *string    `json:"node,omitempty"`
	Ports      *[]AppPort `json:"ports,omitempty"`
	Port       *int64     `json:"port,omitempty"`
}

func (c *Client) CreateApp(ctx context.Context, in AppCreate) (*Application, error) {
	var a Application
	if err := c.do(ctx, http.MethodPost, c.ws("/apps"), in, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

func (c *Client) GetApp(ctx context.Context, id uint) (*Application, error) {
	var a Application
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/apps/%d", id)), nil, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

func (c *Client) UpdateApp(ctx context.Context, id uint, in AppUpdate) (*Application, error) {
	var a Application
	if err := c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/apps/%d", id)), in, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// SetAppMiabiEnv sends only miabi_env, since UpdateApp always sends the limits and registry.
func (c *Client) SetAppMiabiEnv(ctx context.Context, id uint, on bool) error {
	return c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/apps/%d", id)), map[string]bool{"miabi_env": on}, nil)
}

// AppSource is sent whole: the API clears the other source's fields, so a partial body would leave the app describing both.
type AppSource struct {
	SourceType string `json:"source_type"`

	Image      string `json:"image,omitempty"`
	Tag        string `json:"tag,omitempty"`
	RegistryID *uint  `json:"registry_id"`

	GitRepo         string            `json:"git_repo,omitempty"`
	GitRef          string            `json:"git_ref,omitempty"`
	GitRepositoryID *uint             `json:"git_repository_id"`
	BuildMethod     string            `json:"build_method,omitempty"`
	Builder         string            `json:"builder,omitempty"`
	Buildpacks      []string          `json:"buildpacks,omitempty"`
	BuildEnv        map[string]string `json:"build_env,omitempty"`
	SourcePath      string            `json:"source_path,omitempty"`
	Dockerfile      string            `json:"dockerfile,omitempty"`
	BuildTarget     string            `json:"build_target,omitempty"`
	BuildArgs       map[string]string `json:"build_args,omitempty"`
}

type AppSourceResult struct {
	Application Application `json:"application"`
	Change      struct {
		From             string `json:"from"`
		To               string `json:"to"`
		Switched         bool   `json:"switched"`
		PipelineRemoved  bool   `json:"pipeline_removed"`
		RedeployRequired bool   `json:"redeploy_required"`
	} `json:"change"`
}

// SetAppSource switches image/Git in place, so a source change keeps domains, env, volumes, databases and history.
func (c *Client) SetAppSource(ctx context.Context, id uint, in AppSource) (*AppSourceResult, error) {
	var res AppSourceResult
	if err := c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/apps/%d/source", id)), in, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (c *Client) DeleteApp(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/apps/%d", id)), nil, nil)
}

func (c *Client) StopApp(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/apps/%d/stop", id)), nil, nil)
}

func (c *Client) ChangeAppRuntime(ctx context.Context, id uint, runtime string, replicas int64) error {
	body := map[string]any{"runtime": runtime}
	if replicas > 0 {
		body["replicas"] = replicas
	}
	return c.do(ctx, http.MethodPost, c.ws(fmt.Sprintf("/apps/%d/runtime", id)), body, nil)
}

type AppEnvVar struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsSecret bool   `json:"is_secret"`
}

// ListAppEnv returns the app's variables; secret values come back masked.
func (c *Client) ListAppEnv(ctx context.Context, appID uint) ([]AppEnvVar, error) {
	list := []AppEnvVar{}
	return list, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/apps/%d/env", appID)), nil, &list)
}

func (c *Client) SetAppEnv(ctx context.Context, appID uint, v AppEnvVar) error {
	return c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/apps/%d/env", appID)), v, nil)
}

func (c *Client) DeleteAppEnv(ctx context.Context, appID uint, key string) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/apps/%d/env/%s", appID, url.PathEscape(key))), nil, nil)
}

type Deployment struct {
	ID     uint   `json:"id"`
	Status string `json:"status"`
	Error  string `json:"error"`
}

// Settled matches the server's own wait: canary counts, because a canary waits on a person.
func (d *Deployment) Settled() bool {
	switch d.Status {
	case "succeeded", "failed", "canary":
		return true
	}
	return false
}

// DeployResult is either a direct deployment or, for a Git app with a pipeline, a pipeline run.
type DeployResult struct {
	Kind string `json:"kind"`
	Run  *struct {
		ID     uint   `json:"id"`
		Status string `json:"status"`
	} `json:"run"`
	Deployment
}

// DeployApp starts a deployment and lets the server wait up to waitSecs (max 900) for it to settle.
func (c *Client) DeployApp(ctx context.Context, appID uint, waitSecs int) (*DeployResult, error) {
	var out DeployResult
	waitSecs = min(waitSecs, 900)
	path := c.ws(fmt.Sprintf("/apps/%d/deploy?wait=%d", appID, waitSecs))
	if err := c.doTimeout(ctx, time.Duration(waitSecs)*time.Second+requestTimeout, http.MethodPost, path, struct{}{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListDeployments returns the app's deployments, newest first.
func (c *Client) ListDeployments(ctx context.Context, appID uint) ([]Deployment, error) {
	var list []Deployment
	return list, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/apps/%d/deployments", appID)), nil, &list)
}

func (c *Client) GetDeployment(ctx context.Context, appID, id uint) (*Deployment, error) {
	var d Deployment
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/apps/%d/deployments/%d", appID, id)), nil, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) AttachVolume(ctx context.Context, appID, volumeID uint, path string) error {
	body := struct {
		VolumeID uint   `json:"volume_id"`
		Path     string `json:"path"`
	}{VolumeID: volumeID, Path: path}
	return c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/apps/%d/volumes", appID)), body, nil)
}

func (c *Client) DetachVolume(ctx context.Context, appID, volumeID uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/apps/%d/volumes/%d", appID, volumeID)), nil, nil)
}

// RedactedSentinel replaces secret rule fields in API responses, so a Read must not let it overwrite the configuration.
const RedactedSentinel = "***"

// Middleware.Rule is free-form because the gateway's catalogue owns its shape; secret fields come back redacted.
type Middleware struct {
	ID          uint           `json:"id"`
	WorkspaceID uint           `json:"workspace_id"`
	Name        string         `json:"name"`
	DisplayName string         `json:"display_name"`
	Type        string         `json:"type"`
	Paths       []string       `json:"paths,omitempty"`
	Rule        map[string]any `json:"rule,omitempty"`
}

type MiddlewareCreate struct {
	Name        string         `json:"name"`
	DisplayName string         `json:"display_name,omitempty"`
	Type        string         `json:"type"`
	Paths       []string       `json:"paths,omitempty"`
	Rule        map[string]any `json:"rule,omitempty"`
}

type MiddlewareUpdate struct {
	Name  string         `json:"name,omitempty"`
	Type  string         `json:"type,omitempty"`
	Paths []string       `json:"paths"`
	Rule  map[string]any `json:"rule"`
}

func (c *Client) CreateMiddleware(ctx context.Context, in MiddlewareCreate) (*Middleware, error) {
	var m Middleware
	if err := c.do(ctx, http.MethodPost, c.ws("/middlewares"), in, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (c *Client) GetMiddleware(ctx context.Context, id uint) (*Middleware, error) {
	var m Middleware
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/middlewares/%d", id)), nil, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateMiddleware always sends paths and rule: omitted on PATCH they read as "leave alone", so a cleared field would never reach the gateway.
func (c *Client) UpdateMiddleware(ctx context.Context, id uint, in MiddlewareUpdate) (*Middleware, error) {
	var m Middleware
	if err := c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/middlewares/%d", id)), in, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (c *Client) DeleteMiddleware(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/middlewares/%d", id)), nil, nil)
}

type Workspace struct {
	ID          uint   `json:"id"`
	UID         string `json:"uid"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

// CurrentWorkspace reads the workspace the client is bound to; Role stays empty for a workspace-scoped key, which may not list workspaces.
func (c *Client) CurrentWorkspace(ctx context.Context) (*Workspace, error) {
	var w Workspace
	if err := c.do(ctx, http.MethodGet, c.ws(""), nil, &w); err != nil {
		return nil, err
	}
	var list []Workspace
	if err := c.do(ctx, http.MethodGet, "/api/v1/workspaces", nil, &list); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden {
			return &w, nil
		}
		return nil, err
	}
	for _, m := range list {
		if m.ID == w.ID {
			w.Role = m.Role
		}
	}
	return &w, nil
}

type CronJob struct {
	ID                uint     `json:"id"`
	UID               string   `json:"uid"`
	ApplicationID     uint     `json:"application_id"`
	Name              string   `json:"name"`
	DisplayName       string   `json:"display_name,omitempty"`
	Schedule          string   `json:"schedule"`
	Command           []string `json:"command"`
	Entrypoint        []string `json:"entrypoint,omitempty"`
	Image             string   `json:"image,omitempty"`
	RegistryID        *uint    `json:"registry_id,omitempty"`
	RunAsUser         string   `json:"run_as_user,omitempty"`
	TimeoutSecs       int      `json:"timeout_secs"`
	Enabled           bool     `json:"enabled"`
	ConcurrencyPolicy string   `json:"concurrency_policy"`
	HistoryLimit      int      `json:"history_limit"`
	// The server's PUT replaces both, so an unmanaged env is sent back as read; a masked secret keeps its stored value.
	Env        []JobEnvVar `json:"env"`
	InheritEnv *bool       `json:"inherit_env,omitempty"`
}

// JobEnvMask stands in for a secret value in responses; sending it back keeps the stored value.
const JobEnvMask = "••••••••"

type JobEnvVar struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsSecret bool   `json:"is_secret,omitempty"`
}

func (c *Client) CreateCronJob(ctx context.Context, in CronJob) (*CronJob, error) {
	var out CronJob
	return &out, c.do(ctx, http.MethodPost, c.ws("/cronjobs"), in, &out)
}

func (c *Client) GetCronJob(ctx context.Context, id uint) (*CronJob, error) {
	var out CronJob
	return &out, c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/cronjobs/%d", id)), nil, &out)
}

func (c *Client) UpdateCronJob(ctx context.Context, id uint, in CronJob) (*CronJob, error) {
	var out CronJob
	return &out, c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/cronjobs/%d", id)), in, &out)
}

func (c *Client) DeleteCronJob(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/cronjobs/%d", id)), nil, nil)
}

type JobDefinition struct {
	ID            uint        `json:"id"`
	ApplicationID uint        `json:"application_id"`
	Name          string      `json:"name"`
	Command       []string    `json:"command"`
	Entrypoint    []string    `json:"entrypoint,omitempty"`
	Image         string      `json:"image,omitempty"`
	RunAsUser     string      `json:"run_as_user,omitempty"`
	TimeoutSecs   int         `json:"timeout_secs"`
	RunPolicy     string      `json:"run_policy"`
	WaitForDeploy bool        `json:"wait_for_deploy"`
	HistoryLimit  int         `json:"history_limit"`
	BackoffLimit  int         `json:"backoff_limit"`
	Env           []JobEnvVar `json:"env"`
	InheritEnv    *bool       `json:"inherit_env"`
	LastStatus    string      `json:"last_status,omitempty"`
}

func (c *Client) FindJobDefinition(ctx context.Context, appID uint, name string) (*JobDefinition, error) {
	var list []JobDefinition
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/job-definitions?app_id=%d", appID)), nil, &list); err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Name == name {
			return &list[i], nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "job not found"}
}

// ApplyManifest converges, or with del removes, the resources a manifest bundle names.
func (c *Client) ApplyManifest(ctx context.Context, manifest string, del bool) error {
	var out struct {
		Failures []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Error string `json:"error"`
		} `json:"failures"`
	}
	body := map[string]any{"manifests": manifest, "delete": del}
	if err := c.do(ctx, http.MethodPost, c.ws("/apply"), body, &out); err != nil {
		return err
	}
	if len(out.Failures) > 0 {
		f := out.Failures[0]
		return fmt.Errorf("%s %q: %s", f.Kind, f.Name, f.Error)
	}
	return nil
}

type Route struct {
	ID                uint     `json:"id"`
	Name              string   `json:"name"`
	DisplayName       string   `json:"display_name"`
	ApplicationID     uint     `json:"application_id"`
	Path              string   `json:"path"`
	Hosts             []string `json:"hosts"`
	Methods           []string `json:"methods"`
	Middlewares       []string `json:"middlewares"`
	Rewrite           string   `json:"rewrite"`
	TargetPort        int64    `json:"target_port"`
	TLSMode           string   `json:"tls_mode"`
	CertificateID     *uint    `json:"certificate_id"`
	Enabled           bool     `json:"enabled"`
	ExploitProtection bool     `json:"exploit_protection"`
	Generated         bool     `json:"generated"`
	Status            string   `json:"status"`
	StatusReason      string   `json:"status_reason"`
}

// RouteInput is sent whole on update: the server replaces hosts, methods, middlewares, rewrite and port.
type RouteInput struct {
	Name              string   `json:"name,omitempty"`
	DisplayName       string   `json:"display_name,omitempty"`
	ApplicationID     uint     `json:"application_id,omitempty"`
	Path              string   `json:"path,omitempty"`
	Hosts             []string `json:"hosts"`
	Methods           []string `json:"methods"`
	Middlewares       []string `json:"middlewares"`
	Rewrite           string   `json:"rewrite"`
	TargetPort        int64    `json:"target_port"`
	TLSMode           string   `json:"tls_mode,omitempty"`
	CertificateID     *uint    `json:"certificate_id"`
	Enabled           *bool    `json:"enabled,omitempty"`
	ExploitProtection *bool    `json:"exploit_protection,omitempty"`
}

func (c *Client) CreateRoute(ctx context.Context, in RouteInput) (*Route, error) {
	var r Route
	if err := c.do(ctx, http.MethodPost, c.ws("/routes"), in, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) GetRoute(ctx context.Context, id uint) (*Route, error) {
	var r Route
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/routes/%d", id)), nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) UpdateRoute(ctx context.Context, id uint, in RouteInput) (*Route, error) {
	var r Route
	if err := c.do(ctx, http.MethodPatch, c.ws(fmt.Sprintf("/routes/%d", id)), in, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) DeleteRoute(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/routes/%d", id)), nil, nil)
}

// Collections that can be looked up by name; every name is unique in its workspace.
const (
	KindApplication      = "apps"
	KindVolume           = "volumes"
	KindDatabaseInstance = "databases"
	KindSecret           = "secrets"
	KindRegistry         = "registries"
	KindMiddleware       = "middlewares"
	KindRoute            = "routes"
	KindCronJob          = "cronjobs"
	KindStack            = "stacks"
	KindGitRepository    = "git-repositories"
)

// LookupID resolves a workspace-unique name to its id through the collection's list endpoint.
func (c *Client) LookupID(ctx context.Context, kind, name string) (uint, error) {
	return c.lookupIn(ctx, c.ws("/"+kind), kind, name)
}

// LookupDatabaseID resolves a logical database's name, unique on its instance.
func (c *Client) LookupDatabaseID(ctx context.Context, instanceID uint, name string) (uint, error) {
	return c.lookupIn(ctx, c.ws(fmt.Sprintf("/databases/%d/databases", instanceID)), "database", name)
}

func (c *Client) lookupIn(ctx context.Context, base, kind, name string) (uint, error) {
	const size = 100
	seen := map[uint]bool{}
	for page := 0; page < 1000; page++ {
		var list []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s?page=%d&size=%d", base, page, size), nil, &list); err != nil {
			return 0, err
		}
		fresh := false
		for _, item := range list {
			if item.Name == name {
				return item.ID, nil
			}
			if !seen[item.ID] {
				seen[item.ID], fresh = true, true
			}
		}
		// An unpaged collection returns everything on every page, so a page with nothing new is the end.
		if len(list) < size || !fresh {
			break
		}
	}
	return 0, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: fmt.Sprintf("no %s named %q", strings.TrimSuffix(kind, "s"), name)}
}
