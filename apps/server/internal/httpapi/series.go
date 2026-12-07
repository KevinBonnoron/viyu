package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/accounts"
	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// registerSeries lists the routes of the channel catalogs' series and of the recognition setting.
func (s *Server) registerSeries(api Routes) {
	api.GET("/api/series/{id}", s.getSeries)
	api.GET("/api/admin/series-ocr", s.getSeriesOCR)
	api.PATCH("/api/admin/series-ocr", s.setSeriesOCR)
}

// addressed addresses the series' channel by its record id: the native id never leaves the server.
func addressed(item series.Series) series.Series {
	item.ChannelID = item.ChannelRecordID
	return item
}

// seriesDetail is the answer of GET /api/series/{id}. Episodes and Dates split Sync for the page: whether
// episodes may still be added, and whether missing publication dates are still being looked up.
type seriesDetail struct {
	Series   series.Series `json:"series"`
	Sync     jobs.Sync     `json:"sync"`
	Episodes jobs.Status   `json:"episodes"`
	Dates    jobs.Status   `json:"dates"`
}

// getSeries answers GET /api/series/{id} where id is a series record id. Series are public catalog-derived
// data, so the record resolves whether or not the account subscribes to its channel.
func (s *Server) getSeries(e *core.RequestEvent) error {
	noStore(e)
	item, channel, err := s.Series.Get(e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	status, err := s.Analysis.ChannelStatus(channel)
	if err != nil {
		return apierr.Internal("Failed to load playlist", err)
	}
	list := []series.Series{item}
	s.Analysis.ApplyEpisodes(list)
	sync := jobs.Sync{Status: jobs.Merge(jobs.Complete, status.Status), Loaded: status.Loaded}
	return s.respond(e, http.StatusOK, seriesDetail{Series: addressed(list[0]), Sync: sync, Episodes: status.Episodes, Dates: status.Dates})
}

// ocrSetting is the answer of the recognition setting routes.
type ocrSetting struct {
	Enabled bool `json:"enabled"`
	// Available tells whether this build can recognize anything: without the `ocr` build tag the setting can be
	// read but not turned on.
	Available bool `json:"available"`
}

func (s *Server) getSeriesOCR(e *core.RequestEvent) error {
	noStore(e)
	if err := s.Accounts.RequireAdmin(e.Auth.Id); err != nil {
		return err
	}
	enabled, err := series.OCREnabled(s.App)
	if err != nil {
		return apierr.Internal("Failed to read the recognition setting", err)
	}
	return s.respond(e, http.StatusOK, ocrSetting{Enabled: enabled, Available: s.OCR != nil})
}

// setSeriesOCR answers PATCH /api/admin/series-ocr. The change is written under the administration lock; the
// analysis is told only once it is committed, since it recomputes the stored series on either transition.
func (s *Server) setSeriesOCR(e *core.RequestEvent) error {
	noStore(e)
	if err := s.Accounts.RequireAdmin(e.Auth.Id); err != nil {
		return err
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readBody(e, &input, 1024); err != nil || input.Enabled == nil {
		return accounts.AdminInvalid("Choose whether thumbnail recognition is enabled.", nil)
	}
	if *input.Enabled && s.OCR == nil {
		return apierr.New(http.StatusConflict, "OCR_UNAVAILABLE", "Thumbnail recognition is not available in this build.")
	}
	changed := false
	err := s.Accounts.AdminTx(e.Auth.Id, func(tx core.App, _ *core.Record) error {
		var err error
		changed, err = series.SetOCREnabled(tx, *input.Enabled)
		return err
	})
	if err != nil {
		return err
	}
	if changed {
		s.Analysis.OCRSettingChanged(*input.Enabled)
	}
	return s.respond(e, http.StatusOK, ocrSetting{Enabled: *input.Enabled, Available: s.OCR != nil})
}
