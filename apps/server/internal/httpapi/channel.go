package httpapi

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// channel answers GET /api/channel/{id}: the channel, by the record id of a stored channel, never a native
// handle. Its videos are not part of the answer (clients read the videos collection); asking is what
// ensures what is due: the channel's metadata is fetched when it is not fresh, its public catalog is listed
// when that is stale, and, for a request that names a connected source, the session lists the channel too,
// its videos stored with the others. ?retry=1 restarts a listing that failed.
func (s *Server) channel(e *core.RequestEvent) error {
	noStore(e)
	record, err := s.Store.Channel(e.Request.PathValue("id"))
	if err != nil {
		return lookupFailure(err, "Channel")
	}
	platformID, nativeID := record.GetString("platform"), record.GetString("platform_id")
	p, ok := s.Platforms.Get(platformID)
	if !ok {
		return apierr.NotFound("Channel")
	}
	conn, err := s.connectionOf(e)
	if err != nil {
		return err
	}
	if conn.Connected() && conn.Source != platformID {
		return apierr.InvalidInput("The selected source and platform must match.")
	}
	if err = s.Sources.RequireEnabled(e.Auth.Id, platformID); err != nil {
		return err
	}
	ctx, done := s.requestContext(e)
	defer done()
	info := catalog.ChannelOf(record)
	if !catalog.MetadataFresh(record, time.Now()) {
		fetched, err := s.Refresher.Channel(ctx, platformID, nativeID)
		switch {
		case err == nil:
			info = &fetched
		case info == nil:
			return err
		default:
			// A page that was good must not turn into an error: the stored channel answers, and the profile
			// backfill tries again.
			logging.Of(s.App).Warn("Failed to fetch channel profile, serving the stored one", "id", nativeID, "platform", platformID, "error", err)
		}
	}
	if info == nil {
		return apierr.NotFound("Channel")
	}
	if p.CatalogSync() != nil {
		retry := e.Request.URL.Query().Get("retry") == "1"
		if _, _, err := s.Catalogs.Ensure(jobs.CatalogKey{Platform: platformID, ChannelID: nativeID}, retry); err != nil {
			return err
		}
		if conn.Connected() {
			key, err := s.Catalogs.ConnectedKey(e.Auth.Id, platformID, nativeID)
			if err != nil {
				return err
			}
			if _, _, err := s.Catalogs.Ensure(key, retry); err != nil {
				return err
			}
		}
		s.Analysis.Wake(record.Id)
	}
	return s.respond(e, http.StatusOK, struct {
		Channel *platform.Channel `json:"channel"`
	}{info})
}

// channelLive answers GET /api/channel/{id}/live. The status is public information, so it never uses a
// connected source, and a lookup that fails is reported as "not live": the answer only decorates the channel
// page, it must never turn into an error there.
func (s *Server) channelLive(e *core.RequestEvent) error {
	record, err := s.Store.Channel(e.Request.PathValue("id"))
	if err != nil {
		return lookupFailure(err, "Channel")
	}
	platformID, nativeID := record.GetString("platform"), record.GetString("platform_id")
	p, ok := s.Platforms.Get(platformID)
	if !ok {
		return apierr.NotFound("Channel")
	}
	if err = s.Sources.RequireEnabled(e.Auth.Id, platformID); err != nil {
		return err
	}
	if !p.ValidLiveChannel(nativeID) {
		return apierr.InvalidInput("Provide a valid channel.")
	}
	ctx, done := s.requestContext(e)
	defer done()
	stream := s.Live.Lookup(ctx, platformID, nativeID)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.respond(e, http.StatusOK, stream)
}
