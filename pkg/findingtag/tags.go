package findingtag

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

const (
	KEV          = "kev"
	PublicPOC    = "public-poc"
	PublicFacing = "public-facing"
	Automatable  = "automatable"
)

type Tags struct {
	KEV         bool
	PublicPOC   bool
	Automatable bool
}

func Extract(dataSource, data string) (Tags, bool) {
	managed := dataSource == "google:scc" || dataSource == "code:dependency"
	// Only sources with an established triage payload contract own these tags.
	if !managed {
		return Tags{}, false
	}
	if strings.TrimSpace(data) == "" {
		return Tags{}, true
	}
	var raw struct {
		Vulnerability struct {
			KEV *struct {
				CVEID string `json:"cveID"`
			} `json:"kev"`
		} `json:"vulnerability"`
		Finding struct {
			State         json.RawMessage `json:"state"`
			Vulnerability struct {
				CVE struct {
					ID       string          `json:"id"`
					Activity json.RawMessage `json:"exploitation_activity"`
					Release  json.RawMessage `json:"exploit_release_date"`
				} `json:"cve"`
			} `json:"vulnerability"`
		} `json:"finding"`
		Triage *struct {
			Source *struct {
				Utility *struct {
					Automatable string `json:"automatable"`
				} `json:"utility"`
				Exploitation *struct {
					KEV       bool `json:"has_kev"`
					PublicPOC bool `json:"public_poc"`
				} `json:"exploitation"`
			} `json:"source"`
		} `json:"risken_triage"`
	}
	if json.Unmarshal([]byte(data), &raw) != nil {
		return Tags{}, false
	}
	if dataSource == "google:scc" && (string(raw.Finding.State) == "2" || string(raw.Finding.State) == `"INACTIVE"`) {
		return Tags{}, true
	}
	tags := Tags{}
	if raw.Triage != nil && raw.Triage.Source != nil && raw.Triage.Source.Exploitation != nil {
		e := raw.Triage.Source.Exploitation
		tags = Tags{KEV: e.KEV, PublicPOC: e.PublicPOC}
		managed = true
	}
	if raw.Triage != nil && raw.Triage.Source != nil && raw.Triage.Source.Utility != nil {
		tags.Automatable = raw.Triage.Source.Utility.Automatable == "YES"
		managed = true
	}
	if dataSource == "google:scc" {
		cve := raw.Finding.Vulnerability.CVE
		if cve.ID != "" {
			tags.KEV = tags.KEV || (raw.Vulnerability.KEV != nil && raw.Vulnerability.KEV.CVEID == cve.ID)
			tags.PublicPOC = tags.PublicPOC || string(cve.Activity) == "3" || string(cve.Activity) == `"AVAILABLE"` || publishedExploit(cve.Release)
		}
	}
	return tags, managed
}

func publishedExploit(raw json.RawMessage) bool {
	var date string
	if json.Unmarshal(raw, &date) == nil {
		_, err := time.Parse(time.RFC3339Nano, date)
		return err == nil
	}
	var stamp struct {
		Seconds int64 `json:"seconds"`
	}
	return json.Unmarshal(raw, &stamp) == nil && stamp.Seconds > 0
}

var environmentWords = regexp.MustCompile(`[a-z0-9]+`)

func Environment(resource, project string) string {
	for _, name := range []string{resource, project} {
		found := map[string]bool{}
		for _, word := range environmentWords.FindAllString(strings.ToLower(name), -1) {
			switch word {
			case "prd", "prod", "production":
				found["prod"] = true
			case "stg", "stage", "staging":
				found["stg"] = true
			case "dev", "development":
				found["dev"] = true
			case "test", "testing":
				found["test"] = true
			}
		}
		for _, env := range []string{"prod", "stg", "dev", "test"} {
			if found[env] {
				return env
			}
		}
	}
	return ""
}
