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

func TestAccStackAndGitRepository(t *testing.T) {
	name := testAccName("tf-acc-stk")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			testAccCheckGone("miabi_stack", func(c *client.Client, id uint) error {
				_, err := c.GetStack(context.Background(), id)
				return err
			}),
			testAccCheckGone("miabi_git_repository", func(c *client.Client, id uint) error {
				_, err := c.GetGitRepository(context.Background(), id)
				return err
			}),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccStackConfig(name, "Guestbook", `
  env        = { SHARED = "1" }
  secret_env = { TOKEN = "s3cret" }`, "stack_id = miabi_stack.test.id"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_git_repository.test", "url", "https://github.com/miabi-io/guestbook"),
					resource.TestCheckResourceAttr("miabi_git_repository.test", "auth_type", "public"),
					resource.TestCheckResourceAttrPair("miabi_application.test", "git_repository_id", "miabi_git_repository.test", "id"),
					resource.TestCheckResourceAttrPair("miabi_application.test", "stack_id", "miabi_stack.test", "id"),
					resource.TestCheckResourceAttr("miabi_stack.test", "display_name", name),
					testAccCheckStackEnv("miabi_stack.test", map[string]string{"SHARED": "1"}, []string{"TOKEN"}, nil),
					testAccCheckApp("miabi_application.test", func(a *client.Application) error {
						if a.StackID == nil || a.GitRepositoryID == nil || a.GitRepo != "https://github.com/miabi-io/guestbook.git" {
							return fmt.Errorf("saved %+v", a)
						}
						return nil
					}),
				),
			},
			{
				Config: testAccStackConfig(name, "Guestbook source", `
  env = { SHARED = "2" }`, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_git_repository.test", "display_name", "Guestbook source"),
					resource.TestCheckNoResourceAttr("miabi_application.test", "stack_id"),
					testAccCheckStackEnv("miabi_stack.test", map[string]string{"SHARED": "2"}, nil, []string{"TOKEN"}),
					testAccCheckApp("miabi_application.test", func(a *client.Application) error {
						if a.StackID != nil {
							return fmt.Errorf("still in stack %d", *a.StackID)
						}
						return nil
					}),
				),
			},
			{
				ResourceName:            "miabi_stack.test",
				ImportState:             true,
				ImportStateId:           name,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"env", "secret_env"},
			},
			{
				ResourceName:            "miabi_git_repository.test",
				ImportState:             true,
				ImportStateId:           name,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"url", "secret_wo_version"},
			},
		},
	})
}

func testAccStackConfig(name, repoLabel, stackExtra, appExtra string) string {
	return fmt.Sprintf(`
resource "miabi_git_repository" "test" {
  name         = %[1]q
  display_name = %[2]q
  url          = "https://github.com/miabi-io/guestbook"
  auth_type    = "public"
}

resource "miabi_stack" "test" {
  name = %[1]q
%[3]s
}

resource "miabi_application" "test" {
  name              = %[1]q
  source_type       = "git"
  git_repository_id = miabi_git_repository.test.id
  git_ref           = "main"
  build_method      = "dockerfile"
  deploy            = false
  %[4]s
}
`, name, repoLabel, stackExtra, appExtra)
}

// testAccCheckStackEnv checks the live shared variables; secret keys are only checked for presence.
func testAccCheckStackEnv(addr string, want map[string]string, secret, absent []string) resource.TestCheckFunc {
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
		vars, err := c.ListStackEnv(context.Background(), uint(id))
		if err != nil {
			return err
		}
		got := map[string]client.AppEnvVar{}
		for _, v := range vars {
			got[v.Key] = v
		}
		for k, v := range want {
			if got[k].Value != v {
				return fmt.Errorf("stack env %s = %q, want %q", k, got[k].Value, v)
			}
		}
		for _, k := range secret {
			if !got[k].IsSecret {
				return fmt.Errorf("stack env %s should be a stored secret", k)
			}
		}
		for _, k := range absent {
			if _, ok := got[k]; ok {
				return fmt.Errorf("stack env %s should have been removed", k)
			}
		}
		return nil
	}
}

// Covers a stack move (leave, then join), a repository switch through the source endpoint, and deploy_outdated.
func TestAccStackMembershipChanges(t *testing.T) {
	name := testAccName("tf-acc-mv")
	var firstDeploy uint
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccMoveConfig(name, "a", "a", "1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("miabi_application.git", "stack_id", "miabi_stack.a", "id"),
					resource.TestCheckResourceAttrPair("miabi_application.git", "git_repository_id", "miabi_git_repository.a", "id"),
					resource.TestCheckResourceAttr("miabi_application.web", "status", "running"),
					testAccCheckApp("miabi_application.web", func(a *client.Application) error {
						id, err := testAccLatestDeployment(a.ID)
						firstDeploy = id
						return err
					}),
				),
			},
			{
				Config: testAccMoveConfig(name, "b", "b", "2"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("miabi_application.git", "stack_id", "miabi_stack.b", "id"),
					resource.TestCheckResourceAttrPair("miabi_application.git", "git_repository_id", "miabi_git_repository.b", "id"),
					resource.TestCheckResourceAttr("miabi_application.git", "git_repo", "https://github.com/miabi-io/examples.git"),
					testAccCheckApp("miabi_application.web", func(a *client.Application) error {
						id, err := testAccLatestDeployment(a.ID)
						if err == nil && id == firstDeploy {
							err = fmt.Errorf("changing the shared variables did not redeploy the member (still deployment %d)", id)
						}
						return err
					}),
				),
			},
		},
	})
}

func testAccLatestDeployment(appID uint) (uint, error) {
	c, err := testAccClient()
	if err != nil {
		return 0, err
	}
	list, err := c.ListDeployments(context.Background(), appID)
	if err != nil || len(list) == 0 {
		return 0, fmt.Errorf("no deployments for app %d: %v", appID, err)
	}
	return list[0].ID, nil
}

func testAccMoveConfig(name, stack, repo, shared string) string {
	return fmt.Sprintf(`
resource "miabi_git_repository" "a" {
  name      = "%[1]s-a"
  url       = "https://github.com/miabi-io/guestbook"
  auth_type = "public"
}

resource "miabi_git_repository" "b" {
  name      = "%[1]s-b"
  url       = "https://github.com/miabi-io/examples"
  auth_type = "public"
}

resource "miabi_stack" "a" {
  name = "%[1]s-a"
  env  = { SHARED = %[4]q }
}

resource "miabi_stack" "b" {
  name = "%[1]s-b"
}

resource "miabi_application" "git" {
  name              = "%[1]s-git"
  source_type       = "git"
  git_repository_id = miabi_git_repository.%[3]s.id
  git_ref           = "main"
  deploy            = false
  stack_id          = miabi_stack.%[2]s.id
}

resource "miabi_application" "web" {
  name         = "%[1]s-web"
  image        = "nginx"
  tag          = "1.27-alpine"
  memory_bytes = 134217728
  stack_id     = miabi_stack.a.id

  port {
    container_port = 80
  }
}
`, name, stack, repo, shared)
}
