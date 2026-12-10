package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/store"
)

// overviewPart is one of the overview's written parts. The project name
// is saga.json's title and terms are living records, so neither is written
// here.
type overviewPart struct {
	command string
	pkg     string
	title   string
	order   int
	feature bool
}

var overviewParts = map[string]overviewPart{
	"set-work-standards":   {command: "overview set-work-standards", pkg: applayout.OverviewWaysOfWorking + "/" + applayout.WorkStandards, title: "Definition of Done", order: 10},
	"set-technical-design": {command: "overview set-technical-design", pkg: applayout.OverviewTechnicalDesign, title: "Technical design", order: 40},
	"set-pitch":            {command: "overview set-pitch", pkg: applayout.OverviewPitch, title: "Elevator pitch", order: 10},
	"set-data-model":       {command: "overview set-data-model", pkg: applayout.OverviewDataModel, title: "Data model overview", order: 30},
	"set-description":      {command: "overview set-description", pkg: applayout.OverviewDescription, title: "Description", order: 20},
}

// Overview dispatches the overview command family.
func Overview(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	return overviewCommand(ctx, args, out, os.Stdin)
}

func overviewCommand(ctx context.Context, args []string, out io.Writer, stdin io.Reader) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return livingFamilyHelp("overview", []string{"set-pitch", "set-description", "set-data-model", "set-technical-design", "set-work-standards"}, out)
	}
	part, ok := overviewParts[args[0]]
	if !ok {
		return fmt.Errorf("usage: %s", commandUsage["overview"])
	}
	err := setOverviewPart(ctx, part, args[1:], out, stdin)
	if err != nil && jsonFlagRequested(args) {
		return reportJSONMutationFailure(out, err)
	}
	return err
}

// setOverviewPart writes a formal overview part as Markdown,
// creating its fragment the first time.
func setOverviewPart(_ context.Context, part overviewPart, args []string, out io.Writer, stdin io.Reader) error {
	flags := commandFlags(part.command, commandUsage[part.command], out)
	var workKind *string
	if part.pkg == applayout.OverviewWaysOfWorking+"/"+applayout.WorkStandards {
		workKind = flags.String("kind", "", "Definition of Done workflow: features, tasks or bugs; omitted writes the overview")
	}
	var page, title *string
	if part.pkg == applayout.OverviewTechnicalDesign {
		page = flags.String("page", "", "supporting page ID")
		title = flags.String("title", "", "supporting page title")
	}
	var feature *string
	if part.feature {
		feature = flags.String("feature", "", "feature ID or canonical URN")
	}
	subtext := flags.String("subtext", "", "one-line subtext beneath the essay title; omitted preserves it")
	abstract := flags.String("abstract", "", "Markdown abstract, separate from the essay body; omitted preserves it")
	text := flags.String("text", "", "the Markdown content")
	source := flags.String("source", "", "a Markdown file, or - for standard input")
	jsonOutput := flags.Bool("json", false, "emit one machine-readable JSON result")
	quiet := flags.Bool("quiet", false, "suppress successful output")
	if err := flags.Parse(normalizeLivingArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 || (*text == "") == (*source == "") {
		return fmt.Errorf("usage: %s", commandUsage[part.command])
	}
	if workKind != nil && *workKind != "" {
		title, ok := applayout.WorkKindTitle(*workKind)
		if !ok {
			return fmt.Errorf("--kind must be features, tasks or bugs")
		}
		part.pkg = applayout.OverviewWaysOfWorking + "/definition-of-done/" + *workKind + ".fragment"
		part.title = title
		for i, id := range applayout.WorkKindIDs {
			if id == *workKind {
				part.order = (i + 1) * 10
			}
		}
	}
	if page != nil {
		if *page != "" {
			part.pkg = "technical-design-" + *page + ".fragment"
			if !applayout.IsTechnicalDesignPart(part.pkg) {
				return fmt.Errorf("--page must be a valid stable identifier")
			}
			part.title = *page
		}
		if *title != "" {
			part.title = *title
		}
	}
	if *jsonOutput && *quiet {
		return fmt.Errorf("--json and --quiet cannot be combined")
	}
	data := []byte(*text)
	if *source != "" {
		var err error
		if *source == "-" {
			data, err = io.ReadAll(stdin)
		} else {
			data, err = os.ReadFile(*source)
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", strings.ToLower(part.title), err)
		}
	}
	if strings.TrimSpace(string(data)) == "" {
		return fmt.Errorf("the %s is empty; an absent part is already shown as a gap", strings.ToLower(part.title))
	}
	if !strings.HasSuffix(string(data), "\n") {
		data = append(data, '\n')
	}
	given := map[string]bool{}
	flags.Visit(func(value *flag.Flag) { given[value.Name] = true })
	if strings.ContainsAny(*subtext, "\r\n") {
		return fmt.Errorf("--subtext must be one line")
	}
	result := fragmentContentOutput{OK: true, Bytes: len(data)}
	err := authorMutation(flags.Arg(0), func(document *saga.Saga) error {
		if err := writeOverviewPart(document, part, feature, subtext, abstract, data, given, &result); err != nil {
			return err
		}
		if part.feature {
			return clearOverviewRevisions(document, *feature)
		}
		return nil
	})
	if err != nil {
		return err
	}
	switch {
	case *quiet:
		return nil
	case *jsonOutput:
		return writeJSON(out, result)
	}
	fmt.Fprintf(out, "Updated the %s: %s (%d bytes)\n", strings.ToLower(part.title), result.Path, result.Bytes)
	return nil
}

// clearOverviewRevisions records that the feature's overview now absorbs every
// delivery feature deliver marked it for.
func clearOverviewRevisions(document *saga.Saga, selector string) error {
	featureID, _ := applayout.FeatureFromURN(document.Manifest.ID, selector)
	feature := document.FindFeature(featureID)
	if feature == nil || len(feature.Plan.OverviewRevisionPending) == 0 {
		return nil
	}
	plan := feature.Plan
	plan.OverviewRevisionPending = nil
	plan.Schema, plan.Version = applayout.FeaturePlanSchemaURL, 5
	return store.WriteJSON(filepath.Join(document.Root, filepath.FromSlash(feature.Path), applayout.FeaturePlanName), plan, false)
}

func writeOverviewPart(document *saga.Saga, part overviewPart, feature, subtext, abstract *string, data []byte, given map[string]bool, result *fragmentContentOutput) error {
	fragment := document.OverviewPart(part.pkg)
	if document.WaysOfWorking != nil {
		for _, essay := range document.WaysOfWorking.Essays() {
			if essay.Path == applayout.OverviewDir+"/"+part.pkg {
				fragment = essay
				break
			}
		}
	}
	rel := applayout.OverviewDir + "/" + part.pkg
	id := document.Manifest.ID + "-" + strings.ReplaceAll(strings.TrimSuffix(part.pkg, ".fragment"), "/", "-")
	if part.feature {
		featureID, ok := applayout.FeatureFromURN(document.Manifest.ID, *feature)
		if !ok || document.FindFeature(featureID) == nil {
			return fmt.Errorf("--feature must name an existing feature")
		}
		rel = applayout.FeatureRel(featureID) + "/" + part.pkg
		id = applayout.FeatureQualifiedID(featureID, "overview")
		fragment = document.FindFeature(featureID).Overview()
	}

	if fragment == nil {
		if !saga.ValidID(id) {
			return fmt.Errorf("generated fragment identity is invalid or too long; use a shorter page ID")
		}
		if part.feature {
			target := saga.FragmentTarget(document.Manifest.ID, id)
			if existing := saga.MutationIndexFromDocument(document).Targets[target]; existing != "" {
				return fmt.Errorf("overview fragment identity %s is already used at %s", target, existing)
			}
		}
		manifest := saga.FragmentManifest{
			Version: saga.CurrentVersion, ID: id, Subtext: *subtext, Abstract: *abstract,
			Title: part.title, MediaType: "text/markdown", Entrypoint: "content.md", Order: part.order,
		}
		dir := filepath.Join(document.Root, filepath.FromSlash(rel))
		if err := store.CommitDir(document.Root, dir, func(stage string) error {
			if err := os.Chmod(stage, 0o755); err != nil {
				return err
			}
			return populateFragment(stage, manifest, "", data)
		}); err != nil {
			return err
		}
		result.Target = saga.FragmentTarget(document.Manifest.ID, manifest.ID)
		result.Path = rel + "/" + manifest.Entrypoint
		result.MediaType = manifest.MediaType
		return nil
	}
	if (part.feature || part.pkg == applayout.OverviewDataModel || applayout.IsTechnicalDesignPart(part.pkg)) && fragment.MediaType != "text/markdown" {
		return fmt.Errorf("the overview must be Markdown")
	}
	entrypoint := filepath.Join(fragment.Directory, filepath.FromSlash(fragment.Entrypoint))
	if info, err := os.Lstat(entrypoint); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("fragment entrypoint must not be a symlink")
	}
	writes := []store.WriteBatchEntry{{Path: entrypoint, Data: data}}
	if given["subtext"] || given["abstract"] {
		manifestPath := filepath.Join(fragment.Directory, "fragment.json")
		var manifest saga.FragmentManifest
		if err := readStrictJSONPath(manifestPath, &manifest); err != nil {
			return err
		}
		if given["subtext"] {
			manifest.Subtext = *subtext
		}
		if given["abstract"] {
			manifest.Abstract = *abstract
		}
		encoded, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return err
		}
		writes = append(writes, store.WriteBatchEntry{Path: manifestPath, Data: append(encoded, '\n')})
	}
	if err := store.WriteBatch(writes); err != nil {
		return err
	}
	result.Target = fragment.Target
	result.Path = filepath.ToSlash(filepath.Join(fragment.Path, fragment.Entrypoint))
	result.MediaType = fragment.MediaType
	return nil
}
