package findingrisk

import "testing"

func TestEnvironment(t *testing.T) {
	cases := []struct{ resource, project, want string }{
		{"bucket-PROD", "dev-project", "prod"}, {"bucket-prd", "", "prod"}, {"app-staging", "", "stg"}, {"app-dev", "prod-project", "dev"}, {"app_test", "", "test"}, {"bucket", "project-prod", "prod"}, {"product", "", ""}, {"contest", "", ""}, {"app-prod-dev", "", "prod"}, {"app", "project-unknown", ""}, {"prod-app-test", "", "prod"}, {"app", "test-project", "test"},
	}
	for _, c := range cases {
		t.Run(c.resource+"/"+c.project, func(t *testing.T) {
			if got := Environment(c.resource, c.project); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}
