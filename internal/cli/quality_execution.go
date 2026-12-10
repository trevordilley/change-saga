package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/quality"
)

func qualityExecutionSet(args []string, out io.Writer, stdin io.Reader) error {
	name := "quality execution set"
	flags := commandFlags(name, commandUsage[name], out)
	feature := featureIDFlag(flags)
	from := flags.String("from", "", "complete structured execution document, or - for stdin")
	dry := flags.Bool("dry-run", false, "validate without writing")
	jsonOutput := flags.Bool("json", false, "machine-readable mutation")
	if err := flags.Parse(normalizeLivingArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 || *from == "" {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	var value quality.Execution
	if err := readStrictAuthoringJSON(*from, stdin, &value); err != nil {
		return err
	}
	f, err := requireFeature(flags.Arg(0), *feature)
	if err != nil {
		return err
	}
	result, err := quality.SetExecution(flags.Arg(0), f.ID, value, *dry)
	if err != nil {
		return err
	}
	return writeQualityMutation(out, name, []quality.MutationResult{result}, *jsonOutput)
}

func qualityRead(ctx context.Context, operation string, args []string, out io.Writer) (resultErr error) {
	var usage bytes.Buffer
	machine := jsonFlagRequested(args)
	if operation == "exec" {
		machine = false
	}

	defer func() {
		if resultErr == nil {
			return
		}
		var status *StatusError
		if errors.As(resultErr, &status) {
			return
		}
		if machine && !errors.Is(resultErr, flag.ErrHelp) {
			schema := "change-saga.quality-" + operation + "/v1"
			if operation == "stories" {
				schema = "change-saga.story-code/v1"
			}
			if err := writeJSON(out, map[string]any{"schema": schema, "ok": false, "error": map[string]string{"code": "quality_read_failed", "message": resultErr.Error()}}); err != nil {
				resultErr = err
				return
			}
			resultErr = &StatusError{Code: 1}
		} else if usage.Len() > 0 && (operation != "exec" || errors.Is(resultErr, flag.ErrHelp)) {
			_, _ = io.Copy(out, &usage)
		}
	}()

	name := "quality " + operation
	if operation == "stories" {
		name = "story list"
	}
	flags := commandFlags(name, commandUsage[name], &usage)
	against, story, criterion, review := new(string), new(string), new(string), new(string)
	ref := new(string)
	all := new(bool)
	feature := new(string)
	bank := flags.String("bank", "", "automated test-bank ID or URN")
	platform := flags.String("platform", "", "explicit authored platform ID")
	head := new(string)
	if operation != "stories" {
		head = flags.String("head", "", "source view; default HEAD; --head requires --against for test selection")
	}
	repo := flags.String("repo", "", "separate source checkout")
	format := "text"
	jsonOutput := new(bool)
	if operation != "exec" {
		jsonOutput = flags.Bool("json", false, "machine-readable JSON")
	}
	if operation == "coverage" {
		feature = flags.String("feature", "", "coverage feature ID or URN")
	} else if operation == "stories" {
		ref = flags.String("ref", "", "COMMIT:PATH[#LSTART[-LEND]]; recorded source-to-story and test lookup")
	} else {
		ref = flags.String("ref", "", "COMMIT:PATH[#LSTART[-LEND]]; recorded source intersection at that commit")
		against = flags.String("against", "", "exact comparison base; no merge-base inference")
		story = flags.String("story", "", "story ID or URN; whole-story selection")
		criterion = flags.String("criterion", "", "criterion URN; whole-story selection")
		review = flags.String("review", "", "optional named review range adapter")
		all = flags.Bool("all", false, "select all current cases, including manual cases")
	}
	if err := flags.Parse(normalizeLivingArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	if *jsonOutput {
		format = "json"
	}
	if operation == "coverage" {
		if *against != "" || *story != "" || *criterion != "" || *review != "" || *all {
			return fmt.Errorf("quality coverage accepts --feature, --repo and --head, not selection scopes")
		}
		report, err := livingapp.QualityCoverage(ctx, flags.Arg(0), *repo, *head, *feature, livingapp.AutomationFilter{Bank: *bank, Platform: *platform})
		if err != nil {
			return err
		}
		if format == "json" {
			return writeJSON(out, report)
		}
		_, err = io.WriteString(out, report.Text())
		return err
	}
	if *feature != "" {
		return fmt.Errorf("--feature is a coverage filter; use --story, --criterion, --against, --review or --all to select tests")
	}
	if operation == "stories" && *ref == "" {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	plan, err := livingapp.PlanQualityTests(ctx, flags.Arg(0), *repo, livingapp.TestSelectionOptions{Ref: *ref, Against: *against, Head: *head, Story: *story, Criterion: *criterion, Review: *review, All: *all, Bank: *bank, Platform: *platform})
	if err != nil {
		return err
	}
	if operation == "stories" {
		plan.Schema = "change-saga.story-code/v1"
	}
	if operation == "exec" {
		output, err := livingapp.QualityExecOutput(plan)
		if err != nil {
			return err
		}
		if _, err = io.WriteString(out, output); err != nil {
			return err
		}
		if !plan.Complete {
			return &StatusError{Code: 3}
		}
		return nil
	}
	switch format {
	case "json":
		err = writeJSON(out, plan)
	default:
		fmt.Fprintf(out, "%d selected cases across %d stories\n%s\n", len(plan.Tests), len(plan.Stories), plan.Strategy)
		if plan.Source != nil {
			fmt.Fprintf(out, "Source: %s\n", plan.Source.Location.String())
			for _, match := range plan.Source.Matches {
				currency := "current source"
				if !match.SourceCurrent {
					currency = "source needs reassessment"
				}
				fmt.Fprintf(out, "  Owner: %s (%s)\n  Pin: %s\n", match.Target, currency, match.Reference.Location().String())
				if match.Location != nil {
					fmt.Fprintf(out, "  Viewed at: %s\n", match.Location.String())
				}
				for _, reason := range match.Reasons {
					fmt.Fprintf(out, "  Issue: %s\n", reason)
				}
			}
		}
		for _, story := range plan.Stories {
			fmt.Fprintf(out, "\nStory: %s — %s\n", story.Title, story.Story)
			for _, path := range story.Via {
				fmt.Fprintf(out, "  Via: %v\n", path)
			}
		}
		for _, t := range plan.Tests {
			fmt.Fprintf(out, "\n%s — %s\n  Why: %v\n  Stories: %v\n  Criteria: %v\n", t.Title, t.TestCase, t.Reasons, t.Stories, t.Criteria)
			for _, impl := range t.Implementations {
				currency := "current"
				if !impl.Current {
					currency = "needs reassessment"
				}
				fmt.Fprintf(out, "  %s / %s: %s (%s)\n", impl.Platform, impl.Level, impl.AutomatedTest, currency)
			}
			for _, c := range t.Code {
				fmt.Fprintf(out, "  Source: %s\n", c.String())
			}
			for _, c := range t.Commands {
				fmt.Fprintf(out, "  Invocation: %s (cwd %q)\n%s\n", c.Source, c.Cwd, c.Command)
			}
		}
		for _, g := range plan.Gaps {
			fmt.Fprintf(out, "%s: %s — %s\n", g.Code, g.Target, g.Message)
		}
		fmt.Fprintln(out, "No tests were executed. Selection and coverage do not prove correctness or passing results.")
	}
	if err != nil {
		return err
	}
	if !plan.Complete {
		return &StatusError{Code: 3}
	}
	return nil
}
