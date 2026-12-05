package app

import (
	"net/url"
	"slices"
	"testing"
	"time"
)

// Clients list the videos and the series of the channels an account subscribes to with one request, by
// filtering on the subscriptions that point at the channel (a back relation of the records API), whatever the
// number of subscriptions. PocketBase has to accept that filter under the collections' own rules.
func TestBackRelationFiltersScopeVideosAndSeriesToSubscriptions(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serNoDownloader(t), func(o *Options) { o.Jobs.Analysis.Debounce = time.Hour })
	alice := testUser(t, app, "filter-alice@example.test")
	bob := testUser(t, app, "filter-bob@example.test")
	aliceToken, bobToken := tokenOf(t, alice), tokenOf(t, bob)

	channels := map[string]string{}
	videos := map[string][]string{}
	seriesOf := map[string]string{}
	for i, name := range []string{"one", "two", "three"} {
		channel, ids := serSeedCatalog(t, app, serChannel(name), "Outer Wilds #1", "Outer Wilds #2")
		channels[name], videos[name] = channel, ids
		// The stored summary of a series is what lists sort on: three distinct dates.
		seriesOf[name] = acctRecord(t, app, "series", map[string]any{
			"channel": channel, "name": "Outer Wilds", "videos": ids, "order": "episode",
			"latest_published": time.Date(2026, time.Month(2+i), 1, 0, 0, 0, 0, time.UTC),
		}).Id
	}
	favourites := acctRecord(t, app, "collections", map[string]any{"user": alice.Id, "name": "Favourites"})
	acctRecord(t, app, "subscriptions", map[string]any{"user": alice.Id, "channel": channels["one"], "collections": []string{favourites.Id}})
	acctRecord(t, app, "subscriptions", map[string]any{"user": alice.Id, "channel": channels["two"]})
	acctRecord(t, app, "subscriptions", map[string]any{"user": bob.Id, "channel": channels["two"]})
	acctRecord(t, app, "subscriptions", map[string]any{"user": bob.Id, "channel": channels["three"]})

	list := func(collection, token, filter, sort string) (ids []string, total int) {
		t.Helper()
		query := url.Values{"filter": {filter}, "sort": {sort}, "perPage": {"100"}, "fields": {"id"}}
		res := request(t, handler, "/api/collections/"+collection+"/records?"+query.Encode(), token)
		acctExpect(t, res, 200, "")
		var page struct {
			Items      []struct{ ID string } `json:"items"`
			TotalItems int                   `json:"totalItems"`
		}
		acctDecode(t, res, &page)
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		return ids, page.TotalItems
	}
	sorted := func(lists ...[]string) []string {
		out := slices.Concat(lists...)
		slices.Sort(out)
		return out
	}

	// A client filter cannot read @request (PocketBase keeps that for rules), so the account's id is written
	// into the filter.
	of := func(id string) string { return `channel.subscriptions_via_channel.user ?= "` + id + `"` }
	scope := `channel.subscriptions_via_channel.collections ?~ "` + favourites.Id + `"`
	for _, test := range []struct {
		name, filter, token string
		channels            []string
	}{
		{"subscriptions of alice", of(alice.Id), aliceToken, []string{"one", "two"}},
		{"subscriptions of bob", of(bob.Id), bobToken, []string{"two", "three"}},
		{"a collection of alice", scope, aliceToken, []string{"one"}},
		{"the collection of alice among her subscriptions", of(alice.Id) + ` && ` + scope, aliceToken, []string{"one"}},
		{"the collection of alice among the subscriptions of bob", of(bob.Id) + ` && ` + scope, bobToken, nil},
		{"the timeline's own conditions", `(` + of(alice.Id) + `) && delisted_at = ""`, aliceToken, []string{"one", "two"}},
		// The subscriptions of others are not readable through the filter either.
		{"subscriptions of bob asked by alice", of(bob.Id), aliceToken, nil},
	} {
		var want []string
		for _, name := range test.channels {
			want = append(want, videos[name]...)
		}
		got, total := list("videos", test.token, test.filter, "-published,-id")
		if !slices.Equal(sorted(got), sorted(want)) || total != len(want) || len(got) != len(want) {
			t.Fatalf("videos in %s: got %d of %d (%v), want %v", test.name, len(got), total, got, want)
		}
	}

	for _, test := range []struct {
		name, filter, token string
		want                []string
	}{
		// Newest publication first: the sort is on the stored summary.
		{"subscriptions of alice", of(alice.Id), aliceToken, []string{"two", "one"}},
		{"subscriptions of bob", of(bob.Id), bobToken, []string{"three", "two"}},
		{"a collection of alice", scope, aliceToken, []string{"one"}},
		{"the collection of alice among the subscriptions of bob", of(bob.Id) + ` && ` + scope, bobToken, nil},
		{"subscriptions of bob asked by alice", of(bob.Id), aliceToken, nil},
	} {
		var want []string
		for _, name := range test.want {
			want = append(want, seriesOf[name])
		}
		got, total := list("series", test.token, test.filter, "-latest_published,name")
		if !slices.Equal(got, want) || total != len(want) {
			t.Fatalf("series in %s: got %v (%d), want %v", test.name, got, total, want)
		}
	}

	// A page of the list is a page of the same filter: the cursor of the timeline does not depend on how
	// many subscriptions there are.
	query := url.Values{"filter": {of(alice.Id) + ` && published <= "2026-01-02 00:00:00.000Z"`}, "sort": {"-published,-id"}, "perPage": {"2"}, "skipTotal": {"1"}}
	res := request(t, handler, "/api/collections/videos/records?"+query.Encode(), aliceToken)
	acctExpect(t, res, 200, "")
	var page struct {
		Items []struct{ ID string } `json:"items"`
	}
	acctDecode(t, res, &page)
	if len(page.Items) != 2 {
		t.Fatalf("a cursor page under the subscriptions filter: %d items", len(page.Items))
	}
}
