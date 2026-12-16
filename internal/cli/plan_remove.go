package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// planRemove removes a whole body of work, never a feature membership. A Plan's
// Tasks derive that membership; their stories remain independently authored.
func planRemove(ctx context.Context, args []string, out io.Writer) error {
	return runRemoval(ctx, "plan remove", args, out, "plan", "Plan ID or URN; deletes the whole Plan across all features", func(value string) removalCollector {
		return func(root, sagaID string, document requirements.Document) (removalPlan, error) {
			id, err := recordID(value, sagaID, "plan")
			if err != nil {
				return removalPlan{}, err
			}
			sagaDocument, validation, err := saga.Load(root)
			if err != nil {
				return removalPlan{}, err
			}
			if !validation.Valid {
				return removalPlan{}, fmt.Errorf("cannot remove a Plan from a structurally invalid Saga; run change-saga validate")
			}
			plan := sagaDocument.FindPlan(id)
			if plan == nil {
				return removalPlan{}, fmt.Errorf("plan %q does not exist; use change-saga plan list --all", value)
			}
			if plan.Delivered() {
				return removalPlan{}, fmt.Errorf("plan %q was delivered on %s and no longer changes; delivered Plans remain readable and cannot be removed", id, plan.DeliveredAt.Format("2006-01-02"))
			}
			links, err := linkRecordsAbout(root, sagaID, document, plan.Target)
			if err != nil {
				return removalPlan{}, err
			}
			return removalPlan{resource: plan.Target, paths: append([]string{plan.Directory}, links...)}, nil
		}
	})
}
