package findingrisk

import (
	"regexp"
	"strings"
)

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
