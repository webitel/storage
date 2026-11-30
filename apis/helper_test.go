package apis

import "testing"

func TestIsPlaybackStart(t *testing.T) {
	cases := []struct {
		name        string
		rangeHeader string
		want        bool
	}{
		{"no range", "", true},
		{"open range from zero", "bytes=0-", true},
		{"probe range from zero", "bytes=0-1", true},
		{"seek", "bytes=500-", false},
		{"seek with end", "bytes=500-999", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ranges, err := parseRange(tc.rangeHeader, 1000)
			if err != nil {
				t.Fatalf("parseRange(%q): %v", tc.rangeHeader, err)
			}

			if got := isPlaybackStart(ranges); got != tc.want {
				t.Errorf("isPlaybackStart(%q) = %v, want %v", tc.rangeHeader, got, tc.want)
			}
		})
	}
}
