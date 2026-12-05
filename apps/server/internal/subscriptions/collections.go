package subscriptions

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
)

// CheckCollection returns Collection not found unless the collection belongs to the profile.
func CheckCollection(app core.App, profileID, collectionID string) error {
	_, err := app.FindFirstRecordByFilter(collectionsCollection, "id = {:id} && profile = {:profile}", dbx.Params{"id": collectionID, "profile": profileID})
	if errors.Is(err, sql.ErrNoRows) {
		return apierr.NotFound("Collection")
	}
	if err != nil {
		return apierr.Internal("Failed to read the collection", err)
	}
	return nil
}
