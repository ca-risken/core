package findingasset

import (
	"encoding/json"
	"regexp"
	"strings"
)

var googleRelativeName = regexp.MustCompile(`^(projects/[^/[:space:]]+(/[^/[:space:]]+)*|b/[^/[:space:]]+)$`)

var googleFullName = regexp.MustCompile(`^//[a-z0-9.-]+\.googleapis\.com/[^[:space:]]+$`)

func classifyGoogle(source, data string) Asset {
	var record struct {
		Asset struct {
			Name string `json:"name"`
		} `json:"asset"`
		Resource string `json:"resource"`
		Category string `json:"category"`
	}
	if json.Unmarshal([]byte(data), &record) != nil {
		return Asset{Type: "Unknown", Name: "Unknown"}
	}
	full := record.Resource
	if source == "google:asset" {
		full = record.Asset.Name
	}
	a := googleResource(full)
	if source == "google:cloudsploit" {
		if a.Type == "Unknown" && validGoogleRelativeName(full) {
			a = Asset{Type: "Resource", Key: full, Name: full}
		}
		if a.Type == "Unknown" {
			a.Type = "Resource"
		}
		return cloudSploitCategory(a, record.Category)
	}
	return a
}

func googleResource(full string) Asset {
	if !googleFullName.MatchString(full) {
		return Asset{Type: "Unknown", Name: "Unknown"}
	}
	typ := "Resource"
	switch {
	case strings.HasPrefix(full, "//storage.googleapis.com/"):
		typ = "Resource"
	case strings.HasPrefix(full, "//compute.googleapis.com/") && strings.Contains(full, "/instances/"):
		typ = "VM"
	}
	return Asset{Type: typ, Key: full, Name: full}
}

var cloudSploitCategoryName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 ._-]{0,31}$`)

func cloudSploitCategory(a Asset, category string) Asset {
	if a.Type != "Resource" {
		return a
	}
	category = strings.TrimSpace(category)
	if !cloudSploitCategoryName.MatchString(category) || category == "Unknown" || category == "Resource" {
		return Asset{Type: "Unknown", Name: a.Name}
	}
	a.Type = category
	return a
}

func validGoogleRelativeName(resource string) bool {
	if !googleRelativeName.MatchString(resource) {
		return false
	}
	parts := strings.Split(resource, "/")
	for _, part := range parts {
		if part == "undefined" || part == "Unknown" {
			return false
		}
	}
	if len(parts) == 2 {
		return true
	}
	if parts[2] == "global" {
		return len(parts) >= 5 && len(parts)%2 == 1
	}
	return len(parts)%2 == 0
}
