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
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"miabi": providerserver.NewProtocol6WithError(New("acctest")()),
}

func testAccPreCheck(t *testing.T) {
	for _, k := range []string{"MIABI_SERVER", "MIABI_TOKEN"} {
		if os.Getenv(k) == "" {
			t.Fatalf("%s must be set for acceptance tests", k)
		}
	}
}

// testAccName keeps parallel and repeated runs from colliding on the workspace-unique names.
func testAccName(prefix string) string {
	return prefix + "-" + acctest.RandStringFromCharSet(6, acctest.CharSetAlphaNum)
}

func testAccClient() (*client.Client, error) {
	return client.New(context.Background(), client.Config{
		Server:    os.Getenv("MIABI_SERVER"),
		Token:     os.Getenv("MIABI_TOKEN"),
		Workspace: os.Getenv("MIABI_WORKSPACE"),
	})
}

// testAccCheckGone asserts every resource of typ in the final state now reads as not found.
func testAccCheckGone(typ string, get func(*client.Client, uint) error) func(*terraform.State) error {
	return func(s *terraform.State) error {
		c, err := testAccClient()
		if err != nil {
			return err
		}
		for _, rs := range s.RootModule().Resources {
			if rs.Type != typ {
				continue
			}
			id, err := strconv.ParseUint(rs.Primary.ID, 10, 64)
			if err != nil {
				return err
			}
			if err := get(c, uint(id)); !client.IsNotFound(err) {
				return fmt.Errorf("%s %d still exists (err: %v)", typ, id, err)
			}
		}
		return nil
	}
}
