package models

import "testing"

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2.4.5", "2.4.7", -1},
		{"2.4.10", "2.4.9", 1},
		{"v2026.12.18", "2026.12.15", 1},
		{"2026.12.15", "2026.12.15", 0},
		{"1.2", "1.2.1", -1},
		{"1.02", "1.2", 0},
		{"15.300.2", "15.299.7", 1},
		{"2.26.49.97", "2.26.49.97", 0},
		{"11.39.2 (beta)", "11.39.10", -1},
		{"99999999999999999999.1", "99999999999999999998.9", 1},
	} {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
