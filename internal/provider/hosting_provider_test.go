package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// checkNotSent fails when the last create or update named field at all.
func checkNotSent(fake *fakeDevhub, field string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		fake.mu.Lock()
		defer fake.mu.Unlock()

		if _, ok := fake.requests[len(fake.requests)-1][field]; ok {
			return fmt.Errorf("sent %s, want it left out", field)
		}

		return nil
	}
}

func TestDatabaseHostingProvider(t *testing.T) {
	fake, host := newFakeDevhub(t)

	// as the API does: a hostname it recognizes sets the provider, and one it doesn't keeps it
	fake.onWrite = func(previous, response map[string]any) {
		if _, named := response["hosting_provider"]; named {
			return
		}

		hostname, _ := response["hostname"].(string)

		switch {
		case strings.HasSuffix(hostname, ".rds.amazonaws.com"):
			response["hosting_provider"] = "amazon_rds"
		case strings.HasSuffix(hostname, ".supabase.co"):
			response["hosting_provider"] = "supabase"
		case previous != nil:
			response["hosting_provider"] = previous["hosting_provider"]
		}

		if previous != nil {
			if _, sent := response["bundled_ca"]; !sent {
				response["bundled_ca"] = previous["bundled_ca"]
			}
		}
	}

	config := func(hostname, extra string) string {
		return fakeProviderConfig(host) + fmt.Sprintf(`
resource "devhub_querydesk_database" "test" {
  name     = "providers"
  adapter  = "POSTGRES"
  hostname = %q
  database = "postgres"
  %s

  credentials = [
    {
      username         = "postgres"
      password         = "postgres"
      reviews_required = 0
    }
  ]
}
`, hostname, extra)
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// left out, neither is sent, and the provider the API recognizes is read back
			{
				Config: config("orders.c9x2kq1abcd.us-east-1.rds.amazonaws.com", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkNotSent(fake, "hosting_provider"),
					checkNotSent(fake, "bundled_ca"),
					resource.TestCheckResourceAttr("devhub_querydesk_database.test", "hosting_provider", "amazon_rds"),
					resource.TestCheckNoResourceAttr("devhub_querydesk_database.test", "bundled_ca"),
				),
			},
			{
				Config:   config("orders.c9x2kq1abcd.us-east-1.rds.amazonaws.com", ""),
				PlanOnly: true,
			},
			// a new hostname may bring another provider, which the plan leaves to the apply
			{
				Config: config("db.abcdefghijklmnop.supabase.co", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkNotSent(fake, "hosting_provider"),
					resource.TestCheckResourceAttr("devhub_querydesk_database.test", "hosting_provider", "supabase"),
				),
			},
			// set, both are sent as they are
			{
				Config: config("34.118.20.77", `
  hosting_provider = "google_cloud_sql"
  bundled_ca       = "public_roots"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkSent(t, fake, "", "hosting_provider", "google_cloud_sql"),
					checkSent(t, fake, "", "bundled_ca", "public_roots"),
					resource.TestCheckResourceAttr("devhub_querydesk_database.test", "hosting_provider", "google_cloud_sql"),
					resource.TestCheckResourceAttr("devhub_querydesk_database.test", "bundled_ca", "public_roots"),
				),
			},
			// taken out of the configuration, an IP keeps the provider and the CA
			{
				Config: config("34.118.20.78", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkNotSent(fake, "hosting_provider"),
					checkNotSent(fake, "bundled_ca"),
					resource.TestCheckResourceAttr("devhub_querydesk_database.test", "hosting_provider", "google_cloud_sql"),
					resource.TestCheckResourceAttr("devhub_querydesk_database.test", "bundled_ca", "public_roots"),
				),
			},
		},
	})
}
