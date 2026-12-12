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

func TestAccVolumeResource(t *testing.T) {
	name := testAccName("tf-acc-vol")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckGone("miabi_volume", func(c *client.Client, id uint) error {
			_, err := c.GetVolume(context.Background(), id)
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "miabi_volume" "test" { name = %q }

data "miabi_volume" "by_name" { name = miabi_volume.test.name }
`, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_volume.test", "name", name),
					resource.TestCheckResourceAttrSet("miabi_volume.test", "id"),
					resource.TestCheckResourceAttrSet("miabi_volume.test", "docker_name"),
					resource.TestCheckResourceAttrPair("data.miabi_volume.by_name", "id", "miabi_volume.test", "id"),
					resource.TestCheckResourceAttrPair("data.miabi_volume.by_name", "docker_name", "miabi_volume.test", "docker_name"),
				),
			},
			{
				ResourceName:      "miabi_volume.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "miabi_volume.test",
				ImportState:       true,
				ImportStateId:     name,
				ImportStateVerify: true,
			},
		},
	})
}
