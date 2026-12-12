package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/twentyideas/changesaga/internal/cli"
	"github.com/twentyideas/changesaga/internal/gitexec"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		cli.PrintHelp(stdout)
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch args[0] {
	case "help", "-h", "--help":
		cli.PrintHelp(stdout)
		return 0
	case "version", "--version":
		fmt.Fprintln(stdout, cli.VersionString())
		return 0
	case "artifact":
		err = cli.Artifact(ctx, args[1:], stdout)
	case "export":
		err = cli.Export(ctx, args[1:], stdout)
	case "doctor":
		err = cli.Doctor(ctx, args[1:], stdout)
	case "init":
		err = cli.Init(ctx, args[1:], stdout)
	case "setup-initial-saga":
		err = cli.SetupInitialSaga(args[1:], stdout)
	case "setup-ci":
		err = cli.SetupCI(args[1:], stdout)
	case "label", "milestone":
		err = cli.Classification(ctx, args[0], args[1:], stdout)
	case "feature-theme":
		err = cli.FeatureTheme(ctx, args[1:], stdout)
	case "feature":
		err = cli.Feature(ctx, args[1:], stdout)
	case "review":
		err = cli.Review(ctx, args[1:], stdout)
	case "overview":
		err = cli.Overview(ctx, args[1:], stdout)
	case "component", "system", "data-entity", "erd", "erd-overlay":
		err = cli.Technical(ctx, args[0], args[1:], stdout)
	case "inventory":
		err = cli.Inventory(ctx, args[1:], stdout)
	case "deprecation":
		err = cli.Deprecation(ctx, args[1:], stdout)
	case "term":
		err = cli.Term(ctx, args[1:], stdout)
	case "persona":
		err = cli.Persona(ctx, args[1:], stdout)
	case "flag":
		err = cli.FeatureFlag(ctx, args[1:], stdout)
	case "prototype":
		err = cli.Prototype(ctx, args[1:], stdout)
	case "story":
		err = cli.Story(ctx, args[1:], stdout)
	case "criterion":
		err = cli.Criterion(ctx, args[1:], stdout)
	case "citation":
		err = cli.Citation(ctx, args[1:], stdout)
	case "relation":
		err = cli.Relation(ctx, args[1:], stdout)
	case "plan":
		err = cli.Plan(ctx, args[1:], stdout)
	case "task":
		err = cli.Task(ctx, args[1:], stdout)
	case "design":
		err = cli.Design(ctx, args[1:], stdout)
	case "quality":
		err = cli.Quality(ctx, args[1:], stdout)
	case "deck":
		err = cli.Deck(ctx, args[1:], stdout)
	case "add-deck":
		err = cli.AddDeck(ctx, args[1:], stdout)
	case "add-slide":
		err = cli.AddSlide(ctx, args[1:], stdout)
	case "apply-slide":
		err = cli.ApplySlide(ctx, args[1:], stdout)
	case "diagram":
		err = cli.Diagram(ctx, args[1:], stdout)
	case "whiteboard":
		err = cli.Whiteboard(ctx, args[1:], stdout)
	case "set-slide-content":
		err = cli.SetSlideContent(ctx, args[1:], stdout)
	case "add-item":
		err = cli.AddItem(ctx, args[1:], stdout)
	case "add-section":
		err = cli.AddSection(ctx, args[1:], stdout)
	case "add-chapter":
		err = cli.AddChapter(ctx, args[1:], stdout)
	case "add-fragment":
		err = cli.AddFragment(ctx, args[1:], stdout)
	case "set-fragment-content":
		err = cli.SetFragmentContent(ctx, args[1:], stdout)
	case "add-landmark":
		err = cli.AddLandmark(ctx, args[1:], stdout)
	case "revise-deck":
		err = cli.ReviseDeck(ctx, args[1:], stdout)
	case "remove-deck":
		err = cli.RemoveDeck(ctx, args[1:], stdout)
	case "revise-slide":
		err = cli.ReviseSlide(ctx, args[1:], stdout)
	case "remove-slide":
		err = cli.RemoveSlide(ctx, args[1:], stdout)
	case "revise-item":
		err = cli.ReviseItem(ctx, args[1:], stdout)
	case "remove-item":
		err = cli.RemoveItem(ctx, args[1:], stdout)
	case "revise-chapter":
		err = cli.ReviseChapter(ctx, args[1:], stdout)
	case "remove-chapter":
		err = cli.RemoveChapter(ctx, args[1:], stdout)
	case "revise-section":
		err = cli.ReviseSection(ctx, args[1:], stdout)
	case "remove-section":
		err = cli.RemoveSection(ctx, args[1:], stdout)
	case "revise-fragment":
		err = cli.ReviseFragment(ctx, args[1:], stdout)
	case "remove-fragment":
		err = cli.RemoveFragment(ctx, args[1:], stdout)
	case "move-deck":
		err = cli.MoveDeck(ctx, args[1:], stdout)
	case "move-slide":
		err = cli.MoveSlide(ctx, args[1:], stdout)
	case "move-chapter":
		err = cli.MoveChapter(ctx, args[1:], stdout)
	case "move-section":
		err = cli.MoveSection(ctx, args[1:], stdout)
	case "move-fragment":
		err = cli.MoveFragment(ctx, args[1:], stdout)
	case "cover":
		err = cli.Cover(ctx, args[1:], stdout)
	case "remove-coverage":
		err = cli.RemoveCoverage(ctx, args[1:], stdout)
	case "replace-coverage":
		err = cli.ReplaceCoverage(ctx, args[1:], stdout)
	case "references":
		err = cli.References(ctx, args[1:], stdout)
	case "repin":
		err = cli.Repin(ctx, args[1:], stdout)
	case "sync":
		err = cli.Sync(ctx, args[1:], stdout)
	case "add-claim":
		err = cli.AddClaim(ctx, args[1:], stdout)
	case "verify-claim":
		err = cli.VerifyClaim(ctx, args[1:], stdout)
	case "normalize":
		err = cli.Normalize(ctx, args[1:], stdout)
	case "validate":
		err = cli.Validate(ctx, args[1:], stdout)
	case "reconcile":
		err = cli.Reconcile(ctx, args[1:], stdout)
	case "status":
		err = cli.Status(ctx, args[1:], stdout)
	case "check":
		err = cli.Check(ctx, args[1:], stdout)
	case "preintegrate":
		err = cli.Preintegrate(ctx, args[1:], stdout)
	case "query":
		err = cli.Query(ctx, args[1:], stdout)
	case "visual-qa":
		err = cli.VisualQA(ctx, args[1:], stdout)
	case "theme":
		err = cli.Theme(ctx, args[1:], stdout)
	case "serve", "open":
		// The server outlives edits that cross-command Git caches cannot see.
		gitexec.LongRunning()
		err = cli.Serve(ctx, args[1:], stdout, args[0] == "open")
	case "install-skill":
		err = cli.InstallSkill(args[1:], stdout)
	case "spec":
		err = cli.Spec(args[1:], stdout)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		cli.PrintHelp(stderr)
		return 2
	}

	if err == nil {
		return 0
	}
	var statusErr *cli.StatusError
	if errors.As(err, &statusErr) {
		return statusErr.Code
	}
	if errors.Is(err, flag.ErrHelp) || strings.TrimSpace(err.Error()) == "flag: help requested" {
		return 0
	}
	var jsonErr *json.SyntaxError
	if errors.As(err, &jsonErr) {
		fmt.Fprintf(stderr, "invalid JSON: %v\n", err)
	} else {
		fmt.Fprintf(stderr, "error: %v\n", err)
	}
	return 1
}
