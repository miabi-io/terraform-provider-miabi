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
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

func TestAccDatabaseResources(t *testing.T) {
	name := testAccName("tf-acc-db")
	dbName := "tfacc" + name[len(name)-6:]
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckGone("miabi_database_instance", func(c *client.Client, id uint) error {
			_, err := c.GetDatabaseInstance(context.Background(), id)
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: testAccDatabaseConfig(name, dbName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_database_instance.test", "status", "running"),
					resource.TestCheckResourceAttrPair("miabi_database.test", "application_id", "miabi_application.test", "id"),
					resource.TestCheckResourceAttrSet("miabi_database_link.test", "env_vars.0"),
					resource.TestCheckResourceAttrPair("data.miabi_database_instance.by_name", "id", "miabi_database_instance.test", "id"),
				),
			},
			{
				ResourceName:      "miabi_database_instance.test",
				ImportState:       true,
				ImportStateId:     name,
				ImportStateVerify: true,
				// Location and size are create-time inputs the API does not echo back.
				ImportStateVerifyIgnore: []string{"location", "size_mb"},
			},
			{
				ResourceName:      "miabi_database.test",
				ImportState:       true,
				ImportStateId:     name + "/" + dbName,
				ImportStateVerify: true,
			},
			{
				ResourceName:            "miabi_database_link.test",
				ImportState:             true,
				ImportStateId:           fmt.Sprintf("%s/%s/%s", name, name, dbName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"redeploy"},
			},
		},
	})
}

func testAccDatabaseConfig(name, dbName string) string {
	return fmt.Sprintf(`
resource "miabi_application" "test" {
  name   = %[1]q
  image  = "nginx"
  tag    = "1.27-alpine"
  deploy = false
}

resource "miabi_database_instance" "test" {
  engine = "postgres"
  name   = %[1]q
}

resource "miabi_database" "test" {
  instance_id    = miabi_database_instance.test.id
  name           = %[2]q
  application_id = miabi_application.test.id
}

resource "miabi_database_link" "test" {
  application_id = miabi_application.test.id
  instance_id    = miabi_database_instance.test.id
  database_id    = miabi_database.test.id
}

data "miabi_database_instance" "by_name" { name = miabi_database_instance.test.name }
`, name, dbName)
}
