package subscriptions

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

func TestOwnedProfileHidesWhatTheAccountDoesNotOwn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, other := f.user(t, "owned-owner@example.test"), f.user(t, "owned-other@example.test")
	profile := f.profile(t, owner, "Mine")
	got, err := f.service.OwnedProfile(owner.Id, profile.Id)
	if err != nil || got.Id != profile.Id {
		t.Fatalf("own profile: %v %v", got, err)
	}
	for name, ask := range map[string]struct{ user, profile string }{
		"another account": {other.Id, profile.Id},
		"unknown profile": {owner.Id, "missing"},
		"empty profile":   {owner.Id, ""},
		"no account":      {"", profile.Id},
	} {
		if _, err := f.service.OwnedProfile(ask.user, ask.profile); err == nil {
			t.Errorf("%s: no error", name)
		} else {
			requireCode(t, err, http.StatusNotFound, apierr.CodeNotFound)
		}
	}
}

func TestCreateDeduplicatesAndKeepsTheStoredChannelMetadata(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "subscribe@example.test")
	profile := f.profile(t, owner, "Subscriptions")
	channel := f.channel(t, alpha, "public", "Public")
	const count = 4
	var wg sync.WaitGroup
	errs := make(chan error, count)
	ids := make(chan string, count)
	for range count {
		wg.Go(func() {
			subscription, err := f.service.Create(owner.Id, profile.Id, channel.Id, "")
			errs <- err
			if err == nil {
				ids <- subscription.Id
			}
		})
	}
	wg.Wait()
	close(errs)
	close(ids)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent subscribe: %v", err)
		}
	}
	first := ""
	for id := range ids {
		if first == "" {
			first = id
		} else if id != first {
			t.Fatalf("subscribing twice made two subscriptions: %s %s", first, id)
		}
	}
	subs, err := f.app.FindAllRecords(subscriptionsCollection)
	if err != nil || len(subs) != 1 {
		t.Fatalf("subscriptions: %d %v", len(subs), err)
	}
	if got := f.channelOf(t, subs[0]); got.GetString("name") != "Public" {
		t.Fatalf("channel was not resolved publicly: %v", got)
	}
	data, err := json.Marshal(subs[0])
	if err != nil || strings.Contains(string(data), "channel_name") {
		t.Fatalf("subscription contains denormalized metadata: %s %v", data, err)
	}
}

func TestCreateRefusesWhatTheAccountMayNotSubscribeTo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, other := f.user(t, "create-owner@example.test"), f.user(t, "create-other@example.test")
	profile := f.profile(t, owner, "Mine")
	otherProfile := f.profile(t, other, "Theirs")
	public := f.channel(t, alpha, "public", "Public")
	rogue := f.channel(t, strict, "rogue", "Rogue")
	valid := f.channel(t, strict, "ok-fine", "Fine")

	for name, test := range map[string]struct {
		user, profile, channel string
		status                 int
		code                   string
	}{
		"another account's profile":       {owner.Id, otherProfile.Id, public.Id, http.StatusNotFound, apierr.CodeNotFound},
		"unknown profile":                 {owner.Id, "missing", public.Id, http.StatusNotFound, apierr.CodeNotFound},
		"unknown channel":                 {owner.Id, profile.Id, "missing", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"no channel":                      {owner.Id, profile.Id, "", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"identifier the platform refuses": {owner.Id, profile.Id, rogue.Id, http.StatusBadRequest, apierr.CodeInvalidRequest},
	} {
		if _, err := f.service.Create(test.user, test.profile, test.channel, ""); err == nil {
			t.Errorf("%s: subscribed", name)
		} else {
			requireCode(t, err, test.status, test.code)
		}
	}
	// A platform the service does not register (the schema only knows the real ones, so the service is the narrow one).
	registry := platform.NewRegistry(fakePlatform{id: alpha}, fakePlatform{id: beta})
	narrow := New(f.app, catalog.New(f.app, registry, catalog.Options{}), f.sources, registry)
	_, err := narrow.Create(owner.Id, profile.Id, valid.Id, "")
	requireCode(t, err, http.StatusBadRequest, apierr.CodeInvalidRequest)
	if n := f.count(t, subscriptionsCollection); n != 0 {
		t.Fatalf("refused requests created %d subscriptions", n)
	}
	for name, channel := range map[string]string{"public": public.Id, "valid on a strict platform": valid.Id, "padded id": " " + public.Id + " "} {
		if _, err := f.service.Create(owner.Id, profile.Id, channel, ""); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCreateRefusesAPlatformTheAccountTurnedOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "create-off@example.test")
	profile := f.profile(t, owner, "Off")
	channel := f.channel(t, beta, "muted", "Muted")
	if err := f.sources.SetEnabled(owner.Id, beta, false); err != nil {
		t.Fatal(err)
	}
	_, err := f.service.Create(owner.Id, profile.Id, channel.Id, "")
	requireCode(t, err, http.StatusConflict, apierr.CodeDisabled)
	if err := f.sources.SetEnabled(owner.Id, beta, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(owner.Id, profile.Id, channel.Id, ""); err != nil {
		t.Fatalf("subscribing once the platform is back: %v", err)
	}
}

func TestCreateJoinsOnlyCreatorsOfTheSameProfile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, other := f.user(t, "group-create@example.test"), f.user(t, "group-create-other@example.test")
	profile := f.profile(t, owner, "Create")
	otherProfile := f.profile(t, other, "Create other")
	ownerCreator := f.link(t, profile, "Owner", f.subscribe(t, profile, alpha, "create", "create"))
	foreignCreator := f.link(t, otherProfile, "Foreign", f.subscribe(t, otherProfile, alpha, "foreign", "foreign"))
	created := f.channel(t, beta, "create", "")

	for name, creator := range map[string]string{
		"a creator of another profile": foreignCreator,
		"an oversized creator":         strings.Repeat("g", 65),
		"an unknown creator":           "nobody",
	} {
		if _, err := f.service.Create(owner.Id, profile.Id, created.Id, creator); err == nil {
			t.Errorf("%s: joined", name)
		} else {
			requireCode(t, err, http.StatusBadRequest, apierr.CodeInvalidRequest)
		}
	}
	if n := f.count(t, subscriptionsCollection); n != 2 {
		t.Fatalf("rejected joins created subscriptions: %d", n)
	}
	subscription, err := f.service.Create(owner.Id, profile.Id, created.Id, " "+ownerCreator+" ")
	if err != nil || subscription.GetString("creator") != ownerCreator {
		t.Fatalf("own creator: %v %v", subscription, err)
	}
	// Joining again is the same subscription; joining another creator is a conflict.
	if again, err := f.service.Create(owner.Id, profile.Id, created.Id, ownerCreator); err != nil || again.Id != subscription.Id {
		t.Fatalf("joining twice: %v %v", again, err)
	}
	secondCreator := f.link(t, profile, "Second", f.subscribe(t, profile, alpha, "second", "second"))
	_, err = f.service.Create(owner.Id, profile.Id, created.Id, secondCreator)
	requireCode(t, err, http.StatusConflict, apierr.CodeConflict)
}

func TestCreateRefusesACreatorThatAlreadyHasAChannelOnThePlatform(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "group-platform@example.test")
	profile := f.profile(t, owner, "Platform")
	taken := f.link(t, profile, "Taken", f.subscribe(t, profile, alpha, "first", "first"))
	second := f.channel(t, alpha, "second", "second")
	_, err := f.service.Create(owner.Id, profile.Id, second.Id, taken)
	requireCode(t, err, http.StatusBadRequest, apierr.CodeInvalidRequest)
}

func TestGroupCreatesOneStableCreatorAcrossTwoPlatforms(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "group-owner@example.test")
	profile := f.profile(t, owner, "Grouping")
	first := f.subscribe(t, profile, alpha, "zerator-a", "ZeratoR")
	second := f.subscribe(t, profile, beta, "zerator-b", "")
	records, err := f.service.Group(owner.Id, profile.Id, []string{first.Id, second.Id}, "")
	if err != nil || len(records) != 2 {
		t.Fatalf("group: %v %v", records, err)
	}
	creator := f.creator(t, first.Id)
	if creator == "" || creator != f.creator(t, second.Id) {
		t.Fatalf("subscriptions were not placed in one creator: %q %q", creator, f.creator(t, second.Id))
	}
	if name := f.creatorName(t, creator); name != "ZeratoR" {
		t.Fatalf("creator name: %q", name)
	}
	for _, record := range records {
		if record.GetString("creator") != creator {
			t.Fatalf("returned record %s has creator %q, want %q", record.Id, record.GetString("creator"), creator)
		}
	}
	if _, err := f.service.Group(owner.Id, profile.Id, []string{second.Id, first.Id}, ""); err != nil || f.creator(t, first.Id) != creator || f.creator(t, second.Id) != creator {
		t.Fatalf("regrouping changed the stable creator: %v", err)
	}
	if n := f.count(t, creatorsCollection); n != 1 {
		t.Fatalf("regrouping made another creator: %d", n)
	}
	if err := f.app.Delete(second); err != nil {
		t.Fatal(err)
	}
	if f.creator(t, first.Id) != creator {
		t.Fatal("removing one platform must not remove the other subscription or its creator")
	}
}

func TestGroupReusesExistingCreatorAndPullsItsMembers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "group-existing@example.test")
	profile := f.profile(t, owner, "Existing")
	first := f.subscribe(t, profile, alpha, "existing", "")
	second := f.subscribe(t, profile, beta, "existing", "")
	third := f.subscribe(t, profile, strict, "ok-existing", "")
	existing := f.link(t, profile, "Existing", first, second)
	// Naming the lone subscription and one member brings the whole creator.
	records, err := f.service.Group(owner.Id, profile.Id, []string{third.Id, first.Id}, "")
	if err != nil || len(records) != 3 {
		t.Fatalf("group: %v %v", records, err)
	}
	for _, id := range []string{first.Id, second.Id, third.Id} {
		if f.creator(t, id) != existing {
			t.Fatalf("subscription %s is not in the existing creator: %q", id, f.creator(t, id))
		}
	}
}

func TestGroupRefusesWhatCannotBeLinked(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "group-platforms@example.test")
	profile := f.profile(t, owner, "Platforms")
	first := f.subscribe(t, profile, alpha, "first", "")
	second := f.subscribe(t, profile, alpha, "second", "")
	other := f.subscribe(t, profile, beta, "other", "")
	another := f.subscribe(t, profile, strict, "ok-another", "")
	one := f.link(t, profile, "One", first, other)
	two := f.link(t, profile, "Two", second, another)
	for name, test := range map[string]struct {
		ids    []string
		status int
	}{
		"one subscription":     {[]string{first.Id}, http.StatusBadRequest},
		"duplicated id":        {[]string{first.Id, first.Id}, http.StatusBadRequest},
		"empty":                {nil, http.StatusBadRequest},
		"blank ids":            {[]string{" ", ""}, http.StatusBadRequest},
		"missing subscription": {[]string{first.Id, "missingsubscr0"}, http.StatusNotFound},
		"two creators":         {[]string{first.Id, second.Id}, http.StatusConflict},
	} {
		if _, err := f.service.Group(owner.Id, profile.Id, test.ids, ""); err == nil {
			t.Errorf("%s: grouped", name)
		} else {
			requireCode(t, err, test.status, "")
		}
	}
	lonely := f.subscribe(t, profile, alpha, "third", "")
	// Same platform as a member of the creator it would join.
	_, err := f.service.Group(owner.Id, profile.Id, []string{lonely.Id, other.Id}, "")
	requireCode(t, err, http.StatusBadRequest, apierr.CodeInvalidRequest)
	if f.creator(t, lonely.Id) != "" || f.creator(t, first.Id) != one || f.creator(t, second.Id) != two {
		t.Fatal("rejected grouping modified subscriptions")
	}
}

func TestGroupRejectsOtherAccountsAndProfiles(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, other := f.user(t, "group-private-owner@example.test"), f.user(t, "group-private-other@example.test")
	ownerProfile := f.profile(t, owner, "Owner")
	siblingProfile := f.profile(t, owner, "Sibling")
	otherProfile := f.profile(t, other, "Other")
	first := f.subscribe(t, ownerProfile, alpha, "private", "")
	second := f.subscribe(t, ownerProfile, beta, "private-2", "")
	sibling := f.subscribe(t, siblingProfile, beta, "private-3", "")
	foreign := f.subscribe(t, otherProfile, beta, "private-4", "")
	for name, test := range map[string]struct {
		user, profile string
		ids           []string
	}{
		"another account cannot use the profile":      {other.Id, ownerProfile.Id, []string{first.Id, second.Id}},
		"the owner cannot group with another profile": {owner.Id, ownerProfile.Id, []string{first.Id, sibling.Id}},
		"the owner cannot group another account's":    {owner.Id, ownerProfile.Id, []string{first.Id, foreign.Id}},
		"another account with its own profile":        {other.Id, otherProfile.Id, []string{first.Id, foreign.Id}},
	} {
		_, err := f.service.Group(test.user, test.profile, test.ids, "")
		if err == nil {
			t.Errorf("%s: grouped", name)
			continue
		}
		requireCode(t, err, http.StatusNotFound, apierr.CodeNotFound)
	}
	for _, id := range []string{first.Id, second.Id, sibling.Id, foreign.Id} {
		if creator := f.creator(t, id); creator != "" {
			t.Fatalf("rejected request grouped %s into %q", id, creator)
		}
	}
	if n := f.count(t, creatorsCollection); n != 0 {
		t.Fatalf("rejected requests created %d creators", n)
	}
}

func TestUngroupClearsTheCreatorMarksEachMemberAndIsScopedToTheOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, stranger := f.user(t, "ungroup-owner@example.test"), f.user(t, "ungroup-stranger@example.test")
	profile := f.profile(t, owner, "Mine")
	first := f.subscribe(t, profile, alpha, "mine", "")
	second := f.subscribe(t, profile, beta, "mine", "")
	creator := f.link(t, profile, "Mine", first, second)

	_, err := f.service.Ungroup(stranger.Id, profile.Id, creator)
	requireCode(t, err, http.StatusNotFound, apierr.CodeNotFound)
	if f.creator(t, first.Id) != creator {
		t.Fatal("another account separated a creator")
	}
	for name, id := range map[string]string{"blank": "  ", "unknown": "nobody"} {
		if _, err := f.service.Ungroup(owner.Id, profile.Id, id); err == nil {
			t.Errorf("%s creator: separated", name)
		}
	}
	members, err := f.service.Ungroup(owner.Id, profile.Id, " "+creator+" ")
	if err != nil || len(members) != 2 {
		t.Fatalf("ungroup: %v %v", members, err)
	}
	for _, id := range []string{first.Id, second.Id} {
		if f.creator(t, id) != "" || !f.ungrouped(t, id) {
			t.Fatalf("separated subscription %s must have no creator and be ungrouped", id)
		}
	}
	if n := f.count(t, creatorsCollection); n != 0 {
		t.Fatalf("the emptied creator was kept: %d", n)
	}
}

func TestGroupWithANameNamesTheNewCreatorAndRenamesAReusedOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "group-name@example.test")
	profile := f.profile(t, owner, "Named")
	first := f.subscribe(t, profile, alpha, "named-a", "Channel A")
	second := f.subscribe(t, profile, beta, "named-b", "Channel B")
	third := f.subscribe(t, profile, strict, "ok-named", "Channel C")

	if _, err := f.service.Group(owner.Id, profile.Id, []string{first.Id, second.Id}, "  Zerator  "); err != nil {
		t.Fatal(err)
	}
	creator := f.creator(t, first.Id)
	if got := f.creatorName(t, creator); got != "Zerator" {
		t.Fatalf("a named group must take the trimmed name, got %q", got)
	}

	// A blank name keeps the creator as it is when the group is reused.
	if _, err := f.service.Group(owner.Id, profile.Id, []string{first.Id, third.Id}, " "); err != nil {
		t.Fatal(err)
	}
	if f.creator(t, third.Id) != creator || f.creatorName(t, creator) != "Zerator" {
		t.Fatalf("a blank name must keep the reused creator: %q", f.creatorName(t, creator))
	}

	// A name given when a creator is reused renames it.
	if _, err := f.service.Group(owner.Id, profile.Id, []string{first.Id, second.Id}, "ZeratoR"); err != nil {
		t.Fatal(err)
	}
	if got := f.creatorName(t, creator); got != "ZeratoR" || f.count(t, creatorsCollection) != 1 {
		t.Fatalf("the reused creator must be renamed in place: %q", got)
	}

	// Without a name a new creator is named after the first channel, and the name is cut to the schema.
	other := f.profile(t, owner, "Other")
	x := f.subscribe(t, other, alpha, "unnamed-a", "Channel X")
	y := f.subscribe(t, other, beta, "unnamed-b", "Channel Y")
	if _, err := f.service.Group(owner.Id, other.Id, []string{x.Id, y.Id}, ""); err != nil || f.creatorName(t, f.creator(t, x.Id)) != "Channel X" {
		t.Fatalf("an unnamed group takes the first channel's name: %v", err)
	}
	long := f.profile(t, owner, "Long")
	p := f.subscribe(t, long, alpha, "long-a", "")
	q := f.subscribe(t, long, beta, "long-b", "")
	if _, err := f.service.Group(owner.Id, long.Id, []string{p.Id, q.Id}, strings.Repeat("é", maxCreatorNameLength+20)); err != nil {
		t.Fatal(err)
	}
	if got := []rune(f.creatorName(t, f.creator(t, p.Id))); len(got) != maxCreatorNameLength {
		t.Fatalf("the name must be cut to %d runes, got %d", maxCreatorNameLength, len(got))
	}
}

func TestRenameGroupRenamesTheCreatorAndIsScopedToItsOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, stranger := f.user(t, "rename-owner@example.test"), f.user(t, "rename-stranger@example.test")
	profile, sibling := f.profile(t, owner, "Mine"), f.profile(t, owner, "Sibling")
	creator := f.link(t, profile, "Old", f.subscribe(t, profile, alpha, "rename-a", ""), f.subscribe(t, profile, beta, "rename-b", ""))

	record, err := f.service.RenameGroup(owner.Id, profile.Id, " "+creator+" ", "  New name  ")
	if err != nil || record.Id != creator || record.GetString("name") != "New name" || record.GetString("profile") != profile.Id {
		t.Fatalf("rename: %v %v", record, err)
	}
	if got := f.creatorName(t, creator); got != "New name" {
		t.Fatalf("the name was not stored: %q", got)
	}

	for name, test := range map[string]struct {
		user, profile, creator, name string
		status                       int
		code                         string
	}{
		"blank name":          {owner.Id, profile.Id, creator, "   ", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"blank creator":       {owner.Id, profile.Id, " ", "Name", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"unknown creator":     {owner.Id, profile.Id, "nobody", "Name", http.StatusNotFound, apierr.CodeNotFound},
		"another account":     {stranger.Id, profile.Id, creator, "Name", http.StatusNotFound, apierr.CodeNotFound},
		"another own profile": {owner.Id, sibling.Id, creator, "Name", http.StatusNotFound, apierr.CodeNotFound},
		"unknown profile":     {owner.Id, "nobody", creator, "Name", http.StatusNotFound, apierr.CodeNotFound},
	} {
		_, err := f.service.RenameGroup(test.user, test.profile, test.creator, test.name)
		if err == nil {
			t.Errorf("%s: renamed", name)
			continue
		}
		requireCode(t, err, test.status, test.code)
	}
	if got := f.creatorName(t, creator); got != "New name" {
		t.Fatalf("a rejected rename changed the name: %q", got)
	}
}

func TestDetachTakesOneMemberOutAndPrunesWhatIsLeftBelowTwo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, stranger := f.user(t, "detach-owner@example.test"), f.user(t, "detach-stranger@example.test")
	profile, sibling := f.profile(t, owner, "Mine"), f.profile(t, owner, "Sibling")
	first := f.subscribe(t, profile, alpha, "detach-a", "")
	second := f.subscribe(t, profile, beta, "detach-b", "")
	third := f.subscribe(t, profile, strict, "ok-detach", "")
	creator := f.link(t, profile, "Trio", first, second, third)

	// Of three members, the creator keeps the other two.
	records, err := f.service.Detach(owner.Id, profile.Id, " "+third.Id+" ")
	if err != nil || len(records) != 3 || records[0].Id != third.Id {
		t.Fatalf("detach: %v %v", records, err)
	}
	if records[0].GetString("creator") != "" || !records[0].GetBool("ungrouped") || f.creator(t, third.Id) != "" || !f.ungrouped(t, third.Id) {
		t.Fatal("the detached subscription must have no creator and be ungrouped")
	}
	for _, record := range records[1:] {
		if record.GetString("creator") != creator || record.Id == third.Id {
			t.Fatalf("the remaining members must still be in the creator: %v", record)
		}
	}
	if f.creator(t, first.Id) != creator || f.creator(t, second.Id) != creator || f.count(t, creatorsCollection) != 1 {
		t.Fatal("a creator left with two members must be kept")
	}

	// Of two members, the creator is deleted and the other one is released too (but not marked ungrouped).
	records, err = f.service.Detach(owner.Id, profile.Id, second.Id)
	if err != nil || len(records) != 2 || records[0].Id != second.Id || records[1].Id != first.Id || records[1].GetString("creator") != "" {
		t.Fatalf("detach: %v %v", records, err)
	}
	if f.count(t, creatorsCollection) != 0 || f.creator(t, first.Id) != "" || f.ungrouped(t, first.Id) {
		t.Fatal("a creator left with one member must be deleted and release it")
	}

	// No creator, another account's, another profile's and unknown subscriptions are all refused.
	_, err = f.service.Detach(owner.Id, profile.Id, first.Id)
	requireCode(t, err, http.StatusBadRequest, apierr.CodeInvalidRequest)
	foreign := f.subscribe(t, sibling, alpha, "detach-foreign", "")
	foreignB := f.subscribe(t, sibling, beta, "detach-foreign", "")
	foreignCreator := f.link(t, sibling, "Foreign", foreign, foreignB)
	for name, test := range map[string]struct{ user, profile, subscription string }{
		"another account": {stranger.Id, sibling.Id, foreign.Id},
		"another profile": {owner.Id, profile.Id, foreign.Id},
		"unknown":         {owner.Id, profile.Id, "nobody"},
		"unknown profile": {owner.Id, "nobody", foreign.Id},
	} {
		_, err := f.service.Detach(test.user, test.profile, test.subscription)
		if err == nil {
			t.Errorf("%s: detached", name)
			continue
		}
		requireCode(t, err, http.StatusNotFound, apierr.CodeNotFound)
	}
	if f.creator(t, foreign.Id) != foreignCreator || f.ungrouped(t, foreign.Id) {
		t.Fatal("a rejected detach modified a subscription")
	}
	_, err = f.service.Detach(owner.Id, profile.Id, " ")
	requireCode(t, err, http.StatusBadRequest, apierr.CodeInvalidRequest)
}

func TestPruneCreatorsDeletesCreatorsBelowTwoSubscriptions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "prune@example.test")
	profile := f.profile(t, owner, "Prune")
	kept := f.link(t, profile, "Kept", f.subscribe(t, profile, alpha, "k-a", ""), f.subscribe(t, profile, beta, "k-b", ""))
	lone := f.subscribe(t, profile, alpha, "lone", "")
	f.link(t, profile, "Lone", lone)
	f.link(t, profile, "Empty")
	if err := PruneCreators(f.app, profile.Id); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, creatorsCollection); n != 1 {
		t.Fatalf("creators after pruning: %d", n)
	}
	if _, err := f.app.FindRecordById(creatorsCollection, kept); err != nil {
		t.Fatalf("a creator of two subscriptions was pruned: %v", err)
	}
	if f.creator(t, lone.Id) != "" {
		t.Fatal("the subscription of a pruned creator still points at it")
	}
}

func TestSubscribedListsTheChannelsOfOneProfileInOneQuery(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "subscribed@example.test")
	mine, other := f.profile(t, owner, "Mine"), f.profile(t, owner, "Other")
	first := f.subscribe(t, mine, alpha, "first", "First")
	second := f.subscribe(t, mine, beta, "second", "Second")
	f.subscribe(t, other, alpha, "elsewhere", "Elsewhere")
	if channels, err := f.service.Subscribed(f.profile(t, owner, "Empty").Id); err != nil || len(channels) != 0 {
		t.Fatalf("no subscription: %v %v", channels, err)
	}
	var got []string
	queries := countQueries(f.app, "channels", func() {
		channels, err := f.service.Subscribed(mine.Id)
		if err != nil {
			t.Fatal(err)
		}
		for _, channel := range channels {
			got = append(got, channel.Id)
		}
	})
	if len(got) != 2 || !(got[0] == first.GetString("channel") && got[1] == second.GetString("channel") || got[1] == first.GetString("channel") && got[0] == second.GetString("channel")) {
		t.Fatalf("subscribed channels: %v", got)
	}
	if queries != 1 {
		t.Fatalf("channels were read with %d queries, want 1", queries)
	}
	if n := f.count(t, subscriptionsCollection, dbx.HashExp{"profile": mine.Id}); n != 2 {
		t.Fatalf("fixture: %d", n)
	}
}

func TestNewSubscriptionsGetTheirDefaultsFromTheCreateHook(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	RegisterHooks(f.app)
	owner := f.user(t, "defaults@example.test")
	profile := f.profile(t, owner, "Defaults")

	before := time.Now().UTC().Add(-time.Second)
	bare := f.record(t, subscriptionsCollection, map[string]any{"profile": profile.Id, "channel": f.channel(t, alpha, "bare", "Bare").Id})
	if bare.GetString("notify") != NotifyAll {
		t.Fatalf("default notify %q", bare.GetString("notify"))
	}
	if seen := bare.GetDateTime("seen_at").Time(); seen.Before(before) || seen.After(time.Now().Add(time.Second)) {
		t.Fatalf("a new subscription is seen at its creation: %v", seen)
	}

	chosen := f.record(t, subscriptionsCollection, map[string]any{"profile": profile.Id, "channel": f.channel(t, alpha, "chosen", "Chosen").Id, "notify": NotifyLive, "seen_at": "2026-01-02 03:04:05.000Z"})
	if chosen.GetString("notify") != NotifyLive || chosen.GetString("seen_at") != "2026-01-02 03:04:05.000Z" {
		t.Fatalf("explicit values were overwritten: %q %q", chosen.GetString("notify"), chosen.GetString("seen_at"))
	}

	subscribed, err := f.service.Create(owner.Id, profile.Id, f.channel(t, beta, "service", "Service").Id, "")
	if err != nil {
		t.Fatal(err)
	}
	if subscribed.GetString("notify") != NotifyAll || subscribed.GetDateTime("seen_at").IsZero() {
		t.Fatalf("a subscription made by the service: %q %v", subscribed.GetString("notify"), subscribed.GetDateTime("seen_at"))
	}
}
