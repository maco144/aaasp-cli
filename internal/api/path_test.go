package api

import "testing"

func TestPathSegment(t *testing.T) {
	for in, want := range map[string]string{
		"run_123": "run_123",
		"../x":    "..%2Fx",
		"a?b":     "a%3Fb",
		"a#b":     "a%23b",
		"a%2Fb":   "a%252Fb",
		"a/b/c":   "a%2Fb%2Fc",
	} {
		got, err := PathSegment(in)
		if err != nil || got != want {
			t.Errorf("PathSegment(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", ".", ".."} {
		if _, err := PathSegment(in); err == nil {
			t.Errorf("PathSegment(%q): want error", in)
		}
	}
}
