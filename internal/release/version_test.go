package release

import (
	"context"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	order := []string{"v0.1.0", "v0.2.0-development.1", "v0.2.0-development.10", "v0.2.0-experimental.1", "v0.2.0-beta.1", "v0.2.0-rc.1", "v0.2.0", "v0.9.9", "v0.10.0", "v1.0.0"}
	for i, a := range order {
		for j, b := range order {
			if Newer(a, b) != (i > j) {
				t.Errorf("Newer(%s, %s) = %v", a, b, i <= j)
			}
		}
	}
	for _, v := range []string{"", "dev", "v1", "v0.2.0-rc1", "v0.6.0-test2", "v0.6.0-test.2", "2026-12-16"} {
		if Known(v) || Newer(v, "v0.1.0") || Newer("v0.1.0", v) {
			t.Errorf("%q can be compared", v)
		}
	}
}

func TestBranches(t *testing.T) {
	rel := func(tag string, pre bool, asset string) string {
		p := "false"
		if pre {
			p = "true"
		}
		return `{"tag_name":"` + tag + `","prerelease":` + p + `,"assets":[{"name":"` + asset + `","digest":"sha256:` + digest + `"}]}`
	}
	good := "x-1-windows.zip"
	list := func(rs ...string) string { return "[" + strings.Join(rs, ",") + "]" }
	all := list(rel("v0.4.0-development.2", true, "other.zip"), rel("v0.4.0-development.1", true, good), rel("v0.3.0-experimental.1", true, good), rel("v0.2.0", false, good))
	for _, c := range []struct{ branch, body, want string }{
		{Stable, rel("v0.2.0", false, good), "v0.2.0"}, // asks for the latest release only
		{Experimental, all, "v0.3.0-experimental.1"},
		{Development, all, "v0.4.0-development.1"},
		// The release has caught up with what led to it.
		{Development, list(rel("v0.2.0-experimental.9", true, good), rel("v0.2.0", false, good)), "v0.2.0"},
		// Nothing on that branch: the stable one.
		{Experimental, list(rel("v0.2.0", false, good), rel("v0.1.0", false, good)), "v0.2.0"},
	} {
		if r, err := finder(t, c.body).Latest(context.Background(), gh, c.branch, ""); err != nil || r.Version != c.want {
			t.Errorf("%s: %q %v, want %s", c.branch, r.Version, err, c.want)
		}
	}
}
