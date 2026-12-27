package httpapi

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/comments"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// requestComments answers POST /api/video/{videoId}/comments: the server fetches the comment list of a video unless a
// recent one is stored, and clients receive it from the video_comments collection. The list is public unless the request
// names a connected source (it is then bound to the account and its session).
func (s *Server) requestComments(e *core.RequestEvent) error {
	conn, err := s.connectionOf(e)
	if err != nil {
		return err
	}
	record, err := s.Store.Video(e.Request.PathValue("videoId"))
	if err != nil {
		return lookupFailure(err, "Video")
	}
	platformID, nativeID := record.GetString("platform"), record.GetString("platform_id")
	if conn.Connected() && platformID != conn.Source {
		return apierr.RequestFailed()
	}
	p, ok := s.Platforms.Get(platformID)
	if !ok {
		return apierr.NotFound("Video")
	}
	if p.CommentsMode() != platform.CommentsList {
		return apierr.InvalidInput("This platform has no comment list.")
	}
	if !p.ValidVideoID(nativeID) {
		return apierr.InvalidInput("Provide a valid video ID.")
	}
	if err = s.Sources.RequireEnabled(e.Auth.Id, platformID); err != nil {
		return err
	}
	key := comments.Key{RecordID: record.Id, Platform: platformID, VideoID: nativeID}
	if conn.Connected() {
		key.UserID, key.Revision = e.Auth.Id, conn.Revision
	}
	if err := s.Comments.Request(key); err != nil {
		return err
	}
	return noContent(e)
}
