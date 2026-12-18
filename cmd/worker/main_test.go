package main

import (
	"testing"
	"time"
)

func TestParseInterval(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
	}{
		{"", time.Hour},
		{"30m", 30 * time.Minute},
		{"1h", time.Hour},
		{"90s", 90 * time.Second},
		{"invalid", time.Hour},
		{"-5m", time.Hour},
		{"0", time.Hour},
	}
	for _, tc := range cases {
		if got := parseInterval(tc.raw); got != tc.want {
			t.Errorf("parseInterval(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}
