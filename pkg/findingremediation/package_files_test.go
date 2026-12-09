package findingremediation

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPackageFileFormats(t *testing.T) {
	cases := []struct {
		name, assetType, files, kind, location string
		offendingFiles                         bool
	}{
		{"VM disk path", "VM", `[{"disk_path":{"relative_path":"home/kubernetes/bin/kubelet"}}]`, "location", "/home/kubernetes/bin", false},
		{"Workload relative path", "Workload", `[{"path":"usr/local/bin/gosu","disk_path":{}}]`, "location", "/usr/local/bin", false},
		{"relative application path", "Workload", `[{"path":"app/node_modules/next/package.json"}]`, "app", "/app", false},
		{"absolute path preserved", "Image", `[{"path":"/app/node_modules/next/package.json"}]`, "app", "/app", false},
		{"empty path uses disk path", "VM", `[{"path":"","disk_path":{"relative_path":"home/kubernetes/bin/kubelet"}}]`, "location", "/home/kubernetes/bin", false},
		{"direct path takes precedence", "Workload", `[{"path":"usr/local/bin/gosu","disk_path":{"relative_path":"other/bin/gosu"}}]`, "location", "/usr/local/bin", false},
		{"offending package files", "VM", `[{"disk_path":{"relative_path":"home/kubernetes/bin/kubelet"}}]`, "location", "/home/kubernetes/bin", true},
		{"equivalent paths", "VM", `[{"path":"/home/kubernetes/bin/kubelet"},{"disk_path":{"relative_path":"home/kubernetes/bin/crictl"}}]`, "location", "/home/kubernetes/bin", false},
		{"different directories become libraries", "VM", `[{"disk_path":{"relative_path":"home/kubernetes/bin/kubelet"}},{"path":"var/lib/containerd/snapshots/1/fs/bin/tool"}]`, "location", "", false},
		{"mixed app and binary paths", "Workload", `[{"path":"/app/lib/a"},{"path":"/usr/bin/tool"}]`, "location", "", false},
		{"multiple app paths", "Image", `[{"path":"/app/lib/a"},{"path":"app/vendor/b"}]`, "app", "/app", false},
		{"missing package name", "VM", `[{"path":"/usr/bin/tool"}]`, "", "", false},
		{"missing paths", "VM", `[{"disk_path":{}}]`, "location", "", false},
		{"empty path", "Workload", `[{"path":""}]`, "location", "", false},
		{"parent traversal", "VM", `[{"disk_path":{"relative_path":"../home/kubernetes/bin/kubelet"}}]`, "location", "", false},
		{"embedded parent traversal", "Workload", `[{"path":"app/../other/package.json"}]`, "location", "", false},
		{"current directory traversal", "Workload", `[{"path":"./app/package.json"}]`, "location", "", false},
		{"trailing parent directory", "VM", `[{"path":"home/kubernetes/.."}]`, "location", "", false},
		{"trailing current directory", "VM", `[{"path":"home/kubernetes/."}]`, "location", "", false},
		{"directory path", "VM", `[{"path":"home/kubernetes/bin/"}]`, "location", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pkg := map[string]any{"package_name": "example", "package_type": "GO", "package_version": "1"}
			if c.name == "missing package name" {
				delete(pkg, "package_name")
			}
			report := map[string]any{"vulnerability": map[string]any{"offending_package": pkg}}
			if c.offendingFiles {
				pkg["files"] = json.RawMessage(c.files)
			} else {
				report["files"] = json.RawMessage(c.files)
			}
			raw, err := json.Marshal(map[string]any{"finding": report})
			require.NoError(t, err)
			got := ExtractPackage(string(raw))
			require.Equal(t, c.kind, got.WorkType)
			require.Equal(t, c.location, got.WorkLocation)
		})
	}
}
