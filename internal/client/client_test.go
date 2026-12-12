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
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestClient pre-resolves the workspace to skip the /me round-trip.
func newTestClient(t *testing.T, h http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{http: srv.Client(), baseURL: srv.URL, token: "mb_test", workspace: "7"}
}

func TestCreateVolumeUnwrapsEnvelope(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workspaces/7/volumes" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer mb_test" {
			t.Errorf("missing bearer auth, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":42,"name":"data","docker_name":"miabi_data","slug":"data"}}`))
	}))

	v, err := c.CreateVolume(context.Background(), VolumeCreate{Name: "data"})
	if err != nil {
		t.Fatalf("CreateVolume: %s", err)
	}
	if v.ID != 42 || v.Name != "data" || v.DockerName != "miabi_data" {
		t.Fatalf("unexpected volume: %+v", v)
	}
}

func TestErrorEnvelopeMapsToAPIError(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"success":false,"data":null,"error":{"status_code":409,"code":"in_use","message":"still mounted"}}`))
	}))

	err := c.DeleteVolume(context.Background(), 42)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !IsInUse(err) {
		t.Errorf("IsInUse = false, want true for: %v", err)
	}
	if IsNotFound(err) {
		t.Errorf("IsNotFound = true, want false for: %v", err)
	}
}

func TestNotFoundDetected(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":false,"data":null,"error":{"status_code":404,"code":"not_found","message":"gone"}}`))
	}))

	_, err := c.GetVolume(context.Background(), 1)
	if !IsNotFound(err) {
		t.Errorf("IsNotFound = false, want true for: %v", err)
	}
}

func TestGetSecretPagesAndMatchesByID(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("page") {
		case "1":
			// A full page that does not contain the target forces a second page.
			items := "["
			for i := 1; i <= 200; i++ {
				if i > 1 {
					items += ","
				}
				items += `{"id":` + itoa(i) + `,"name":"s","version":1}`
			}
			items += "]"
			_, _ = w.Write([]byte(`{"success":true,"data":` + items + `}`))
		default:
			_, _ = w.Write([]byte(`{"success":true,"data":[{"id":555,"name":"DB_PASSWORD","version":3}]}`))
		}
	}))

	s, err := c.GetSecret(context.Background(), 555)
	if err != nil {
		t.Fatalf("GetSecret: %s", err)
	}
	if s.Name != "DB_PASSWORD" || s.Version != 3 {
		t.Fatalf("unexpected secret: %+v", s)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(b[pos:])
}
