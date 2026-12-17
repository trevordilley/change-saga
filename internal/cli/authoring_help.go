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

// Keep the ordinary help and text spec on the same complete authoring path.
const whiteboardPrototypeGuidance = `
Registered prototypes on whiteboards:
  1. Read the existing prototype and its exact definition pin:
     change-saga query prototype --saga change.saga --prototype PROTOTYPE_ID
     Copy data.prototype.target to source.target and data.prototype.content_digest
     to source.revision. Do not use data.prototype.source.content_digest (the HTML
     package hash) or a repository commit as the definition pin.
  2. For an existing board, keep its complete source:
     change-saga whiteboard get --id architecture change.saga > board.json
     Add a native element to its elements array, preserving the other elements:
     {"id":"checkout","kind":"prototype","label":"Checkout","x":200,"y":150,
      "width":900,"height":650,"style":"primary",
      "source":{"target":"<data.prototype.target>","revision":"<data.prototype.content_digest>"}}
     A new board needs a complete diagram document; spec --json exposes a full
     example at whiteboards.diagram_source.prototype.example_document.
  3. Publish the complete board and check its references:
     change-saga whiteboard publish --id architecture --from board.json change.saga
     change-saga whiteboard check --id architecture change.saga
  Visible supported html/repo nodes run automatically, together, without an
  activation click, selection or zoom threshold. Pan/zoom preserves visible
  sessions; offscreen exit unloads them and entry starts them automatically.
  Navigate canvas routes input over live apps without resetting them. Open
  prototype retains the canonical full page and story/criterion annotations.
  External/embed providers remain link-out only. Stale pins stay exact; missing
  sources never substitute current content. No autoplay flag is needed.
`

func printWhiteboardPrototypeGuidance(name string, out io.Writer) {
	if name == "whiteboard abstraction edit" {
		fmt.Fprint(out, abstractionAuthoringGuidance)
	}
	if name == "whiteboard" || name == "whiteboard publish" {
		fmt.Fprint(out, whiteboardPrototypeGuidance)
		fmt.Fprint(out, abstractionAuthoringGuidance)
	}
}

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
		"whiteboard abstraction edit", "whiteboard list", "whiteboard rename", "whiteboard assign-role", "whiteboard unassign-role",
		"whiteboard archive", "whiteboard restore",
		"plan set", "plan remove", "plan checkpoint", "plan expect", "plan pass", "plan widen", "plan create", "plan list", "plan guide", "plan add-phase", "plan remove-phase", "plan add-prototype", "plan link-review", "plan deliver",
		"task add", "task depend", "task set", "task done", "task remove", "task list",
	} {
		if command, ok := grammar.Lookup(name); ok {
			commandUsage[name] = command.Usage
			commandDescription[name] = command.Summary
		}
	}
}
