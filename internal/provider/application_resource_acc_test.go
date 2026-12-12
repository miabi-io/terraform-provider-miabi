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
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

func TestAccApplicationResource(t *testing.T) {
	name := testAccName("tf-acc-app")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckGone("miabi_application", func(c *client.Client, id uint) error {
			_, err := c.GetApp(context.Background(), id)
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: testAccApplicationConfig(name, "1.27-alpine", `
  env = {
    GREETING = "hello"
    KEEP     = "1"
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_application.test", "name", name),
					resource.TestCheckResourceAttr("miabi_application.test", "display_name", name),
					resource.TestCheckResourceAttr("miabi_application.test", "status", "running"),
					resource.TestCheckResourceAttr("miabi_application.test", "tag", "1.27-alpine"),
					resource.TestCheckResourceAttr("miabi_application.test", "primary_port", "80"),
					resource.TestCheckResourceAttr("miabi_application.test", "port.#", "1"),
					resource.TestCheckResourceAttr("miabi_application.test", "env.GREETING", "hello"),
					testAccCheckAppEnv("miabi_application.test", map[string]string{"GREETING": "hello", "KEEP": "1"}, nil),
				),
			},
			{
				Config: testAccApplicationConfig(name, "1.28-alpine", `
  env = {
    GREETING = "bonjour"
  }
  secret_env = {
    API_TOKEN = "s3cret"
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_application.test", "status", "running"),
					resource.TestCheckResourceAttr("miabi_application.test", "tag", "1.28-alpine"),
					resource.TestCheckResourceAttr("miabi_application.test", "env.%", "1"),
					resource.TestCheckResourceAttr("miabi_application.test", "secret_env.%", "1"),
					testAccCheckAppEnv("miabi_application.test", map[string]string{"GREETING": "bonjour"}, []string{"KEEP"}),
				),
			},
			{
				ResourceName:      "miabi_application.test",
				ImportState:       true,
				ImportStateVerify: true,
				// Imported env, ports and mounts are unmanaged until listed in config, and secret values never come back.
				ImportStateVerifyIgnore: []string{"env", "secret_env", "port", "mount"},
			},
			{
				ResourceName:            "miabi_application.test",
				ImportState:             true,
				ImportStateId:           name,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"env", "secret_env", "port", "mount"},
			},
			{
				Config: testAccApplicationConfig(name, "1.28-alpine", `
  env = {
    GREETING = "bonjour"
  }
  secret_env = {
    API_TOKEN = "s3cret"
  }`) + `
data "miabi_application" "by_name" { name = miabi_application.test.name }
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.miabi_application.by_name", "id", "miabi_application.test", "id"),
					resource.TestCheckResourceAttr("data.miabi_application.by_name", "tag", "1.28-alpine"),
				),
			},
		},
	})
}

func testAccApplicationConfig(name, tag, extra string) string {
	return fmt.Sprintf(`
resource "miabi_application" "test" {
  name         = %q
  image        = "nginx"
  tag          = %q
  memory_bytes = 134217728
%s

  port {
    container_port = 80
  }
}
`, name, tag, extra)
}

// testAccCheckAppEnv compares the live variables, which state alone cannot prove reached the server.
func testAccCheckAppEnv(addr string, want map[string]string, absent []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("%s not in state", addr)
		}
		id, err := strconv.ParseUint(rs.Primary.ID, 10, 64)
		if err != nil {
			return err
		}
		c, err := testAccClient()
		if err != nil {
			return err
		}
		vars, err := c.ListAppEnv(context.Background(), uint(id))
		if err != nil {
			return err
		}
		got := map[string]string{}
		for _, v := range vars {
			got[v.Key] = v.Value
		}
		for k, v := range want {
			if got[k] != v {
				return fmt.Errorf("env %s = %q, want %q", k, got[k], v)
			}
		}
		for _, k := range absent {
			if _, ok := got[k]; ok {
				return fmt.Errorf("env %s should have been removed", k)
			}
		}
		return nil
	}
}
