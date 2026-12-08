package finding

import "testing"

func TestOrgFindingPaginationAllViews(t *testing.T) {
	cases := []struct {
		name          string
		limit, offset int32
		invalid       bool
	}{{"default", 0, 0, false}, {"max", 200, 0, false}, {"oversized", 2147483647, 0, true}, {"negative limit", -1, 0, true}, {"negative offset", 1, -1, true}}
	for _, tt := range cases {
		for _, asset := range []bool{false, true} {
			t.Run(tt.name+map[bool]string{false: "/normal", true: "/asset"}[asset], func(t *testing.T) {
				req := ListFindingForOrgRequest{OrganizationId: 1, Limit: tt.limit, Offset: tt.offset, AssetView: asset}
				if err := req.Validate(); (err != nil) != tt.invalid {
					t.Fatalf("unexpected validation: %v", err)
				}
			})
		}
	}
}
