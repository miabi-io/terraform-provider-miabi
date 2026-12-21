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

package provider

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

func testCertPEM(t *testing.T, serial int64, host string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestCertificateManifest(t *testing.T) {
	m := &certificateModel{
		Name: types.StringValue("shop-wildcard"),
		ACME: &certificateACMEModel{Domain: types.StringValue("shop.example.com"), Wildcard: types.BoolValue(true), AutoRenew: types.BoolValue(false)},
	}
	doc, err := certificateManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Kind     string
		Metadata struct{ Name string }
		Spec     map[string]map[string]any
	}
	if err := json.Unmarshal([]byte(doc), &got); err != nil {
		t.Fatal(err)
	}
	a := got.Spec["acme"]
	if got.Kind != "Certificate" || got.Metadata.Name != "shop-wildcard" || a["domain"] != "shop.example.com" || a["wildcard"] != true || a["autoRenew"] != false {
		t.Errorf("manifest = %s", doc)
	}
	if _, ok := got.Spec["import"]; ok {
		t.Error("an acme certificate must not carry an import block")
	}

	m = &certificateModel{
		Name:   types.StringValue("partner"),
		Import: &certificateImportModel{Certificate: types.StringValue("PEM"), KeySecret: types.StringValue("partner-key")},
	}
	doc, _ = certificateManifest(m)
	if err := json.Unmarshal([]byte(doc), &got); err != nil {
		t.Fatal(err)
	}
	if im := got.Spec["import"]; im["certificate"] != "PEM" || im["keySecretRef"] != "partner-key" {
		t.Errorf("manifest = %s", doc)
	}
}

func TestACMENames(t *testing.T) {
	tests := []struct {
		cert     client.Certificate
		domain   string
		wildcard bool
	}{
		{client.Certificate{RequestedNames: []string{"shop.example.com", "*.shop.example.com"}}, "shop.example.com", true},
		{client.Certificate{RequestedNames: []string{"*.shop.example.com", "Shop.example.com"}}, "shop.example.com", true},
		{client.Certificate{RequestedNames: []string{"shop.example.com"}}, "shop.example.com", false},
		{client.Certificate{DNSNames: []string{"*.shop.example.com"}}, "shop.example.com", true},
		{client.Certificate{CommonName: "shop.example.com"}, "shop.example.com", false},
	}
	for _, tt := range tests {
		d, w := acmeNames(&tt.cert)
		if d != tt.domain || w != tt.wildcard {
			t.Errorf("acmeNames(%+v) = %q, %v; want %q, %v", tt.cert, d, w, tt.domain, tt.wildcard)
		}
	}
}

func TestLeafSerialMatchesServerFormat(t *testing.T) {
	chain := testCertPEM(t, 0xabc123, "partner.example.com") + testCertPEM(t, 7, "ca.example.com")
	if got := leafSerial(chain); got != "abc123" {
		t.Errorf("leafSerial = %q", got)
	}
	if leafSerial("not a pem") != "" {
		t.Error("garbage should have no serial")
	}
}

func TestImportedCertificateDrift(t *testing.T) {
	pemA := testCertPEM(t, 0xa1, "partner.example.com")
	prior := certificateModel{Import: &certificateImportModel{Certificate: types.StringValue(pemA), KeySecret: types.StringValue("partner-key")}}
	var diags diag.Diagnostics

	m := certificateToModel(context.Background(), &client.Certificate{ID: 3, Name: "partner", Source: "imported", SerialHex: "a1"}, prior, &diags)
	if m.Import.Certificate.ValueString() != pemA || m.Import.KeySecret.ValueString() != "partner-key" {
		t.Errorf("an unchanged chain should keep the configured PEM: %+v", m.Import)
	}

	m = certificateToModel(context.Background(), &client.Certificate{ID: 3, Name: "partner", Source: "imported", SerialHex: "b2"}, prior, &diags)
	if m.Import.Certificate.ValueString() != "" {
		t.Error("a chain replaced outside Terraform should show as drift")
	}

	m = certificateToModel(context.Background(), &client.Certificate{ID: 3, Name: "partner", Source: "imported", SerialHex: "a1"}, certificateModel{}, &diags)
	if m.Import == nil || m.ACME != nil {
		t.Error("an imported read with no prior state should fill the import block")
	}
	if diags.HasError() {
		t.Fatal(diags)
	}
}

func TestACMECertificateKeepsConfiguredDomainCase(t *testing.T) {
	prior := certificateModel{ACME: &certificateACMEModel{Domain: types.StringValue("Shop.Example.com")}}
	var diags diag.Diagnostics
	m := certificateToModel(context.Background(), &client.Certificate{
		ID: 4, Name: "shop", Source: "acme", Status: "failed", AutoRenew: true,
		RequestedNames: []string{"shop.example.com", "*.shop.example.com"},
	}, prior, &diags)
	if m.ACME.Domain.ValueString() != "Shop.Example.com" || !m.ACME.Wildcard.ValueBool() || !m.ACME.AutoRenew.ValueBool() {
		t.Errorf("acme = %+v", m.ACME)
	}
	if m.NotAfter.ValueString() != "" {
		t.Error("an unissued certificate has no expiry")
	}
}
