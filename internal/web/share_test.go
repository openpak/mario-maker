package web

import (
	"strings"
	"testing"
)

func TestCourseCredit(t *testing.T) {
	for _, tc := range []struct{ title, maker, want string }{
		{"空の城！ 🌟", "Zoë", "“空の城！ 🌟” by Zoë"},
		{"@everyone\n<@&42> **level**", "https://example.org/\u202e#here", "“everyone &42 level” by https example org here"},
		{"[]@", "  ", "“Untitled course” by an unknown maker"},
		{strings.Repeat("雪", 100), "A", "“" + strings.Repeat("雪", 63) + "…” by A"},
	} {
		if got := courseCredit(tc.title, tc.maker); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
