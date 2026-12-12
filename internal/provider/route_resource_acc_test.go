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
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

func TestAccRouteResource(t *testing.T) {
	domain := os.Getenv("MIABI_ACC_DOMAIN")
	if domain == "" {
		t.Skip("MIABI_ACC_DOMAIN (a domain added to the test workspace) is required for route tests")
	}
	name := testAccName("tf-acc-rt")
	// Mixed case on purpose: the server lowercases hosts, and the configured spelling must survive the apply.
	host := strings.ToUpper(name[:1]) + name[1:] + "." + domain
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckGone("miabi_route", func(c *client.Client, id uint) error {
			_, err := c.GetRoute(context.Background(), id)
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: testAccRouteConfig(name, host, `
  middlewares = [miabi_middleware.test.name]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_route.test", "name", name),
					resource.TestCheckResourceAttr("miabi_route.test", "hosts.0", host),
					resource.TestCheckResourceAttr("miabi_route.test", "path", "/"),
					resource.TestCheckResourceAttr("miabi_route.test", "middlewares.0", name),
					resource.TestCheckResourceAttr("miabi_route.test", "enabled", "true"),
					resource.TestCheckResourceAttrPair("miabi_route.test", "application_id", "miabi_application.test", "id"),
					resource.TestCheckResourceAttrPair("data.miabi_middleware.by_name", "id", "miabi_middleware.test", "id"),
					resource.TestCheckResourceAttr("data.miabi_middleware.by_name", "type", "rateLimit"),
				),
			},
			{
				Config: testAccRouteConfig(name, host, `
  methods = ["GET", "HEAD"]
  enabled = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_route.test", "methods.#", "2"),
					resource.TestCheckResourceAttr("miabi_route.test", "enabled", "false"),
					resource.TestCheckNoResourceAttr("miabi_route.test", "middlewares.#"),
				),
			},
			{
				ResourceName:            "miabi_route.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"status", "hosts"},
			},
			{
				ResourceName:            "miabi_route.test",
				ImportState:             true,
				ImportStateId:           name,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"status", "hosts"},
			},
		},
	})
}

func testAccRouteConfig(name, host, extra string) string {
	return fmt.Sprintf(`
resource "miabi_application" "test" {
  name   = %[1]q
  image  = "nginx"
  tag    = "1.27-alpine"
  deploy = false

  port {
    container_port = 80
  }
}

resource "miabi_middleware" "test" {
  name      = %[1]q
  type      = "rateLimit"
  rule_json = jsonencode({ unit = "minute", requestsPerUnit = 60 })
}

data "miabi_middleware" "by_name" { name = miabi_middleware.test.name }

resource "miabi_route" "test" {
  name           = %[1]q
  application_id = miabi_application.test.id
  hosts          = [%[2]q]
  tls_mode       = "none"
%[3]s
}
`, name, host, extra)
}
