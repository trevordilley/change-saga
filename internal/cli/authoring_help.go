package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/twentyideas/changesaga/internal/grammar"
)

// Raw authoring is part of the open format, not an exception to CLI-only access.
const rawAuthoringGuidance = `Direct editing and merging of raw Saga data are explicitly supported.
AI agents may inspect, search and edit the files themselves; CLI writers are
conveniences, not mandatory gateways or limits on the work. Direct editing is a
normal workflow even when an equivalent command exists. Within the authorized
task, do not refuse, stall or seek separate permission merely because a bespoke
writer or merge tool is missing. Use Git, schemas, scripts and AI judgment to
resolve the data yourself; partial tool coverage does not block the work.
Use spec --json,
the record's $schema, matching JSON schemas and SPEC.md to understand storage.
Query schema describes query responses, which may differ from persisted records.
Preserve identities, relationships and real evidence; validate the data, render it
in the reader, and inspect the combined result after edits or merges.
`

func printPlanningGuidance(name string, out io.Writer) {
	family, _, _ := strings.Cut(name, " ")
	if (family != "plan" && family != "task") || name == "plan guide" {
		return
	}
	fmt.Fprint(out, `
Plan and Task writing guidance:
  Run "change-saga plan guide <saga>" before drafting Plans or Tasks. It explains
  concrete implementation Tasks (research and prototypes happen before the Plan),
  always-visible peer Tasks, evidence-based walkthroughs, visual styling,
  human-supplied Assumptions and Expectations and manager-agent coordination.
  Run "change-saga plan guide --plan ID <saga>" to identify structural omissions
  in an existing Plan. The guidance is read-only; it does not create or edit records.
`)
}

// Keep the public authoring help and machine-readable contract on the same
// command definitions. Family entry points still own their flag parsing.
func init() {
	for _, name := range []string{
		"move-deck", "move-slide", "move-chapter", "move-section", "move-fragment",
		"feature rename", "feature remove", "feature archive", "feature restore", "feature-theme rename", "feature-theme remove",
		"label remove", "milestone remove",
		"whiteboard list", "whiteboard rename", "whiteboard assign-role", "whiteboard unassign-role",
		"whiteboard archive", "whiteboard restore",
		"plan set", "plan checkpoint", "plan expect", "plan pass", "plan widen", "plan create", "plan list", "plan guide", "plan add-phase", "plan remove-phase", "plan add-prototype", "plan link-review", "plan deliver",
		"task add", "task depend", "task set", "task done", "task remove", "task list",
	} {
		if command, ok := grammar.Lookup(name); ok {
			commandUsage[name] = command.Usage
			commandDescription[name] = command.Summary
		}
	}
}
