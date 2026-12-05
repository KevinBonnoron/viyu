package jobs

import (
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/testutil"
)

// jobs.status and jobs.kind are selects: the constants the code writes and the schema list the same values, so
// one added to the code without the schema (or the other way round) fails here.
func TestJobSelectsMatchTheConstants(t *testing.T) {
	t.Parallel()
	collection, err := testutil.NewApp(t).FindCollectionByNameOrId(jobsCollection)
	if err != nil {
		t.Fatal(err)
	}
	for name, constants := range map[string][]string{
		"status": {jobPending, jobRunning, jobComplete, jobFailed},
		"kind":   {listingKind},
	} {
		field, ok := collection.Fields.GetByName(name).(*core.SelectField)
		if !ok || field.MaxSelect != 1 || !field.Required {
			t.Fatalf("jobs.%s must be a required single select: %#v", name, field)
		}
		for _, value := range constants {
			if !slices.Contains(field.Values, value) {
				t.Errorf("jobs.%s does not accept %q: %v", name, value, field.Values)
			}
		}
		if len(field.Values) != len(constants) {
			t.Errorf("jobs.%s accepts %v, the constants are %v", name, field.Values, constants)
		}
	}
}
