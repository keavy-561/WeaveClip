package service

import "testing"

func TestResolveRenderResolution(t *testing.T) {
	portrait := `{"width":1080,"height":1920,"canvas":{"width":1080,"height":1920}}`
	landscape := `{"canvas":{"width":1920,"height":1080}}`
	cases := []struct{ in, tl, aspect, want string }{
		{"1080p", portrait, "9:16", "1080x1920"},
		{"1080p", landscape, "16:9", "1920x1080"},
		{"1080p", "{}", "16:9", "1920x1080"},
		{"720p", portrait, "9:16", "720x1280"},
		{"2160p", landscape, "16:9", "3840x2160"},
		{"1921x1081", landscape, "16:9", "1922x1082"},
		{"", portrait, "9:16", "1080x1920"},
		{"bad", landscape, "16:9", "1920x1080"},
	}
	for _, tc := range cases {
		if got := resolveRenderResolution(tc.in, []byte(tc.tl), tc.aspect); got != tc.want {
			t.Errorf("resolveRenderResolution(%q, aspect=%s) = %s, want %s", tc.in, tc.aspect, got, tc.want)
		}
	}
}
