package main

import "testing"

func TestParseGeometryRoundTrip(t *testing.T) {
	cases := []string{
		"1120x760+100+50",
		"1440x900-40-20",
		"760x560+0+0",
	}
	for _, value := range cases {
		width, height, x, y, ok := parseGeometry(value)
		if !ok {
			t.Fatalf("parseGeometry(%q) failed", value)
		}
		if got := formatGeometry(width, height, x, y); got != value {
			t.Fatalf("round trip = %q, want %q", got, value)
		}
	}
}

func TestParseGeometryRejectsGarbage(t *testing.T) {
	for _, value := range []string{"", "1120x760", "abc", "1120x760+100", "x760+0+0", "1120X760+0+0"} {
		if _, _, _, _, ok := parseGeometry(value); ok {
			t.Fatalf("parseGeometry(%q) should fail", value)
		}
	}
}

func TestParseGeometryTrimsWhitespace(t *testing.T) {
	if _, _, _, _, ok := parseGeometry("  1120x760+0+0  "); !ok {
		t.Fatal("surrounding whitespace should be tolerated")
	}
}

func TestFormatGeometryKeepsNegativeOffsets(t *testing.T) {
	if got := formatGeometry(1024, 768, -120, -40); got != "1024x768-120-40" {
		t.Fatalf("formatGeometry = %q", got)
	}
}
