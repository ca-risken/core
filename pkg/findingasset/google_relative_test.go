package findingasset

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGoogleCloudSploitRelativeResources(t *testing.T) {
	cases := []struct{ name, resource, category, want string }{
		{"service account key", "projects/example/serviceAccounts/test@example.iam.gserviceaccount.com/keys/key1", "IAM", "IAM"},
		{"firewall", "projects/example/global/firewalls/allow-ssh", "VPC Network", "VPC Network"},
		{"project settings", "projects/example", "Compute", "Compute"},
		{"api", "projects/123456/services/example.googleapis.com", "API", "API"},
		{"bucket", "b/example-bucket", "Storage", "Storage"},
		{"unknown target", "Unknown", "Dataproc", "Dataproc"},
		{"missing target", "", "Storage", "Storage"},
		{"short name", "example-bucket", "Storage", "Storage"},
		{"undefined target", "projects/example/global/images/undefined", "Compute", "Compute"},
		{"incomplete path", "projects/example/global/firewalls", "VPC Network", "VPC Network"},
		{"missing category", "b/example-bucket", "", "Unknown"},
		{"invalid category", "b/example-bucket", "bad/category", "Unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, err := json.Marshal(map[string]string{"resource": c.resource, "category": c.category})
			require.NoError(t, err)
			a := Classify("google:cloudsploit", "", string(data))
			require.Equal(t, c.want, a.Type)
			if c.want == "Unknown" || !validGoogleRelativeName(c.resource) {
				require.Empty(t, a.Key)
			} else {
				require.Len(t, a.Key, 43)
				require.Equal(t, c.resource, a.Name)
				require.Equal(t, a, Classify("google:cloudsploit", "", string(data)))
			}
		})
	}
}

func TestGoogleRelativeResourcesRemainDistinct(t *testing.T) {
	cases := []struct{ name, left, right string }{
		{"project scope", "projects/one/global/firewalls/ssh", "projects/two/global/firewalls/ssh"},
		{"different buckets", "b/one", "b/two"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			classify := func(resource string) Asset {
				data, _ := json.Marshal(map[string]string{"resource": resource, "category": "Storage"})
				return Classify("google:cloudsploit", "", string(data))
			}
			require.NotEqual(t, classify(c.left).Key, classify(c.right).Key)
		})
	}
}

func TestGoogleCategoryWithoutResource(t *testing.T) {
	cases := []struct{ name, resource, category, want string }{
		{"unknown resource", "Unknown", "Dataproc", "Dataproc"},
		{"empty resource", "", "Logging", "Logging"},
		{"undefined resource", "projects/example/global/images/undefined", "Compute", "Compute"},
		{"no category", "Unknown", "", "Unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, _ := json.Marshal(map[string]string{"resource": c.resource, "category": c.category})
			first := ClassifyFinding("google:cloudsploit", "finding-one", "", string(data))
			second := ClassifyFinding("google:cloudsploit", "finding-two", "", string(data))
			require.Equal(t, c.want, first.Type)
			require.Equal(t, "Unknown", first.Name)
			if c.want != "Unknown" {
				require.Len(t, first.Key, 43)
				require.NotEqual(t, first.Key, second.Key)
				require.Equal(t, first, ClassifyFinding("google:cloudsploit", "finding-one", "", string(data)))
			} else {
				require.Empty(t, first.Key)
			}
		})
	}
}
