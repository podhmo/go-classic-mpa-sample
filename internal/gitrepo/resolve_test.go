package gitrepo

import "testing"

func TestParseGitVersion(t *testing.T) {
	for in, want := range map[string]Version{
		"git version 2.56.0":                 {2, 56, 0},
		"git version 2.39.3 (Apple Git-145)": {2, 39, 3},
		"git version 2.38.1.windows.1":       {2, 38, 1},
		"git version 1.9.0":                  {1, 9, 0},
	} {
		if got := parseGitVersion(in); got != want {
			t.Errorf("parseGitVersion(%q) = %v, want %v", in, got, want)
		}
	}
	if !((Version{2, 38, 0}).AtLeast(2, 38)) || (Version{2, 37, 9}).AtLeast(2, 38) {
		t.Error("AtLeast boundary wrong")
	}
}
