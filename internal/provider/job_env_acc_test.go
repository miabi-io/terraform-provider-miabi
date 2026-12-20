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
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

// The job's command fails unless its own variables reached the run and the app's did not.
func TestAccJobEnv(t *testing.T) {
	name := testAccName("tf-acc-jenv")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccJobEnvConfig(name, "hello", `secret_env = { TOKEN = "s3cret" }`, "0 3 * * *"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("miabi_job.test", "inherit_env", "false"),
					resource.TestCheckResourceAttr("miabi_cronjob.test", "env.GREETING", "hello"),
					resource.TestCheckResourceAttr("miabi_cronjob.test", "inherit_env", "true"),
					testAccCheckJobRun("miabi_job.test", map[string]bool{"GREETING": false, "TOKEN": true}),
					testAccCheckCronJobEnv("miabi_cronjob.test", map[string]bool{"GREETING": false, "TOKEN": true}),
				),
			},
			{
				Config: testAccJobEnvConfig(name, "bonjour", "", "0 3 * * *"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("miabi_cronjob.test", "secret_env.%"),
					testAccCheckCronJobEnv("miabi_cronjob.test", map[string]bool{"GREETING": false}),
				),
			},
			{
				// Removing env from config clears the variables it managed.
				Config: testAccJobEnvConfig(name, "", "", "0 3 * * *"),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckJobRun("miabi_job.test", map[string]bool{}),
					testAccCheckCronJobEnv("miabi_cronjob.test", map[string]bool{}),
				),
			},
			{
				// A variable added outside Terraform survives an unrelated change.
				PreConfig: func() { testAccAddCronJobVar(t, name+"-cron") },
				Config:    testAccJobEnvConfig(name, "", "", "0 4 * * *"),
				Check:     testAccCheckCronJobEnv("miabi_cronjob.test", map[string]bool{"ADDED": false}),
			},
			{
				ResourceName:      "miabi_cronjob.test",
				ImportState:       true,
				ImportStateVerify: true,
				// Imported variables stay unmanaged until listed in config.
				ImportStateVerifyIgnore: []string{"env", "secret_env"},
			},
		},
	})
}

func testAccAddCronJobVar(t *testing.T, name string) {
	ctx := context.Background()
	c, err := testAccClient()
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.LookupID(ctx, client.KindCronJob, name)
	if err != nil {
		t.Fatal(err)
	}
	cj, err := c.GetCronJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	cj.Env = append(cj.Env, client.JobEnvVar{Key: "ADDED", Value: "1"})
	if _, err := c.UpdateCronJob(ctx, id, *cj); err != nil {
		t.Fatal(err)
	}
}

// An empty greeting leaves env out of the configuration.
func testAccJobEnvConfig(name, greeting, secret, schedule string) string {
	test := `test "$GREETING" = "` + greeting + `" && test -z "$APP_ONLY"`
	envLine := fmt.Sprintf("env = { GREETING = %q }", greeting)
	if greeting == "" {
		envLine = ""
	}
	if secret != "" {
		test += ` && test "$TOKEN" = s3cret`
	}
	return fmt.Sprintf(`
resource "miabi_application" "test" {
  name         = %[1]q
  image        = "nginx"
  tag          = "1.27-alpine"
  memory_bytes = 134217728
  env          = { APP_ONLY = "1" }

  port {
    container_port = 80
  }
}

resource "miabi_job" "test" {
  application_id  = miabi_application.test.id
  name            = "%[1]s-job"
  command         = ["sh", "-c", %[2]q]
  timeout_seconds = 120
  inherit_env     = false
  %[3]s
  %[4]s
}

resource "miabi_cronjob" "test" {
  application_id = miabi_application.test.id
  name           = "%[1]s-cron"
  command        = ["true"]
  schedule       = %[5]q
  enabled        = false
  %[3]s
  %[4]s
}
`, name, test, envLine, secret, schedule)
}

// testAccCheckJobRun waits for the job's run and checks the stored variables; key → is_secret.
func testAccCheckJobRun(addr string, want map[string]bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("%s not in state", addr)
		}
		appID, err := strconv.ParseUint(rs.Primary.Attributes["application_id"], 10, 64)
		if err != nil {
			return err
		}
		c, err := testAccClient()
		if err != nil {
			return err
		}
		var def *client.JobDefinition
		err = client.Poll(context.Background(), 3*time.Second, 3*time.Minute, func() (bool, error) {
			d, err := c.FindJobDefinition(context.Background(), uint(appID), rs.Primary.Attributes["name"])
			if err != nil {
				return false, err
			}
			def = d
			return d.LastStatus == "succeeded" || d.LastStatus == "failed", nil
		})
		if err != nil {
			return err
		}
		if def.LastStatus != "succeeded" {
			return fmt.Errorf("job run %s: its variables did not reach the run as configured", def.LastStatus)
		}
		if def.InheritEnv == nil || *def.InheritEnv {
			return fmt.Errorf("inherit_env not stored as false")
		}
		return compareJobEnv(def.Env, want)
	}
}

func testAccCheckCronJobEnv(addr string, want map[string]bool) resource.TestCheckFunc {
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
		cj, err := c.GetCronJob(context.Background(), uint(id))
		if err != nil {
			return err
		}
		return compareJobEnv(cj.Env, want)
	}
}

func compareJobEnv(got []client.JobEnvVar, want map[string]bool) error {
	if len(got) != len(want) {
		return fmt.Errorf("env %+v, want keys %v", got, want)
	}
	for _, v := range got {
		secret, ok := want[v.Key]
		if !ok || secret != v.IsSecret {
			return fmt.Errorf("env %+v, want keys %v", got, want)
		}
	}
	return nil
}
