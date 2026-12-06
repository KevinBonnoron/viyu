package subscriptions

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// ClearHistory deletes every watch history entry of the account; clearing an empty history is not an error.
// The entries go one by one, in one transaction: record deletes broadcast realtime events, so connected
// clients drop the entries without a refetch, and a failure leaves the history whole.
func (s *Service) ClearHistory(userID string) error {
	err := s.app.RunInTransaction(func(tx core.App) error {
		entries, err := tx.FindRecordsByFilter(historyCollection, "user = {:user}", "", 0, 0, dbx.Params{"user": userID})
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := tx.Delete(entry); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return internalError("Failed to clear history", err)
	}
	return nil
}
