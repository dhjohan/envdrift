package version

import "testing"

func TestResolve(t *testing.T) {
	cases := []struct {
		name     string
		injected string
		built    string
		want     string
	}{
		{"linker flag wins", "0.1.0", "v0.9.9", "0.1.0"},
		{"prerelease linker flag wins", "1.2.3-rc1", "", "1.2.3-rc1"},
		{"go install tag", Default, "v0.1.0", "0.1.0"},
		{"go install pseudo-version", Default, "v0.0.0-20260101000000-abcdef123456", "0.0.0-20260101000000-abcdef123456"},
		{"local build", Default, "(devel)", Default},
		{"no build info", Default, "", Default},
		{"empty linker flag falls back to build info", "", "v0.2.0", "0.2.0"},
		{"empty linker flag without tag", "", "(devel)", Default},
		{"non-numeric tag is not a module version", Default, "vbanana", Default},
		{"partial tag is not a module version", Default, "v1.2", Default},
		{"trailing junk tag is not a module version", Default, "v1.2.3junk", Default},
		{"leading zero tag is not a module version", Default, "v01.2.3", Default},
		{"build metadata tag", Default, "v1.2.3+incompatible", "1.2.3+incompatible"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := resolve(c.injected, c.built); got != c.want {
				t.Fatalf("resolve(%q, %q) = %q, want %q", c.injected, c.built, got, c.want)
			}
		})
	}
}

func TestCurrentIsNeverEmpty(t *testing.T) {
	if Current() == "" {
		t.Fatal("Current() must not be empty")
	}
}
