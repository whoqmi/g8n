package spec

import (
	"strings"
	"testing"
)

func TestFloatPattern(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"1", true},
		{"1.5", true},
		{"-1.5", true},
		{"+1.5", true},
		{".5", true},
		{"1.", true},
		{"1e3", true},
		{"1E-3", true},
		{"1e+3", true},
		{"0", true},
		// Go source literals are not configuration values.
		{"1_000.5", false},
		{"0x1p2", false},
		{"0b1.1p1", false},
		// Non-finite spellings are rejected as defaults elsewhere, and here too.
		{"NaN", false},
		{"Inf", false},
		{"-Infinity", false},
		{"1e", false},
		{" 1", false},
		{"1 ", false},
		{"1,5", false},
		{"abc", false},
		{"", false},
	} {
		if got := FloatRx.MatchString(c.in); got != c.want {
			t.Errorf("FloatRx.MatchString(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseFloatLiteral(t *testing.T) {
	for _, c := range []struct {
		in    string
		want  float64
		match string
	}{
		{"1.5", 1.5, ""},
		{"1e3", 1000, ""},
		{"1e-400", 0, ""},
		{"1_000.5", 0, "not a decimal number"},
		{"0x1p2", 0, "not a decimal number"},
		{"NaN", 0, "not a decimal number"},
		{"Inf", 0, "not a decimal number"},
		{"1e400", 0, "out of range"},
	} {
		got, err := KindFloat64.ParseLiteral(c.in)

		if c.match == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", c.in, err)
				continue
			}

			if got.Float != c.want {
				t.Errorf("%s = %v, want %v", c.in, got.Float, c.want)
			}

			continue
		}

		if err == nil || !strings.Contains(err.Error(), c.match) {
			t.Errorf("%s: error = %v, want it to mention %q", c.in, err, c.match)
		}
	}
}

func TestValidURL(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"http://h", true},
		{"https://h/p?q=1#f", true},
		{"HTTP://H", true},
		{"http://h:8080", true},
		{"http://[::1]:8080", true},
		{"http://user:pw@h/p", true},
		{"http://h/a%20b", true},
		{"mailto:a@b", true},
		{"urn:isbn:1", true},
		{"file:///x", true},
		{"ftp://h", true},
		{"ws://h", true},
		// A relative reference is not a URL.
		{"/x", false},
		{"//h/p", false},
		{"a/b", false},
		{"x", false},
		{"?q=1", false},
		{"#frag", false},
		// A scheme that requires a host must carry one.
		{"http://", false},
		{"https:///p", false},
		// The port must be a number in range.
		{"http://h:0", true},
		{"http://h:65535", true},
		{"http://h:65536", false},
		{"http://h:99999", false},
		{"http://h:abc", false},
		// Escapes must be well-formed, in the path and in the opaque part.
		{"http://h/%41", true},
		{"http://h/%", false},
		{"http://h/%zz", false},
		{"mailto:a%40b", true},
		{"mailto:a%", false},
	} {
		if got := ValidURL(c.in); got != c.want {
			t.Errorf("ValidURL(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
