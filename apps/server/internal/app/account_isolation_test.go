package app

import (
	"net/http"
	"testing"
)

// A subscription belongs to the account that made it: another account neither sees it in the records API
// nor removes it.
func TestAccountCannotSeeOrRemoveAnotherAccountsSubscription(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	owner := testUser(t, app, "subscription-owner@example.test")
	other := testUser(t, app, "other-subscription-owner@example.test")
	token, otherToken := tokenOf(t, owner), tokenOf(t, other)
	ownedChannel := storedChannel(t, app, testPlatforms().Default().ID(), "UCownedownedownedownedow", "Owned")

	res := send(t, handler, http.MethodPost, "/api/subscriptions", token, `{"channelId":"`+ownedChannel+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("subscription was rejected: %d %s", res.Code, res.Body)
	}
	records, err := app.FindAllRecords("subscriptions")
	if err != nil || len(records) != 1 || records[0].GetString("user") != owner.Id {
		t.Fatalf("unexpected persisted subscriptions: %+v %v", records, err)
	}

	path := "/api/collections/subscriptions/records/" + records[0].Id
	if res := request(t, handler, path, otherToken); res.Code == http.StatusOK {
		t.Fatalf("another account read the subscription: %s", res.Body)
	}
	if res := send(t, handler, http.MethodDelete, path, otherToken, ""); res.Code >= 200 && res.Code < 300 {
		t.Fatalf("another account deleted the subscription: %d", res.Code)
	}
	if res := send(t, handler, http.MethodDelete, path, token, ""); res.Code != http.StatusNoContent {
		t.Fatalf("the owner could not unsubscribe: %d %s", res.Code, res.Body)
	}
}
