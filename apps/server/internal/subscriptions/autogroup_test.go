package subscriptions

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestChannelNameKeyIgnoresCaseAccentsAndPunctuation(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"ZeratoR":   "zerator",
		"zerator":   "zerator",
		"Angèle":    "angele",
		"Mister V!": "misterv",
		"Squeezie_": "squeezie",
		"ＫＡＭＥＴＯ０":   "kameto0", // compatibility forms
		"   ":       "",
		"***":       "",
		"日本語チャンネル":  "日本語チャンネル",
	} {
		if got := channelNameKey(name); got != want {
			t.Errorf("channelNameKey(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestChannelNameSegmentKeysSplitBundledNames(t *testing.T) {
	t.Parallel()
	for name, want := range map[string][]string{
		"Yves Rougy | Yorzian": {"yvesrougy", "yorzian"},
		"Yorzian (Twitch)":     {"yorzian", "twitch"},
		"A / B / Gaming":       {"gaming"}, // one or two letters never match
		"Jean-Michel":          nil,        // a hyphen without spaces is part of a name
		"Yorzian":              nil,
		"Yorzian | Yorzian":    {"yorzian"},
	} {
		got := channelNameSegmentKeys(name)
		if len(got) != len(want) {
			t.Errorf("channelNameSegmentKeys(%q) = %v, want %v", name, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("channelNameSegmentKeys(%q) = %v, want %v", name, got, want)
			}
		}
	}
}

func TestAutoGroupMatchesABundledNameAgainstAWholeName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user(t, "autogroup-bundled@example.test")
	first := f.subscribe(t, user, alpha, "yves", "Yves Rougy | Yorzian")
	second := f.subscribe(t, user, beta, "yorzian", "Yorzian")
	// Two unrelated creators that merely share a part of their name stay apart.
	f.subscribe(t, user, alpha, "foo", "Foo | Gaming")
	f.subscribe(t, user, beta, "bar", "Bar | Gaming")

	created, err := AutoGroup(f.app, user.Id)
	if err != nil || created != 1 {
		t.Fatalf("created=%d err=%v, want one group", created, err)
	}
	if creator := f.creator(t, first.Id); creator == "" || f.creator(t, second.Id) != creator {
		t.Fatal("\"Yves Rougy | Yorzian\" and \"Yorzian\" were not linked")
	}
	if n := f.count(t, subscriptionsCollection, dbx.NewExp("creator != ''")); n != 2 {
		t.Fatalf("only the bundled pair may be grouped, got %d members", n)
	}
}

func TestAutoGroupLeavesABundledNameAloneWhenAWholeNameAlreadyMatches(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user(t, "autogroup-ambiguous@example.test")
	bundled := f.subscribe(t, user, alpha, "one", "Someone | Yorzian")
	f.subscribe(t, user, alpha, "two", "Yorzian")
	f.subscribe(t, user, beta, "yorzian", "Yorzian")
	// The exact "Yorzian" pair is the one to link; the bundled name is not guessed on top of it.
	created, err := AutoGroup(f.app, user.Id)
	if err != nil || created != 1 {
		t.Fatalf("created=%d err=%v, want the exact pair only", created, err)
	}
	if f.creator(t, bundled.Id) != "" {
		t.Fatal("the bundled name was grouped next to an exact match")
	}
}

func TestAutoGroupLinksOnlyObviousCrossPlatformCreators(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user(t, "autogroup@example.test")
	first := f.subscribe(t, user, alpha, "zerator-a", "ZeratoR")
	second := f.subscribe(t, user, beta, "zerator-b", "zerator")
	unrelated := f.subscribe(t, user, alpha, "other", "Someone else")
	// Two channels of one platform and one of another share a name: nobody can say which is which.
	f.subscribe(t, user, alpha, "ambiguous-1", "Ambiguous")
	f.subscribe(t, user, alpha, "ambiguous-2", "Ambiguous")
	f.subscribe(t, user, beta, "ambiguous-3", "Ambiguous")

	created, err := AutoGroup(f.app, user.Id)
	if err != nil || created != 1 {
		t.Fatalf("created=%d err=%v, want one group", created, err)
	}
	creator := f.creator(t, first.Id)
	if creator == "" || f.creator(t, second.Id) != creator {
		t.Fatalf("the two channels of one creator were not linked: %q %q", creator, f.creator(t, second.Id))
	}
	if f.creator(t, unrelated.Id) != "" {
		t.Fatal("an unrelated channel was grouped")
	}
	if n := f.count(t, subscriptionsCollection, dbx.NewExp("creator != ''")); n != 2 {
		t.Fatalf("only the unambiguous pair may be grouped, got %d members", n)
	}
	if again, err := AutoGroup(f.app, user.Id); err != nil || again != 0 {
		t.Fatalf("grouping must be idempotent: %d %v", again, err)
	}
}

func TestAutoGroupNeverTouchesASeparatedSubscriptionOrOneThatHasACreator(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user(t, "autogroup-kept@example.test")
	first := f.subscribe(t, user, alpha, "kept-a", "Kept Creator")
	second := f.subscribe(t, user, beta, "kept-b", "Kept Creator")
	f.setUngrouped(t, first)
	if created, err := AutoGroup(f.app, user.Id); err != nil || created != 0 {
		t.Fatalf("a separated subscription was merged again: %d %v", created, err)
	}
	if f.creator(t, first.Id) != "" || f.creator(t, second.Id) != "" {
		t.Fatal("a creator was written next to a separated subscription")
	}
}

func TestAutoGroupStaysInsideOneAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first, second := f.user(t, "autogroup-first@example.test"), f.user(t, "autogroup-second@example.test")
	f.subscribe(t, first, alpha, "split-a", "Split Creator")
	f.subscribe(t, second, beta, "split-b", "Split Creator")
	if created, err := AutoGroup(f.app, first.Id); err != nil || created != 0 {
		t.Fatalf("channels of two accounts were merged: %d %v", created, err)
	}
}

func TestSubscribingMergesTheCreatorWithoutAskingAndSeparatingIsRemembered(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	RegisterHooks(f.app)
	owner := f.user(t, "autogroup-flow@example.test")
	existing := f.subscribe(t, owner, alpha, "flow-a", "Flow Creator")
	// The second channel is stored first: a subscription is made on a channel record.
	channel := f.channel(t, beta, "flow-b", "Flow Creator")

	created, err := f.service.Create(owner.Id, channel.Id, "")
	creator := created.GetString("creator")
	if err != nil || creator == "" {
		t.Fatalf("the new subscription must come back already grouped: %v %v", created, err)
	}
	if f.creator(t, existing.Id) != creator {
		t.Fatal("the existing subscription was not linked to the new one")
	}
	if name := f.creatorName(t, creator); name != "Flow Creator" {
		t.Fatalf("the creator is named after its first channel: %q", name)
	}

	// Separating deletes the creator and marks each channel, so neither refreshing nor subscribing merges them again.
	if _, err := f.service.Ungroup(owner.Id, creator); err != nil {
		t.Fatal(err)
	}
	if f.creator(t, existing.Id) != "" || f.creator(t, created.Id) != "" || !f.ungrouped(t, existing.Id) || !f.ungrouped(t, created.Id) {
		t.Fatal("separated channels must have no creator and be marked ungrouped")
	}
	if n := f.count(t, creatorsCollection); n != 0 {
		t.Fatalf("the emptied creator was kept: %d", n)
	}
	if grouped, err := AutoGroup(f.app, owner.Id); err != nil || grouped != 0 || f.creator(t, existing.Id) != "" {
		t.Fatalf("a separated creator was merged again: %d %v", grouped, err)
	}
	if again, err := f.service.Create(owner.Id, channel.Id, ""); err != nil || again.GetString("creator") != "" {
		t.Fatalf("subscribing again merged a separated creator: %v %v", again, err)
	}

	// The user can still link them by hand, which lifts the mark.
	if _, err := f.service.Group(owner.Id, []string{existing.Id, created.Id}, ""); err != nil || f.creator(t, existing.Id) == "" || f.creator(t, existing.Id) != f.creator(t, created.Id) {
		t.Fatalf("manual regrouping of separated channels failed: %v", err)
	}
	if f.ungrouped(t, existing.Id) || f.ungrouped(t, created.Id) {
		t.Fatal("grouping by hand kept the ungrouped mark")
	}
}

func TestAutoGroupOfAnUnknownUserDoesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if created, err := AutoGroup(f.app, "missing"); err != nil || created != 0 {
		t.Fatalf("created=%d err=%v", created, err)
	}
}

// However a subscription is created (the records API, an import, the service), the account's obvious
// cross-platform duplicates are grouped once it is, and no other account's subscriptions are touched.
func TestCreatingASubscriptionGroupsTheSameCreatorOnAnotherPlatform(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	RegisterHooks(f.app)
	owner := f.user(t, "hook-create@example.test")
	stranger := f.user(t, "hook-stranger@example.test")
	first := f.subscribe(t, owner, alpha, "hook-a", "Hook Creator")
	if f.creator(t, first.Id) != "" {
		t.Fatal("a lone subscription was grouped")
	}
	other := f.subscribe(t, stranger, beta, "hook-stranger", "Hook Creator")
	second := f.subscribe(t, owner, beta, "hook-b", "Hook Creator")

	creator := f.creator(t, first.Id)
	if creator == "" || f.creator(t, second.Id) != creator {
		t.Fatalf("the two channels of one creator were not grouped by the creation: %q %q", creator, f.creator(t, second.Id))
	}
	if f.creator(t, other.Id) != "" {
		t.Fatal("a subscription of another account joined the creator")
	}
}

// A refresh that brings a channel the name another platform's channel already has is what makes two
// subscriptions one creator: every account following the renamed channel is grouped again.
func TestRenamingASubscribedChannelGroupsTheAccountsFollowingIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	RegisterHooks(f.app)
	first := f.user(t, "hook-rename-1@example.test")
	second := f.user(t, "hook-rename-2@example.test")
	alphaChannel := f.channel(t, alpha, "rename-a", "Rename Creator")
	betaChannel := f.channel(t, beta, "rename-b", "Another Name")
	subscriptions := map[string][2]*core.Record{}
	for _, user := range []*core.Record{first, second} {
		subscriptions[user.Id] = [2]*core.Record{
			f.record(t, subscriptionsCollection, map[string]any{"user": user.Id, "channel": alphaChannel.Id}),
			f.record(t, subscriptionsCollection, map[string]any{"user": user.Id, "channel": betaChannel.Id}),
		}
	}
	for id, pair := range subscriptions {
		if f.creator(t, pair[0].Id) != "" || f.creator(t, pair[1].Id) != "" {
			t.Fatalf("different names were grouped for %s", id)
		}
	}

	// Saved again with the same name: nothing to group.
	if err := f.app.Save(betaChannel); err != nil {
		t.Fatal(err)
	}
	betaChannel.Set("name", "Rename Creator")
	if err := f.app.Save(betaChannel); err != nil {
		t.Fatal(err)
	}
	for id, pair := range subscriptions {
		if creator := f.creator(t, pair[0].Id); creator == "" || f.creator(t, pair[1].Id) != creator {
			t.Fatalf("the rename did not group the subscriptions of %s", id)
		}
	}
	if n := f.count(t, creatorsCollection); n != 2 {
		t.Fatalf("one creator per account, got %d", n)
	}
}
