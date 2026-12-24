package findingtag

import "testing"

func TestExtract(t *testing.T) {
	cases := []struct {
		name, source, data string
		want               Tags
		managed            bool
	}{
		{"KEV and PoC", "google:scc", `{"risken_triage":{"source":{"exploitation":{"has_kev":true,"public_poc":true}}}}`, Tags{KEV: true, PublicPOC: true}, true},
		{"empty known source clears old tags", "google:scc", "", Tags{}, true},
		{"explicit false", "google:scc", `{"risken_triage":{"source":{"exploitation":{"has_kev":false,"public_poc":false}}}}`, Tags{}, true},
		{"missing known source clears old tags", "google:scc", `{}`, Tags{}, true},
		{"dependency", "code:dependency", `{"risken_triage":{"source":{"exploitation":{"public_poc":true}}}}`, Tags{PublicPOC: true}, true},
		{"assessment ACTIVE is not KEV", "google:scc", `{"risken_triage":{"source":{"exploitation":{"public_poc":true,"epss_score":0.5}},"assessment":{"exploitation":{"result":"ACTIVE"}}}}`, Tags{PublicPOC: true}, true},
		{"other data source unchanged", "aws:cloudsploit", `{}`, Tags{}, false},
		{"unknown is not true", "google:scc", `{"risken_triage":{"source":{"exploitation":{"has_kev":null}}}}`, Tags{}, true},
		{"SCC public exploit numeric", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1","exploitation_activity":3}}}}`, Tags{PublicPOC: true}, true},
		{"SCC public exploit string", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1","exploitation_activity":"AVAILABLE"}}}}`, Tags{PublicPOC: true}, true},
		{"SCC exploit release", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1","exploit_release_date":{"seconds":1770000000}}}}}`, Tags{PublicPOC: true}, true},
		{"SCC release string", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1","exploit_release_date":"2026-01-01T00:00:00Z"}}}}`, Tags{PublicPOC: true}, true},
		{"SCC matching KEV", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1"}}},"vulnerability":{"kev":{"cveID":"CVE-2026-1"}}}`, Tags{KEV: true}, true},
		{"SCC other CVE is not KEV", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1"}}},"vulnerability":{"kev":{"cveID":"CVE-2026-2"}}}`, Tags{}, true},
		{"SCC invalid release", "google:scc", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1","exploit_release_date":{}}}}}`, Tags{}, true},
		{"other source native fields not inferred", "aws:cloudsploit", `{"finding":{"vulnerability":{"cve":{"id":"CVE-2026-1","exploitation_activity":3}}}}`, Tags{}, false},
		{"automatable YES", "google:scc", `{"risken_triage":{"source":{"utility":{"automatable":"YES"}}}}`, Tags{Automatable: true}, true},
		{"automatable NO", "google:scc", `{"risken_triage":{"source":{"utility":{"automatable":"NO"}}}}`, Tags{}, true},
		{"automatable unknown", "google:scc", `{"risken_triage":{"source":{"utility":{"automatable":"UNKNOWN"}}}}`, Tags{}, true},
		{"automatable null", "google:scc", `{"risken_triage":{"source":{"utility":{"automatable":null}}}}`, Tags{}, true},
		{"PoC alone does not imply automatable", "google:scc", `{"risken_triage":{"source":{"exploitation":{"public_poc":true}}}}`, Tags{PublicPOC: true}, true},
		{"all flags", "google:scc", `{"risken_triage":{"source":{"exploitation":{"has_kev":true,"public_poc":true},"utility":{"automatable":"YES"}}}}`, Tags{KEV: true, PublicPOC: true, Automatable: true}, true},
		{"unsupported triage source is not managed", "aws:cloudsploit", `{"risken_triage":{"source":{"exploitation":{"has_kev":true}}}}`, Tags{}, false},
		{"SCC inactive numeric clears tags", "google:scc", `{"finding":{"state":2},"risken_triage":{"source":{"exploitation":{"has_kev":true,"public_poc":true},"utility":{"automatable":"YES"}}}}`, Tags{}, true},
		{"SCC inactive string clears tags", "google:scc", `{"finding":{"state":"INACTIVE","vulnerability":{"cve":{"id":"CVE-2026-1","exploitation_activity":3}}}}`, Tags{}, true},
		{"invalid data", "google:scc", `{`, Tags{}, false},
		{"invalid bool", "google:scc", `{"risken_triage":{"source":{"exploitation":{"has_kev":"true"}}}}`, Tags{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, managed := Extract(c.source, c.data)
			if got != c.want || managed != c.managed {
				t.Fatalf("got %+v,%v want %+v,%v", got, managed, c.want, c.managed)
			}
		})
	}
}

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
