package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/areas"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
	reviewserver "github.com/twentyideas/changesaga/internal/server"
	"github.com/twentyideas/changesaga/internal/store"
	"github.com/twentyideas/changesaga/internal/theme"
	"github.com/twentyideas/changesaga/skills"
)

// Version, Commit, and BuildDate describe the running binary. Release builds
// overwrite them with -ldflags -X; local builds keep the -dev default.
var (
	Version   = "0.2.0-dev"
	Commit    = ""
	BuildDate = ""
)

// VersionString renders the version plus whatever build metadata was injected.
func VersionString() string {
	info, _ := debug.ReadBuildInfo()
	return versionString(Version, Commit, BuildDate, info)
}

func versionString(version, commit, buildDate string, info *debug.BuildInfo) string {
	// `go install module@version` cannot supply linker flags. Preserve release
	// injection when present, but make an installed module report its module and
	// VCS metadata instead of the source-tree development placeholder.
	if info != nil {
		if strings.HasSuffix(version, "-dev") && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = strings.TrimPrefix(info.Main.Version, "v")
		}
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				if commit == "" {
					commit = setting.Value
					if len(commit) > 12 {
						commit = commit[:12]
					}
				}
			case "vcs.time":
				if buildDate == "" {
					buildDate = setting.Value
				}
			}
		}
	}

	out := version
	if commit != "" {
		out += " (" + commit + ")"
	}
	if buildDate != "" {
		out += " built " + buildDate
	}
	return out
}

type StatusError struct{ Code int }

func (e *StatusError) Error() string { return "command reported a non-success status" }

// commandOrder fixes the order the top-level help lists commands in;
// commandUsage is the single source of each command's usage line so the
// overview, the per-command -h banner, and argument errors cannot drift apart.
var commandOrder = []string{
	"label", "milestone", "deprecation", "init", "setup-initial-saga", "feature-theme", "feature", "overview", "inventory", "component", "system", "data-entity", "erd", "erd-overlay", "term", "persona", "flag", "prototype", "story", "criterion", "citation", "relation", "design", "plan", "task", "quality", "deck", "add-deck", "add-slide", "apply-slide", "diagram", "whiteboard", "set-slide-content", "add-item", "add-chapter", "add-section", "add-fragment", "set-fragment-content", "add-landmark", "revise-deck", "remove-deck", "revise-slide", "remove-slide", "revise-item", "remove-item", "revise-chapter", "remove-chapter", "revise-section", "remove-section", "revise-fragment", "remove-fragment", "cover", "remove-coverage", "replace-coverage", "references", "repin", "sync", "add-claim", "verify-claim",
	"review", "doctor", "compile", "validate", "status", "reconcile", "check", "preintegrate", "query", "visual-qa",
	"setup-ci",
	"move-deck", "move-slide", "move-chapter", "move-section", "move-fragment",
	"theme", "serve", "open", "install-skill", "spec",
}

var commandUsage = map[string]string{
	"compile":               "change-saga compile [--inspect|--discard] [--keep N] [--repo PATH --head REV --against REV] [--json] <saga>",
	"deprecation":           "change-saga deprecation <add|revise|set-state> [flags] <saga>",
	"deprecation add":       "change-saga deprecation add --id ID --target URN --scope content|code --reason TEXT [--ref LOCATION...] [--replacement URN] [flags] <saga>",
	"deprecation revise":    "change-saga deprecation revise --deprecation URN --revision ID --parent URN... --target URN --scope content|code --reason TEXT [--ref LOCATION...] [--replacement URN] [flags] <saga>",
	"deprecation set-state": "change-saga deprecation set-state --deprecation URN --event ID --parent URN... --state active|withdrawn --reason TEXT [flags] <saga>",

	"component":                  "change-saga component <add|revise|set-state> [flags] <saga>",
	"system":                     "change-saga system <add|revise|set-state> [flags] <saga>",
	"data-entity":                "change-saga data-entity <add|revise|set-state> [flags] <saga>",
	"erd":                        "change-saga erd <add|revise|set-state> [flags] <saga>",
	"erd-overlay":                "change-saga erd-overlay <add|revise|set-state> [flags] <saga>",
	"inventory":                  "change-saga inventory <adopt-format> [flags] <saga>",
	"init":                       "change-saga init [flags] [name.saga]",
	"setup-initial-saga":         "change-saga setup-initial-saga [--repo PATH] [--overhaul]",
	"setup-ci":                   "change-saga setup-ci [--repo PATH]",
	"label":                      "change-saga label add|rename|remove [flags] <saga>",
	"label add":                  "change-saga label add --id ID --title TEXT [--json] <saga>",
	"label rename":               "change-saga label rename --label ID|URN --title TEXT [--json] <saga>",
	"milestone":                  "change-saga milestone add|rename|remove [flags] <saga>",
	"milestone add":              "change-saga milestone add --id ID --title TEXT [--json] <saga>",
	"milestone rename":           "change-saga milestone rename --milestone ID|URN --title TEXT [--json] <saga>",
	"feature-theme":              "change-saga feature-theme add|rename|remove|set-overview|set-features [flags] <saga>",
	"feature-theme add":          "change-saga feature-theme add --id ID --title TEXT (--text MARKDOWN | --source FILE|-) [--feature ID|URN...] [--json] <saga>",
	"feature-theme set-overview": "change-saga feature-theme set-overview --theme ID|URN (--text MARKDOWN | --source FILE|-) [--json] <saga>",
	"feature-theme set-features": "change-saga feature-theme set-features --theme ID|URN [--feature ID|URN...] [--json] <saga>",

	"feature":                       "change-saga feature <add|rename|remove|archive|restore|deliver|set-overview|set-plan> [flags] <saga>",
	"feature set-overview":          "change-saga feature set-overview --feature ID|URN (--text MARKDOWN | --source FILE|-) [--subtext TEXT] [--abstract MARKDOWN] [--json|--quiet] <saga>",
	"feature set-plan":              "change-saga feature set-plan --feature ID|URN [--status planned|built] [--milestone ID|URN] [--priority N] [--label ID|URN...] [--clear-labels] [--augments ID|URN] [--json] <saga>",
	"feature deliver":               "change-saga feature deliver --feature ID|URN [--into ID|URN] [--dry-run] [--json] <saga>",
	"feature add":                   "change-saga feature add --id ID --title TEXT [--description TEXT] [flags] <saga>",
	"overview":                      "change-saga overview <set-pitch|set-description|set-data-model|set-technical-design|set-work-standards> [flags] <saga>",
	"overview set-pitch":            "change-saga overview set-pitch (--text TEXT | --source FILE|-) [--json|--quiet] <saga>",
	"overview set-work-standards":   "change-saga overview set-work-standards (--text TEXT | --source FILE|-) [--kind features|tasks|bugs] [--subtext TEXT] [--abstract MARKDOWN] [--json|--quiet] <saga>",
	"overview set-technical-design": "change-saga overview set-technical-design (--text TEXT | --source FILE|-) [--page ID] [--title TEXT] [--subtext TEXT] [--abstract MARKDOWN] [--json|--quiet] <saga>",
	"overview set-data-model":       "change-saga overview set-data-model (--text TEXT | --source FILE|-) [--json|--quiet] <saga>",
	"overview set-description":      "change-saga overview set-description (--text TEXT | --source FILE|-) [--json|--quiet] <saga>",
	"term":                          "change-saga term <add|revise|set-state|remove> [flags] <saga>",
	"term remove":                   "change-saga term remove --term URN [--dry-run] [--json] <saga>",
	"term add":                      "change-saga term add --id ID --name TEXT --definition TEXT [--definition-maturity STATE] [--implementation-evidence STATE] [--alias TEXT...] [--story URN...] [--record URN...] [--ref LOCATION...] [flags] <saga>",
	"term revise":                   "change-saga term revise --term URN --revision ID --parent URN... --name TEXT --definition TEXT [--definition-maturity STATE] [--implementation-evidence STATE] [--alias TEXT...] [--story URN...] [--record URN...] [--ref LOCATION...] [flags] <saga>",
	"term set-state":                "change-saga term set-state --term URN --event ID --parent URN... --state active|retired [--reason TEXT] [flags] <saga>",
	"persona":                       "change-saga persona <add|revise|set-state|remove> [flags] <saga>",
	"persona remove":                "change-saga persona remove --persona URN [--dry-run] [--json] <saga>",
	"persona add":                   "change-saga persona add --id ID --name TEXT --description TEXT [--revision r1] [--event active] [flags] <saga>",
	"persona revise":                "change-saga persona revise --persona URN --revision ID --parent URN... --name TEXT --description TEXT [flags] <saga>",
	"persona set-state":             "change-saga persona set-state --persona URN --event ID --parent URN... --state active|retired [--reason TEXT] [flags] <saga>",
	"flag":                          "change-saga flag <add|revise|set-state|remove> [flags] <saga>",
	"flag remove":                   "change-saga flag remove --flag URN [--dry-run] [--json] <saga>",
	"flag add":                      "change-saga flag add --id ID --description TEXT --target URN... [--state off|on] [flags] <saga>",
	"flag revise":                   "change-saga flag revise --flag URN --revision ID --parent URN... --description TEXT --target URN... [flags] <saga>",
	"flag set-state":                "change-saga flag set-state --flag URN --event ID --parent URN... --state off|on|retired [--reason TEXT] [flags] <saga>",
	"story move":                    "change-saga story move --story URN --feature ID [--json] <saga>",
	"prototype":                     "change-saga prototype <add|add-external|add-html|revise|update|annotate|remove> [flags] <saga>",
	"prototype remove":              "change-saga prototype remove --prototype URN [--dry-run] [--json] <saga>",
	"prototype add":                 "change-saga prototype add --feature ID --id ID --title TEXT --path PATH [--root DIR] [--revision ID] [--commit REV] [--state STATE] [flags] <saga>",
	"prototype update":              "change-saga prototype update --prototype URN [--revision ID] [--commit REV] [--title TEXT] [--state STATE] [flags] <saga>",
	"prototype add-html":            "change-saga prototype add-html --feature ID --id ID --revision ID --title TEXT --source PATH [--state STATE] [flags] <saga>",
	"prototype add-external":        "change-saga prototype add-external --feature ID --id ID --revision ID --title TEXT --url URL [--embed-url URL --provider ID --embed-origin ORIGIN] [flags] <saga>",
	"prototype revise":              "change-saga prototype revise --prototype URN --revision ID --parent URN... --title TEXT (--source PATH | --url URL) [flags] <saga>",
	"prototype annotate":            "change-saga prototype annotate --prototype URN --id ID --target URN --rationale TEXT --story-content-digest URN (--prototype-definition-digest URN | --prototype-content-digest DIGEST) [selector] [flags] <saga>",
	"story":                         "change-saga story <list|add|revise|set-state|move|withdraw|consolidate|remove> [flags] <saga>",
	"story remove":                  "change-saga story remove --story URN [--dry-run] [--json] <saga>",
	"story list":                    "change-saga story list --ref LOCATION [--bank ID|URN] [--platform ID] [--repo PATH] [--json] <saga>",
	"story add":                     "change-saga story add --feature ID --id ID --revision ID --event ID --title TEXT --statement TEXT [--priority TEXT] [flags] <saga>",
	"story revise":                  "change-saga story revise --story URN --revision ID --parent URN... [--title TEXT] [--statement TEXT] [--priority TEXT] [flags] <saga>",
	"story set-state":               "change-saga story set-state --story URN --event ID --parent URN... --state STATE [flags] <saga>",
	"story withdraw":                "change-saga story withdraw --story URN --event ID --parent URN... --reason TEXT [flags] <saga>",
	"story consolidate":             "change-saga story consolidate --duplicate URN --canonical URN --event ID --parent URN... --map FROM=TO... --reason TEXT [--apply] [flags] <saga>",
	"criterion":                     "change-saga criterion <add|revise|remove> [flags] <saga>",
	"criterion add":                 "change-saga criterion add --story URN --parent REVISION --revision ID --id ID --statement TEXT [flags] <saga>",
	"criterion revise":              "change-saga criterion revise --story URN --criterion URN --parent REVISION --revision ID (--statement TEXT|--title TEXT|--subtext TEXT|--overview TEXT|--overview-source FILE|--edit) [flags] <saga>",
	"criterion remove":              "change-saga criterion remove --story URN --criterion URN --parent REVISION --revision ID --reason TEXT [flags] <saga>",
	"citation":                      "change-saga citation <add|remove> [flags] <saga>",
	"citation remove":               "change-saga citation remove --citation URN [--dry-run] [--json] <saga>",
	"citation add":                  "change-saga citation add --feature ID --id ID --kind KIND --title TEXT --reference LOCATOR [flags] <saga>",
	"relation":                      "change-saga relation <add|repin|supersede|status> [flags] <saga>",
	"relation add":                  "change-saga relation add --feature ID --id ID --type TYPE --from URN --to URN --rationale TEXT [--scope self|descendants] [flags] <saga>",
	"relation repin":                "change-saga relation repin --relation URN --rationale TEXT [--to-definition-digest DIGEST] [--from-definition-digest DIGEST] [--to-content-digest DIGEST] [--from-content-digest DIGEST] [--feature ID] [--json] <saga>",
	"relation supersede":            "change-saga relation supersede --relation URN [--feature ID] [--request-id ID] [--json] <saga>",
	"relation status":               "change-saga relation status [--relation URN] [--json] <saga>",
	"design":                        "change-saga design <operation> [flags] <saga>",
	"design-add-chapter":            "change-saga design add-chapter --feature ID [flags] <saga> <name>",
	"design-add-section":            "change-saga design add-section [flags] <saga> <section/path>",
	"design-add-fragment":           "change-saga design add-fragment (--feature ID | --section TARGET) [flags] <saga>",
	"design-set-fragment-content":   "change-saga design set-fragment-content --target TARGET --source FILE|- [--feature ID] [--json|--quiet] <saga>",
	"task":                          "change-saga task <add|depend|set|done|remove|list> [flags] <saga>",
	"plan":                          "change-saga plan <create|list|guide|set|remove|add-phase|remove-phase|add-prototype|link-review|checkpoint|expect|pass|widen|deliver> [flags] <saga>",
	"quality":                       "change-saga quality <list|exec|coverage|bank|execution|test-case|policy|evidence|run> [operation] [flags] <saga>",
	"quality list":                  "change-saga quality list (--against REV [--head REV] | --story ID|URN | --criterion URN | --review ID | --ref LOCATION | --all) [--repo PATH] [--bank ID|URN] [--platform ID] [--json] <saga>",
	"quality exec":                  "change-saga quality exec (--against REV [--head REV] | --story ID|URN | --criterion URN | --review ID | --ref LOCATION | --all) [--bank ID|URN] [--platform ID] [--repo PATH] <saga>",
	"quality coverage":              "change-saga quality coverage [--bank ID|URN] [--platform ID] [--feature ID|URN] [--head REV] [--repo PATH] [--json] <saga>",
	"quality bank":                  "change-saga quality bank set --from FILE|- [--dry-run] [--json] <saga>",
	"quality bank set":              "change-saga quality bank set --from FILE|- [--dry-run] [--json] <saga>",
	"quality execution":             "change-saga quality execution set --feature ID --from FILE|- [--dry-run] [--json] <saga>",
	"quality execution set":         "change-saga quality execution set --feature ID --from FILE|- [--dry-run] [--json] <saga>",
	"quality test-case":             "change-saga quality test-case <add|revise|set-state|remove> [flags] <saga>",
	"quality test-case remove":      "change-saga quality test-case remove --test-case URN [--dry-run] [--json] <saga>",
	"quality test-case add":         "change-saga quality test-case add [--feature ID] --id ID [--revision r1] [--event proposed] --title TEXT --kind KIND... [--automation MODE] --step JSON... --expected-result TEXT [--precondition TEXT...] [--from FILE|-] [flags] <saga>",
	"quality test-case revise":      "change-saga quality test-case revise --test URN --parent REVISION... --revision ID [definition flags] [--from FILE|-] [flags] <saga>",
	"quality test-case set-state":   "change-saga quality test-case set-state --test URN --parent EVENT... --state STATE [--event ID] [--reason TEXT] [flags] <saga>",
	"quality policy":                "change-saga quality policy set [flags] <saga>",
	"quality policy set":            "change-saga quality policy set [--feature ID] --criterion URN --story-content-digest URN --require KIND... --rationale TEXT [--allow MODE...] [--supersedes POLICY...] [--id ID] [flags] <saga>",
	"quality evidence":              "change-saga quality evidence add [flags] <saga>",
	"quality evidence add":          "change-saga quality evidence add --test URN --role ROLE (--code LOCATION... | --verification URN... | --citation URN...) [--test-content-digest URN] [--step ID...] [--supersedes EVIDENCE...] [--id ID] [--batch FILE|-] [flags] <saga>",
	"quality run":                   "change-saga quality run record [flags] <saga>",
	"quality run record":            "change-saga quality run record --test URN --result RESULT --summary TEXT --evidence URN... [--parent RUN...] [--test-content-digest URN] [--command TEXT] [--commit REV] [--id ID] [flags] <saga>",
	"deck":                          "change-saga deck overview [flags] <saga>",
	"deck overview":                 "change-saga deck overview (--deck TARGET | --review ID | --plan ID) (--file JSON [--dry-run] | --check) [--json] <saga>",
	"add-deck":                      "change-saga add-deck (--feature ID [--role ux] | --role onboarding | --role ways-of-working | --feature-theme ID) [flags] <saga> <name>",
	"add-slide":                     "change-saga add-slide (--deck TARGET | --review ID) --intent INTENT --layout LAYOUT [flags] <saga> <name>",
	"apply-slide":                   "change-saga apply-slide (--from FILE|- [--review ID] [--plan ID] [--repo PATH] [--dry-run] [--json] | --print-current SLIDE [--review ID] [--plan ID]) <saga>",
	"whiteboard":                    "change-saga whiteboard <abstraction|export|publish|get|describe|check|list|rename|assign-role|unassign-role|archive|restore> [flags] <saga>",
	"whiteboard publish":            "change-saga whiteboard publish --id ID --revision ID [--parent ID] [--name TITLE] [--repo PATH] --from FILE|- <saga>",
	"whiteboard get":                "change-saga whiteboard get --id ID [--revision ID] [--focus PATH] <saga>",
	"whiteboard describe":           "change-saga whiteboard describe --id ID [--level ID] [--inside PATH] [--view outline|full] [--focus PATH] [--format text|json] [--story URN]... [--intent proposed|implemented|unspecified]... <saga>",
	"whiteboard check":              "change-saga whiteboard check --id ID [--revision ID] [--focus PATH] [--json] <saga>",
	"diagram":                       "change-saga diagram <describe|get|edit|icons|check> [flags] <saga>",
	"diagram describe":              "change-saga diagram describe --slide TARGET [--review ID] [--level ID] [--inside PATH] [--view outline|full] [--offset N] [--limit N] [--format text|json] [--story URN]... [--intent proposed|implemented|unspecified]... <saga>",
	"diagram get":                   "change-saga diagram get --slide TARGET [--review ID] --id ELEMENT <saga>",
	"diagram edit":                  "change-saga diagram edit --slide TARGET [--review ID] --expected SNAPSHOT --request-id ID --from FILE|- [--repo PATH] [--dry-run] [--json] <saga>",
	"diagram icons":                 "change-saga diagram icons [--query TEXT] [--json]",
	"diagram check":                 "change-saga diagram check [--review ID] [--slide TARGET] [--json] <saga>",
	"set-slide-content":             "change-saga set-slide-content [--review ID] --target TARGET --source FILE|- [--json|--quiet] <saga>",
	"add-item":                      "change-saga add-item [--review ID] --slide TARGET --kind KIND [selector] [--record URN] [flags] <saga>",
	"add-chapter":                   "change-saga add-chapter (--feature ID | --app designsystem) [flags] <saga> <name>",
	"add-section":                   "change-saga add-section [flags] <saga> <section/path>",
	"add-fragment":                  "change-saga add-fragment (--feature ID | --app designsystem | --section TARGET) [flags] <saga>",
	"set-fragment-content":          "change-saga set-fragment-content --target TARGET --source FILE|- [--json|--quiet] <saga>",
	"add-landmark":                  "change-saga add-landmark [flags] <saga>",
	"revise-deck":                   "change-saga revise-deck --deck TARGET [--title TEXT] [--objective TEXT] [--rank N] [--dry-run] [--json] <saga>",
	"remove-deck":                   "change-saga remove-deck --deck TARGET [--dry-run] [--json] <saga>",
	"revise-slide":                  "change-saga revise-slide [--review ID] --slide TARGET [--title TEXT] [--section TEXT] [--intent INTENT] [--layout LAYOUT] [--takeaway TEXT] [--exception-rationale TEXT] [--rank N] [--dry-run] [--json] <saga>",
	"remove-slide":                  "change-saga remove-slide --slide TARGET [--expected-snapshot SHA256] [--dry-run] [--json] <saga>",
	"revise-item":                   "change-saga revise-item [--review ID] --item URN|ID [--slide TARGET] [--kind KIND] [--label TEXT] [--description TEXT] [selector] [callout flags] [--record URN] [--rank N] [--dry-run] [--json] <saga>",
	"remove-item":                   "change-saga remove-item --item URN|ID [--slide TARGET] [--dry-run] [--json] <saga>",
	"revise-chapter":                "change-saga revise-chapter --target TARGET [--title TEXT] [--order N] [--dry-run] [--json] <saga>",
	"remove-chapter":                "change-saga remove-chapter --target TARGET [--dry-run] [--json] <saga>",
	"revise-section":                "change-saga revise-section --target TARGET [--title TEXT] [--order N] [--dry-run] [--json] <saga>",
	"remove-section":                "change-saga remove-section --target TARGET [--dry-run] [--json] <saga>",
	"revise-fragment":               "change-saga revise-fragment --target TARGET [--title TEXT] [--order N] [--dry-run] [--json] <saga>",
	"remove-fragment":               "change-saga remove-fragment --target TARGET [--dry-run] [--json] <saga>",
	"cover":                         "change-saga cover [flags] [--batch FILE|-] [--dry-run] [--against REV [--head REV]] <saga>",
	"remove-coverage":               "change-saga remove-coverage --record PATH [--dry-run] [--json|--quiet] <saga>",
	"replace-coverage":              "change-saga replace-coverage --record PATH [coverage flags] [--batch FILE|-] [--dry-run] [--against REV [--head REV]] <saga>",
	"references":                    "change-saga references [--stale] [--diff] [--json] [--repo PATH] [--against REV [--head REV]] <saga>",
	"repin":                         "change-saga repin (--onto REV [--branch REV] [--review ID] | --accept-proposed (--record FILE [--reference N] | --target URN | --review ID | --all) [--head REV]) [--dry-run] [--json] [--repo PATH] <saga>",
	"sync":                          "change-saga sync --repo PATH [--commit REV] [--json] <saga>",
	"add-claim":                     "change-saga add-claim --target TARGET --kind KIND --statement TEXT --ref LOCATION [--ref LOCATION...] <saga>",
	"verify-claim":                  "change-saga verify-claim --claim ID --status STATUS --summary TEXT [flags] <saga>",
	"review":                        "change-saga review <create|list|test-plan|approve|request-changes|withdraw|comment> [flags] <saga>",
	"review create":                 "change-saga review create [--id ID] [--base REV] [--head REF] [--pr N] [--url URL] [--title TEXT] [flags] <saga>",
	"review follow":                 "change-saga review follow --review ID --head REF [--json] <saga>",
	"review list":                   "change-saga review list [--review ID] [--uncovered] [--all] [--repo PATH] [--json] <saga>",
	"review test-plan":              "change-saga review test-plan --review ID [--repo PATH] [--json] <saga>",
	"review refresh-coverage":       "change-saga review refresh-coverage --review ID [--accept-proposed [--path P] [--note TEXT]] [--repo PATH] [--dry-run] [--json] <saga>",
	"review approve":                "change-saga review approve --review ID --slide ID --reviewer-kind human|ai [--body TEXT] [flags] <saga>",
	"review request-changes":        "change-saga review request-changes --review ID --slide ID --reviewer-kind human|ai --body TEXT [flags] <saga>",
	"review withdraw":               "change-saga review withdraw --review ID --slide ID --reviewer-kind human|ai [flags] <saga>",
	"review comment":                "change-saga review comment --review ID (--target SLIDE[/ITEM] | --reply-to ID | --path PATH --line N [--end-line M] [--side new|old] [--target SLIDE[/ITEM]]) --body TEXT --reviewer-kind human|ai [--resolve|--reopen] [flags] <saga>",
	"validate":                      "change-saga validate [--json] [--fix] <saga>",
	"doctor":                        "change-saga doctor [--json] [<saga>]",
	"reconcile":                     "change-saga reconcile --against REV [--head REV] [--repo PATH] [--json [--summary]] [--all] <saga>",
	"status":                        "change-saga status [--json] [--full] [--repo PATH] [--feature ID] [--against REV [--head REV]] <saga>",
	"check":                         "change-saga check --covers AREA[,AREA...] [--json] [--repo PATH] [--feature ID] [--against REV [--head REV]] <saga>",
	"preintegrate":                  "change-saga preintegrate --ref REF --ref REF [--repo PATH] [--json] <saga>",
	"query":                         "change-saga query <operation> --saga PATH [--repo PATH] [operation flags]",
	"visual-qa":                     "change-saga visual-qa [--feature ID] [--deck TARGET] [--review ID] [--slide TARGET] [--output DIR] [--repo PATH] [--playwright-dir DIR] [--json] <saga>",
	"serve":                         "change-saga serve [--addr ADDR] [--repo PATH] [--open] [--detach] [--against REV [--head REV]] [--plan ID [--tasks [--live]]] <saga>",
	"open":                          "change-saga open [--addr ADDR] [--repo PATH] [--against REV [--head REV]] [--plan ID [--tasks [--live]]] <saga>",
	"install-skill":                 "change-saga install-skill",
	"spec":                          "change-saga spec [--json]",
}

func PrintHelp(out io.Writer) {
	fmt.Fprint(out, `Change Saga — review a large change by its architecture, not line by line

Change Saga makes large changes, often AI-written, easy to digest. The author,
or their coding agent, creates a review deck for the pull request: slides that
explain the change's architecture, so a person reviews the architecture instead
of every line of code. Coverage makes that review trustworthy: every changed
line is linked to the slide Item that explains it.

Create a review for this pull request (or branch):
  1. "init" the repository's Saga, change.saga at its root, if it has none.
     Reviewers can collapse it in the pull request's file tree.
  2. "review create" works out the pull request, its base, and the review id
     (through gh when installed, else origin's default branch and the branch
     name); pass --pr, --base, or --id to choose.
  3. Explain the architecture, one idea per slide: "apply-slide --review"
     publishes a slide from a diagram source the CLI renders to SVG, with an
     Item for each element that explains part of the change.
  4. "cover --target ITEM --path PATH --changed-lines" links every changed
     line to the Item that explains it.
  5. "review list" or "status --against BASE" reports the deck's coverage;
     "check --covers review --against BASE" asks it with an exit code, for CI.
     Reviewers decide and discuss per slide ("review approve", "review
     request-changes", "review comment"); the Saga itself carries no approvals.
Coverage is not semantic proof: a person still judges whether each slide is right.
Do this when the pull request is created or updated, not after every commit or
coding session; a deck may lag its branch between PR updates. Review the big
change a person reviews as a whole: when an integration branch gathers many
workspaces' or agents' work, only its pull request gets a review, not each
child branch merging into it; the deck, coverage, and reconciling for all of
that work happen then, once.

Do what the user asks, at the smallest scope that completely satisfies the
request. A focused code review begins with its review deck; new product work
often begins with personas, valuable user stories, and pass/fail criteria.
Neither path requires inventing the whole product model up front. Before a
story becomes accepted, it must have at least one pass/fail criterion; add only
the narrowest obligation supported by the confirmed intent rather than
inventing behavior to satisfy the format.

Growing the Saga, if and when the team wants it (never required):
  The same Saga can document the application itself: living documentation,
  kept honest by the code. It holds an overview, the personas the app serves,
  a design system, an onboarding deck, feature flags, and durable features,
  the product domains that each hold their own stories, design, quality, and
  implementation deck. A monorepo keeps one change.saga at its root and
  documents each app through its own features. Every link is pinned, so when a
  story or the code changes, whatever relied on the old version goes visibly
  stale. "setup-initial-saga" guides a first pass; or take one step at a time:
  - Product intent: requests to describe implemented features should create or
    update actual Product feature story records with story add/revise. Preserve
    grounded intent; technical decks reference those stories and explain mechanisms.
  - Technical: for an implementation change, "add-deck", "add-slide", and
    "add-item" explain it in a feature's implementation deck, and "cover"
    references every changed line from the Item that explains it. The first
    command that needs a feature creates one named after the branch (or pass
    --feature); with one feature, --feature is implied. The review deck
    explains the transition; living documentation explains the current
    application. Each has independent coverage.
  - Product: write user stories with acceptance criteria ("story",
    "criterion"). An accepted story has at least one criterion; use the
    narrowest pass/fail obligation confirmed by the user. Relate the slides
    that implement them ("relation");
    prototype the experience ("prototype"); cite sources ("citation").
  - People: name who gets value from the app ("persona"), the "As a ..." of a
    user story and never a tool or agent that operates it; a story names the
    personas it serves. Gate unreleased work with "flag".
  - Design: UX, UI, and technical design ("design"), related to the stories
    it addresses.
  - Quality: test cases that verify acceptance criteria ("quality").
  - Language: the overview's pitch and description ("overview") and the
    project's own vocabulary ("term").
  - Upkeep: once living documentation exists, "reconcile --against main"
    explains affected records, HEAD reference currency, baseline debt and
    regressions, with typed inspection/repair paths; reassess and update only
    what needs it, then "validate". "status" reports coverage by area, with
    no verdict ("status --full" shows every area for a Saga that holds only
    reviews). "check --covers implementation --against main" asks about
    changed-line coverage; "check --covers health" separately checks current
    health. Neither proves semantic correctness.

Records are Git-native and partitioned so parallel workspaces can author them
and merge cleanly; "plan" and "task" lay out larger work before it is built.
Direct editing and merging of raw Saga data are explicitly supported. CLI writers
are conveniences, not mandatory gateways. Within an authorized task, edit and merge
the data yourself; a missing writer or partial checker is not a reason to stop or
request separate permission just for raw editing. Use spec --json and the matching
JSON schemas, validate the data, and inspect its rendered result.

Usage:
`)
	for _, command := range commandOrder {
		fmt.Fprintf(out, "  %s\n", commandUsage[command])
	}
	fmt.Fprint(out, `
Run "change-saga <command> -h" for command-specific options.
`)
	printPlanningGuidance("plan", out)
	fmt.Fprint(out, `

Using a coding agent?
  Ask it to "create a review for this PR" (or branch) with the Change Saga
  skill, which also covers ongoing authoring.
  If its Change Saga skill is not installed or current, run
  "change-saga install-skill" and give the resulting agent-agnostic bootstrap
  prompt to the agent. The command does not modify the repository or create a Saga.

Growing the Saga with a coding agent?
  Run "change-saga setup-initial-saga" once. It inspects the repository and
  prints the guided interview and investigation workflow. It grows a Saga that
  holds only reviews; if the Saga already holds living documentation, it
  recommends ordinary updates unless the user requests an overhaul.

Separating Saga changes from application CI and review ownership?
  Run "change-saga setup-ci" for the default of no CI and no CODEOWNERS
  on Saga-only changes, plus optional checks and review ownership.
  It prints guidance without changing files or repository settings.
`)
	printInitialSagaHelp(out)
}

// commandFlags builds a flag set whose -h output always leads with the command
// it was actually invoked as. The stock flag banner prints the flag set's name
// and nothing else, which made "change-saga open -h" claim to be serve and gave
// a flagless command like install-skill an empty, unexplained banner.
func commandFlags(name, usage string, out io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(out)
	flags.Usage = func() {
		fmt.Fprintf(out, "Usage:\n  %s\n", usage)
		if description := commandDescription[name]; description != "" {
			fmt.Fprintf(out, "\n%s\n", description)
		}
		printPlanningGuidance(name, out)
		printWhiteboardPrototypeGuidance(name, out)
		count := 0
		flags.VisitAll(func(*flag.Flag) { count++ })
		if count > 0 {
			fmt.Fprint(out, "\nFlags:\n")
			flags.PrintDefaults()
		}
	}
	return flags
}

var commandDescription = map[string]string{
	"setup-ci":                    "Print a CI and review-ownership setup guide for a coding agent or maintainer.\nDefault: changes only under root change.saga invoke no CI and have no CODEOWNERS.\nExplains exclusions and optional checks or product, architecture and quality owners,\nincluding provider limits. Does not modify files or host settings.",
	"review test-plan":            "Follow the named review's changed code to affected stories and select their automated tests. Returns test code, recorded commands, selection reasons, and mapping gaps without executing tests. Exit 3 means the plan is partial; --json includes a deduplicated commands list.",
	"component":                   "Define an identifiable unit of logic with exact pinned code. Add a stable identity or revise current technical-definition content in place; Git records earlier values.",
	"system":                      "Define a reusable interaction diagram with pinned Components, directed data flow, and exact scoped code. Implementation Items pin its exact content digest without inheriting coverage.",
	"data-entity":                 "Define a logical payload or persisted record: curated fields, holding Components, and owned relationships. Requires inventory format 2; current content states proposed or implemented intent.",
	"erd":                         "Author the application ERD: an offline SVG visual, its directory of data-entity pins, and element bindings. Requires inventory format 2.",
	"erd-overlay":                 "Propose data-model changes against an exact ERD content digest: replacement or new entity pins, removals, and an optional visual. Requires inventory format 2.",
	"inventory":                   "Adopt inventory format 2 explicitly. Existing records are not rewritten; legacy revisions read as unspecified intent. Older change-saga versions then refuse the inventory instead of dropping content.",
	"init":                        "Create the repository's Saga: the saga.json manifest and a reviewer README. With no\npath it creates change.saga in the --repo directory (by default the current\ndirectory), identified and titled after the repository's origin remote (or, without\none, its top-level directory). The recommended idiom is one Saga per repository; a\nmonorepo documents each app as features of it. Another Saga never blocks init, which\nonly notes it. Then start with a review of the branch or pull request (review create):\nits deck explains the change's architecture and covers every changed line. That is the\nbest way to learn the tool, and a Saga of reviews alone is complete; personas,\nstories, features, design, and living documentation are there if the team ever\nwants them. To document existing\ncode instead, observe HEAD with status and reference the code each Item explains.",
	"setup-initial-saga":          "Print a repository-aware, one-time agent workflow for growing the app's Saga into\nliving documentation through a product interview and evidence gathering, for a team that wants\nliving documentation beyond its reviews; not the first step. The command does not modify the\nrepository. It grows a Saga that holds only reviews; if the Saga already holds living\ndocumentation, it stops and recommends normal authoring unless --overhaul explicitly\nrequests a major documentation rebuild.",
	"reconcile":                   "Build a read-only documentation reconciliation queue: separate review and documentation\ndiff coverage, living reference currency at HEAD, baseline debt and regressions,\nand affected records with reasons and typed inspection/repair paths. Requires\n--against. Exits 0 when the report is produced, regardless of findings.\nAffected means reassess, not automatically edit. Fresh pins are not semantic proof.\nUse after implementing, verifying, and authoring the PR review deck; reconcile\ncurrent documentation, then validate and run this command again.\n\nThe report leads with the references this change made stale, each with a proposed range\nto accept after reading its diff (repin --accept-proposed). Debt that predates the change\nis a count; --all lists its tasks. --json --summary emits only that summary.",
	"status":                      "Report how completely the change's review deck explains it (--against), or each\nopen review its range, then coverage by area, stale records, and ordered next\nactions: required work first (keep what exists healthy, explain every changed\nline), then optional growth suggestions. A Saga that holds only reviews is\nreported review first, without its documentation areas or growth suggestions;\n--full (and --json) gives the full report. Status has no verdict: it exits 0\nwhenever its report can be trusted, and 1 only when the Saga is malformed (for\nexample, a duplicate ID) or the checkout does not match the declared repository.\nTeams write their own rules over --json, or ask check. Use reconcile --against REV\nfor a documentation repair queue with independent HEAD currency and baseline debt.",
	"check":                       "Ask whether the named coverage areas are fully covered in scope: the change\nwith --against, the whole app without, narrowed by --feature. It exits 0 when\nthey are, 3 with only those areas' gaps when they are not, and 1 when the\nreport cannot be trusted. Nothing is required unless someone asks.\n\nThe review area asks about the pull request's review deck alone; the others\nfollow the chain persona -> story -> design -> code:\n  review          every changed line of the change is explained by its review\n                  deck (the open review that follows HEAD); a change with no\n                  review is uncovered\n  implementation  every changed line is referenced by the implementation deck\n                  (or narrative), or test code by its test case's evidence\n  stories         every changed line reaches a story through the chain\n  personas        every changed line reaches a persona\n  design          every story in scope has design\n  quality         every acceptance criterion in scope has a test\n  health          nothing that already existed went stale or broke\n\nComparison coverage can use deleted-line evidence valid at base. Check HEAD\nhealth separately without --against; use reconcile for debt and repair paths.",
	"visual-qa":                   "Render selected implementation or onboarding slides, or with --review a pull request\nreview's slides, both as raw assets and inside the actual reviewer at 1280x720 and\n1024x576. The managed output includes screenshots, a contact sheet, and visual-qa.json\nwith mechanical clipping, text-overflow, missing-selector, and reliable Item-overlap\nfindings. The command is read-only with respect to the Saga and\nexits 3 when error-severity findings exist. It does not judge whether semantic arrows or\nrelationships are correct.",
	"preintegrate":                "Read committed Saga snapshots from two or more explicit Git refs and report\nstable-ID collisions and deterministic overlapping-story-intent candidates with exact ref/commit provenance. It is advisory and read-only: it\nnever chooses semantic equivalence, updates a ref, checks out, or merges Git.",
	"label":                       "Manage shared feature labels; features reference their stable IDs.",
	"milestone":                   "Manage shared milestones; features reference their stable IDs.",
	"feature-theme":               "Author optional product themes: Markdown overview and many-to-many feature membership. Use add-deck --feature-theme ID for the normal rationale deck; theme still controls visual styling.",
	"feature":                     "Manage durable product domains: add, rename without changing identity, remove an unused feature, or archive one to hide it while keeping its records. A Roadmap feature that augments an existing one is delivered into it with feature deliver. A feature holds report content, stories, design, quality, and an implementation deck. Story identity never names a feature, so story move preserves links.",
	"overview":                    "Write the overview's formal Markdown essays, including Definition of Done\n(how work becomes defined and what makes it complete). Add --kind\nfeatures|tasks|bugs to write one of its fixed child workflow essays.\nWays of Working defines the standards essay and Version Control Strategy,\nReviewing Work and Releasing Work process decks (--role ways-of-working).\nThe overview is formal: the project's name (saga.json's title), an elevator pitch, a\ndescription (a short essay), and its terms and vocabulary (\"term\"). Every part\nis optional; an absent part is shown as a gap, never an error.",
	"overview set-pitch":          "Write the elevator pitch: what the application is and who it is for, in a few\nsentences. The first write creates ___overview/pitch.fragment; later writes\nreplace its content.",
	"overview set-description":    "Write the description: a short essay on what the application does and how it is\norganized. The first write creates ___overview/description.fragment; later\nwrites replace its content.",
	"term":                        "Define the project's own vocabulary: the words the team says every day that a\nnewcomer cannot decode without context. Definition maturity (unknown, proposed,\nor accepted) is independent of implementation-evidence availability (unknown,\nabsent, partial, or present). Evidence availability never proves implementation;\nunknown is unverified, while absent records an observed gap. A term may be\nbacked by product intent without any code reference. Exact --ref pins are\nwatched for staleness and never count toward changed-line coverage.",
	"term add":                    "Add an active term. Definition maturity and implementation-evidence availability\ndefault independently to unknown. --ref is optional and pins linked code at a\nresolved full commit (for example HEAD:internal/kinds.go#L12). A current or\nstale reference is evidence health, not proof that the concept is implemented.",
	"term revise":                 "Append a complete term revision: its definition maturity, implementation-evidence\navailability, name, definition, aliases, and every story, record, and optional\ncode reference it names. Several parent heads reconcile a revision conflict.",
	"term remove":                 "Delete a term. Records that existed only to link to it are deleted with it; Git keeps the history.\nAnything with content of its own that referenced it is listed with how to adjust it, and\nstatus and check --covers health report it until you do.",
	"term set-state":              "Retire a term the project no longer uses, or restore it. It stays as history.",
	"persona remove":              "Delete a persona. Records that existed only to link to it are deleted with it; Git keeps the history.\nAnything with content of its own that referenced it is listed with how to adjust it, and\nstatus and check --covers health report it until you do.",
	"persona":                     "Author the people the app serves. A persona is someone who gets value from the\napp, the \"As a ...\" of a user story; a tool, agent, or system that operates the\napp is not one, however much of the work it does. Personas are optional living\nrecords: a current story may name the personas it serves, and status reports\neach active persona no accepted story serves as a coverage gap. Nothing blocks\non personas.",
	"persona add":                 "Add an active persona: a person or role who gets value from the app, the one a\nuser story is written for. Good: \"Shop owner: runs the store and needs the\nweek's orders in one place.\" Bad: \"Coding agent\" -- it operates the app on\nsomeone else's behalf, so it is a way of working, not someone served.",
	"persona revise":              "Append a complete persona revision: its name and description. Keep the persona a\nperson who gets value from the app, never a tool, agent, or system that operates\nit: you would write \"As a shop owner, I can ...\", never \"As a coding agent, I\ncan ...\". Retire one that turns out not to be a persona with `persona\nset-state`; it stays as history.",
	"flag remove":                 "Delete a feature flag. Records that existed only to link to it are deleted with it; Git keeps the history.\nAnything with content of its own that referenced it is listed with how to adjust it, and\nstatus and check --covers health report it until you do.",
	"flag":                        "Author feature flags that gate stories or whole features. A gated story can be\nimplemented but not enabled; status reports it that way.",
	"prototype":                   "Author current interactive HTML experiences or explicitly allowed external\nembeds and pin them to the stories and criteria they clarify. A prototype may lead, follow,\nor evolve alongside its requirements.",
	"prototype add-html":          "Copy an HTML prototype into the Saga, for one that does not live in the project. Each\nrevision is a full copy, so later edits outside the Saga never change it. Prefer prototype add.",
	"prototype add":               "Add a prototype: an HTML file in the project, committed with the code. Nothing is copied;\nthe Saga points at the file and the folder beside it (--root) as of a commit. Commit the file\nfirst. When it changes, the reviewer shows the prototype as stale until prototype update.",
	"prototype update":            "Record a new version of a prototype added with prototype add, after its file changed and was\ncommitted. It keeps the path, title, and state unless you change them.",
	"prototype add-external":      "Add a prototype that lives outside the Saga. A plain --url is a reference; an --embed-url\nrenders inline only with explicit provider, origin, sandbox, and permission allowlisting.",
	"prototype revise":            "Replace current prototype documentation and explicit source pins. Copied HTML remains content-addressed.",
	"prototype remove":            "Delete a prototype and its annotations. Records that existed only to link to it are deleted with it; Git keeps the history.\nAnything with content of its own that referenced it is listed with how to adjust it, and\nstatus and check --covers health report it until you do.",
	"prototype annotate":          "Pin one part of a prototype to the story or criterion it means, with a rationale and an\nelement, text, region, or provider selector. A prototype may stay unlinked while exploration\ncontinues; it simply cannot contribute to readiness until a current annotation connects it.",
	"quality":                     "Define verification, author suite execution documentation, select from Git diffs or stories, and emit scripts without executing tests. Coverage reports distinguish definitions, current implemented E2E cases and execution availability; no run result is needed.",
	"quality test-case":           "Define test cases with ordered steps, lifecycle them, and revise them as the behavior they\nverify evolves.",
	"quality list":                "Select human-readable cases through recorded dependencies. --ref COMMIT:PATH[#LSTART[-LEND]] looks up recorded owners at an exact source commit, including Quality bank test/product evidence. Comparison ranges are exact; criterion selection conservatively includes the whole story. Includes manual cases, source evidence, authored invocation mappings, and explicit gaps. Exit 3 means partial. Never executes commands or reads run results.",
	"quality exec":                "Interpolate selected test data into each bank’s authored template and emit its exact output. The bank defines the output; there is no format override or CLI-added wrapper. Use quality list --json for diagnostics and mappings. Exit 3 means partial; never executes commands or reads run results.",
	"quality coverage":            "Count definition coverage, CURRENT implemented E2E coverage, and current execution instruction availability separately over all criteria of accepted stories in non-archived features, including zero-test stories. An explicit level=e2e bank entry with current exact test source is required; --bank/--platform filter implementation scope and each platform is counted separately; automated unit/integration tests never implicitly count as E2E. No execution results are consulted.",
	"quality bank set":            "Author a project-wide automated test bank. Platform and runtime describe this runner context. Automated entries declare unit/integration/e2e, exact source evidence and canonical case/step pins. The bank’s template controls output entirely; selected Tests/Selectors/Cases/Blocks and comparison/gap data are interpolated without a format override. Optional ordered blocks supply documentation data. Never executes instructions or records results. Git owns history.",
	"quality execution set":       "Replace a feature's optional current execution.json documentation. Ordered blocks contain Markdown prose and inert POSIX shell, per-block cwd, exact test-case content pins, and optional exact source dependencies. A suite or label selector can map several canonical cases; no per-function catalog is required. Preserve stable block IDs; Git owns history. Reads never refresh stale pins.",
	"quality test-case add":       "Add a test case: immutable identity, a complete first revision with ordered steps and declared\npositive/negative/edge kinds, and a proposed lifecycle root. Link it to criteria with verifies\nrelations; an unlinked test is an orphan and cannot satisfy coverage.",
	"quality test-case revise":    "Append a complete immutable revision. Name every current head; with one parent, omitted\nfields are inherited, while reconciling several heads requires the complete definition. Step IDs\nremoved earlier cannot be reused. Evidence and verifies relations retain their historical pins.",
	"quality test-case remove":    "Delete a test case, its evidence, and the relations that named it. Records that existed only to link to it are deleted with it; Git keeps the history.\nAnything with content of its own that referenced it is listed with how to adjust it, and\nstatus and check --covers health report it until you do.",
	"quality test-case set-state": "Append a proposed, active, deprecated, or retired lifecycle event. Name every current head;\nnaming several heads reconciles a conflict. Lifecycle is not a run result.",
	"quality policy":              "Declare required coverage kinds for one criterion at an exact story content digest.",
	"quality policy set":          "Record an immutable policy for one criterion and story revision. Without a policy,\npositive, negative, and edge are required. Explain omitted kinds in the rationale.\nSupersede every current head for the same pin so exactly one remains.",
	"quality evidence":            "Map an exact test-definition content digest and stable step IDs to test code or implementation under test.",
	"quality evidence add":        "Record immutable evidence. test_implementation code references join global changed-source\naccounting; implementation_under_test references name the code the test exercises. Repeat\n--step to map specific actions/assertions. Legacy execution_artifact records remain supported\nwithout affecting coverage or readiness. --batch validates the whole set before the first write.",
	"quality run":                 "Deprecated compatibility writer for immutable execution history.",
	"quality run record":          "Append an immutable legacy run pinned to a test revision, code commit (--commit, default HEAD\nof --repo), and evidence. Name every current run head. Results never affect Quality coverage,\nreadiness, or the definition reader. Recorded commands are inert and never executed.",
	"story":                       "Create and edit current user stories, acceptance criteria, state, and reason. Stories may lead, follow, or evolve alongside prototypes; cite their source. An accepted story needs at least one independent pass/fail criterion. Add the narrowest obligation supported by confirmed intent. Git records earlier values.",
	"feature deliver":             "Deliver a Roadmap feature into the existing feature it augments: move its stories, prototypes, test cases, citations, relations, and decks there with their URNs unchanged,\nthen delete the Roadmap feature. The recipient's overview is marked for revision until feature set-overview rewrites it.",
	"feature set-overview":        "Write detailed authored Markdown in the feature report without changing feature.json.\nUse headings for description, purpose, rationale, and boundaries; Git retains prior prose.",
	"story list":                  "Look up stories and canonical test cases through recorded source ownership, including Quality bank implementation-under-test links. --ref is COMMIT:PATH[#LSTART[-LEND]]. Current Saga definitions are evaluated at that source commit; moved lines remap, stale candidates and gaps remain explicit. JSON includes source_lookup provenance, stories, tests, invocations and gaps; exit 3 means partial. Never executes tests.",
	"story add":                   "Use Title for the short value and Statement for the full authored need: As a <persona> I can <value>.\nUse --overview or --overview-source for detailed Markdown purpose, rationale and boundaries.\nAdd a sourced user story and its first complete acceptance-criteria revision.\nIt may begin from a prototype, precede one, or evolve alongside one. A proposed story\nmay remain without criteria while its behavior is unknown; do not invent them.",
	"story revise":                "Append a complete story revision as requirements or prototypes evolve. Naming one\nparent inherits every field you leave out, so revising a title keeps the criteria,\ncitations, personas, and overview; explicit --overview empty clears prose. Use\n--overview-source FILE|- for multiline Markdown; --from remains a complete snapshot.\nRemove a criterion with `criterion remove`. Name every\ncurrent parent head when reconciling concurrent edits; prior revisions remain history.",
	"story set-state":             "Append a lifecycle decision without rewriting the story. Acceptance records intent,\nnot implementation completion or peer-review approval. Before setting accepted, ensure\nevery current revision head has at least one pass/fail criterion; add only the narrowest\ncriterion implied by confirmed intent.",
	"story remove":                "Delete a story and its acceptance criteria. Records that exist only to link to it\n(relations, prototype annotations, quality policies, coverage exceptions) are deleted with\nit; Git keeps the history. Slides, test cases, terms, flags, and onboarding Items that\nreferenced it are listed with how to adjust them, and status reports them until you do.",
	"story withdraw":              "Withdraw a proposed or deferred story by appending an explicit rejected lifecycle\nevent with a reason. Accepted intent cannot be withdrawn through this convenience.",
	"story consolidate":           "Preview, then deliberately consolidate one duplicate story into a canonical existing\nstory. Every current duplicate criterion requires an exact mapping. Applying appends an\nhonest rejected (or accepted-to-retired) lifecycle event and replaces only affected\nrelations while preserving their prior records as superseded history.",
	"criterion":                   "Edit one acceptance criterion in the current story while preserving stable criterion identities. Each criterion is one independent,\nobservable pass/fail obligation, no broader than the confirmed story requires.",
	"criterion add":               "Add one explicitly identified, independent pass/fail criterion. Use the narrowest\nobligation supported by confirmed intent. Historical criterion IDs are never reusable,\nincluding after removal.",
	"criterion revise":            "Revise one criterion's statement, title, or Markdown overview without changing its\nstable identity. Omitted fields are preserved; empty title or overview clears it.\nUse --edit to inspect the complete proposed story revision in $EDITOR.",
	"criterion remove":            "Remove one criterion through a complete story revision. The required reason is\nreturned as commit guidance; no mutable tombstone is stored.",
	"citation":                    "Create immutable provenance records for requirements and design decisions.",
	"citation remove":             "Delete a citation and the relations that named it. Records that existed only to link to it are deleted with it; Git keeps the history.\nAnything with content of its own that referenced it is listed with how to adjust it, and\nstatus and check --covers health report it until you do.",
	"citation add":                "Record where a requirement or decision came from: an external URL, issue, document,\nrepository commit, or recorded decision. Provenance is context, not delivery evidence.\n--feature only chooses where the citation is stored: its URN names no feature, so a\nstory in any feature may cite it.",
	"relation":                    "Create, re-affirm, explicitly supersede, or check the currency of pinned traceability relations.",
	"relation add":                "Link stories and criteria to design, slide explanations, and verification\nevidence with a typed rationale. Pin mutable requirement endpoints so their links go stale\nafter later edits. Test cases may verify criteria,\nscope is self unless a Deck/Slide source declares descendants, and each omitted required\nrevision pin defaults to the endpoint's unique current head (reported as it is pinned).",
	"relation repin":              "Say that one relation still holds, and advance its pins to the heads it is behind.\nEdit the current relation pins and reassessment rationale in place; Git retains prior values. Use it\nwhen a criterion was reworded and you have read the new wording; a revision that left the\ncriterion alone carries its pin forward on its own and asks nothing.",
	"relation supersede":          "Retire one relation without erasing it. Add its corrected replacement separately;\na pivot is represented by normal requirement, design, plan, and relation revisions.",
	"relation status":             "Report each relation as current, stale, conflicted, invalid, or superseded by comparing\nits persisted revision and digest pins with current heads. Only a current relation counts\nas coverage; every other status lists concrete reasons.",
	"design":                      "Develop technical-design chapters, sections, and fragments that trace to user\nstories and acceptance criteria. Design may evolve alongside prototypes and requirements;\nits addressable packages are partitioned for parallel authoring and clean merges.",
	"design-add-chapter":          "Add one independently authored technical-design concern. Chapters may be developed\nin parallel and should cite the requirements their contained design addresses.",
	"design-add-section":          "Partition a design chapter around one coherent subsystem, workflow, or decision so\nconcurrent agents can work without contending on a shared fragment.",
	"design-add-fragment":         "Add an addressable technical-design artifact. Prefer a diagram, prototype walkthrough,\nor concrete example and relate it to the stories and acceptance criteria it develops.",
	"design-set-fragment-content": "Replace authored design content while preserving its stable target. Refresh\ncontent-digest-pinned relations after intentional changes so downstream work is not stale.",
	"task":                        "A Task is one well-understood piece of a Plan's work, which you are confident one human developer, coding without AI help, would finish in two days or less.\nEvery Task must name a user story or unblock a Task that leads to one. Dependencies decide what can run in parallel.",
	"plan":                        "A Plan is a body of work and how it can be executed in parallel: the technical design for a change,\nas a slide deck organized by phase, and the Tasks that carry it out. It belongs to no feature;\nits stories and features are worked out from its Tasks.",
	"deck":                        "Author a deck overview report with references to its existing slides and Items.",
	"deck overview":               "Replace a deck overview from a JSON object with body (Markdown) and annotations\n([{id,label,slide,item?}]). Cite annotations with [label](annotation:ID); every slide\nshould be referenced. Missing slide coverage warns; broken or cross-deck references\nfail before writing. References navigate existing evidence and never add code coverage.\n--check checks authored every-slide citation coverage (exit 3 for gaps, 1 for errors).\nUse ![alt](slide:SLIDE_ID) to reuse an existing same-deck image asset.",
	"add-deck":                    "Add an implementation deck. The implementation decks appear in the Saga's Technical\nsection; split the delivered change into decks only where a concern warrants its own review.",
	"add-slide":                   "Add one visual argument to an implementation deck. Intent names the\nreviewer job; layout names geometry, not meaning. Establish the system model, then\nforeground consequential tradeoffs, hidden coupling, and deviations that may surprise a reviewer.",
	"apply-slide":                 "Publish one complete implementation or review slide from structured JSON: its visual asset or a\n\"diagram\" source the CLI renders to SVG, semantic Items and selectors, exact code evidence,\nand pinned Item-level criterion links. With --review (or \"review\" in the request) the slide\ngoes to that pull request review's deck; its Items carry no evidence and are covered after\npublishing with cover --changed-lines. --dry-run returns the same semantic diff without\npublishing; updates require the current snapshot. --print-current SLIDE prints the slide's\ncomplete current request (expected_snapshot and a fresh request_id filled in) to edit and\napply, so changing one field never means rebuilding the slide. SLIDE is an ID, target, or\nrecord path; an ID slides of several decks share must be given as its target, and a review\nslide's ID needs --review. An update identical to the current revision publishes nothing and\nreports the slide unchanged.",
	"whiteboard":                  "Publish and inspect current technical-design documents; assign roles, rename, archive, and restore while preserving identity. Reader Filters offer a features-only search combobox that opens on focus, plus implementation-intent toggles; feature selection follows current story membership. Remove a selected feature with its × button; Close dismisses the panel while retaining the active filter. Reassess exact source pins when content changes; Git owns history.",
	"whiteboard publish":          "Replace the current diagram.Document from JSON. Sources pin stable targets and exact content digests.",
	"whiteboard get":              "Return the complete current diagram source (geometry, styles and every representation) or a focused appearance with --focus, for editing. To read or understand a board, use whiteboard describe: an outline that costs a fraction of the source. Use Git for history.",
	"whiteboard describe":         "Read a board as an outline: one entry per concept (its representations across levels merged), nested under what contains it, with labels, notes, fields, source pins and relationships. A leveled board opens at its opening level with per-level counts; --level ID reads one level and --inside PATH one element's whole inside. --view full (the JSON default) lists every representation with transformed geometry; --focus PATH reads a frame instance. Read progressively: it is far cheaper than the SVG. Repeat --story URN and --intent proposed|implemented|unspecified to filter by any selected story AND any selected effective intent; empty selections mean any. Mark plain semantic elements directly with intent and stories when drafting a technical design.",
	"whiteboard check":            "Validate current whiteboard content and resolve its exact source pins.",
	"diagram":                     "Edit and check diagram-sourced slides of implementation and review decks. A diagram is an\nordered list of explicitly positioned nodes, edges, text, groups, and graphics; the CLI\nrenders it to the slide's SVG. Read any slide compactly with `change-saga diagram describe`;\nname a review slide by its URN or with --review.",
	"diagram edit":                "Apply a JSON array of operations (add, update, move, remove, style, align, distribute,\ncanvas, scale) to a slide's diagram at an exact snapshot and republish it through apply-slide,\nkeeping its Items, evidence, and criterion links. Nothing moves unless named: moving a\nnode leaves its edges where they are. [] re-renders the unchanged source.",
	"diagram describe":            "Read one slide compactly: its takeaway, Items in reading order with their first code\nreferences (path:start-end, old side marked, and note; the rest counted) and criterion-link\ncounts, and, for a diagram-sourced slide, its groups, nodes, edges, and\ncontainment in document order. In text, a diagram with levels of abstraction reads as an\noutline instead (JSON keeps the element list unless --view outline): concepts merged across levels and nested by containment, opening at its first level\nwith what each concept hides inside; --level ID and --inside PATH drill in, --view outline|full\nchooses. Geometry, styling, decorative elements, and asset bytes are omitted, so the view cannot\nrebuild the drawing. Text by default; --format json for tools. Repeat --story URN and --intent proposed|implemented|unspecified to filter by any selected story AND any selected effective intent; empty selections mean any. Mark plain semantic elements directly with intent and stories when drafting a technical design.",
	"diagram get":                 "Return one diagram element's complete stored properties, resolved style, and selector,\nwith the snapshot to pass to diagram edit --expected.",
	"diagram icons":               "List the bundled Lucide icons a diagram element may name in \"icon\"; --query matches names and search tags.",
	"diagram check":               "Re-render each diagram-sourced slide with this binary and report any whose published\nSVG differs from its source. Exits 3 when one is stale; repair with an empty diagram edit.\nA merged review's slides are history: checked only when named (--review or --slide), and\nthen reported without affecting the exit code.",
	"set-slide-content":           "Replace a slide's visual entrypoint while preserving its stable target and items.",
	"add-item":                    "Add one semantic visual item, including an evidence-bearing callout overlay, and append\nit to the slide reading order. Code references attach here.",
	"review":                      "A review is a pull request's slide deck: one review per pull request, viewed from the\nmerge-base of its base and its head, and following the head as commits are pushed. The deck\nexplains what the change did and why, the transition the current documentation no longer\nshows. Its Items reference the code the change touched (shown as a diff against the base)\nand the Saga records it revised. Approval and comments exist only here, per review slide:\nthe documentation itself has none. The tool records decisions and reports whether each is\nout of date for the current head; it never declares a review approved.",
	"review create":               "Create the review for one pull request (or branch) and its empty review deck: the usual\nfirst step with Change Saga. Create one for the big change a person reviews as a whole\n(an integration branch's pull request), not for each child branch merging into it.\n--base is what the pull request merges into; --head is the ref\nthe review follows (the pull request's branch), defaulting to the checked-out branch. What is\nnot given is worked out: the pull request's number, URL, title, and base through gh when it\nis installed and origin is on GitHub (set CHANGE_SAGA_NO_GH=1 to skip it), else --base is\norigin's default branch, and --id is pr-N for a pull request, else the branch name.\nAuthor each slide as one request with a diagram source: apply-slide --review ID --from\nSLIDE.json (hand-drawn SVG goes through add-slide, set-slide-content, and add-item --review);\nthen cover --target <review Item URN> --path PATH --changed-lines; confirm with review list.",
	"review follow":               "Set the ref an open review follows, usually its pull request's branch. review create\nrecords the checked-out branch; a review created without one follows HEAD, and after\nits change lands would take the next branch's change for its own.",
	"review refresh-coverage":     "Refresh a review deck's coverage after new commits, over the review's current range. It\nre-pins references whose lines only moved and whole-file references whose file event (add,\nrename, mode change, delete) is still in the range; each reference keeps its side (new-side\nevidence stale at the head needs judgment, never a re-pin to the merge-base). Newly changed\nlines are reported uncovered, never silently given to an Item: coverage says someone linked\nevery changed line to its explanation. When one Item covers the file it is the proposed\nowner; after reading the new lines, --accept-proposed [--path P] gives them to it under a\nneutral note (\"added in <head>\") unless --note says more. Stale references needing\njudgment are listed with their proposed range and accept command; refresh never accepts\nthem: an edit inside a range asks the author to re-read.",
	"review list":                 "Report every review slide by slide: each reviewer's current decision, the head commit it\nwas given at, and whether it is out of date because the slide or the code it references changed\nsince. Reports how completely each review's deck covers the review's own range: every changed\nline covered by a review Item reference, with the uncovered lines as ready-to-use locations,\nstale references, and overlap. --uncovered lists only the gaps. There is no verdict; a team\nwrites its own rule over the JSON.\n\nA review whose change has merged is history. It is merged when repin --onto recorded it, or\nwhen Git shows it landed: its review.json is in its base (or origin's default branch), and\nthe commit that brought it in, or the head the review follows, shows the change merged with\nit. Detection only reads. The text hides merged reviews unless --all or --review names one;\n--json lists every review with its state (open or merged) and state_source (recorded,\ndetected, or unknown: the Saga lives outside the checkout, the base does not resolve, or the\nhistory fits both a merged change and one not yet begun, such as a fast-forward).",
	"review approve":              "Approve one review slide at the pull request's current head. Declare the reviewer seat:\n--reviewer-kind human for your own decision, or ai with --reviewer-name, --agent, and the exact\n--model. The decision goes out of date when the slide or the code it references changes.",
	"review request-changes":      "Request changes on one review slide at the pull request's current head, saying what\nshould change.",
	"review withdraw":             "Withdraw your current decision on one review slide.",
	"review comment":              "Comment on a review slide or Item, on lines of the review's diff, or reply to a comment.\n--resolve or --reopen sets the thread's state. Documentation has no comments; discuss a\nchange to it on the review slide or Item that references it.\n\n--path with --line (and --end-line for a range) comments on those lines of the review's\ncurrent range: --side new (the default) for the head's lines, old for the merge-base's\nlines the change deleted or replaced. The comment records the exact code it was made on,\nso a later push that changes those lines shows the thread as outdated at its original\nline; lines that only moved carry the thread along with a note. Without --target it is\nfiled under the first Item whose code holds the lines, else the review itself.",
	"set-fragment-content":        "Replace a fragment entrypoint through the supported authoring API. Use --source -\nto read content from standard input; the fragment media type and metadata are preserved.",
	"add-chapter":                 "Add one independently reviewable narrative chapter to the Saga.",
	"add-section":                 "Group related narrative content inside a chapter.",
	"add-fragment":                "Add a narrative artifact to a chapter or section. Implementation evidence belongs on\ndeck Items; use add-slide and add-item for the implementation deck.",
	"add-landmark":                "Create a coverable target for one Markdown heading, exact text span, HTML/SVG\nelement, or normalized image region inside a fragment. An SVG --element-id is\nmeasured into an on-canvas link automatically; --hotspot overrides its bounds.\nHTML elements need --hotspot for an on-canvas link. Visual landmarks require a\nsemantic --description for non-visual consumers.",
	"cover": `Reference the code a review target explains, pinned at a commit with a digest of
its content. --side new pins the comparison's head and --side old its merge-base (for
deleted lines); --commit pins any revision; --ref names a location directly. --file
references a whole file (renames, mode and binary changes). In the implementation deck
the target is an Item. Narrative targets are section/fragment paths, target URNs, and
<fragment-path>#<landmark-id>.
A pull request review's Item explains its review's change, so with neither --against nor
--head, cover on a review Item compares the review's own range: the merge-base of its base
and the head it follows (its frozen range after merge). --changed-lines then needs no
--against. Pass --against to compare anything else.
--batch reads newline-delimited JSON records (or one JSON array) with the per-record
fields target, path, side, lines, changed_lines, file, commit, refs, note, and name; the
whole batch is resolved before anything is written, and a failing record leaves the saga
untouched.`,
	"remove-coverage":  "Delete one exact coverage record named by query mappings or fragment-diffs.",
	"revise-deck":      "Correct a deck's title, objective, or rank in place. Its identity and slides are\nunchanged. Repeating a revise is a no-op reported as replayed.",
	"remove-deck":      "Remove a deck and its content from active design. Git retains earlier slide content; ordinary assets are retained. Dangling relations are listed.",
	"revise-slide":     "Correct a slide's title, section, intent, layout, takeaway, or rank in place;\nset-slide-content replaces its visual. Its identity and Items are unchanged.",
	"remove-slide":     "Remove a slide and its Items from active design, with history in Git. --expected-snapshot guards against a newer edit. Review slides stay protected.",
	"revise-item":      "Correct an Item's label, description, kind, selector, callout fields, record, or\nrank in place. Its identity and code evidence are unchanged.",
	"remove-item":      "Delete an Item and its code evidence, and drop it from its slide's reading order.\nA callout about the Item must be revised or removed first.",
	"revise-chapter":   "Correct a chapter's title or display order in place. Its identity and content are\nunchanged.",
	"remove-chapter":   "Delete a chapter with its sections and fragments. Relations that pointed at them\nare listed; status reports them stale until superseded.",
	"revise-section":   "Correct a section's title or display order in place. Its identity and content are\nunchanged.",
	"remove-section":   "Delete a section with its sections and fragments. Relations that pointed at them\nare listed; status reports them stale until superseded.",
	"revise-fragment":  "Correct a fragment's title or display order in place. Its identity and content are\nunchanged.",
	"remove-fragment":  "Delete a fragment with its landmarks and code evidence. Relations that pointed at them\nare listed; status reports them stale until superseded.",
	"replace-coverage": "Atomically replace one coverage record with one or more newly resolved records.\nUse --batch to split or retarget broad evidence without leaving partial coverage.",
	"references":       "List every code reference: current (remapped when its lines only moved), or stale with the\nreason its code changed. Observing, health is judged at --head; comparing, at both sides.\n--diff adds the patch since the pin.",
	"repin":            "After a change lands, re-pin evidence references to the landed commit (following moved\nlines, or the content digest when the branch commit is gone) and record the branch's commit\nmessages in ___merges/<commit>.json so a squash merge keeps its reasoning. It also freezes the\nlanded change's review (--review, or the Saga's only open review) at its exact base and head\nin review.json, so the review stays viewable after the branch is gone.\n\nWith --accept-proposed it repairs stale evidence instead: each stale reference in the named\nscope moves to the range its diff proposes (the pinned start and end mapped through the\nhunks, widened over lines inserted inside), keeping its note, owner, record, and side. Read\neach proposal's diff first (references --stale, reconcile, or --dry-run): accepting says the\nexplanation still holds. A reference with no proposal is refused; re-cover it by hand.\nSlides managed by apply-slide are updated through one complete-slide transaction each.\n--all reaches every open review deck too, other pull requests' included; a review whose\nrange cannot be read is skipped and reported, and merged reviews are never touched.",
	"sync":             "Move a companion Saga's sync cursor (sync.json) to the code commit it now documents,\ndefault HEAD of --repo. Move it in every Saga commit that updates the documentation, so a\ncomparison reads the Saga that documented its merge-base. A Saga in its code repository\nhas no cursor: it documents the commit it is read at. repin moves it too.",
	"add-claim":        "Record one falsifiable author assertion and the code that supports it. Claims do not\ncount toward coverage and are independently verified.",
	"verify-claim":     "Append an independent verification result without rewriting the claim or prior results.",
	"open":             "Start a managed loopback reviewer, open it in a browser, and return after\nprinting the PID and active URL. Without --against it observes the app at --head: every\nnode current and stale references as health warnings; a node's history links to the reviews\nthat changed it. With --against it compares what --head changes since their merge-base, the\nway a pull request does, and shows the Changed, Affected, and Code layers read-only beside the\npull request's review, where approvals happen. Documentation has no approval or comment\ncontrols in either mode. Use --plan ID --tasks --live to follow canonical Plan/Task\nstate from this server’s working tree without reloading. An operator edits ordinary\nSaga records; no notification commands or commits are required. Live never infers\ncompletion or passes checkpoints. Toggle Live off in the Tasks view to pause.",
	"serve":            "Serve the saga on loopback for review. Detached instances are managed with\nchange-saga serve status [SAGA] and change-saga serve stop [SAGA]. Use --plan ID --tasks\n--live to open Plan Tasks following this server’s working tree. Live is unavailable\nfor pinned --head openings and delivered Plans.",
	"install-skill":    "Print the agent-agnostic prompt that installs the change-saga authoring skill\nand change-saga-context reading skill. Pipe it to a coding agent; it neither\nwrites to this repository nor creates a saga.",
	"validate":         "Check the format and authoring completeness, including a warning for every Markdown\nfootnote without an evidence-bearing exact-text landmark. --fix adds missing stable\nheading anchors and changes nothing else.",
	"doctor":           "Report this executable, build identity, Plan capabilities and whole-Saga format support.\nWith a Saga path, run read-only validation of all record families; never normalize or repair.",
}

func flagWasSet(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(value *flag.Flag) {
		if value.Name == name {
			found = true
		}
	})
	return found
}

func Init(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	flags := commandFlags("init", commandUsage["init"], out)
	title := flags.String("title", "", "saga title")
	id := flags.String("id", "", "stable saga identifier")
	repoDir := flags.String("repo", ".", "source repository checkout")
	repository := flags.String("repository", "", "portable absolute source repository URI; defaults to origin")
	allowLocalRepository := flags.Bool("allow-local-repository", false, "persist a local file:// repository identity when origin is unavailable")
	allowRepositoryMismatch := flags.Bool("allow-repository-mismatch", false, "accept an explicitly declared repository that differs from origin")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("usage: %s", commandUsage["init"])
	}
	// Without a path the Saga is created in the directory --repo names, which
	// is the current directory unless --repo says otherwise.
	root := filepath.Join(*repoDir, DefaultSagaName)
	if flags.NArg() == 1 {
		root = flags.Arg(0)
	}
	if !strings.HasSuffix(filepath.Base(root), ".saga") {
		return fmt.Errorf("saga directory must end in .saga")
	}
	if _, err := os.Stat(root); err == nil {
		return fmt.Errorf("%s already exists", root)
	} else if !os.IsNotExist(err) {
		return err
	}
	if *id != "" && !saga.ValidID(*id) {
		return fmt.Errorf("--id must be a stable 1-128 character identifier")
	}
	repositoryURI, repositoryRoot, err := discoverRepository(ctx, *repoDir, *repository, *allowLocalRepository, *allowRepositoryMismatch)
	if err != nil {
		return err
	}
	// A Saga's identity defaults to its directory name, but the default name
	// is the tool's, not the project's: change.saga is named after the
	// repository it documents, the name its recorded repository ends in rather
	// than the checkout's folder, which may be named anything.
	name := strings.TrimSuffix(filepath.Base(root), ".saga")
	if filepath.Base(root) == DefaultSagaName {
		name = repositoryName(repositoryURI, repositoryRoot)
	}
	if *title == "" {
		*title = name
	}
	if *id == "" {
		// A name with no letter or digit would slug to a placeholder that
		// identifies nothing, so it is refused rather than guessed.
		if strings.IndexFunc(strings.ToLower(name), func(r rune) bool { return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' }) < 0 {
			return fmt.Errorf("cannot derive a Saga id from %q; pass --id", name)
		}
		*id = store.Slug(name)
	}
	if !saga.ValidID(*id) {
		return fmt.Errorf("cannot derive a Saga id from %q; pass --id", name)
	}
	// One Saga per repository is the recommended idiom, not a rule: another
	// Saga never blocks init, but the author is told so they can reconsider.
	existing, _ := findSagaDirectories(repositoryRoot)
	manifest := saga.Manifest{Schema: saga.SagaSchemaURL, Version: saga.SagaVersion, ID: *id, Title: *title, Source: saga.Source{Repository: repositoryURI}}
	// The overview's name is the manifest title. Its pitch, description, and
	// terms, like features and personas, are authored after init; until then each
	// is shown as a gap.
	// A failed init must not leave a half-built .saga behind, because the
	// directory would then block a retry while never loading.
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	// The saga itself is staged and published atomically; its containing
	// directories are ordinary parents and may be created up front. The parent
	// is then resolved, because a saga may legitimately live under a symlinked
	// ancestor such as macOS /tmp even though nothing inside a saga may be a
	// symlink.
	if err := os.MkdirAll(filepath.Dir(absRoot), 0o755); err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absRoot))
	if err != nil {
		return err
	}
	err = store.CommitDir(parent, filepath.Join(parent, filepath.Base(absRoot)), func(stage string) error {
		if err := os.Chmod(stage, 0o755); err != nil {
			return err
		}
		reservedDirs := []string{"___claims", "___verifications", saga.CodeDirName}
		for _, dir := range reservedDirs {
			if err := os.MkdirAll(filepath.Join(stage, dir), 0o755); err != nil {
				return err
			}
		}
		if err := store.WriteJSON(filepath.Join(stage, saga.ManifestName), manifest, true); err != nil {
			return err
		}
		return store.WriteFile(filepath.Join(stage, "README.md"), []byte(reviewerBootstrapREADME), 0o644, true)
	})
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists", root)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Created %s\n", root)
	if len(existing) > 0 {
		printExistingSagaNote(out, existing)
	}
	fmt.Fprintf(out, `Start with a review of this branch or pull request. Creating one is the best
way to learn Change Saga: its slide deck explains the change's architecture, so
a reviewer reads the architecture instead of every line, and coverage links
every changed line to the slide Item that explains it. review create works out
the id and base from the pull request or branch, and each command prints the next:
  change-saga review create %[1]s
  change-saga apply-slide --review ID --from SLIDE.json %[1]s
  change-saga cover --target ITEM_URN --path PATH --changed-lines %[1]s
  change-saga review list %[1]s
  change-saga check --covers review --against BASE %[1]s
Commit the Saga with the change; reviewers can collapse %[2]s in the pull
request's file tree. Do this when the pull request is created or updated, not
after every commit or coding session, and for the big change a person reviews
(an integration branch's pull request), not for each child branch merging into it;
that review then covers, and reconciles for, all of their work at once.

A Saga of reviews alone is complete. If the team ever wants living
documentation of the app (personas, stories, features, design), the same Saga
grows into it: change-saga setup-initial-saga guides a first pass.

Or, to document existing code instead (no change needed): observe the app at
HEAD, start with the overview and the project's terms, and reference the code
each Item explains at the current commit, a range or a whole file at a time:
  change-saga status %[1]s
  change-saga overview set-pitch --text TEXT %[1]s
  change-saga cover --target ITEM --path PATH (--lines RANGES | --file) %[1]s
`, root, filepath.Base(root))
	return nil
}

func AddChapter(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	return addChapter(ctx, args, out, narrativeAuthoring)
}

func addChapter(_ context.Context, args []string, out io.Writer, scope authoringScope) error {
	command := scope.command("add-chapter")
	flags := commandFlags(command, commandUsage[command], out)
	title := flags.String("title", "", "chapter title")
	id := flags.String("id", "", "stable chapter identifier")
	order := flags.Int("order", 0, "display order")
	feature, app := scope.placeFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return fmt.Errorf("usage: %s", commandUsage[command])
	}
	scope, err := scope.placed(feature, app)
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(flags.Arg(1), ".chapter")
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) || filepath.Clean(name) != name || filepath.Base(name) != name || strings.HasPrefix(name, "___") {
		return fmt.Errorf("chapter name must be a single non-reserved path component")
	}
	var created, createdID, createdTarget string
	err = authorMutation(flags.Arg(0), func(document *saga.Saga) error {
		hierarchyRoot, err := scope.hierarchyRoot(document)
		if err != nil {
			return err
		}
		chapterTitle, chapterID := *title, *id
		if chapterTitle == "" {
			chapterTitle = strings.ReplaceAll(name, "-", " ")
		}
		if chapterID == "" {
			chapterID = store.Slug(name)
		}
		if !saga.ValidID(chapterID) || targetIDExists(document, chapterID) {
			return fmt.Errorf("chapter id %q is invalid or already used", chapterID)
		}
		dir := filepath.Join(hierarchyRoot, store.Slug(name)+".chapter")
		manifest := saga.ChapterManifest{Version: saga.CurrentVersion, ID: chapterID, Title: chapterTitle, Order: *order}
		// One staged rename: a failed chapter never leaves a manifest-less
		// directory behind that would invalidate the saga for every later
		// command.
		err = store.CommitDir(document.Root, dir, func(stage string) error {
			if err := os.Chmod(stage, 0o755); err != nil {
				return err
			}
			for _, reserved := range []string{saga.CodeDirName} {
				if err := os.Mkdir(filepath.Join(stage, reserved), 0o755); err != nil {
					return err
				}
			}
			// A chapter starts with no fragment: an empty one would only be
			// a warning to author or remove it.
			return store.WriteJSON(filepath.Join(stage, "chapter.json"), manifest, true)
		})
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("chapter %s already exists", filepath.Base(dir))
		}
		rel, _ := filepath.Rel(document.Root, dir)
		created = filepath.ToSlash(rel)
		createdID = chapterID
		createdTarget = saga.ChapterTarget(document.Manifest.ID, chapterID)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Added chapter %s\n", created)
	fmt.Fprintf(out, "Target: %s\n", createdTarget)
	fmt.Fprintf(out, "Next: write the chapter's content, directly or in a section:\n")
	fmt.Fprintf(out, "  %s --section %s --title \"Fragment title\" --source FILE %s%s\n", scope.commandText("add-fragment"), createdID, scope.placeArguments(), flags.Arg(0))
	fmt.Fprintf(out, "  %s --title \"Section title\" %s%s %s/section-name\n", scope.commandText("add-section"), scope.placeArguments(), flags.Arg(0), createdID)
	return nil
}

func AddSection(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	return addSection(ctx, args, out, narrativeAuthoring)
}

func addSection(_ context.Context, args []string, out io.Writer, scope authoringScope) error {
	command := scope.command("add-section")
	flags := commandFlags(command, commandUsage[command], out)
	title := flags.String("title", "", "section title")
	id := flags.String("id", "", "stable section identifier")
	order := flags.Int("order", 0, "display order")
	feature, app := scope.placeFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return fmt.Errorf("usage: %s", commandUsage[command])
	}
	scope, err := scope.placed(feature, app)
	if err != nil {
		return err
	}
	sectionPath := filepath.Clean(flags.Arg(1))
	parentPath, name := filepath.Dir(sectionPath), filepath.Base(sectionPath)
	if parentPath == "." || name == "." || strings.HasPrefix(name, "___") || strings.HasSuffix(name, ".chapter") || strings.HasSuffix(name, ".fragment") {
		return fmt.Errorf("sections must be created inside an existing chapter or section")
	}
	var created, createdID, createdTarget string
	err = authorMutation(flags.Arg(0), func(document *saga.Saga) error {
		parentDir, _, err := scope.resolveTarget(document, parentPath, false)
		if err != nil {
			return fmt.Errorf("resolve parent: %w", err)
		}
		dir := filepath.Join(parentDir, name)
		sectionTitle, sectionID := *title, *id
		if sectionTitle == "" {
			sectionTitle = strings.ReplaceAll(name, "-", " ")
		}
		if sectionID == "" {
			sectionID = store.Slug(strings.ReplaceAll(filepath.ToSlash(flags.Arg(1)), "/", "-"))
		}
		if !saga.ValidID(sectionID) || targetIDExists(document, sectionID) {
			return fmt.Errorf("section id %q is invalid or already used", sectionID)
		}
		manifest := saga.SectionManifest{Version: saga.CurrentVersion, ID: sectionID, Title: sectionTitle, Order: *order}
		err = store.CommitDir(document.Root, dir, func(stage string) error {
			if err := os.Chmod(stage, 0o755); err != nil {
				return err
			}
			for _, reserved := range []string{saga.CodeDirName} {
				if err := os.Mkdir(filepath.Join(stage, reserved), 0o755); err != nil {
					return err
				}
			}
			return store.WriteJSON(filepath.Join(stage, "section.json"), manifest, true)
		})
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("section %s already exists", flags.Arg(1))
		}
		if err == nil {
			rel, _ := filepath.Rel(document.Root, dir)
			created = filepath.ToSlash(rel)
			createdID = sectionID
			createdTarget = saga.SectionTarget(document.Manifest.ID, sectionID)
		}
		return err
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Added section %s\n", created)
	fmt.Fprintf(out, "Target: %s\n", createdTarget)
	fmt.Fprintf(out, "Next: %s --section %s --title \"Fragment title\" %s%s\n", scope.commandText("add-fragment"), createdID, scope.placeArguments(), flags.Arg(0))
	return nil
}

func AddFragment(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	return addFragment(ctx, args, out, narrativeAuthoring)
}

func addFragment(_ context.Context, args []string, out io.Writer, scope authoringScope) error {
	command := scope.command("add-fragment")
	flags := commandFlags(command, commandUsage[command], out)
	section := flags.String("section", ".", "containing section")
	id := flags.String("id", "", "stable fragment identifier")
	title := flags.String("title", "", "fragment title")
	kind := flags.String("type", "markdown", "markdown, html, svg, image, or text")
	mediaType := flags.String("media-type", "", "explicit media type")
	source := flags.String("source", "", "source file to copy into the fragment")
	entrypointFlag := flags.String("entrypoint", "", "entrypoint within a source directory")
	name := flags.String("name", "", "fragment directory name without .fragment")
	order := flags.Int("order", 0, "display order")
	feature, app := scope.placeFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: %s", commandUsage[command])
	}
	scope, err := scope.placed(feature, app)
	if err != nil {
		return err
	}
	entrypoint, content, resolvedType, err := fragmentContent(*kind, *mediaType, *source)
	if err != nil {
		return err
	}
	if *entrypointFlag != "" {
		// Entrypoints use the format's portable slash-path grammar. Do not
		// normalize a Windows backslash into a different, accepted path.
		entrypoint = *entrypointFlag
	}
	if reason := saga.EntrypointError(entrypoint); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if !saga.ValidMediaType(resolvedType) {
		return fmt.Errorf("unsupported fragment media type %q", resolvedType)
	}
	var created, createdTarget string
	err = authorMutation(flags.Arg(0), func(document *saga.Saga) error {
		sectionDir, _, err := scope.resolveTarget(document, *section, false)
		if err != nil {
			return err
		}
		fragmentName, fragmentID := *name, *id
		if fragmentName == "" {
			fragmentName = store.Slug(firstNonEmpty(*title, fragmentID, *kind))
		}
		if fragmentID == "" {
			sectionName := filepath.ToSlash(*section)
			if scope.design {
				sectionName = "design-" + sectionName
			}
			fragmentID = store.Slug(document.Manifest.ID + "-" + strings.ReplaceAll(sectionName, "/", "-") + "-" + fragmentName)
		}
		if !saga.ValidID(fragmentID) || targetIDExists(document, fragmentID) {
			return fmt.Errorf("fragment id %q is invalid or already used", fragmentID)
		}
		fragmentDir := filepath.Join(sectionDir, store.Slug(fragmentName)+".fragment")
		manifest := saga.FragmentManifest{Version: saga.CurrentVersion, ID: fragmentID, Title: *title, MediaType: resolvedType, Entrypoint: entrypoint, Order: *order}
		err = createFragment(document.Root, fragmentDir, manifest, *source, content)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("fragment %s already exists", fragmentDir)
		}
		rel, _ := filepath.Rel(document.Root, fragmentDir)
		created = filepath.ToSlash(rel)
		createdTarget = saga.FragmentTarget(document.Manifest.ID, fragmentID)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Added fragment %s\n", created)
	fmt.Fprintf(out, "Target: %s\n", createdTarget)
	switch {
	case *source == "":
		fmt.Fprintf(out, "Next: %s --target %s --source FILE|- %s\n", scope.commandText("set-fragment-content"), createdTarget, flags.Arg(0))
	case resolvedType == "text/html" || strings.HasPrefix(resolvedType, "image/"):
		// Written content that is visual still needs its meaningful elements
		// named so they can be linked.
		fmt.Fprintf(out, "Next: change-saga add-landmark --target %s %s --label TEXT --description TEXT %s\n", createdTarget, selectorHint(resolvedType), flags.Arg(0))
	}
	return nil
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func Validate(_ context.Context, args []string, out io.Writer) error {
	flags := commandFlags("validate", commandUsage["validate"], out)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	fix := flags.Bool("fix", false, "add missing stable anchors to Markdown headings in narrative fragments")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: %s", commandUsage["validate"])
	}
	fixes := []AnchorFix{}
	if *fix {
		applied, err := fixHeadingAnchors(flags.Arg(0))
		if err != nil {
			return err
		}
		fixes = applied
	}
	_, validation, err := validateSaga(flags.Arg(0))
	if err != nil {
		return err
	}
	if *jsonOutput {
		if err := writeJSON(out, validationOutput{Validation: validation, Fixes: fixes}); err != nil {
			return err
		}
	} else {
		for _, applied := range fixes {
			fmt.Fprintf(out, "Fixed %s:%d heading %q now anchors as {#%s}\n", applied.Path, applied.Line, applied.Heading, applied.Anchor)
		}
		fmt.Fprintln(out, map[bool]string{true: "Valid saga", false: "Invalid saga"}[validation.Valid])
		for _, issue := range validation.Issues {
			fmt.Fprintf(out, "  %s: %s: %s\n", issue.Severity, issue.Path, issue.Message)
		}
	}
	if !validation.Valid {
		return &StatusError{Code: 1}
	}
	return nil
}

// validateSaga checks every record family for both validate and doctor. Plan
// support alone says nothing about whether the rest of a Saga can be read.
func validateSaga(root string) (*saga.Saga, saga.Validation, error) {
	document, validation, err := saga.Load(root)
	if err != nil {
		return document, validation, err
	}
	appendPrototypeIssues(root, document, &validation)
	appendQualityIssues(root, document, &validation)
	appendAppIssues(root, document, &validation)
	appendInventoryIssues(root, document, &validation)
	appendWhiteboardIssues(root, document, &validation)
	appendPlanModelIssues(root, document, &validation)
	appendThemeIssues(root, &validation)
	return document, validation, nil
}

// Plan baselines use the same exact canonical entity pins as the overall ERD.
func appendPlanModelIssues(root string, document *saga.Saga, validation *saga.Validation) {
	if document == nil {
		return
	}
	for _, plan := range document.Plans {
		if err := requirements.ValidatePlanDataModelSources(root, document.Manifest.ID, plan.DataModel); err != nil {
			path, _ := filepath.Rel(root, filepath.Join(plan.Directory, saga.PlanManifestName))
			appendLoadIssues(validation, filepath.ToSlash(path), err)
		}
	}
}

// appendPrototypeIssues reports the prototype capability through
// the same validation surface as the rest of the Saga. The prototype loader
// validates every identity, immutable revision, html digest, and pinned
// annotation as it reads, so a load failure is the validation result.
func appendPrototypeIssues(root string, document *saga.Saga, validation *saga.Validation) {
	if document == nil {
		return
	}
	if _, err := prototypes.Load(root, ""); err != nil {
		appendLoadIssues(validation, "___requirements/prototypes", err)
	}
}

// appendQualityIssues reports the quality capability. The quality
// loader validates identities, revision/lifecycle/run graphs, step history,
// evidence and policy supersession as it reads, so a load failure is the
// validation result. A feature without a ___quality root has simply not adopted it.
func appendQualityIssues(root string, document *saga.Saga, validation *saga.Validation) {
	if document == nil {
		return
	}
	if _, err := quality.Load(root); err != nil {
		appendLoadIssues(validation, quality.RootDir, err)
	}
}

// appendAppIssues reports the app-level records and the requirements that
// depend on them: personas, flags, stories and the personas they serve,
// app-unique IDs across features, and the records onboarding Items explain.
func appendAppIssues(root string, document *saga.Saga, validation *saga.Validation) {
	if document == nil {
		return
	}
	records, err := requirements.Load(root, document.Manifest.ID)
	if err != nil {
		appendLoadIssues(validation, "___requirements", err)
		return
	}
	if err := semanticgraph.ProjectSlideCriterionLinks(document, &records); err != nil {
		appendLoadIssues(validation, "___requirements/relations", err)
		return
	}
	for _, deck := range append(append([]*saga.Deck{}, document.Onboarding...), document.ThemeDecks()...) {
		for _, slide := range deck.Slides {
			for _, item := range slide.Items {
				if item.Record == "" {
					continue
				}
				if err := requireAppRecord(root, document.Manifest.ID, item.Record); errors.Is(err, errRecordMissing) {
					// A removed record leaves the Item explaining nothing: a
					// link to fix, reported, not a reason the Saga cannot load.
					validation.Issues = append(validation.Issues, saga.Issue{Severity: "warning", Path: item.Path, Message: deck.Role + " item explains a removed record; revise its --record or remove the Item: " + err.Error()})
				} else if err != nil {
					validation.Issues = append(validation.Issues, saga.Issue{Severity: "error", Path: item.Path, Message: deck.Role + " item: " + err.Error()})
					validation.Valid = false
				}
			}
		}
	}
}

func appendLoadIssues(validation *saga.Validation, path string, err error) {
	for _, message := range strings.Split(err.Error(), "\n") {
		validation.Issues = append(validation.Issues, saga.Issue{Severity: "error", Path: path, Message: message})
	}
	validation.Valid = false
}

// AnchorFix is one heading that --fix gave a stable anchor.
type AnchorFix struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Heading string `json:"heading"`
	Anchor  string `json:"anchor"`
}

// validationOutput keeps validate --json a single JSON value while still
// reporting what --fix changed. "fixes" is always present, empty when nothing
// was rewritten, so a consumer never has to test for the key.
type validationOutput struct {
	saga.Validation
	Fixes []AnchorFix `json:"fixes"`
}

// fixHeadingAnchors is the only mutating part of validate. It rewrites narrative
// Markdown fragments in place and nothing else.
func fixHeadingAnchors(root string) ([]AnchorFix, error) {
	var applied []AnchorFix
	err := authorMutation(root, func(document *saga.Saga) error {
		var walk func(*saga.Section) error
		walk = func(section *saga.Section) error {
			for _, fragment := range section.Fragments {
				if fragment.MediaType != "text/markdown" || fragment.Entrypoint == "" {
					continue
				}
				entrypoint := filepath.Join(fragment.Directory, filepath.FromSlash(fragment.Entrypoint))
				content, err := os.ReadFile(entrypoint)
				if err != nil {
					// A fragment whose entrypoint cannot be read is already an
					// invalid saga; report that through validation rather than
					// failing the fix of every other fragment.
					continue
				}
				fixed, added := saga.FixMarkdownHeadingAnchors(content, reservedLandmarkIDs(fragment))
				if len(added) == 0 {
					continue
				}
				if err := store.WriteFile(entrypoint, fixed, 0o644, false); err != nil {
					return err
				}
				for _, anchor := range added {
					applied = append(applied, AnchorFix{Path: filepath.ToSlash(filepath.Join(fragment.Path, fragment.Entrypoint)), Line: anchor.Line, Heading: anchor.Heading, Anchor: anchor.Anchor})
				}
			}
			for _, child := range section.Children {
				if err := walk(child); err != nil {
					return err
				}
			}
			return nil
		}
		return walk(document.Section)
	})
	return applied, err
}

// reservedLandmarkIDs keeps a generated heading anchor from claiming an id a
// non-heading landmark already owns, which the loader rejects as a conflict.
func reservedLandmarkIDs(fragment *saga.Fragment) map[string]bool {
	reserved := map[string]bool{}
	for index := range fragment.Landmarks {
		landmark := &fragment.Landmarks[index]
		if landmark.Selector.Type != "heading" {
			reserved[landmark.ID] = true
		}
	}
	return reserved
}

func Status(ctx context.Context, args []string, out io.Writer) error {
	ctx, endGit := gitexec.Begin(ctx)
	defer endGit()
	flags := commandFlags("status", commandUsage["status"], out)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	maxItems := flags.Int("max", 100, "maximum uncovered items and next actions in text mode; 0 means all")
	repoDir := flags.String("repo", "", "source repository checkout; required when separate")
	opening := registerOpenFlags(flags)
	allowRepositoryMismatch := flags.Bool("allow-repository-mismatch", false, "use a checkout whose origin differs from the declared repository")
	feature := flags.String("feature", "", "narrow the report to one feature (id or URN)")
	full := flags.Bool("full", false, "report every documentation area and growth suggestion, even for a Saga that holds only reviews")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: %s", commandUsage["status"])
	}
	status, err := buildStatus(ctx, flags.Arg(0), *repoDir, opening.rng(), *allowRepositoryMismatch, *feature)
	if err != nil {
		return err
	}
	// A Saga that holds only reviews is reported review first; asking with
	// --full, or a Saga that documents the application, gets the full report.
	if *full {
		status.Documentation.Report = reportFull
	}
	status.NextActions = reviewFirstActions(status.NextActions, status.Documentation)
	switch {
	case *jsonOutput:
		if err := writeJSON(out, status); err != nil {
			return err
		}
	case status.Documentation.Report == reportFull:
		printReport(out, status, *maxItems)
		printComparison(out, status.Comparison, *maxItems)
		printLivingStatus(out, status, *maxItems)
	default:
		printReviewFirst(out, status, *maxItems)
	}
	// Status has no verdict: it exits zero whenever its report can be
	// trusted, whatever the report finds.
	return status.trustworthy(flags.Arg(0))
}

func buildReport(ctx context.Context, root, repoDir string, rng gitdiff.Range, allowRepositoryMismatch ...bool) (coverage.Report, error) {
	value, err := readComparison(ctx, root, repoDir, rng, len(allowRepositoryMismatch) > 0 && allowRepositoryMismatch[0])
	if err != nil {
		return coverage.Report{}, err
	}
	return value.report, nil
}

func shortOID(value string) string {
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

// printCursor says which code commit a companion Saga documents.
func printCursor(out io.Writer, view opening) {
	switch {
	case !view.Companion:
	case view.Cursor == "":
		fmt.Fprintln(out, "Companion Saga with no sync cursor; run change-saga sync --repo PATH after documenting the code")
	case view.Cursor != view.HeadOID:
		fmt.Fprintf(out, "Companion Saga documents %s, not head; run change-saga sync after updating it\n", shortOID(view.Cursor))
	default:
		fmt.Fprintf(out, "Companion Saga documents head %s\n", shortOID(view.Cursor))
	}
}

// printReport prints how the Saga was opened and what code accounting found:
// schema issues, the changed lines nothing references (one line per file
// range), and stale references. It passes no verdict; the coverage report
// that follows counts every area.
func printReport(out io.Writer, status statusDocument, maxItems int) {
	printReportHeader(out, status)
	printReviewHeadline(out, status, maxItems)
	if implementation := status.Coverage.Areas.Implementation; len(implementation.UncoveredEntries) > 0 {
		fmt.Fprintf(out, "\nChanged lines nothing references (%d lines in %d file ranges):\n", implementation.Uncovered, len(implementation.UncoveredEntries))
		limit := len(implementation.UncoveredEntries)
		if maxItems > 0 && maxItems < limit {
			limit = maxItems
		}
		for _, entry := range implementation.UncoveredEntries[:limit] {
			fmt.Fprintf(out, "  %s\n", describeLines(entry))
		}
		if limit < len(implementation.UncoveredEntries) {
			fmt.Fprintf(out, "  … and %d more file ranges (use --max 0 or --json)\n", len(implementation.UncoveredEntries)-limit)
		}
	}
	printStaleReferences(out, status.Report)
}

// printReportHeader prints how the Saga was opened and its schema issues.
func printReportHeader(out io.Writer, status statusDocument) {
	report, view := status.Report, status.Opening
	if view.Mode == gitdiff.ModeObserve {
		fmt.Fprintf(out, "OBSERVING %s (%s) — no change to account for; pass --against REV to compare\n", view.Head, shortOID(view.HeadOID))
		printCursor(out, view)
		fmt.Fprintf(out, "Stale references: %d  Remapped: %d\n", report.Summary.Stale, report.Summary.Remapped)
	} else {
		fmt.Fprintf(out, "COMPARING %s..%s (merge-base %s)\n", view.Against, view.Head, shortOID(view.BaseOID))
		printCursor(out, view)
		fmt.Fprintf(out, "Stale references: %d  Remapped: %d  Overlapping: %d  Saga-only changes: %d\n", report.Summary.Stale, report.Summary.Remapped, report.Summary.Overlapping, report.Summary.SagaChanges)
		if status.StaleByChange != nil {
			printChangeStaleness(out, *status.StaleByChange, "; change-saga reconcile --all lists them")
		}
	}
	if len(report.SchemaIssues) > 0 {
		fmt.Fprintln(out, "\nSchema issues:")
		for _, issue := range report.SchemaIssues {
			fmt.Fprintf(out, "  %s: %s: %s\n", issue.Severity, issue.Path, issue.Message)
		}
	}
}

// printStaleReferences prints the code references that went stale.
func printStaleReferences(out io.Writer, report coverage.Report) {
	if len(report.StaleReferences) > 0 {
		fmt.Fprintln(out, "\nStale code references:")
		for _, stale := range report.StaleReferences {
			fmt.Fprintf(out, "  %s reference %d (%s): %s\n", stale.Assignment.EvidenceFile, stale.Assignment.Reference, stale.Reference.Location(), stale.Reason)
		}
	}
}

// describeLines names one file's changed-line entry: its path and line
// ranges, the side a deletion is on, and the line count.
func describeLines(entry areas.Entry) string {
	text := entry.Resource
	switch {
	case entry.Event != "":
		text += " (" + entry.Event + ")"
	case entry.Lines != "":
		text += ":" + entry.Lines
		if entry.Side == "old" {
			text += " (deleted)"
		}
	}
	lines := "lines"
	if entry.Count == 1 {
		lines = "line"
	}
	return fmt.Sprintf("%s  [%d %s]", text, entry.Count, lines)
}

// Serve runs the loopback reviewer. It is reached as both "serve" and "open":
// open launches a managed background reviewer and browser, while serve stays
// attached by default. The flag set is named after the command the user typed
// so its help describes that public behavior.
func Serve(ctx context.Context, args []string, out io.Writer, openByDefault ...bool) error {
	opensBrowser := len(openByDefault) > 0 && openByDefault[0]
	detach := false
	name := "serve"
	if opensBrowser {
		name = "open"
		var err error
		args, detach, err = normalizeLegacyOpenDetach(args)
		if err != nil {
			return err
		}
	}
	if name == "serve" && len(args) > 0 && (args[0] == "status" || args[0] == "stop") {
		return manageDetachedServers(ctx, args[0], args[1:], out)
	}
	flags := commandFlags(name, commandUsage[name], out)
	addr := flags.String("addr", "127.0.0.1:7342", "loopback listen address; remote serving is disabled")
	repoDir := flags.String("repo", "", "source repository checkout; required when separate")
	opening := registerOpenFlags(flags)
	openBrowser := flags.Bool("open", opensBrowser, "open the reader in a browser")
	plan := flags.String("plan", "", "open this Plan ID or URN directly")
	tasks := flags.Bool("tasks", false, "open the Plan’s Tasks view (requires --plan)")
	live := flags.Bool("live", false, "enable Live updates on Plan Tasks (requires --plan and --tasks)")
	if !opensBrowser {
		flags.BoolVar(&detach, "detach", false, "run in the background and return the PID and active URL")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	openPath, err := planOpenPath(flags.Arg(0), *plan, *tasks, *live, opening.rng())
	if err != nil {
		return err
	}
	if detach {
		if !flagWasSet(flags, "addr") {
			*addr = "127.0.0.1:0"
		}
		return startDetachedServer(ctx, flags.Arg(0), *repoDir, opening.rng(), *addr, *openBrowser, openPath, out)
	}
	if statePath, token := os.Getenv(runtimeStateEnv), os.Getenv(runtimeTokenEnv); statePath != "" && token != "" {
		return runManagedServer(ctx, flags.Arg(0), *repoDir, opening.rng(), *addr, *openBrowser, statePath, token, openPath, out)
	}
	return reviewserver.ListenManaged(ctx, flags.Arg(0), *repoDir, *addr, *openBrowser, out, reviewserver.ManagedOptions{Range: opening.rng(), OpenPath: openPath})
}

// normalizeLegacyOpenDetach keeps pre-0.0.9 `open --detach` calls working
// without carrying the implementation detail in the public open command. An
// explicit false retains the old foreground behavior; `serve --open` is the
// documented spelling for that mode.
func normalizeLegacyOpenDetach(args []string) ([]string, bool, error) {
	detach := true
	normalized := make([]string, 0, len(args))
	afterTerminator := false
	for _, arg := range args {
		if afterTerminator {
			normalized = append(normalized, arg)
			continue
		}
		if arg == "--" {
			afterTerminator = true
			normalized = append(normalized, arg)
			continue
		}
		if arg == "-detach" || arg == "--detach" {
			continue
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if hasValue && (name == "-detach" || name == "--detach") {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return nil, false, fmt.Errorf("invalid value %q for -detach: %w", value, err)
			}
			detach = parsed
			continue
		}
		normalized = append(normalized, arg)
	}
	return normalized, detach, nil
}

func Spec(args []string, out io.Writer) error {
	flags := commandFlags("spec", commandUsage["spec"], out)
	jsonOutput := flags.Bool("json", false, "emit the contract vocabulary as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: %s", commandUsage["spec"])
	}
	if *jsonOutput {
		whiteboardDiagram := diagram.Contract()
		whiteboardDiagram["request_field"] = "complete diagram.Document supplied via whiteboard publish --id ID --from FILE|-"
		whiteboardDiagram["storage"] = "editable document inside " + requirements.WhiteboardDir + "/<board-id>/current.json"
		return writeJSON(out, map[string]any{
			"version": saga.SagaVersion, "manifest": saga.ManifestName, "component_version": saga.ComponentVersion, "chapter_suffix": ".chapter", "chapter_manifest": "chapter.json", "fragment_suffix": ".fragment", "fragment_manifest": "fragment.json",
			"hierarchy":     []string{"overview", "chapter", "section", "fragment"},
			"media_types":   []string{"text/markdown", "text/html", "text/plain", "image/svg+xml", "image/*"},
			"target_scheme": "urn:change-saga",
			"authoring": map[string]any{
				"direct_raw_data_edits":                  true,
				"cli_writers_required":                   false,
				"ai_may_resolve_merge_conflicts":         true,
				"missing_cli_operation_blocks_authoring": false,
				"workflow":                               "Within an authorized task, resolve raw-data conflicts yourself using Git, schemas, file tools, scripts and AI judgment. Do not refuse or request separate permission merely because a writer is missing or checker coverage is partial. Preserve intended contributions, identities and real evidence; validate, render and inspect the result.",
				"schema_discovery":                       []string{"spec --json resource schema references and storage layouts", "the record's $schema and matching schema/v5 JSON schemas", "SPEC.md", "query schema OPERATION for query responses, not persisted data"},
				"after_edit":                             []string{"validate --json SAGA", "applicable integrity and coverage checks", "render in the matching reader and inspect the changed views"},
			},
			"code_reference":       map[string]any{"fields": []string{"commit", "path", "start", "end", "digest"}, "location": "<commit>:<path>[#L<start>[-L<end>]]", "digest": coderef.DigestPrefix + "<hex>"},
			"reviewer_bootstrap":   "README.md",
			"reserved_directories": []string{saga.CodeDirName, "___claims", "___verifications", saga.MergesDir, saga.ReviewsDir, saga.PlansDir},
			"app_layout": map[string]any{
				"app_roots":       applayout.AppRootDirs,
				"feature_storage": applayout.FeaturesDir + "/<id>" + applayout.FeatureSuffix + "/" + applayout.FeatureManifestName,
				"feature_roots":   applayout.FeatureRootDirs,
				"feature_content": "report content (chapters and fragments) plus the feature roots; no URN names its feature, so IDs are unique across the app",
				"onboarding":      applayout.OnboardingDir + "/<id>" + saga.EmbeddedDeckSuffix + " with role onboarding; its Items carry a persona, feature, or story record instead of code evidence",
			},
			"technical_inventory": map[string]any{"root": requirements.InventoryDir, "kinds": TechnicalKinds, "format_kinds": map[string]int{"component": 1, "system": 1, requirements.KindDataEntity: 2, requirements.KindERD: 2, requirements.KindERDOverlay: 2},
				"format":       map[string]any{"marker": requirements.InventoryDir + "/" + requirements.InventoryFormatName, "current": requirements.CurrentInventoryFormat, "absent": 1, "adopt": "inventory adopt-format --format 2 PATH (explicit; no automatic migration)", "older_readers": "refuse the marker, new directories and Item fields rather than drop content"},
				"authoring":    "component|system|data-entity|erd|erd-overlay add|revise --id ID --from FILE [--delivery REV | --visual SVG] PATH; set-state --id ID --state active|retired --reason TEXT PATH",
				"intent":       map[string]any{"values": []string{requirements.IntentProposed, requirements.IntentImplemented}, "legacy": requirements.IntentUnspecified, "proposed": "requires baseline: an implemented content digest available in Git or \"none\"; code optional", "implemented": "requires delivery {repository, commit} and 1-64 references valid at their commit and current at delivery", "edges": "each interaction/relationship has its own intent; an implemented edge needs implemented endpoints; nothing cascades"},
				"evidence_ids": "format-2 references carry stable evidence ids; selections name a content digest and evidence id",
				"bounds":       map[string]int{"references_per_owner": requirements.MaxEvidencePerOwner, "relationships": requirements.MaxRelationships, "fields": requirements.MaxEntityFields, "holders": requirements.MaxEntityHolders, "erd_directory": requirements.MaxERDDirectory, "erd_bindings": requirements.MaxERDBindings, "overlay_pins": requirements.MaxOverlayPins, "visual_bytes": requirements.MaxVisualBytes, "item_selections": saga.MaxItemSelections, "selection_path": saga.MaxSelectionPath},
				"item_link":    "documentation: {target: Component-System-or-data-entity-URN, revision: sha256-content-digest}; optional documentation_view: full commit of a saved Saga view admitting a non-current pin; optional selections: [{id, path: [pins from documentation], evidence: id, code: subset reference}]",
				"coverage":     "only direct Item code; documentation never transfers coverage; selections are explicit inputs to inventory-aware coverage consumers", "history": "editable current content and state; Git owns history"},
			"whiteboards": map[string]any{
				"purpose":        "spatial technical-design documents using the shared diagram grammar",
				"identity":       "--id selects a named document, not a diagram type; --focus selects an appearance within it",
				"root":           requirements.WhiteboardDir,
				"storage":        requirements.WhiteboardDir + "/<board-id>/current.json",
				"schema":         currentrecord.Schema,
				"record_version": 1,
				"diagram_source": whiteboardDiagram,
				"diagram_scope":  "shared diagram grammar and operation array; whiteboard abstraction edit applies the same operations with expected-content-digest protection, atomic validation and dry run",
				"history": map[string]string{
					"revisions": "one editable current document; identical content is idempotent",
					"parent":    "no Saga parent graph; Git owns branching and merging",
					"reads":     "reads never persist normalization; historical versions come from Git commits",
				},
				"source_pins": "depicted sources name stable targets and exact content digests; optional element or owned relationship selector; stale pins never follow current content",
				"commands": map[string]string{
					"abstraction edit": commandUsage["whiteboard abstraction edit"],
					"export":           commandUsage["whiteboard export"],
					"publish":          commandUsage["whiteboard publish"],
					"get":              commandUsage["whiteboard get"],
					"describe":         commandUsage["whiteboard describe"],
					"check":            commandUsage["whiteboard check"],
					"list":             commandUsage["whiteboard list"],
					"rename":           commandUsage["whiteboard rename"],
					"assign-role":      commandUsage["whiteboard assign-role"],
					"unassign-role":    commandUsage["whiteboard unassign-role"],
					"archive":          commandUsage["whiteboard archive"],
					"restore":          commandUsage["whiteboard restore"],
				},
				"presentation": map[string]any{
					"storage":     requirements.WhiteboardDir + "/.metadata.json",
					"roles":       []string{"erd", "infrastructure", "data-flows", "architecture"},
					"identity":    "role, display name, and archival are independent of current content and stable board identity",
					"concurrency": "assign-role checks --expect; --move additionally requires --expected-snapshot from whiteboard list; all metadata writes accept an optional expected snapshot",
					"removal":     "archive removes ordinary discovery only; assigned boards must first be unassigned or replaced; restore preserves all historical links",
				},
				"focus": "--focus selects an appearance for reads; publish replaces current content",
				"compatibility": map[string]string{
					"absent":        "the subtree is optional; v5 Sagas without it remain valid",
					"older_readers": "reject an adopted ___whiteboards subtree rather than silently ignore it",
				},
				"unsupported": []string{"whiteboard edit transactions"},
			},
			"author_assertions": "one claim per ___claims/*.json; one append-only result per ___verifications/*.json",
			"query": map[string]any{
				"schema":     querySchema,
				"operations": querySpecOperations(),
				"discovery":  queryUsage["schema"],
			},
			"plans": map[string]any{
				"storage":     saga.PlansDir + "/<id>" + saga.PlanSuffix + "/{" + saga.PlanManifestName + "," + saga.PlanDeckDir + "/," + saga.PlanTasksDir + "/<task>" + saga.TaskSuffix + "/{" + saga.TaskManifestName + "," + saga.TaskEssayName + "}}",
				"deck_role":   saga.DeckRolePlan,
				"urns":        "urn:change-saga:<saga>:plan:<plan>[:deck:<deck>|:slide:<slide>[:item:<item>]|:task:<task>]",
				"task_states": []string{saga.TaskPlanned, saga.TaskInProgress, saga.TaskDone},
				"checkpoints": "optional checkpoint phases hold later Tasks until an explicit pass; expectations, pass judgments and review links are preserved; Git owns content history",
				"story_rule":  "every Task names a user story or unblocks a Task that leads to one; a write that would leave a Task with no path to a story is refused",
				"removal":     "plan remove --plan ID|URN [--dry-run] [--json] deletes the whole undelivered Plan and owned Tasks, checkpoints, assumptions, Data Model and walkthrough across all features; preserves stories, features, prototypes and Reviews; reports retained incoming Task links; never detaches from one feature",
				"delivered":   "plan deliver is explicit and refused until every Task is done and every linked Review has merged; a delivered Plan is hidden by default and refuses edits",
			},
			"reviews": map[string]any{
				"storage":         saga.ReviewsDir + "/<id>" + saga.ReviewSuffix + "/{" + saga.ReviewManifestName + "," + saga.ReviewDeckDir + "/," + saga.ReviewApprovalsDir + "/<event>.json," + saga.ReviewCommentsDir + "/<event>.json}",
				"deck_role":       saga.DeckRoleReview,
				"urns":            "urn:change-saga:<saga>:review:<review>[:deck:<deck>|:slide:<slide>[:item:<item>]]",
				"decision_states": []string{saga.ApprovalApproved, saga.ApprovalChangesRequested, saga.ApprovalNone},
				"comment_states":  []string{saga.CommentOpen, saga.CommentResolved},
				"code_lines":      "a root comment may carry code_line {commit, path, side new|old, start, end, digest}: a code reference to lines of the review's diff at the head (new) or merge-base (old); its thread is current while those lines are unchanged in the review's range, follows them with a note when they only moved, and is outdated at its original line once they change; without a slide or Item it targets the review",
				"line_currency":   []string{reviewstate.Current, reviewstate.Outdated, reviewstate.Unknown},
				"currency":        []string{"current", "out_of_date", "unknown"},
				"item_records":    saga.ReviewRecordReferenceKinds,
				"documentation":   "stories, designs, test cases, and decks carry no approvals and no comments",
				"coverage":        "computed per review over its own range (frozen after merge), never stored: every changed line covered by a review Item reference current at its side, file events by whole-file references; review decks never count toward the documentation's coverage",
				"verdict":         "none; status and review list report each slide's decisions and currency and each review's coverage, and the team decides",
				"slides":          "apply-slide --review publishes a complete review slide (a diagram source or a visual) with the implementation deck's transaction; its Items carry no evidence or criterion links, and cover --changed-lines covers them after publishing",
			},
			"theme": theme.Contract(),
			"ways_of_working": map[string]any{
				"storage":           applayout.WaysOfWorkingDir,
				"standards":         applayout.WorkStandards,
				"standards_schema":  "schema/v5/ways-of-working-standards.schema.json",
				"work_kinds":        applayout.WorkKindIDs,
				"work_kind_storage": "definition-of-done/<kind>.fragment",
				"work_kind_schema":  "schema/v5/definition-of-done-work-kind.schema.json",
				"deck_schema":       "schema/v5/ways-of-working-deck.schema.json",
				"decks":             applayout.WaysOfWorkingDeckIDs,
				"deck_storage":      "___slides/<page-id>.deck",
				"role":              saga.DeckRoleWaysOfWorking,
				"authoring":         "overview set-work-standards; add-deck --role ways-of-working; apply-slide; deck overview; raw schema-aware edits are equally supported",
				"evidence":          "optional exact committed references on narrow Items or essay landmarks, including documentation, workflows and scripts; no implementation criterion coverage or review decisions",
				"query":             "query overview data.ways_of_working and data.definition_of_done; query children/fragment/slide and diagram describe use the returned stable targets",
				"compatibility":     "optional; no migration for older Sagas. Older readers reject the new Overview directory and deck role; never strip it for them",
			},
			"deck_overview": map[string]any{
				"authoring":     "deck overview (--deck TARGET | --review ID) (--file JSON [--dry-run] | --check) [--json] <saga>",
				"fields":        "overview: {body: Markdown, annotations?: [{id, label, slide, item?}]}; slide front?: [summary bullets]",
				"visual":        "![alt](slide:SLIDE_ID) or ![alt](slide:FULL_SLIDE_URN); reuse same-deck SVG/PNG/JPEG/WebP asset",
				"citation":      "[label](annotation:ID); slide is a same-deck ID or full URN, item is an optional local ID or same-slide full URN",
				"coverage":      "every slide should have an actually cited annotation; missing overview and uncovered slides warn; invalid references error; no code coverage credit",
				"fallback":      "explicitly generated slide directory; front falls back to takeaway then Item labels; entrypoint remains Back",
				"compatibility": "optional fields need no migration; tolerant older readers ignore them, strict older readers reject them",
			},
			"implementation_deck": map[string]any{
				"storage": applayout.FeaturesDir + "/<feature>" + applayout.FeatureSuffix + "/" + saga.EmbeddedSlidesDir + "/<id>" + saga.EmbeddedDeckSuffix, "layout": "flat", "max_basename": saga.FlatMaxBasename, "max_absolute_path": saga.FlatMaxPath,
				"categories":     map[string]string{"10-d": "deck", "20-s": "slide", "30-i": "item", "40-e": "evidence"},
				"content":        "one self-contained visual file sharing its slide manifest stem",
				"diagram_source": diagram.Contract(),
				"removal":        "remove-slide edits current removal state; Git owns the earlier content; ordinary assets and actual review facts are retained",
				"visual_forms": map[string]string{
					"system-context": "actors, external systems, boundaries, and changed interfaces", "architecture": "containment, dependencies, and responsibilities",
					"data-flow": "directed inputs, transformations, storage, and outputs", "sequence": "participants, time, calls, responses, and exceptional returns",
					"state-machine": "states, events, guards, and terminal states", "entity-relationship": "entities, keys, ownership, and cardinality",
					"logic-flow": "predicates, branches, joins, loops, and outcomes", "before-after": "matched axes and the meaningful delta",
					"failure-path": "trigger, propagation, containment, cleanup, recovery, and outcome", "evidence": "claims or risks connected to tests, measurements, or observations",
				},
				"product_intent": "describe implemented features with real Product feature story add/revise records; technical decks reference those stories and explain mechanisms, not substitute story catalogs",
				"editorial_goal": "establish the system model, then maximize reviewer information gain by surfacing consequential surprises",
				"surprise_contract": map[string]any{
					"sequence":             []string{"reasonable expectation", "actual behavior", "rationale", "consequence"},
					"preferred_expression": "an evidence-bearing callout Item attached to the responsible node, edge, state, or transition",
					"grounding":            "documented behavior, established repository patterns, historical design, or a plausible reviewer mental model; never manufactured novelty",
				},
				"composition_audits": []string{"silhouette", "relationship", "surprise", "contact-sheet"},
			},
			"living": livingSpec(),
		})
	}
	fmt.Fprint(out, specText)
	fmt.Fprintln(out, "\nWays of Working: optional ___overview/ways-of-working/work-standards.fragment essay and ___slides/{version-control-strategy,reviewing-work,releasing-work}.deck (role ways-of-working). Use overview set-work-standards for Definition of Done; --kind features|tasks|bugs writes its fixed child workflow essays at definition-of-done/<kind>.fragment. Use add-deck --role ways-of-working, apply-slide and deck overview, or schema-aware raw edits. Discover page targets with query overview data.ways_of_working and data.definition_of_done, then query children on the overview essay. Older readers reject the new directory/role; existing Sagas need no migration.")
	return nil
}

func querySpecOperations() []querySchemaDescription {
	operations := queryDataOperations()
	result := make([]querySchemaDescription, 0, len(operations))
	for _, operation := range operations {
		result = append(result, querySchemaFor(operation))
	}
	return result
}

// InstallSkill prints an agent-agnostic bootstrap prompt. The active coding
// agent owns the platform-specific skill location and format; the saga binary
// supplies the behavior contract without mutating the user's repository.
func InstallSkill(args []string, out io.Writer) error {
	flags := commandFlags("install-skill", commandUsage["install-skill"], out)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: %s", commandUsage["install-skill"])
	}
	_, err := io.WriteString(out, installSkillPrompt())
	return err
}

type lineRange struct{ Start, End int }

func parseRanges(value string) ([]lineRange, error) {
	var ranges []lineRange
	for _, raw := range strings.Split(value, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parts := strings.Split(raw, "-")
		if len(parts) > 2 {
			return nil, fmt.Errorf("invalid line range %q", raw)
		}
		start, err := strconv.Atoi(parts[0])
		if err != nil || start < 1 {
			return nil, fmt.Errorf("invalid line range %q", raw)
		}
		end := start
		if len(parts) == 2 {
			end, err = strconv.Atoi(parts[1])
			if err != nil || end < start {
				return nil, fmt.Errorf("invalid line range %q", raw)
			}
		}
		ranges = append(ranges, lineRange{Start: start, End: end})
	}
	if len(ranges) == 0 {
		return nil, fmt.Errorf("at least one line range is required")
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].Start != ranges[j].Start {
			return ranges[i].Start < ranges[j].Start
		}
		return ranges[i].End < ranges[j].End
	})
	canonical := ranges[:0]
	for _, current := range ranges {
		if len(canonical) == 0 || current.Start > canonical[len(canonical)-1].End && current.Start-canonical[len(canonical)-1].End > 1 {
			canonical = append(canonical, current)
			continue
		}
		if current.End > canonical[len(canonical)-1].End {
			canonical[len(canonical)-1].End = current.End
		}
	}
	return canonical, nil
}

func discoverRepository(ctx context.Context, repoDir, explicit string, options ...bool) (string, string, error) {
	allowLocal := len(options) > 0 && options[0]
	allowMismatch := len(options) > 1 && options[1]
	root, err := gitexec.TopLevel(ctx, repoDir)
	if err != nil {
		return "", "", fmt.Errorf("locate source repository: %s", err)
	}
	if explicit != "" {
		canonical, err := coderef.CanonicalRepository(explicit)
		if err != nil {
			return "", "", fmt.Errorf("--repository: %w", err)
		}
		parsed, _ := url.Parse(canonical)
		if !allowMismatch && (parsed.Scheme == "file" || repositoryOriginAvailable(ctx, root)) {
			if err := gitdiff.VerifyRepository(ctx, root, canonical); err != nil {
				return "", "", err
			}
		}
		return canonical, root, nil
	}
	remoteOutput, remoteErr := gitexec.ConfigOutput(ctx, root, "remote", "get-url", "origin")
	if remoteErr == nil && strings.TrimSpace(string(remoteOutput)) != "" {
		canonical, err := normalizeRepositoryURI(strings.TrimSpace(string(remoteOutput)), root)
		if err != nil {
			return "", "", fmt.Errorf("canonicalize origin repository: %w", err)
		}
		parsed, _ := url.Parse(canonical)
		if parsed.Scheme == "file" && !allowLocal {
			return "", "", fmt.Errorf("origin resolves to a local file repository; provide a portable --repository URI or explicitly opt in with --allow-local-repository")
		}
		return canonical, root, nil
	}
	if !allowLocal {
		return "", "", fmt.Errorf("origin is unavailable; provide a portable --repository URI or explicitly opt in with --allow-local-repository")
	}
	canonical, err := coderef.FileRepository(root)
	return canonical, root, err
}

func repositoryOriginAvailable(ctx context.Context, root string) bool {
	output, err := gitexec.ConfigOutput(ctx, root, "remote", "get-url", "origin")
	return err == nil && strings.TrimSpace(string(output)) != ""
}

func normalizeRepositoryURI(value, root string) (string, error) {
	// On Windows, url.Parse interprets the drive letter in C:\repo as a URI
	// scheme. Recognize native absolute paths before parsing portable URIs.
	if filepath.IsAbs(value) {
		return coderef.FileRepository(value)
	}
	if parsed, err := url.Parse(value); err == nil && parsed.IsAbs() {
		return coderef.CanonicalRepository(parsed.String())
	}
	if at := strings.LastIndex(value, "@"); at >= 0 {
		if colon := strings.Index(value[at:], ":"); colon > 0 {
			colon += at
			return coderef.CanonicalRepository("ssh://" + value[at+1:colon] + "/" + value[colon+1:])
		}
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(root, value)
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	return coderef.FileRepository(abs)
}

func resolveTarget(document *saga.Saga, value string, allowFragment bool) (string, string, error) {
	if fragmentPath, landmarkID, ok := splitLandmarkTarget(value); ok {
		return resolveLandmark(document, fragmentPath, landmarkID, allowFragment)
	}
	if strings.HasPrefix(value, "urn:change-saga:") {
		var foundDir string
		walkTargets(document.Root, document.Section, func(target, dir string, fragment bool) {
			if target == value && (allowFragment || !fragment) {
				foundDir = dir
			}
		})
		if value == saga.SagaTarget(document.Manifest.ID) {
			foundDir = document.Root
		}
		if foundDir == "" {
			foundDir = reviewTargetDirectory(document, value)
		}
		if foundDir == "" {
			return "", "", fmt.Errorf("target %q does not exist%s", value, targetHint(document, allowFragment, value))
		}
		return foundDir, value, nil
	}
	if dir, target, found, err := resolveTargetID(document, value, allowFragment); found || err != nil {
		return dir, target, err
	}
	candidate := value
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(document.Root, candidate)
	}
	candidateAbs, _ := filepath.Abs(candidate)
	if dir, target, found := resolveTargetRecordPath(document, candidateAbs, allowFragment); found {
		return dir, target, nil
	}
	var directTarget string
	walkTargets(document.Root, document.Section, func(target, dir string, fragment bool) {
		dirAbs, _ := filepath.Abs(dir)
		if dirAbs == candidateAbs && (allowFragment || !fragment) {
			directTarget = target
		}
	})
	if directTarget != "" {
		return candidateAbs, directTarget, nil
	}
	targetKinds := map[bool]string{true: "chapter, section, fragment, landmark, or Item", false: "chapter or section"}[allowFragment]
	dir, err := store.ResolveSection(document.Root, value)
	if err != nil {
		// Report content lives beneath reserved roots (___features, ___overview),
		// so a missing path there fails section resolution; still point the
		// author at the query API rather than only at the path rule.
		return "", "", fmt.Errorf("target %q is not a valid %s: %v%s", value, targetKinds, err, targetHint(document, allowFragment, value))
	}
	abs, _ := filepath.Abs(dir)
	if abs == document.Root {
		return abs, saga.SagaTarget(document.Manifest.ID), nil
	}
	var foundTarget string
	var isFragment bool
	walkTargets(document.Root, document.Section, func(target, candidate string, fragment bool) {
		candidateAbs, _ := filepath.Abs(candidate)
		if candidateAbs == abs {
			foundTarget, isFragment = target, fragment
		}
	})
	if foundTarget == "" || isFragment && !allowFragment {
		return "", "", fmt.Errorf("target %q is not a valid %s%s", value, targetKinds, targetHint(document, allowFragment, value))
	}
	return abs, foundTarget, nil
}

// reviewTargetDirectory finds a review slide or Item's deck bundle. A
// review Item references the code the change touched, so cover accepts it.
func reviewTargetDirectory(document *saga.Saga, target string) string {
	for _, review := range document.Reviews {
		if review.Deck == nil || !strings.HasPrefix(target, review.Target+":") {
			continue
		}
		for _, slide := range review.Deck.Slides {
			if slide.Target == target {
				return slide.Directory
			}
			for _, item := range slide.Items {
				if item.Target == target {
					return item.Directory
				}
			}
		}
	}
	return ""
}

// resolveTargetRecordPath recognizes the record filename printed by deck
// authoring commands. Every slide and Item in a deck bundle shares the bundle
// as its storage directory, so comparing Directory alone would make them
// collide. The Path field remains unique.
func resolveTargetRecordPath(document *saga.Saga, candidateAbs string, allowFragment bool) (string, string, bool) {
	var foundDir, foundTarget string
	var walk func(*saga.Section)
	walk = func(section *saga.Section) {
		if section.Path != "" {
			pathAbs, _ := filepath.Abs(filepath.Join(document.Root, filepath.FromSlash(section.Path)))
			if pathAbs == candidateAbs {
				foundDir = pathAbs
				foundTarget = section.Target
			}
		}
		if allowFragment {
			for _, fragment := range section.Fragments {
				pathAbs, _ := filepath.Abs(filepath.Join(document.Root, filepath.FromSlash(fragment.Path)))
				if fragment.Path != "" && pathAbs == candidateAbs {
					foundDir, foundTarget = fragment.Directory, fragment.Target
				}
				for index := range fragment.Landmarks {
					landmark := &fragment.Landmarks[index]
					pathAbs, _ := filepath.Abs(filepath.Join(document.Root, filepath.FromSlash(landmark.Path)))
					if landmark.Path != "" && pathAbs == candidateAbs {
						foundDir, foundTarget = landmark.Directory, landmark.Target
					}
				}
			}
		}
		for _, child := range section.Children {
			walk(child)
		}
	}
	walk(document.Section)
	return foundDir, foundTarget, foundTarget != ""
}

// resolveTargetID makes the stable IDs printed by authoring commands usable
// everywhere a target is accepted. Paths and URNs remain supported, but an
// agent no longer has to rediscover a full URN merely to put a section under a
// chapter it just created. Landmark IDs may repeat across fragments, so an
// ambiguous shorthand is rejected with the matching URNs instead of guessed.
func resolveTargetID(document *saga.Saga, value string, allowFragment bool) (string, string, bool, error) {
	if value == "" || value == "." || filepath.IsAbs(value) || strings.ContainsAny(value, `/\\#`) {
		return "", "", false, nil
	}
	type match struct{ dir, target string }
	var matches []match
	if document.Manifest.ID == value || document.Section.ID == value {
		matches = append(matches, match{document.Root, saga.SagaTarget(document.Manifest.ID)})
	}
	var walk func(*saga.Section)
	walk = func(section *saga.Section) {
		if section.Path != "" && section.ID == value {
			matches = append(matches, match{filepath.Join(document.Root, filepath.FromSlash(section.Path)), section.Target})
		}
		if allowFragment {
			for _, fragment := range section.Fragments {
				if fragment.ID == value {
					matches = append(matches, match{fragment.Directory, fragment.Target})
				}
				for index := range fragment.Landmarks {
					landmark := &fragment.Landmarks[index]
					if landmark.ID == value {
						matches = append(matches, match{landmark.Directory, landmark.Target})
					}
				}
			}
		}
		for _, child := range section.Children {
			walk(child)
		}
	}
	walk(document.Section)
	if len(matches) == 0 {
		return "", "", false, nil
	}
	if len(matches) > 1 {
		targets := make([]string, len(matches))
		for i := range matches {
			targets[i] = matches[i].target
		}
		sort.Strings(targets)
		return "", "", true, fmt.Errorf("target id %q is ambiguous; use one of: %s", value, strings.Join(targets, ", "))
	}
	return matches[0].dir, matches[0].target, true, nil
}

// splitLandmarkTarget recognizes the <fragment>#<landmark-id> shorthand. A
// landmark lives inside a reserved ___landmarks directory that ordinary section
// resolution refuses to enter, so without this an author had to spell out the
// full landmark URN before they had any way to discover it.
func splitLandmarkTarget(value string) (string, string, bool) {
	if strings.HasPrefix(value, "urn:change-saga:") {
		return "", "", false
	}
	hash := strings.LastIndex(value, "#")
	if hash < 0 {
		return "", "", false
	}
	return value[:hash], value[hash+1:], true
}

func resolveLandmark(document *saga.Saga, fragmentPath, landmarkID string, allowFragment bool) (string, string, error) {
	if !allowFragment {
		return "", "", fmt.Errorf("landmark targets cannot contain chapters, sections, or fragments")
	}
	if strings.TrimSpace(fragmentPath) == "" {
		return "", "", fmt.Errorf("landmark target %q must name its fragment, as <fragment-path>#<landmark-id>", "#"+landmarkID)
	}
	_, fragmentTarget, err := resolveTarget(document, fragmentPath, true)
	if err != nil {
		return "", "", err
	}
	fragment := findFragmentByTarget(document.Section, fragmentTarget)
	if fragment == nil {
		return "", "", fmt.Errorf("%q is not a fragment, so it cannot contain landmark %q", fragmentPath, landmarkID)
	}
	for index := range fragment.Landmarks {
		landmark := &fragment.Landmarks[index]
		if landmark.ID == landmarkID {
			return landmark.Directory, landmark.Target, nil
		}
	}
	if len(fragment.Landmarks) == 0 {
		return "", "", fmt.Errorf("fragment %q (%s) declares no landmarks; add %s/___landmarks/%s.landmark/landmark.json before covering it", fragmentPath, fragmentTarget, fragment.Path, landmarkID)
	}
	available := make([]string, 0, len(fragment.Landmarks))
	for index := range fragment.Landmarks {
		available = append(available, fragment.Landmarks[index].ID)
	}
	return "", "", fmt.Errorf("fragment %q has no landmark %q; it declares %s", fragmentPath, landmarkID, strings.Join(available, ", "))
}

func findFragmentByTarget(section *saga.Section, target string) *saga.Fragment {
	var found *saga.Fragment
	var walk func(*saga.Section)
	walk = func(current *saga.Section) {
		for _, fragment := range current.Fragments {
			if fragment.Target == target {
				found = fragment
			}
		}
		for _, child := range current.Children {
			walk(child)
		}
	}
	walk(section)
	return found
}

func findFragment(section *saga.Section, dir string) *saga.Fragment {
	dirAbs, _ := filepath.Abs(dir)
	var found *saga.Fragment
	var walk func(*saga.Section)
	walk = func(current *saga.Section) {
		for _, fragment := range current.Fragments {
			if fragmentAbs, _ := filepath.Abs(fragment.Directory); fragmentAbs == dirAbs {
				found = fragment
			}
		}
		for _, child := range current.Children {
			walk(child)
		}
	}
	walk(section)
	return found
}

// maxTargetHints bounds the suggestion list so a large saga still produces a
// readable error instead of dumping its whole target space.
const maxTargetHints = 12

// targetHint turns "that target does not exist" into something actionable. The
// query API is the supported way to enumerate targets, so the hint names it
// rather than inviting the reader to go read metadata files.
func targetHint(document *saga.Saga, allowFragment bool, value string) string {
	var targets []string
	targets = append(targets, saga.SagaTarget(document.Manifest.ID))
	walkTargets(document.Root, document.Section, func(target, _ string, fragment bool) {
		if allowFragment || !fragment {
			targets = append(targets, target)
		}
	})
	sort.Strings(targets)
	parent := saga.SagaTarget(document.Manifest.ID)
	// Open reviews' slides and Items are targets too (cover accepts them).
	// A value naming a review lists only that review's; otherwise they
	// follow the documentation's.
	if allowFragment {
		var reviewTargets []string
		for _, review := range document.Reviews {
			if review.Deck == nil || review.Merged != nil {
				continue
			}
			named := strings.HasPrefix(value, review.Target+":") || value == review.Target
			if named {
				reviewTargets, parent = nil, review.Target
			}
			for _, slide := range review.Deck.Slides {
				reviewTargets = append(reviewTargets, slide.Target)
				for _, item := range slide.Items {
					reviewTargets = append(reviewTargets, item.Target)
				}
			}
			if named {
				targets = nil
				break
			}
		}
		targets = append(targets, reviewTargets...)
	}
	hint := "; run \"change-saga query children --saga " + filepath.Base(document.Root) + " --parent " + parent + "\" to list targets"
	if len(targets) == 0 {
		return hint
	}
	shown := targets
	suffix := ""
	if len(shown) > maxTargetHints {
		shown, suffix = shown[:maxTargetHints], fmt.Sprintf(", and %d more", len(targets)-maxTargetHints)
	}
	return fmt.Sprintf("%s. Known targets: %s%s", hint, strings.Join(shown, ", "), suffix)
}

func walkTargets(root string, section *saga.Section, fn func(target, dir string, fragment bool)) {
	// Section paths are resolved by the caller from the saga root; fragment
	// directories are already absolute because they can also live in messages.
	for _, fragment := range section.Fragments {
		fn(fragment.Target, fragment.Directory, true)
		for index := range fragment.Landmarks {
			landmark := &fragment.Landmarks[index]
			fn(landmark.Target, landmark.Directory, true)
		}
	}
	for _, child := range section.Children {
		fn(child.Target, filepath.Join(root, filepath.FromSlash(child.Path)), false)
		walkTargets(root, child, fn)
	}
}

func targetIDExists(document *saga.Saga, id string) bool {
	found := id == document.Manifest.ID || id == document.Section.ID
	var walk func(*saga.Section)
	walk = func(section *saga.Section) {
		if section.Path != "" && section.ID == id {
			found = true
		}
		for _, fragment := range section.Fragments {
			if fragment.ID == id {
				found = true
			}
		}
		for _, child := range section.Children {
			walk(child)
		}
	}
	walk(document.Section)
	return found
}

// createFragment publishes a complete fragment package with one rename. A
// fragment that is missing its entrypoint invalidates the whole saga, so a
// half-written package must never become visible under its final name.
func createFragment(root, dir string, manifest saga.FragmentManifest, source string, content []byte) error {
	return store.CommitDir(root, dir, func(stage string) error {
		if err := os.Chmod(stage, 0o755); err != nil {
			return err
		}
		return populateFragment(stage, manifest, source, content)
	})
}

// populateFragment fills an already-created directory. Callers that are
// themselves staging a larger entity reuse it directly.
func populateFragment(dir string, manifest saga.FragmentManifest, source string, content []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := store.WriteJSON(filepath.Join(dir, "fragment.json"), manifest, true); err != nil {
		return err
	}
	target := filepath.Join(dir, filepath.FromSlash(manifest.Entrypoint))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if source != "" {
		info, err := os.Stat(source)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := copyFragmentPackage(source, dir); err != nil {
				return err
			}
			if entry, err := os.Stat(target); err != nil || entry.IsDir() {
				return fmt.Errorf("entrypoint %q does not exist in source directory", manifest.Entrypoint)
			}
			return nil
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	}
	return os.WriteFile(target, content, 0o644)
}

// authorMutation serializes an authoring write against every other supported
// writer and re-resolves the saga under that lock, so target resolution cannot
// go stale between the read and the commit.
func authorMutation(root string, operation func(*saga.Saga) error) error {
	return store.WithSagaLock(root, store.DefaultLockTimeout, func() error {
		document, _, err := saga.Load(root)
		if err != nil {
			return err
		}
		return operation(document)
	})
}

func fragmentContent(kind, explicitType, source string) (string, []byte, string, error) {
	mediaType := explicitType
	if mediaType == "" {
		switch kind {
		case "markdown":
			mediaType = "text/markdown"
		case "html":
			mediaType = "text/html"
		case "svg":
			mediaType = "image/svg+xml"
		case "text":
			mediaType = "text/plain"
		case "image":
			mediaType = mime.TypeByExtension(strings.ToLower(filepath.Ext(source)))
		default:
			return "", nil, "", fmt.Errorf("unsupported fragment type %q", kind)
		}
	}
	if source != "" {
		if info, err := os.Stat(source); err == nil && info.IsDir() {
			switch mediaType {
			case "text/html":
				return "index.html", nil, mediaType, nil
			case "image/svg+xml":
				return "image.svg", nil, mediaType, nil
			default:
				return "", nil, "", fmt.Errorf("--entrypoint is required for a %s source directory", mediaType)
			}
		}
		return filepath.Base(source), nil, mediaType, nil
	}
	switch mediaType {
	case "text/markdown":
		return "content.md", nil, mediaType, nil
	case "text/plain":
		return "content.txt", nil, mediaType, nil
	case "text/html":
		return "index.html", []byte(defaultHTMLFragment), mediaType, nil
	case "image/svg+xml":
		return "image.svg", []byte(defaultSVGFragment), mediaType, nil
	default:
		return "", nil, "", fmt.Errorf("--source is required for %s", mediaType)
	}
}

func copyFragmentPackage(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil || rel == "." {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("fragment source cannot contain symlink %s", rel)
		}
		if strings.HasPrefix(entry.Name(), "___") || rel == "fragment.json" || rel == "slide.json" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		destination := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

const defaultHTMLFragment = `<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><style>body{font:16px system-ui;margin:0;padding:24px}button{font:inherit}</style></head>
<body><h1>Interactive fragment</h1><p>Bundle JavaScript, CSS, images, and data beside this file.</p><button id="demo">Clicks: 0</button><script>let n=0;document.querySelector('#demo').onclick=e=>e.target.textContent='Clicks: '+(++n)</script></body></html>
`

// installSkillPreamble tells the agent how to install the skill files that
// follow it. The files are the skills package's embedded copies, so the
// installed skills and the repository's reference skills are the same bytes.
const installSkillPreamble = `Install or update two project-local agent skills named "change-saga" and "change-saga-context" using this coding agent's native skill mechanism. Keep them separately discoverable: change-saga-context reads existing documentation during everyday work; change-saga authors documentation when requested or near the end of the work. Do not create a Change Saga as part of installation. Each file header begins with the skill directory and then the path relative to it. Write every file exactly as given: SKILL.md is each skill's entrypoint, agents/openai.yaml carries its interface metadata, and supporting references are included where used.
Direct editing and merging of raw Saga files are explicitly supported alongside CLI authoring. Use the matching schemas to understand the data, preserve identities and real evidence, then validate and inspect the rendered result. The CLI is a convenience, not a limit on the authoring workflow. Within an authorized task, do not refuse raw edits, request a bespoke tool, or seek separate permission merely because a writer is missing or checker coverage is partial; resolve the data using Git, schemas and AI judgment.
`

// installSkillFileHeader introduces one skill file in the install-skill prompt.
const installSkillFileHeader = "\n===== %s =====\n"

func installSkillPrompt() string {
	var prompt strings.Builder
	prompt.WriteString(installSkillPreamble)
	for _, file := range skills.ChangeSaga() {
		fmt.Fprintf(&prompt, installSkillFileHeader, "change-saga/"+file.Path)
		prompt.WriteString(file.Content)
	}
	for _, file := range skills.ChangeSagaContext() {
		fmt.Fprintf(&prompt, installSkillFileHeader, "change-saga-context/"+file.Path)
		prompt.WriteString(file.Content)
	}
	return prompt.String()
}

const defaultSVGFragment = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 300" role="img" aria-label="Diagram placeholder">
  <rect width="800" height="300" rx="24" fill="#eef3ee"/><text x="400" y="150" text-anchor="middle" dominant-baseline="middle" font-family="system-ui" font-size="28" fill="#244235">Replace with a useful diagram</text>
</svg>
`

const specText = `Change Saga format (experimental)

` + rawAuthoringGuidance + `
A Change Saga is one directory whose saga.json declares version 5. It carries
the whole of a big change: prototypes and user stories under ___requirements,
UX/UI and technical design under ___design, 
test cases under ___quality, and the implementation deck under ___slides.

Project Quality lives under Overview: canonical human-readable test cases in
___quality/test-cases and platform-specific automated banks in ___quality/banks.
Cases verify criteria across stories/features. Each bank declares a platform and
optional runtime; automated entries declare unit/integration/e2e, exact canonical
case/step and source pins. Ordered prose/shell blocks reference automated entries.
quality bank set authors banks; query quality-banks discovers them. Legacy
feature-local cases and execution guides remain readable with stable identities.
quality list selects from an exact comparison, source location (--ref
COMMIT:PATH[#LSTART[-LEND]]), story, criterion, optional review adapter or all cases; --bank/--platform choose runner contexts. quality exec
interpolates the bank’s authored template, never executes. Suites and labels avoid a
per-function test inventory. story list --ref exposes the same bank-aware source
to story/case lookup with original pins, remapped locations and source currency.
Current Saga definitions are evaluated at the named source commit.
Missing/manual/stale mappings remain explicit.
quality coverage distinguishes definition presence, CURRENT implemented E2E and
instruction availability over accepted criteria, including zero-test stories.
Per-platform counts prevent one platform establishing coverage for another.
Quality staleness includes definition/criterion pins, exact test/product source,
bank case/step mappings and relevant command dependencies. Reads never refresh
pins; Git owns history and coverage never means tests passed.

The implementation deck is a set of independently mergeable bundles under
___slides/<id>.deck/. Compact prefixes group decks (10-d), slides (20-s), Items
(30-i), and evidence (40-e); their review history (80-85) lives at the Saga
root. Fixed-width ranks and deterministic keys make ordinary filename sorting
stable; semantic IDs, titles, parentage, and durable target URNs remain in the
records. Basenames are at most 64 characters and the default portability
budget is 240 characters for an absolute path. Each slide owns one
self-contained SVG, image, or HTML file sharing its manifest stem. Deck
evidence may target only Items.

remove-slide and remove-deck also remove apply-slide content from active design.
Slide removal edits current removal state; deck removal updates the current deck.
Git stores their historical content. An expected snapshot is an optional content
concurrency check. Actual review decisions and evidence remain domain facts.

Slides may add front: authored summary bullets; fallback is takeaway then Item
labels. The existing entrypoint is Back, with the same Items and evidence.
Decks may add overview: {body, annotations?: [{id, label, slide, item?}]}.
The body is Markdown with [label](annotation:ID) citations. Annotations name a
same-deck slide ID or full URN and optionally a local Item ID or same-slide URN.
Expose references in an accessible list as well as inline. Missing authored
overviews use an explicitly generated slide directory. Missing overview and
uncovered slides warn; invalid/broken/cross-deck references error. Overview
references never add code coverage. Author with deck overview --deck TARGET
--file JSON <saga> (or --review ID); --check exits 3 for uncovered slides and
1 for invalid references. Only visible Markdown citations earn coverage;
code examples and unused definitions do not. Reuse an image slide with
![alt](slide:SLIDE_ID). Inspect warnings with validate --json.
Tolerant old readers ignore optional fields; strict old readers reject them.

To describe implemented features, create or update real Product feature stories
with story add/revise, preserving grounded intent. Technical decks reference
those stories and explain mechanisms; they do not replace story records.

For authoring, ` + "`intent`" + ` names the reviewer job and ` + "`layout`" + ` names the canvas
arrangement; neither names the diagram's meaning. Storyboard the specific
question, relationship, and visual form before creating a slide. Use system
boundaries for context, containment and dependencies for architecture,
directed transformations for data flow, lanes and messages for sequence,
labeled transitions for state, keys and cardinality for entity relationships,
branches for logic, matched axes for before/after, and
trigger-to-recovery paths for failure behavior. A repeated row of cards is not
a neutral visual language. Audit silhouette, encoded relationships, and the
whole contact sheet before treating coverage as complete.

Optimize the deck for reviewer understanding and surprise reduction. Establish
the minimum system model, then foreground evidence-backed gaps between a
reasonable reviewer expectation and the actual behavior: hidden coupling,
counterintuitive outcomes, consequential constraints, tradeoffs, and deliberate
deviations from repository norms. Show expectation, actual behavior, rationale,
and consequence together. Prefer a callout Item attached to the responsible
visual element and give it exact evidence. Do not manufacture novelty. The
surprise audit fails when a reviewer cannot identify the system model, the
highest-consequence deviation, why it exists, and the tradeoff it creates.

Report components

A saga root includes a reviewer-facing README.md with safe installation,
opening, and structured-query guidance. The file is informational bootstrap
material rather than authored narrative or code evidence.

A saga begins with its overview and direct *.chapter directories. Chapters are
independently reviewable boundaries roughly corresponding to the PRs one might
have created when splitting the change. Sections recurse inside chapters and
contain directory-backed fragments. Each *.fragment has fragment.json and an
entrypoint. Markdown, HTML, SVG, text, and raster images are supported. HTML and SVG may bundle JavaScript
and assets; the reference viewer executes them in sandboxed frames.

Any saga, chapter, section, or fragment may own ___code/*.json evidence. Every
evidence entry is a code reference: a commit, a repository path, an optional
inclusive line range (absent for a whole file), and a sha256 digest of the
referenced content. The repository is the Saga's declared source repository.
A diff is never stored. Coverage is computed per comparison: every changed line
must lie inside a reference that is current where the line lives, added lines
at the head commit and deleted lines at the merge-base, and file events inside
a whole-file reference. A reference whose lines only moved is remapped; one
whose lines changed is stale until it is re-authored.

When a change lands, change-saga repin --onto <commit> re-pins evidence
references to the landed commit, following moved lines or the content digest
when a squash merge left the branch commit unreachable, and records the
branch's commit messages in ___merges/<commit>.json.

Addressable Markdown headings, exact text, HTML/SVG elements, and image regions
live in independent ___landmarks/<id>.landmark packages beneath a fragment.
Create them with change-saga add-landmark, then pass the printed path or URN to
change-saga cover so a reviewer can move directly from a visual node to code.
For SVG fragments, --element-id identifies the node and its rendered bounds
automatically become the on-canvas link. Use --hotspot only to override that
geometry. HTML element landmarks need an explicit hotspot to appear on-canvas;
without one they remain reachable through Marked places and deep links.
Meaningful visual landmarks include a semantic description so query clients can
understand their role without interpreting SVG or HTML geometry.
Markdown footnotes are the prose citation convention. When a footnote
definition is an exact-text landmark with evidence, the renderer turns both its
inline reference and footer entry into controls that open the linked code.
A prose citation and a code-bearing visual node have the same completion rule:
each needs a stable landmark with focused code references. A rendered footnote
without that association is incomplete. Requirements provenance citations are
separate and do not prove implementation.

Falsifiable author assertions live as independent ___claims/<id>.json records.
Append-only ___verifications/<id>.json records mark them unverified, verified,
failed, or inconclusive and preserve the method and reproducible command. Claim
evidence never contributes to coverage. Git history supplies attribution.

Components and Systems store stable identities with editable current content
and state under ___inventory. Semantic source links name a stable target and an
exact content digest. Source commit/range pins remain real code evidence.
Technical definitions never transfer code coverage to a slide automatically.

Git is the revision history. Stories, personas, terms, flags, deprecations,
prototypes, inventory and test definitions use current.json, with authored
content and current state. Whiteboards use ___whiteboards/<id>/current.json
containing name and document. Existing identity files keep stable URNs.
There are no content revision IDs, parent/head graphs or Saga reconciliation.
Use add for new identities and revise/set-state/publish to edit current values.
Whiteboards use whiteboard publish --id ID --from FILE|- PATH and get|describe|
check --id ID [--focus PATH] PATH. Their diagram grammar and renderer are shared
with slides.
` + whiteboardPrototypeGuidance + `
Historical versions are read from Git; query history --node URN
reports their actual commits. Normal reads never write normalization. Writers
and normalize PATH convert exact legacy pins before discarding old graph files;
ambiguous legacy content is retained for explicit resolution. Older readers must
upgrade before consuming the current-record and version-2 complete-slide layouts.

The Saga is documentation. Stories, designs, test cases, and decks carry no
approvals and no comments. A pull request's review is where a change is
explained and approved. Each review is ___reviews/<id>.review/: review.json
names the pull request, the base it merges into, and the ref its head follows
(the checkout's HEAD when omitted), and after merge the frozen base, head, and
landed commits; deck/ is one flat deck bundle with role review, whose slide and
Item URNs are urn:change-saga:<saga>:review:<id>:slide:<slide>[:item:<item>];
approvals/<event>.json and comments/<event>.json are append-only records. A
review is viewed from the merge-base of its base and head, so its Items' code
references show as diffs; an Item may also carry a record URN (a persona,
feature, story, test case, deck, slide, chapter, section, or fragment) to open
beside the change. Review decks never count toward the documentation's
coverage. A review has its own coverage, computed over its range (the frozen
range after merge) with the same rule: every changed line covered by a review
Item reference current at its side, and file events by whole-file references.
status and review list report it with the uncovered lines; cover --target on a
review Item compares the review's range unless --against is given.

A decision (approved, changes_requested, or none to withdraw) names one review
slide, the reviewer persona, the pull request head commit it was given at, and
the slide's content digest. The latest decision per Git author and persona is
current. It is out of date when the slide's records changed since, or when the
code its Items reference changed between that commit and the current head.
Comments attach to review slides and Items, or to lines of the review's diff
(review comment --path --line [--side old]); a reply names its parent and may
resolve or reopen the thread. A code-line thread is outdated once its lines
change in a later head, and query review-threads reads every thread. Decisions declare a human or AI reviewer persona
in addition to their Git-derived author; AI personas name an independent
review seat, their agent kind, and model. status and review list report every
slide's decisions and currency, and each review's coverage, with no verdict: the team decides what it
requires. repin freezes the landed change's review, and a record's history
links to the reviews that changed it.

All-atoms-mapped is an omission invariant, not a correctness or explanation-
quality verdict. Use query mappings --sort scrutiny to inspect broad or thin
coverage records, and query claims/verifications to independently test author
assertions.

The authoritative specification is SPEC.md in the Change Saga repository.
`
