package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Whiteboard manages complete technical-design documents using the shared
// diagram grammar, exact source pins and editable current records.
func Whiteboard(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return livingFamilyHelp("whiteboard", []string{"abstraction", "export", "publish", "get", "describe", "check", "list", "assign-role", "unassign-role", "rename", "archive", "restore"}, out)
	}
	err := whiteboardCommand(ctx, args[0], args[1:], out)
	if err != nil && jsonFlagRequested(args) {
		return reportLivingMutationFailure(out, "whiteboard "+args[0], err)
	}
	return err
}

func whiteboardCommand(ctx context.Context, op string, args []string, out io.Writer) error {
	if op == "export" {
		return whiteboardExportCommand(ctx, args, out)
	}
	if op == "abstraction" {
		return whiteboardAbstractionCommand(ctx, args, out)
	}
	switch op {
	case "list", "assign-role", "unassign-role", "rename", "archive", "restore":
		return whiteboardMetadataCommand(ctx, op, args, out)
	}
	if op != "publish" && op != "get" && op != "describe" && op != "check" {
		return fmt.Errorf("whiteboards support abstraction, export, publish, get, describe, check, list, assign-role, unassign-role, rename, archive and restore; usage: %s", commandUsage["whiteboard"])
	}
	name := "whiteboard " + op
	flags := commandFlags(name, commandUsage[name], out)
	boardID := flags.String("id", "", "whiteboard document ID")
	focus := flags.String("focus", "", "frame or element instance path")
	repo := flags.String("repo", "", "source checkout used to pin evidence on publish")
	from := flags.String("from", "", "complete diagram.Document JSON file, or - for stdin")
	title := flags.String("name", "Whiteboard", "whiteboard title")
	format := flags.String("format", "text", "text or json (describe)")
	level := flags.String("level", "", "describe: only what is painted at this abstraction level")
	inside := flags.String("inside", "", "describe: one element's whole inside, every level (any of its paths)")
	view := flags.String("view", "", "describe: outline (compact concept tree; default for text) or full (every representation; default for json)")
	var stories, intents stringList
	if op == "describe" {
		flags.Var(&stories, "story", "story URN to match; repeat for any selected story")
		flags.Var(&intents, "intent", "proposed, implemented or unspecified; repeat for any selected intent")
	}
	jsonOutput := flags.Bool("json", false, "machine-readable result")
	if err := flags.Parse(normalizeLivingArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 || !livingid.ValidID(*boardID) {
		return fmt.Errorf("requires --id with a valid whiteboard document ID and one Saga path")
	}
	if *format != "text" && *format != "json" {
		return fmt.Errorf("--format must be text or json")
	}
	filter := diagram.Filter{Stories: stories, Intents: intents}
	if err := filter.Validate(); err != nil {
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
	if op == "publish" {
		if *from == "" {
			return fmt.Errorf("publishing a whiteboard requires --from")
		}
		if *focus != "" {
			return fmt.Errorf("publishing replaces the complete board; --focus is read-only")
		}
		data, err := readBoundedInput(*from, requirements.MaxRecordBytes, "whiteboard diagram")
		if err != nil {
			return err
		}
		var doc diagram.Document
		if err := requirements.DecodeInventoryJSON(data, &doc); err != nil {
			return err
		}
		if err := pinWhiteboardEvidence(ctx, firstNonEmpty(*repo, root), &doc); err != nil {
			return err
		}
		value, err := requirements.PublishWhiteboard(ctx, root, manifest.ID, *boardID, "", "", *title, doc)
		if err != nil {
			return err
		}
		return writeJSON(out, value)
	}
	if *from != "" {
		return fmt.Errorf("--from requires whiteboard publish")
	}
	if op == "check" {
		if err := requirements.ValidateWhiteboard(root, manifest.ID, *boardID); err != nil {
			return err
		}
	}
	value, err := requirements.LoadResolvedWhiteboard(root, manifest.ID, *boardID, "")
	if err != nil {
		return err
	}
	if value == nil {
		return fmt.Errorf("whiteboard %q does not exist; publish it with whiteboard publish --id %s", *boardID, *boardID)
	}
	if op == "get" && *focus == "" {
		return writeJSON(out, value.Revision.Document)
	}
	displayName := value.Revision.Name
	{
		metadata, err := requirements.LoadWhiteboardMetadata(root, manifest.ID)
		if err != nil {
			return err
		}
		if metadata.Boards[*boardID].Name != "" {
			displayName = metadata.Boards[*boardID].Name
		}
	}
	digest, err := requirements.WhiteboardContentDigest(value.Revision)
	if err != nil {
		return err
	}
	if *view != "" && *view != "outline" && *view != "full" {
		return fmt.Errorf("--view must be outline or full")
	}
	if op != "describe" && (*level != "" || *inside != "" || *view != "") {
		return fmt.Errorf("--level, --inside and --view apply only to whiteboard describe")
	}
	if op == "describe" && (*level != "" || *inside != "") && *view == "full" {
		return fmt.Errorf("--level and --inside read the outline; drop --view full")
	}
	outline := op == "describe" && *focus == "" && (*view == "outline" || *level != "" || *inside != "" || (*view == "" && *format == "text"))
	if outline {
		options := diagram.OutlineOptions{Level: *level, Inside: *inside, Filter: filter}
		// A leveled board opens progressively: the opening level first.
		if a := value.Revision.Document.Abstraction; options.Level == "" && options.Inside == "" && *view == "" && a != nil && len(a.Levels) > 1 {
			options.Level = a.InitialLevel
			if options.Level == "" {
				options.Level = a.Levels[0].ID
			}
		}
		result, err := value.Composition.Outline(options)
		if err != nil {
			return err
		}
		if *format == "json" {
			// Agents parse the outline rather than read it, so it is compact.
			encoder := json.NewEncoder(out)
			encoder.SetEscapeHTML(false)
			return encoder.Encode(map[string]any{"whiteboard": *boardID, "name": displayName, "content_digest": digest, "outline": result})
		}
		if _, err := fmt.Fprintf(out, "Whiteboard %s: %s (content %s)\n", *boardID, displayName, digest); err != nil {
			return err
		}
		result.WriteText(out, "whiteboard describe --id "+*boardID)
		return nil
	}
	description, err := value.Composition.DescribeFiltered(*focus, filter)
	if err != nil {
		return err
	}
	if op == "check" {
		warnings := whiteboardNoteWarnings(value.Revision.Document, manifest.Source.Repository)
		needsStoryState := false
		for _, instance := range append(description.Elements, description.Connections...) {
			if len(instance.Stories) > 0 && (instance.Intent == "proposed" || instance.Intent == "implemented") {
				needsStoryState = true
				break
			}
		}
		if needsStoryState {
			records, err := requirements.Load(root, manifest.ID)
			if err != nil {
				warnings = append(warnings, whiteboardWarning{Code: "intent_consistency_unavailable", Message: fmt.Sprintf("Could not evaluate intent against story lifecycle: %v", err)})
			} else {
				warnings = append(warnings, whiteboardIntentWarnings(description, records)...)
			}
		}
		for _, d := range description.AbstractionDiagnostics {
			warnings = append(warnings, whiteboardWarning{Element: d.Element, Code: "abstraction_inactive_" + d.Field, Message: d.Message})
		}
		for _, message := range value.Revision.Document.AbstractionPrecisionWarnings() {
			warnings = append(warnings, whiteboardWarning{Code: "abstraction_precision", Message: message})
		}
		if *jsonOutput || *format == "json" {
			return writeJSON(out, map[string]any{"whiteboard": *boardID, "content_digest": digest, "valid": true, "warnings": warnings})
		}
		if _, err := fmt.Fprintf(out, "Whiteboard %s: valid\n", *boardID); err != nil {
			return err
		}
		for _, warning := range warnings {
			fmt.Fprintf(out, "Warning %s [%s]: %s\n", warning.Element, warning.Code, warning.Message)
		}
		return nil
	}
	if op == "get" || *jsonOutput || *format == "json" {
		return writeJSON(out, map[string]any{"whiteboard": *boardID, "content_digest": digest, "name": displayName, "diagram": description})
	}
	fmt.Fprintf(out, "Whiteboard %s: %s\n", *boardID, displayName)
	if description.Focus != "" {
		fmt.Fprintf(out, "Focus: %s\n", description.Focus)
	}
	diagram.WriteAbstractionScopes(out, description.AbstractionScopes)
	for _, d := range description.AbstractionDiagnostics {
		fmt.Fprintf(out, "Warning %s.%s: %s\n", d.Element, d.Field, d.Message)
	}
	seen := map[string]bool{}
	for _, element := range description.Elements {
		writeWhiteboardInstance(out, element)
		seen[element.Path] = true
	}
	for _, connection := range description.Connections {
		if !seen[connection.Path] {
			writeWhiteboardInstance(out, connection)
		}
	}
	if len(description.Context) > 0 {
		fmt.Fprintln(out, "Context:")
		for _, element := range description.Context {
			writeWhiteboardInstance(out, element)
		}
	}
	return nil
}

func writeWhiteboardInstance(out io.Writer, instance diagram.Instance) {
	element := instance.Element
	fmt.Fprintf(out, "  %s [%s]", instance.Path, element.Kind)
	if element.Label != "" {
		fmt.Fprintf(out, " %q", element.Label)
	}
	if instance.Opaque {
		fmt.Fprint(out, " (SVG; structured detail unavailable)")
	}
	if instance.From != "" || instance.To != "" {
		fmt.Fprintf(out, " %s -> %s", instance.From, instance.To)
	}
	if instance.About != "" {
		fmt.Fprintf(out, " about=%s", instance.About)
	}
	fmt.Fprintf(out, " intent=%s stories=%s\n", instance.Intent, strings.Join(instance.Stories, ","))
	diagram.WriteElementAbstraction(out, element.Abstraction)
	diagram.WriteAbstractionInstance(out, instance.Abstraction)
	for _, text := range []string{element.Summary, element.Description, element.Detail, element.Note} {
		if text != "" {
			fmt.Fprintf(out, "    %s\n", text)
		}
	}
	for _, ref := range element.Evidence {
		fmt.Fprintf(out, "    evidence: %s — %s\n", ref.Location().String(), ref.Note)
	}
	for _, link := range element.CriterionLinks {
		fmt.Fprintf(out, "    criterion: %s @ %s — %s\n", link.Criterion, link.StoryRevision, link.Rationale)
	}
	if element.Record != "" {
		fmt.Fprintf(out, "    record: %s\n", element.Record)
	}
	if element.Documentation != nil {
		fmt.Fprintf(out, "    documentation: %s @ %s\n", element.Documentation.Target, element.Documentation.Revision)
	}
	if source := instance.Source; source != nil {
		fmt.Fprintf(out, "    source: %s @ %s", source.Target, source.Revision)
		if source.Element != "" {
			fmt.Fprintf(out, " element=%s", source.Element)
		}
		if source.Relationship != "" {
			fmt.Fprintf(out, " relationship=%s", source.Relationship)
		}
		fmt.Fprintln(out)
	}
}

func appendWhiteboardIssues(root string, document *saga.Saga, validation *saga.Validation) {
	if document == nil || document.Manifest.Version != 5 {
		return
	}
	if err := requirements.ValidateWhiteboards(root, document.Manifest.ID); err != nil {
		appendLoadIssues(validation, requirements.WhiteboardDir, err)
	}
}

// Inputs may name a commit-ish and omit a digest. Publication records the exact
// authored bytes; a supplied digest must match, never silently replacing it.
func pinWhiteboardEvidence(ctx context.Context, checkout string, doc *diagram.Document) error {
	var resolver *coderesolve.Resolver
	defer func() {
		if resolver != nil {
			resolver.Close()
		}
	}()
	for i := range doc.Elements {
		for j, ref := range doc.Elements[i].Evidence {
			if resolver == nil {
				var err error
				resolver, err = coderesolve.New(ctx, checkout)
				if err != nil {
					return err
				}
			}
			commit, err := resolveCommit(ctx, checkout, ref.Commit)
			if err != nil {
				return err
			}
			location := ref.Location()
			location.Commit = commit
			authored, err := resolver.Author(ctx, location, ref.Note)
			if err != nil {
				return err
			}
			if ref.Digest != "" && ref.Digest != authored.Digest {
				return fmt.Errorf("%s: evidence digest does not match saved bytes", doc.Elements[i].ID)
			}
			doc.Elements[i].Evidence[j] = authored
		}
		for j, selection := range doc.Elements[i].Selections {
			if resolver == nil {
				var err error
				resolver, err = coderesolve.New(ctx, checkout)
				if err != nil {
					return err
				}
			}
			commit, err := resolveCommit(ctx, checkout, selection.Code.Commit)
			if err != nil {
				return err
			}
			location := selection.Code.Location()
			location.Commit = commit
			authored, err := resolver.Author(ctx, location, selection.Code.Note)
			if err != nil {
				return err
			}
			if selection.Code.Digest != "" && selection.Code.Digest != authored.Digest {
				return fmt.Errorf("%s: selected-byte digest does not match saved bytes", doc.Elements[i].ID)
			}
			doc.Elements[i].Selections[j].Code = authored
		}

	}
	return nil
}
