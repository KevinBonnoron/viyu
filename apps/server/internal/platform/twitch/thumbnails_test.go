package twitch

import (
	"slices"
	"testing"
)

func TestCleanThumbnailsDropsTwitchsProcessingPlaceholder(t *testing.T) {
	t.Parallel()
	var p *Platform
	const placeholder = "https://vod-secure.twitch.tv/_404/404_processing_320x180.png"
	const preview = "https://static-cdn.jtvnw.net/cf_vods/d1m7jfoe9zdc1j/abc/thumb/thumb0-320x180.jpg"
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"the placeholder first", []string{placeholder, preview}, []string{preview}},
		{"only the placeholder", []string{placeholder}, []string{}},
		{"a preview alone", []string{preview}, []string{preview}},
		{"duplicates and blanks", []string{"", preview, preview}, []string{preview}},
		{"nothing", nil, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			given := slices.Clone(c.in)
			got := p.CleanThumbnails("123456", c.in)
			if !slices.Equal(got, c.want) || got == nil {
				t.Fatalf("CleanThumbnails = %q, want %q", got, c.want)
			}
			if !slices.Equal(c.in, given) {
				t.Fatalf("the argument was changed: %q", c.in)
			}
		})
	}
}
