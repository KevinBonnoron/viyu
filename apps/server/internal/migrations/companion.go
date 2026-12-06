package migrations

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// dropCompanionDevices deletes the paired browsers of the abandoned YouTube companion. The subscriptions it
// created stay as they are: importExact drops their `synced` mark right after the data migrations, so they need
// no data step. A database created from the snapshot never had the collection, and a second run finds nothing.
func dropCompanionDevices(app core.App) error {
	collection, err := app.FindCollectionByNameOrId("companion_devices")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return app.Delete(collection)
}
