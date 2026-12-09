package policy

import "testing"

func TestCompileAction(t *testing.T) {
	cases := []struct {
		name, pattern, action string
		want                  bool
	}{
		{"legacy viewer read", "get|list", "diagnosis/get-portscan-setting", true},
		{"legacy viewer list", "get|list", "finding/list-finding", true},
		{"target is not get", "get|list", "diagnosis/put-portscan-target", false},
		{"setting is not get", "get|list", "diagnosis/put-portscan-setting", false},
		{"legacy editor read", "get|list|^finding/.+", "project/get-project", true},
		{"legacy editor write", "get|list|^finding/.+", "finding/put-finding", true},
		{"legacy editor other write", "get|list|^finding/.+", "diagnosis/put-portscan-target", false},
		{"new viewer read", "^[^/]+/(get|list)-[^/]+$", "finding/list-finding", true},
		{"new viewer write", "^[^/]+/(get|list)-[^/]+$", "diagnosis/put-portscan-target", false},
		{"custom grouped expression unchanged", "(foo|get|list)", "get", true},
		{"custom policy unchanged", "aws/.*", "aws/put-aws", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pattern, err := CompileAction(c.pattern)
			if err != nil {
				t.Fatal(err)
			}
			if got := pattern.MatchString(c.action); got != c.want {
				t.Fatalf("authorized = %t, want %t", got, c.want)
			}
		})
	}
}
