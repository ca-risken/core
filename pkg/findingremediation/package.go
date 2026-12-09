package findingremediation

import (
	"encoding/json"
	"strings"
)

type Package struct {
	Type, Name, Platform, CurrentVersion, FixedVersion, WorkType, WorkLocation string
}

func MethodKey(method string) string {
	b, _ := json.Marshal([4]string{"", "", "", "remediation:" + method})
	return string(b)
}
func ParseKey(key string) ([4]string, bool) {
	var parts []string
	if json.Unmarshal([]byte(key), &parts) != nil || len(parts) != 4 {
		return [4]string{}, false
	}
	return [4]string{parts[0], parts[1], parts[2], parts[3]}, true
}
func MethodFromKey(key string) (string, bool) {
	p, ok := ParseKey(key)
	if !ok || p[0] != "" || p[1] != "" || p[2] != "" || !strings.HasPrefix(p[3], "remediation:") {
		return "", false
	}
	method := strings.TrimPrefix(p[3], "remediation:")
	return method, method != "" && !strings.Contains(method, ":")
}
func ScopedPackageKey(key, method string) string {
	p, _ := ParseKey(key)
	p[3] = "remediation:" + method + ":" + p[3]
	b, _ := json.Marshal(p)
	return string(b)
}
func PackageSelection(key string) ([4]string, string, bool) {
	p, ok := ParseKey(key)
	if !ok {
		return p, "", false
	}
	if strings.HasPrefix(p[3], "remediation:") {
		method, scope, found := strings.Cut(strings.TrimPrefix(p[3], "remediation:"), ":")
		if found && method != "" {
			p[3] = scope
			return p, method, true
		}
	}
	return p, "", false
}
func SelectedMethod(key string) (string, bool) {
	if m, ok := MethodFromKey(key); ok {
		return m, true
	}
	_, m, ok := PackageSelection(key)
	return m, ok
}
func (p Package) Key() string {
	typ, platform := p.Type, ""
	if p.Name == "" {
		typ = ""
	} else if typ == "OS" {
		platform = p.Platform
	}
	scope := ""
	if p.WorkType != "" {
		scope = p.WorkType + ":" + p.WorkLocation
	}
	b, _ := json.Marshal([4]string{typ, p.Name, platform, scope})
	return string(b)
}
func ExtractPackage(raw string) Package {
	var d struct {
		Finding struct {
			Files         json.RawMessage `json:"files"`
			Vulnerability struct {
				Offending struct {
					Name     string          `json:"package_name"`
					Type     string          `json:"package_type"`
					Platform string          `json:"cpe_uri"`
					Version  string          `json:"package_version"`
					Files    json.RawMessage `json:"files"`
				} `json:"offending_package"`
				Fixed struct {
					Version string `json:"package_version"`
				} `json:"fixed_package"`
			} `json:"vulnerability"`
		} `json:"finding"`
	}
	if json.Unmarshal([]byte(raw), &d) != nil {
		return Package{}
	}
	v := d.Finding.Vulnerability
	o := v.Offending
	p := Package{Type: o.Type, Name: o.Name, Platform: o.Platform, CurrentVersion: o.Version, FixedVersion: v.Fixed.Version}
	if o.Type == "OS" {
		p.WorkType, p.WorkLocation = "os", o.Platform
		return p
	}
	if o.Name == "" {
		return p
	}
	p.WorkType = "location"
	files := append(sccFiles(d.Finding.Files), sccFiles(o.Files)...)
	if len(files) == 0 {
		return p
	}
	scope := ""
	for i, f := range files {
		path := f.Path
		if path == "" {
			path = f.DiskPath.RelativePath
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		for _, part := range strings.Split(path, "/") {
			if part == "." || part == ".." {
				return p
			}
		}
		if strings.HasSuffix(path, "/") || strings.Count(path, "/") < 2 {
			return p
		}
		kind, location := "location", path[:strings.LastIndex(path, "/")]
		switch {
		case strings.HasPrefix(path, "/app/"):
			kind, location = "app", "/app"
		case strings.Contains(path, "/node_modules/"):
			location = strings.SplitN(path, "/node_modules/", 2)[0] + "/node_modules"
		case strings.Contains(path, "/site-packages/"):
			location = strings.SplitN(path, "/site-packages/", 2)[0] + "/site-packages"
		case strings.Contains(path, "/dist-packages/"):
			location = strings.SplitN(path, "/dist-packages/", 2)[0] + "/dist-packages"
		}
		next := kind + ":" + location
		if i > 0 && next != scope {
			return p
		}
		scope = next
	}
	p.WorkType, p.WorkLocation, _ = strings.Cut(scope, ":")
	return p
}
