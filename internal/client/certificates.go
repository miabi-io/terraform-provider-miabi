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
	"time"
)

const (
	KindCertificate = "certificates"
	KindDomain      = "domains"
)

// Certificate never carries the PEM or the key; an imported chain is tracked by its leaf serial.
type Certificate struct {
	ID             uint      `json:"id"`
	Name           string    `json:"name"`
	Source         string    `json:"source"`
	Status         string    `json:"status"`
	CommonName     string    `json:"common_name"`
	DNSNames       []string  `json:"dns_names"`
	Issuer         string    `json:"issuer"`
	NotAfter       time.Time `json:"not_after"`
	SerialHex      string    `json:"serial_hex"`
	RequestedNames []string  `json:"requested_names"`
	AutoRenew      bool      `json:"auto_renew"`
	LastError      string    `json:"last_error"`
}

func (c *Client) GetCertificate(ctx context.Context, id uint) (*Certificate, error) {
	var cert Certificate
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/certificates/%d", id)), nil, &cert); err != nil {
		return nil, err
	}
	return &cert, nil
}

func (c *Client) DeleteCertificate(ctx context.Context, id uint) error {
	return c.do(ctx, http.MethodDelete, c.ws(fmt.Sprintf("/certificates/%d", id)), nil, nil)
}

type Domain struct {
	ID              uint   `json:"id"`
	Name            string `json:"name"`
	TLSMode         string `json:"tls_mode"`
	Verified        bool   `json:"verified"`
	CertificateID   *uint  `json:"certificate_id"`
	CertificateName string `json:"certificate_name"`
}

func (c *Client) GetDomain(ctx context.Context, id uint) (*Domain, error) {
	var d Domain
	if err := c.do(ctx, http.MethodGet, c.ws(fmt.Sprintf("/domains/%d", id)), nil, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// SetDomainCertificate attaches certID to the domain, or detaches its certificate when certID is nil.
func (c *Client) SetDomainCertificate(ctx context.Context, domainID uint, certID *uint) (*Domain, error) {
	var d Domain
	body := map[string]any{"certificate_id": certID}
	if err := c.do(ctx, http.MethodPut, c.ws(fmt.Sprintf("/domains/%d/certificate", domainID)), body, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
