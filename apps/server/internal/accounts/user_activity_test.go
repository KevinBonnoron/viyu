package accounts

import (
	"encoding/json"
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestActivityAPIRejectsForeignOwnership(t *testing.T) {
	t.Parallel()
	for _, collection := range []string{"video_reactions", "watch_history"} {
		t.Run(collection, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			handler := e.handler(t)
			owner, token := e.user(t, "activity-owner@example.test", "")
			other, otherToken := e.user(t, "activity-other@example.test", "")
			base := "/api/collections/" + collection + "/records"
			video := e.video(t, "shared-video")
			payload := func(userID string) map[string]any {
				if collection == "video_reactions" {
					return map[string]any{"user": userID, "video": video.Id, "reaction": "like"}
				}
				return map[string]any{"user": userID, "video": video.Id, "watched_at": "2026-01-01 00:00:00.000Z", "position": 45, "duration_watched": 30}
			}
			for _, invalid := range []struct{ name, user string }{{"missing user", ""}, {"foreign user", other.Id}} {
				response := send(t, handler, http.MethodPost, base, token, payload(invalid.user))
				if response.Code != http.StatusBadRequest {
					t.Fatalf("%s assignment accepted: %d %s", invalid.name, response.Code, response.Body)
				}
			}
			response := send(t, handler, http.MethodPost, base, token, payload(owner.Id))
			var created struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || created.ID == "" {
				t.Fatalf("owner could not save activity: %d %s", response.Code, response.Body)
			}
			path := base + "/" + created.ID
			update := map[string]any{"reaction": "dislike", "position": 90}
			for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
				if response := send(t, handler, method, path, otherToken, update); response.Code != http.StatusNotFound {
					t.Fatalf("foreign account could %s private activity: %d %s", method, response.Code, response.Body)
				}
			}
			if response := send(t, handler, http.MethodPatch, path, token, map[string]any{"user": other.Id}); response.Code != http.StatusNotFound {
				t.Fatalf("owner could hand its activity to another account: %d %s", response.Code, response.Body)
			}
			if response := send(t, handler, http.MethodPatch, path, token, update); response.Code != http.StatusOK {
				t.Fatalf("updating own activity failed: %d %s", response.Code, response.Body)
			}
			record, err := e.app.FindRecordById(collection, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if record.GetString("user") != owner.Id {
				t.Fatalf("activity ownership changed: %+v", record)
			}
			if collection == "video_reactions" && record.GetString("reaction") != "dislike" {
				t.Fatalf("reaction update did not persist: %+v", record)
			}
			if collection == "watch_history" && record.GetFloat("position") != 90 {
				t.Fatalf("resume position update did not persist: %+v", record)
			}
			for name, token := range map[string]string{"owner": token, "foreign": otherToken} {
				response := send(t, handler, http.MethodGet, base, token, nil)
				var listing struct {
					TotalItems int `json:"totalItems"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &listing); err != nil {
					t.Fatal(err)
				}
				want := map[string]int{"owner": 1, "foreign": 0}[name]
				if response.Code != http.StatusOK || listing.TotalItems != want {
					t.Fatalf("%s listed %d activity records, want %d: %d %s", name, listing.TotalItems, want, response.Code, response.Body)
				}
			}
		})
	}
}

func TestDeletingUserCascadesOnlyItsActivity(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, _ := e.user(t, "cascade-activity@example.test", "")
	other, _ := e.user(t, "cascade-other@example.test", "")
	video := e.video(t, "shared-video")
	records := make(map[string][]*core.Record)
	for _, collection := range []string{"video_reactions", "watch_history"} {
		for _, user := range []*core.Record{owner, other} {
			values := map[string]any{"user": user.Id, "video": video.Id, "watched_at": "2026-01-01 00:00:00.000Z", "position": 75}
			if collection == "video_reactions" {
				values = map[string]any{"user": user.Id, "video": video.Id, "reaction": "dislike"}
			}
			records[collection] = append(records[collection], e.record(t, collection, values))
		}
	}
	if err := e.app.Delete(owner); err != nil {
		t.Fatal(err)
	}
	for collection, activity := range records {
		if _, err := e.app.FindRecordById(collection, activity[0].Id); err == nil {
			t.Fatalf("deleting a user left its %s activity", collection)
		}
		kept, err := e.app.FindRecordById(collection, activity[1].Id)
		if err != nil || kept.GetString("user") != other.Id {
			t.Fatalf("deleting one user changed another user's %s activity: %+v %v", collection, kept, err)
		}
	}
}
