package app

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// contentCommentsDownloader answers the comment extraction of YouTube videos like the real downloader: the
// author of the comments says whose session asked (none, "Private" or "Other"), a few ids fail in the ways a
// downloader fails, and the failures write secrets to stderr that must never reach a client.
const contentCommentsDownloader = `case "$*" in
 *'/feed/subscriptions'*) printf '%s\n' '{"_type":"playlist","id":"subscriptions","title":"Subscriptions","extractor_key":"YoutubeTab","entries":[]}'; exit 0 ;;
esac
cookie=
previous=
for arg in "$@"; do
  if [ "$previous" = '--cookies' ]; then cookie=$arg; fi
  previous=$arg
done
case "$*" in
 *'watch?v=error000001'*) echo 'secret-cookie /tmp/private-cookies downloader error' >&2; exit 1 ;;
 *'watch?v=badjson0001'*) printf '%s\n' '{bad json'; exit 0 ;;
 *'watch?v=empty000001'*) printf '%s\n' '{"id":"empty000001","comments":[]}'; exit 0 ;;
 *'watch?v=denied00001'*) echo 'sign in secret-cookie /tmp/private-cookies' >&2; exit 1 ;;
esac
if [ -n "$cookie" ]; then
  case "$(cat "$cookie")" in *other-session*) author=Other ;; *) author=Private ;; esac
else
  author=Public
fi
printf '{"id":"dQw4w9WgXcQ","comments":[{"id":"comment1","author":"%s","text":"hello","timestamp":1700000000,"like_count":12,"parent":"root"},{"id":"reply1","author":"Reply","text":"reply","parent":"comment1"}]}\n' "$author"`

type commentsRow struct {
	User      string             `json:"user"`
	Comments  []platform.Comment `json:"comments"`
	Error     string             `json:"error"`
	FetchedAt string             `json:"fetched_at"`
}

// commentRows reads the comment lists of a video as the client of an account does.
func commentRows(t *testing.T, handler http.Handler, video, token string) []commentsRow {
	t.Helper()
	res := request(t, handler, "/api/collections/video_comments/records?filter=(video='"+video+"')", token)
	if strings.Contains(res.Body.String(), "secret-cookie") || strings.Contains(res.Body.String(), "/tmp/") || strings.Contains(res.Body.String(), "revision") {
		t.Fatalf("an unsafe comments record: %s", res.Body)
	}
	return contentDecode[struct {
		Items []commentsRow `json:"items"`
	}](t, res).Items
}

// openComments asks for the comments of a video and waits for the row of user ("" for the public one) to be answered.
func openComments(t *testing.T, handler http.Handler, video, query, token, user string) commentsRow {
	t.Helper()
	if res := send(t, handler, http.MethodPost, "/api/video/"+video+"/comments"+query, token, ""); res.Code != http.StatusNoContent {
		t.Fatalf("ask for comments: %d %s", res.Code, res.Body)
	}
	var answered commentsRow
	waitFor(t, "the comments", func() bool {
		for _, row := range commentRows(t, handler, video, token) {
			if row.User == user && (row.FetchedAt != "" || row.Error != "") {
				answered = row
				return true
			}
		}
		return false
	})
	return answered
}

func TestCommentsArePublicAndConnectedOnesAreIsolatedPerAccount(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, contentCommentsDownloader)
	app, handler := newApp(t, option)
	user, token := viewerOf(t, handler)
	other := testUser(t, app, "comments-other@example.test")
	otherToken := tokenOf(t, other)
	contentConnect(t, handler, token, contentCookies)
	contentConnect(t, handler, otherToken, strings.ReplaceAll(contentCookies, "fixture-session", "other-session"))

	video := storedVideo(t, app, platform.Video{ID: "dQw4w9WgXcQ"})
	for _, tc := range []struct{ query, token, user, author string }{
		{"", token, "", "Public"},
		{"?source=youtube", token, user.Id, "Private"},
		{"?source=youtube", otherToken, other.Id, "Other"},
		{"", otherToken, "", "Public"},
	} {
		row := openComments(t, handler, video, tc.query, tc.token, tc.user)
		if len(row.Comments) != 1 {
			t.Fatalf("comments: %+v", row)
		}
		comment := row.Comments[0]
		if comment.ID != "comment1" || comment.Author != tc.author || comment.Text != "hello" || comment.PublishedAt != "2023-11-14T22:13:20Z" || comment.LikeCount != 12 || len(comment.Replies) != 1 {
			t.Fatalf("as %q: %+v", tc.author, row)
		}
		if reply := comment.Replies[0]; reply.ID != "reply1" || reply.Author != "Reply" || reply.Text != "reply" || len(reply.Replies) != 0 {
			t.Fatalf("reply: %+v", reply)
		}
	}
	for _, row := range commentRows(t, handler, video, token) {
		if row.User == other.Id {
			t.Fatalf("an account read the comments of another account's session: %+v", row)
		}
	}
	if res := anonymousRequest(t, handler, "/api/collections/video_comments/records"); strings.Contains(res.Body.String(), "comment1") {
		t.Fatalf("comments were read without an account: %s", res.Body)
	}
	// One extraction for the public list, one for each account's session.
	if extractions := calls.count("--get-comments"); extractions != 3 {
		t.Fatalf("%d comment extractions, want one public and one per account: %q", extractions, calls.all())
	}
	// The private cookie jars of the connected extractions do not outlive them.
	var jars []string
	for _, call := range calls.all() {
		if _, jar, found := strings.Cut(call, "--cookies "); found {
			jars = append(jars, strings.Fields(jar)[0])
		}
	}
	if len(jars) == 0 {
		t.Fatalf("the connected extractions used no cookie jar: %q", calls.all())
	}
	waitFor(t, "the cookie jars to be removed", func() bool {
		for _, jar := range jars {
			if _, err := os.Stat(jar); !os.IsNotExist(err) {
				return false
			}
		}
		return true
	})

	if res := send(t, handler, http.MethodDelete, "/api/sources/youtube", token, ""); res.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", res.Code, res.Body)
	}
	if rows := commentRows(t, handler, video, token); len(rows) != 1 || rows[0].User != "" {
		t.Fatalf("the comments of a removed connection stayed: %+v", rows)
	}
}

func TestCommentsRefuseUnsafeInputsAndHideDownloaderFailures(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, contentCommentsDownloader)
	app, handler := newApp(t, option)
	user, token := viewerOf(t, handler)
	stored := func(id string) string { return storedVideo(t, app, platform.Video{ID: id}) }
	ask := func(video, query string) int {
		return send(t, handler, http.MethodPost, "/api/video/"+video+"/comments"+query, token, "").Code
	}
	for _, id := range []string{"http:127.0.0.1", "-proxy"} {
		contentExpectError(t, send(t, handler, http.MethodPost, "/api/video/"+stored(id)+"/comments", token, ""), http.StatusBadRequest, "INVALID_SOURCE_INPUT")
	}
	video := stored("dQw4w9WgXcQ")
	if code := ask(video, "?source=unknown"); code != http.StatusBadRequest {
		t.Fatalf("unknown source: %d", code)
	}
	if code := ask(video, "?source=youtube"); code != http.StatusConflict {
		t.Fatalf("a source that is not connected: %d", code)
	}
	if len(calls.all()) != 0 {
		t.Fatalf("a refused request launched the downloader: %q", calls.all())
	}
	for _, id := range []string{"error000001", "badjson0001"} {
		if row := openComments(t, handler, stored(id), "", token, ""); row.Error != "SOURCE_REQUEST_FAILED" || row.FetchedAt != "" {
			t.Fatalf("%s: %+v", id, row)
		}
	}
	if row := openComments(t, handler, stored("empty000001"), "", token, ""); row.Error != "" || row.Comments == nil || len(row.Comments) != 0 {
		t.Fatalf("empty comments: %+v", row)
	}
	contentConnect(t, handler, token, contentCookies)
	if row := openComments(t, handler, stored("denied00001"), "?source=youtube", token, user.Id); row.Error != "SOURCE_SESSION_INVALID" {
		t.Fatalf("a refused session: %+v", row)
	}
}

func TestVideosWithoutACommentListHaveNone(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, "exit 1")
	app, handler := newApp(t, option)
	// A Twitch VOD's conversation is its chat, not a list.
	vod := storedVideo(t, app, platform.Video{ID: "123456", Platform: "twitch", ChannelID: "channel", ChannelName: "Channel"})
	contentExpectError(t, send(t, handler, http.MethodPost, "/api/video/"+vod+"/comments", "", ""), http.StatusBadRequest, "INVALID_SOURCE_INPUT")
	if len(calls.all()) != 0 {
		t.Fatalf("the downloader was asked for a comment list that does not exist: %q", calls.all())
	}
}
