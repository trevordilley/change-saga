package cli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func whiteboardAbstractionCommand(ctx context.Context, args []string, out io.Writer) error {
	name := "whiteboard abstraction edit"
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, commandUsage[name])
		fmt.Fprint(out, abstractionAuthoringGuidance)
		return nil
	}
	if args[0] != "edit" {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	flags := commandFlags(name, commandUsage[name], out)
	id := flags.String("id", "", "stable whiteboard document ID")
	expected := flags.String("expected-content-digest", "", "exact current content digest from whiteboard describe")
	from := flags.String("from", "", "same shared operation array as diagram edit; JSON file or - for stdin")
	dryRun := flags.Bool("dry-run", false, "resolve and validate the complete edit without writing")
	jsonOutput := flags.Bool("json", false, "machine-readable result")
	if err := flags.Parse(normalizeLivingArgs(args[1:])); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 || *id == "" || *expected == "" || *from == "" {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	data, err := readBoundedInput(*from, requirements.MaxRecordBytes, "abstraction operations")
	if err != nil {
		return err
	}
	ops, err := diagram.DecodeOperations(data)
	if err != nil {
		return err
	}
	root := flags.Arg(0)
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		return err
	}
	if manifest.Version != 5 {
		return fmt.Errorf("whiteboards require a v5 Saga")
	}
	result, err := requirements.EditWhiteboardAbstraction(ctx, root, manifest.ID, *id, *expected, ops, *dryRun)
	if err != nil {
		return err
	}
	if *jsonOutput {
		return writeJSON(out, result)
	}
	verb := "Applied"
	if *dryRun {
		verb = "Would apply"
	}
	fmt.Fprintf(out, "%s shared abstraction operations to %s\nContent digest: %s\nChanged elements: %v\n", verb, *id, result.ContentDigest, result.ChangedElements)
	return nil
}

const abstractionAuthoringGuidance = `
Levels of abstraction:
  Design for depth: levels are one narrative; a reader stepping down must never
  lose their place. Persist landmarks (same position, name, shape, colour),
  expand elements in place, carry each relationship down to the parts that
  realise it, and move things locally - never reflow the whole board between
  levels; split into another board instead. Each deeper level shows a new
  picture - the inside of what the reader zoomed or switched into, drawn as its
  own flow, structure or system. Text about
  an element belongs to that element (label, description hover, note callout),
  never on a deeper level. Expand only elements with parts worth drawing; stop
  when no new structure remains. Nest parts inside the element they explain
  (expands) and fill its region. Author top-down and start big: overview at
  about 64x ordinary sizes (font 1280, stroke 128), opened via initial_level and
  kept sparse; halve sizes per 2x step; step 2-4x between levels. Out of room?
    {"op":"scale","value":4}
  multiplies every length and keeps level zooms. Give prototypes on large boards
  a viewport_width (390 phone, 1280 desktop) so their page lays out normally.
  Keep each level's camera width at least the canvas extent / 10000; whiteboard
  check warns past that, where panning jitters. Split boards that need more depth.
  Read the complete source with whiteboard get; inspect named levels, canonical
  paths, frozen/mapped sources and effective membership with whiteboard describe.
  Use the returned content_digest as --expected-content-digest for an atomic edit.
  The focused level/range/expansion/map array is shared with diagram edit:
    {"op":"level-add","id":"overview","set":{"name":"Overview","zoom":1}}
    {"op":"level-add","id":"detail","set":{"name":"Detail","zoom":2}}
    {"op":"level-rename","id":"detail","set":{"name":"Service detail"}}
    {"op":"level-move","id":"detail","set":{"zoom":4}}
    {"op":"range-set","id":"summary","set":{"through":"overview"}}
    {"op":"range-set","id":"contents","set":{"from":"detail"}}
    {"op":"expand-set","id":"contents","set":{"expands":"summary"}}
  level-remove removes a stable ID only after all references are repaired in the
  same final-valid batch; never cascade or silently remove the last level.
  range-clear and expand-clear remove only their own metadata. For pinned frames:
    {"op":"level-map-set","id":"frame","set":{"level_map":{"child-overview":"overview","child-detail":"detail"}}}
  level-map-clear freezes the child opening level. A map includes every child
  level once in increasing host order, starting at the frame's first active level.
  --dry-run resolves and validates without writes; stale digests fail unchanged.
  Existing element IDs, geometry and exact pins are preserved by abstraction edits;
  scale changes only lengths.
  This focused command rejects move/remove/update and other general diagram edits
  (scale is accepted).
  level-move without before appends to the end, including a zoom-only change.
  To retain a middle position, specify before with its next stable level ID.
  range-set replaces both bounds; omitted bounds become unbounded. Include both
  from and through when adjusting one bound while preserving the other.
  Initial-level selection and explicit opt-out remain complete-source edits.
  Complete-source whiteboard publish and slide authoring remain supported.
  whiteboard export --id ID [--level ID] --output FILE.svg writes one static root
  anchor outside the Saga; omission selects authored initial/first, not the last
  browser camera. Complete source, Items, identity and exact pins remain saved.
  Zero metadata means zero saved levels; one level still zooms physically.
  The level follows zoom by default (Follow zoom); readers can change it by hand
  with Option/Alt + scroll, [ / ] or gauge marks, which turns Follow zoom off
  until L turns it back on. Make every level make sense both when zoomed into
  and when switched from the opening view: nest parts where their parent was. Go to level
  is separate from Focus section.
  Home chooses the exact initial anchor; Fit fits the whole board; resize keeps
  world center/width. Legacy overview-only paint is suppressed in opted-in scopes,
  detailed fields are kept, and inactive legacy policies stay saved with diagnostics.
  install-skill includes a self-contained Levels of abstraction authoring guide.
  Repository source and operation examples: examples/levels-of-abstraction/README.md.
`
