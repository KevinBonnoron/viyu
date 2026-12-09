package series

import (
	"reflect"
	"testing"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

const (
	futureRedeemedIntro = "Je découvre le DLC de XENOBLADE CHRONICLES 3… quelle intro de FOU ! (Let's play FUTURE REDEEMED #1)"
	futureRedeemedNext  = "Un contenu additionnel riche en émotions ! (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #2)"
)

func TestInferJoinsNamesThatDifferByAddedWordsWhenNumberingContinues(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "2", Title: futureRedeemedNext, Published: "2026-03-02"},
		platform.Video{ID: "1", Title: futureRedeemedIntro, Published: "2026-03-01"},
	)...)
	if len(list) != 1 || list[0].Title != "Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED" || !reflect.DeepEqual(ids(list[0]), []string{"1", "2"}) {
		t.Fatalf("series=%+v", list)
	}
	for _, item := range list[0].Items {
		if want := map[string]float64{"1": 1, "2": 2}[item.Video.ID]; item.Episode == nil || *item.Episode != want {
			t.Fatalf("episode of %s = %v want %v", item.Video.ID, item.Episode, want)
		}
	}
}

func TestInferJoinsSeveralVideosOnEachSide(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "1", Title: "A (Let's play FUTURE REDEEMED #1)", Published: "2026-03-01"},
		platform.Video{ID: "2", Title: "B (Let's play FUTURE REDEEMED #2)", Published: "2026-03-02"},
		platform.Video{ID: "3", Title: "C (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #3)", Published: "2026-03-03"},
		platform.Video{ID: "4", Title: "D (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #4)"},
	)...)
	if len(list) != 1 || !reflect.DeepEqual(ids(list[0]), []string{"1", "2", "3", "4"}) {
		t.Fatalf("series=%+v", list)
	}
}

func TestInferRefusesToJoinNamesWhoseNumberingDoesNotContinue(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		videos []platform.Video
		series int
	}{
		"same number on both sides": {[]platform.Video{
			{ID: "a", Title: "Intro (Let's play FUTURE REDEEMED #1)", Published: "2026-03-01"},
			{ID: "b", Title: "Autre (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #1)", Published: "2026-03-02"},
		}, 0},
		"two series both starting at 1": {[]platform.Video{
			{ID: "a1", Title: "A (Let's play FUTURE REDEEMED #1)", Published: "2026-03-01"},
			{ID: "a2", Title: "B (Let's play FUTURE REDEEMED #2)", Published: "2026-03-02"},
			{ID: "b1", Title: "C (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #1)", Published: "2026-03-03"},
			{ID: "b2", Title: "D (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #2)", Published: "2026-03-04"},
		}, 2},
		"a gap": {[]platform.Video{
			{ID: "a", Title: futureRedeemedIntro, Published: "2026-03-01"},
			{ID: "b", Title: "Suite (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #3)", Published: "2026-03-03"},
		}, 0},
		"publication contradicts the numbers": {[]platform.Video{
			{ID: "a", Title: futureRedeemedIntro, Published: "2026-03-05"},
			{ID: "b", Title: futureRedeemedNext, Published: "2026-03-01"},
		}, 0},
		"neither name contains the other's words in order": {[]platform.Video{
			{ID: "a", Title: "Intro (Let's play FUTURE REDEEMED #1)", Published: "2026-03-01"},
			{ID: "b", Title: "Suite (Let's play REDEEMED FUTURE #2)", Published: "2026-03-02"},
		}, 0},
		"two longer names could take the shorter one": {[]platform.Video{
			{ID: "1", Title: "Intro (Let's play FUTURE REDEEMED #1)", Published: "2026-03-01"},
			{ID: "2", Title: "A (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #2)", Published: "2026-03-02"},
			{ID: "3", Title: "B (Let's play XENOBLADE X - FUTURE REDEEMED #2)", Published: "2026-03-02"},
		}, 0},
	} {
		if list := infer(channelVideos("UCantistar", c.videos...)...); len(list) != c.series {
			t.Errorf("%s: series=%+v", name, list)
		}
	}
}

func TestInferJoinsFractionalNumbering(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "1", Title: "Intro (Let's play FUTURE REDEEMED #1.2)", Published: "2026-03-01"},
		platform.Video{ID: "2", Title: "Suite (Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED #2.2)", Published: "2026-03-02"},
	)...)
	if len(list) != 1 || !reflect.DeepEqual(ids(list[0]), []string{"1", "2"}) {
		t.Fatalf("series=%+v", list)
	}
}

func TestInferJoinsWhenOnePublicationIsKnownOnlyToTheDay(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "1", Title: futureRedeemedIntro, Published: "2026-03-01T12:00:00Z"},
		platform.Video{ID: "2", Title: futureRedeemedNext, Published: "2026-03-01"},
	)...)
	if len(list) != 1 || !reflect.DeepEqual(ids(list[0]), []string{"1", "2"}) {
		t.Fatalf("series=%+v", list)
	}
	list = infer(channelVideos("UCantistar",
		platform.Video{ID: "1", Title: futureRedeemedIntro, Published: "2026-03-02T12:00:00Z"},
		platform.Video{ID: "2", Title: futureRedeemedNext, Published: "2026-03-01"},
	)...)
	if len(list) != 0 {
		t.Fatalf("an earlier day contradicts the numbers: %+v", list)
	}
}

func TestInferKeepsTheUnnumberedOpenerOfAJoinedSeries(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "0", Title: "Intro • Future Redeemed", Published: "2026-03-01"},
		platform.Video{ID: "2", Title: "Future Redeemed #2", Published: "2026-03-02"},
		platform.Video{ID: "3", Title: "Future Redeemed #3", Published: "2026-03-03"},
		platform.Video{ID: "4", Title: "Xenoblade Future Redeemed #4", Published: "2026-03-04"},
	)...)
	if len(list) != 1 || list[0].Title != "Xenoblade Future Redeemed" || !reflect.DeepEqual(ids(list[0]), []string{"0", "2", "3", "4"}) {
		t.Fatalf("series=%+v", list)
	}
	if first := list[0].Items[0]; first.Episode == nil || *first.Episode != 1 {
		t.Fatalf("opener=%+v", first)
	}
}

func TestInferAttachesTheUnnumberedOpenerNamedByAGroup(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "0", Title: "Intro (Let's play - BONUS)"},
		platform.Video{ID: "2", Title: "Un (Let's play - BONUS #2)"},
		platform.Video{ID: "3", Title: "Deux (Let's play - BONUS #3)"},
	)...)
	if len(list) != 1 || list[0].Title != "Let's play - BONUS" || !reflect.DeepEqual(ids(list[0]), []string{"0", "2", "3"}) {
		t.Fatalf("series=%+v", list)
	}
	if first := list[0].Items[0]; first.Episode == nil || *first.Episode != 1 {
		t.Fatalf("opener=%+v", first)
	}
}

func TestInferGroupsChaptersWhoseTitlesDifferAroundTheGroup(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "1", Title: "Intro - First chapter (Let's play Game - BONUS #1)", Published: "2026-03-01"},
		platform.Video{ID: "2", Title: "Intro - Second chapter (Let's play Game - BONUS #2) 🔥", Published: "2026-03-02"},
		platform.Video{ID: "3", Title: "Third chapter (Let's play Game - BONUS #3) (Let's Play)", Published: "2026-03-03"},
	)...)
	if len(list) != 1 || list[0].Title != "Let's play Game - BONUS" || !reflect.DeepEqual(ids(list[0]), []string{"1", "2", "3"}) {
		t.Fatalf("series=%+v", list)
	}
}

func TestInferAttachesOpenerAfterFillingThumbnailNumbers(t *testing.T) {
	t.Parallel()
	videos := channelVideos("UCantistar",
		platform.Video{ID: "intro", Title: "Intro • Future Redeemed", Published: "2026-03-01"},
		platform.Video{ID: "two", Title: "Future Redeemed #2", Published: "2026-03-02"},
		platform.Video{ID: "three", Title: "Future Redeemed #3", Published: "2026-03-03"},
		platform.Video{ID: "four", Title: "Fourth | Xenoblade Future Redeemed", Published: "2026-03-04"},
	)
	list := NewParser(nil).Infer(videos, map[string]int{"youtube:four": 4, "youtube:two": 99})
	if len(list) != 1 || list[0].Title != "Xenoblade Future Redeemed" || !reflect.DeepEqual(ids(list[0]), []string{"intro", "two", "three", "four"}) {
		t.Fatalf("series=%+v", list)
	}
	for i, item := range list[0].Items {
		if item.Episode == nil || *item.Episode != float64(i+1) {
			t.Fatalf("item %d = %+v", i, item)
		}
	}
}

func TestInferDoesNotAttachNumberedTitleAsOpener(t *testing.T) {
	t.Parallel()
	list := infer(channelVideos("UCantistar",
		platform.Video{ID: "nine", Title: "Episode 9 (Game - BONUS) (Let's Play)"},
		platform.Video{ID: "two", Title: "Second (Game - BONUS #2)"},
		platform.Video{ID: "three", Title: "Third (Game - BONUS #3)"},
	)...)
	if len(list) != 1 || !reflect.DeepEqual(ids(list[0]), []string{"two", "three"}) {
		t.Fatalf("series=%+v", list)
	}
}

func TestGroupLabelAllowsPunctuationButNotTrailingWords(t *testing.T) {
	t.Parallel()
	p := NewParser(nil)
	for _, title := range []string{
		"First chapter (Let's play Game - BONUS #1)...",
		"First chapter (Let's play Game - BONUS #1) (Let's Play)! 🔥",
		"First chapter (Let's play Game - BONUS #1) #lets_play",
	} {
		if got, ok := p.Parse(title); !ok || got.Name != "Let's play Game - BONUS" || got.Episode == nil || *got.Episode != 1 {
			t.Errorf("%q: %+v, %v", title, got, ok)
		}
	}
	if _, ok := p.groupLabel("First chapter (Let's play Game - BONUS #1)... extra words"); ok {
		t.Fatal("trailing words must prevent selection of the group")
	}
}

func TestInferDoesNotJoinNamesAcrossChannels(t *testing.T) {
	t.Parallel()
	videos := channelVideos("UCantistar", platform.Video{ID: "a", Title: futureRedeemedIntro, Published: "2026-03-01"})
	videos = append(videos, channelVideos("UCother", platform.Video{ID: "b", Title: futureRedeemedNext, Published: "2026-03-02"})...)
	if list := infer(videos...); len(list) != 0 {
		t.Fatalf("series=%+v", list)
	}
}
