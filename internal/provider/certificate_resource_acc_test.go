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
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

func testAccCertificateGone(c *client.Client, id uint) error {
	_, err := c.GetCertificate(context.Background(), id)
	return err
}

// An unverified domain is enough: the declared certificate waits for it instead of failing the apply.
func TestAccCertificateACME(t *testing.T) {
	domain := os.Getenv("MIABI_ACC_DOMAIN")
	if domain == "" {
		t.Skip("MIABI_ACC_DOMAIN (a domain added to the test workspace) is required for certificate tests")
	}
	name := testAccName("tf-acc-cert")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckGone("miabi_certificate", testAccCertificateGone),
		Steps: []resource.TestStep{
			{
				Config: testAccCertificateACMEConfig(name, domain, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_certificate.test", "source", "acme"),
					resource.TestCheckResourceAttr("miabi_certificate.test", "acme.domain", domain),
					resource.TestCheckResourceAttr("miabi_certificate.test", "acme.wildcard", "true"),
					resource.TestCheckResourceAttr("miabi_certificate.test", "acme.auto_renew", "true"),
					resource.TestCheckResourceAttr("miabi_domain_certificate.test", "certificate_name", name),
					resource.TestCheckResourceAttrPair("miabi_domain_certificate.test", "certificate_id", "miabi_certificate.test", "id"),
					resource.TestCheckResourceAttrPair("data.miabi_certificate.by_name", "id", "miabi_certificate.test", "id"),
					resource.TestCheckResourceAttr("data.miabi_certificate.by_name", "wildcard", "true"),
				),
			},
			{
				Config: testAccCertificateACMEConfig(name, domain, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("miabi_certificate.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("miabi_certificate.test", "acme.auto_renew", "false"),
			},
			{
				ResourceName:            "miabi_certificate.test",
				ImportState:             true,
				ImportStateId:           name,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"status", "last_error"},
			},
			{
				ResourceName:      "miabi_domain_certificate.test",
				ImportState:       true,
				ImportStateId:     domain,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCertificateACMEConfig(name, domain string, autoRenew bool) string {
	return fmt.Sprintf(`
resource "miabi_certificate" "test" {
  name = %[1]q
  acme = {
    domain     = %[2]q
    wildcard   = true
    auto_renew = %[3]t
  }
}

resource "miabi_domain_certificate" "test" {
  domain         = %[2]q
  certificate_id = miabi_certificate.test.id
}

data "miabi_certificate" "by_name" { name = miabi_certificate.test.name }
`, name, domain, autoRenew)
}

func testAccKeyPair(t *testing.T, host string) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host, "*." + host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
}

// Importing needs a verified domain, which a throwaway acceptance domain is not.
func TestAccCertificateImported(t *testing.T) {
	domain := os.Getenv("MIABI_ACC_TLS_DOMAIN")
	if domain == "" {
		t.Skip("MIABI_ACC_TLS_DOMAIN (a verified domain in the test workspace) is required for imported certificate tests")
	}
	name := testAccName("tf-acc-tls")
	cert1, key1 := testAccKeyPair(t, domain)
	cert2, key2 := testAccKeyPair(t, domain)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckGone("miabi_certificate", testAccCertificateGone),
		Steps: []resource.TestStep{
			{
				Config: testAccCertificateImportConfig(name, cert1, key1, 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_certificate.test", "source", "imported"),
					resource.TestCheckResourceAttr("miabi_certificate.test", "status", "active"),
					resource.TestCheckResourceAttr("miabi_certificate.test", "common_name", domain),
					resource.TestCheckResourceAttr("miabi_certificate.test", "import.certificate", cert1),
				),
			},
			{
				Config: testAccCertificateImportConfig(name, cert1, key1, 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: testAccCertificateImportConfig(name, cert2, key2, 2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("miabi_certificate.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("miabi_certificate.test", "import.certificate", cert2),
			},
		},
	})
}

func testAccCertificateImportConfig(name, certPEM, keyPEM string, keyVersion int) string {
	return fmt.Sprintf(`
resource "miabi_secret" "key" {
  name             = "%[1]s-key"
  value_wo         = %[3]q
  value_wo_version = %[4]d
}

resource "miabi_certificate" "test" {
  name = %[1]q
  import = {
    certificate = %[2]q
    key_secret  = miabi_secret.key.name
  }
}
`, name, certPEM, keyPEM, keyVersion)
}
