package findingasset

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestCloudSploitCategoryFallback(t *testing.T) {
	cases := []struct{ name, source, data, want string }{
		{"AWS precise resource wins", "aws:cloudsploit", `{"data":{"resource":"arn:aws:s3:::example","category":"IAM"}}`, "S3Bucket"},
		{"AWS category fallback", "aws:cloudsploit", `{"data":{"resource":"arn:aws:cloudtrail:ap-northeast-1:123456789012:trail/example","category":"CloudTrail"}}`, "CloudTrail"},
		{"AWS missing category", "aws:cloudsploit", `{"data":{"resource":"arn:aws:cloudtrail:ap-northeast-1:123456789012:trail/example"}}`, "Unknown"},
		{"no stable identifier", "aws:cloudsploit", `{"data":{"resource":"global","category":"IAM"}}`, "Unknown"},
		{"Google precise resource wins", "google:cloudsploit", `{"resource":"//compute.googleapis.com/projects/p/zones/z/instances/i","category":"Storage"}`, "VM"},
		{"Google category fallback", "google:cloudsploit", `{"resource":"//storage.googleapis.com/buckets/example","category":"Storage"}`, "Storage"},
		{"Google unknown category", "google:cloudsploit", `{"resource":"//storage.googleapis.com/buckets/example","category":""}`, "Unknown"},
	}
	cases = append(cases,
		struct{ name, source, data, want string }{"category at column limit", "google:cloudsploit", `{"resource":"//storage.googleapis.com/buckets/example","category":"` + strings.Repeat("A", 32) + `"}`, strings.Repeat("A", 32)},
		struct{ name, source, data, want string }{"category over column limit", "google:cloudsploit", `{"resource":"//storage.googleapis.com/buckets/example","category":"` + strings.Repeat("A", 33) + `"}`, "Unknown"},
		struct{ name, source, data, want string }{"invalid category", "google:cloudsploit", `{"resource":"//storage.googleapis.com/buckets/example","category":"bad/type"}`, "Unknown"},
	)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := Classify(c.source, "", c.data)
			require.Equal(t, c.want, a.Type)
			if c.want != "Unknown" {
				require.Len(t, a.Key, 43)
			}
		})
	}
}
