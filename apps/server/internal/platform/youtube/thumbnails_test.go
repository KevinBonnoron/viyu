package youtube

import (
	"slices"
	"testing"
)

func TestCleanThumbnailsDropsSignedCustomLiveVariantsAndEndsWithTheStablePicture(t *testing.T) {
	t.Parallel()
	var p *Platform
	const stable = "https://i.ytimg.com/vi/8IGoycN4gm4/hq720.jpg?sqp=-oaymwEhCK4FEIIDSFryq4qpAxMIARUAAAAAGAElAADIQj0AgKJD&rs=AOn4CLB"
	const fallback = "https://i.ytimg.com/vi/8IGoycN4gm4/hqdefault.jpg"
	cases := []struct {
		name string
		id   string
		in   []string
		want []string
	}{
		{
			"only signed live thumbnails",
			"8IGoycN4gm4",
			[]string{"https://i.ytimg.com/vi/8IGoycN4gm4/hq720_custom_2.jpg?sqp=-oaymwEdCNAFEJQDSFryq4qpAw8IARUAAIhCGAHYAQHiAQoIGBACGAY4AUAB&rs=AOn4CLBc"},
			[]string{fallback},
		},
		{
			"stable addresses stay, in order, before the fallback",
			"8IGoycN4gm4",
			[]string{"https://i.ytimg.com/vi/8IGoycN4gm4/hq720_custom_1.jpg?sqp=a&rs=b", stable, "https://i.ytimg.com/vi_webp/8IGoycN4gm4/maxresdefault_custom.webp?sqp=a&rs=b", "https://example.test/own.jpg"},
			[]string{stable, "https://example.test/own.jpg", fallback},
		},
		{
			"the fallback is moved to the end, once",
			"8IGoycN4gm4",
			[]string{fallback, stable, fallback},
			[]string{stable, fallback},
		},
		{"an empty list gets the fallback", "8IGoycN4gm4", nil, []string{fallback}},
		{"no known id, no fallback", "", []string{"https://i.ytimg.com/vi/x/hq720_custom_2.jpg?sqp=a", stable}, []string{stable}},
		{"an id YouTube cannot have gets no fallback", "../etc", []string{stable}, []string{stable}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			given := slices.Clone(c.in)
			got := p.CleanThumbnails(c.id, c.in)
			if !slices.Equal(got, c.want) {
				t.Fatalf("CleanThumbnails = %q, want %q", got, c.want)
			}
			if !slices.Equal(c.in, given) {
				t.Fatalf("the argument was changed: %q", c.in)
			}
			if again := p.CleanThumbnails(c.id, got); !slices.Equal(again, got) {
				t.Fatalf("not idempotent: %q then %q", got, again)
			}
		})
	}
}
