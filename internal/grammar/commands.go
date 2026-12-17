package grammar

// Shared flag declarations. Every living mutation accepts an idempotency key
// and a machine-readable result.
var (
	requestIDFlag = Flag{Name: "request-id", Value: "ID", Description: "idempotency key; replaying the same request is a no-op"}
	jsonFlag      = Flag{Name: "json", Description: "emit a machine-readable result"}
	fromFileFlag  = Flag{Name: "from", Value: "FILE|-", Description: "read the complete structured request from a JSON file, or - for stdin"}
	sagaOnly      = []string{"<saga>"}
	// featureIDFlag is required by commands that create feature content and accepted by
	// commands that change an existing record, where it must name the feature that
	// already holds the record.
	featureIDFlag     = Flag{Name: "feature", Value: "ID", Description: "feature id or URN that holds the record"}
	featureCreateFlag = Flag{Name: "feature", Value: "ID", Required: true, Description: "feature id or URN the new content belongs to"}
	// againstFlag and headFlag choose how a Saga is opened. The comparison is
	// never stored: without --against a command observes --head.
	againstFlag = Flag{Name: "against", Value: "REV", Description: "compare --head with its merge-base with this revision; omit to observe --head"}
	headFlag    = Flag{Name: "head", Value: "REV", Description: "the commit to observe, or the head of the comparison; defaults to HEAD"}
)

// reviewDecisionFlags declare the reviewer seat of a review decision or
// comment and where its commits live.
var reviewDecisionFlags = []Flag{
	required("reviewer-kind", "KIND", "human for your own decision, ai for an AI reviewer's"),
	optional("reviewer-name", "NAME", "a distinct AI reviewer seat (AI only)"), optional("agent", "AGENT", "AI agent kind (AI only)"),
	optional("model", "MODEL", "exact AI model name (AI only)"), optional("repo", "PATH", "code checkout when separate"), jsonFlag,
}

// termDefinitionFlags declare the complete content of a term revision.
func termDefinitionFlags() []Flag {
	return []Flag{
		required("name", "TEXT", "the term as the team says it"), required("definition", "TEXT", "what the term means in this project"),
		optional("definition-maturity", "STATE", "unknown, proposed, or accepted; defaults to unknown and is independent of implementation evidence"),
		optional("implementation-evidence", "STATE", "unknown, absent, partial, or present; defaults to unknown and never proves implementation"),
		repeatable("alias", "TEXT", "another spelling the team uses", false), repeatable("story", "URN", "story URN or ID the term belongs to", false),
		repeatable("record", "URN", "persona, feature, flag, or term URN the term names", false),
		repeatable("ref", "LOCATION", "code that defines the term, <commit>:<path>#L<start>[-L<end>]; the commit may be any revision", false),
		optional("repo", "PATH", "code checkout when separate"),
	}
}

func required(name, value, description string) Flag {
	return Flag{Name: name, Value: value, Required: true, Description: description}
}

func optional(name, value, description string) Flag {
	return Flag{Name: name, Value: value, Description: description}
}

func repeatable(name, value, description string, isRequired bool) Flag {
	return Flag{Name: name, Value: value, Required: isRequired, Repeatable: true, Description: description}
}

// commands is the command-shape table. Usage strings of implemented commands
// are byte-identical to the CLI's own usage lines; a CLI test enforces that
// and that every declared flag is accepted by the real flag set.
var commands = []Command{
	{Name: "quality bank set", Status: StatusImplemented, Mutates: true, Writes: []string{"test-bank"}, Usage: "change-saga quality bank set --from FILE|- [--dry-run] [--json] <saga>", Summary: "Author a project-wide platform bank: classified implementations, exact case/source pins, explicit runner selectors and the output template interpolated by quality exec. Optional blocks supply ordered documentation data. Rendering never executes.", Positionals: []string{"<saga>"}, Flags: []Flag{required("from", "FILE|-", "complete test bank"), boolean("dry-run", "validate without publishing"), boolean("json", "machine readable")}},
	{Name: "quality execution set", Status: StatusImplemented, Mutates: true, Writes: []string{"quality-execution"}, Usage: "change-saga quality execution set --feature ID --from FILE|- [--dry-run] [--json] <saga>", Summary: "Author ordered Markdown and POSIX shell execution documentation; suite invocations explicitly map multiple canonical test-case pins. Never executes or records results.", Positionals: []string{"<saga>"}, Flags: []Flag{required("feature", "ID", "legacy feature execution guide"), required("from", "FILE|-", "complete execution document"), boolean("dry-run", "validate without publishing"), boolean("json", "machine readable")}},
	{Name: "story list", Status: StatusImplemented, Usage: "change-saga story list --ref LOCATION [--bank ID|URN] [--platform ID] [--repo PATH] [--json] <saga>", Summary: "Recorded source-to-story and canonical test-case lookup at COMMIT:PATH[#LSTART[-LEND]], including Quality banks. Current Saga definitions; moved source remaps, stale candidates/gaps stay explicit; JSON source_lookup matches retain pins and source currency. Exit 3 is partial, never executes.", Positionals: sagaOnly, Flags: []Flag{required("ref", "LOCATION", "commit, repository path and optional inclusive line range"), optional("bank", "ID|URN", "automated bank output scope"), optional("platform", "ID", "platform output scope"), optional("repo", "PATH", "source checkout"), jsonFlag}},
	{Name: "quality list", Status: StatusImplemented, Usage: "change-saga quality list (--against REV [--head REV] | --story ID|URN | --criterion URN | --review ID | --ref LOCATION | --all) [--repo PATH] [--bank ID|URN] [--platform ID] [--json] <saga>", Summary: "Recorded dependency traversal: whole-story intent/product selection, bank-entry test/config selection and committed Quality record changes, invocation mappings and gaps; never executes tests or reads results.", Positionals: []string{"<saga>"}, Flags: qualitySelectionFlags(false)},
	{Name: "quality exec", Status: StatusImplemented, Usage: "change-saga quality exec (--against REV [--head REV] | --story ID|URN | --criterion URN | --review ID | --ref LOCATION | --all) [--bank ID|URN] [--platform ID] [--repo PATH] <saga>", Summary: "Interpolate selected tests into authored bank templates. Banks own all output text; no format override or automatic wrappers. Exit 3 means partial selection; broken/missing relevant bank templates fail with exit 1 and empty stdout. quality list --json exposes diagnostics. Never executes.", Positionals: []string{"<saga>"}, Flags: qualitySelectionFlags(true)},
	{Name: "quality coverage", Status: StatusImplemented, Usage: "change-saga quality coverage [--bank ID|URN] [--platform ID] [--feature ID|URN] [--head REV] [--repo PATH] [--json] <saga>", Summary: "Accepted criteria denominator including zero-test stories; distinguish current definitions, implemented explicit E2E cases, and execution availability. No run result dependency.", Positionals: []string{"<saga>"}, Flags: []Flag{optional("bank", "ID|URN", "test bank scope"), optional("platform", "ID", "platform scope"), optional("feature", "ID|URN", "optional feature scope"), optional("head", "REV", "source view; default HEAD"), optional("repo", "PATH", "source checkout"), boolean("json", "machine readable")}},
	{
		Name: "apply-slide", Status: StatusImplemented, Mutates: true,
		Writes:  []string{"slide-transaction", "slide-asset", "diagram-source", "item", "code-evidence", "criterion-link"},
		Usage:   "change-saga apply-slide (--from FILE|- [--review ID] [--plan ID] [--repo PATH] [--dry-run] [--json] | --print-current SLIDE [--review ID] [--plan ID]) <saga>",
		Summary: "atomically publish one complete implementation or pull request review slide, its visual or rendered diagram source, and semantic Items; implementation Items carry exact code evidence and pinned criterion links, review Items are covered afterwards with cover",
		Flags: []Flag{
			optional("from", "FILE|-", "complete versioned JSON request"), optional("review", "ID", "publish into (or, with --print-current, read from) this pull request review's deck"), optional("plan", "ID", "publish into (or, with --print-current, read from) this Plan's deck"),
			optional("repo", "PATH", "code checkout used to verify exact evidence digests"),
			{Name: "dry-run", Description: "validate and return the semantic diff without publishing"}, jsonFlag,
			optional("print-current", "SLIDE", "print the slide's complete current request, ready to edit and apply; SLIDE is an ID, target, or path (an ID several decks share needs the target)"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "diagram check", Status: StatusImplemented,
		Usage:   "change-saga diagram check [--review ID] [--slide TARGET] [--json] <saga>",
		Summary: "re-render every diagram-sourced slide, open reviews' slides included, and report any whose published SVG differs from its source; exits 3 when one is stale (a merged review's slides are history: checked only when named, never failing the check)",
		Flags: []Flag{
			optional("review", "ID", "check only this pull request review's slides"), optional("slide", "TARGET", "check only this slide"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "diagram describe", Status: StatusImplemented,
		Usage:   "change-saga diagram describe --slide TARGET [--review ID] [--level ID] [--inside PATH] [--view outline|full] [--offset N] [--limit N] [--format text|json] [--story URN]... [--intent proposed|implemented|unspecified]... <saga>",
		Summary: "read one slide compactly: takeaway, Items in reading order, and a diagram's semantic elements and connections without geometry or asset bytes",
		Flags: []Flag{
			required("slide", "TARGET", "slide to describe"), optional("review", "ID", "the pull request review whose slide this is"), optional("format", "FORMAT", "text (default) or json"),
			optional("level", "ID", "outline only what the diagram paints at this abstraction level"),
			optional("inside", "PATH", "outline one diagram element's whole inside across every level"),
			optional("view", "outline|full", "outline (default for diagrams with levels) or full (the paged element list)"),
			optional("offset", "N", "first diagram element to include"), optional("limit", "N", "diagram elements per page, 1-100"),
			repeatable("story", "URN", "match any selected story; includes criterion and record links", false),
			repeatable("intent", "proposed|implemented|unspecified", "match any selected effective intent; inherited from enclosing groups or frames", false),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "diagram edit", Status: StatusImplemented, Mutates: true,
		Writes:  []string{"slide-transaction", "slide-asset", "diagram-source"},
		Usage:   "change-saga diagram edit --slide TARGET [--review ID] --expected SNAPSHOT --request-id ID --from FILE|- [--repo PATH] [--dry-run] [--json] <saga>",
		Summary: "apply explicit operations to a diagram-sourced slide at an exact snapshot and republish it with its Items, evidence, and criterion links unchanged",
		Flags: []Flag{
			required("slide", "TARGET", "slide whose diagram to edit"), optional("review", "ID", "the pull request review whose slide this is"),
			required("expected", "SNAPSHOT", "exact authoring snapshot the operations apply to"),
			required("request-id", "ID", "idempotency key; retrying the same edit is a no-op"),
			required("from", "FILE|-", "JSON array of diagram operations; [] re-renders unchanged source"),
			optional("repo", "PATH", "code checkout used to re-verify exact evidence digests"),
			{Name: "dry-run", Description: "validate and return the semantic diff without publishing"}, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "diagram get", Status: StatusImplemented,
		Usage:   "change-saga diagram get --slide TARGET [--review ID] --id ELEMENT <saga>",
		Summary: "return one diagram element's complete properties, resolved style, selector, and the snapshot an edit must expect",
		Flags: []Flag{
			required("slide", "TARGET", "slide whose diagram holds the element"), optional("review", "ID", "the pull request review whose slide this is"), required("id", "ELEMENT", "diagram element id"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "diagram icons", Status: StatusImplemented,
		Usage:   "change-saga diagram icons [--query TEXT] [--json]",
		Summary: "list the bundled, digest-pinned icons a diagram may reference",
		Flags: []Flag{
			optional("query", "TEXT", "substring the icon name must contain"), jsonFlag,
		},
	},
	{
		Name: "feature add", Status: StatusImplemented, Mutates: true, Writes: []string{"feature"},
		Usage:   "change-saga feature add --id ID --title TEXT [--description TEXT] [flags] <saga>",
		Summary: "add a durable product domain; it holds its own stories, design, quality, and implementation deck",
		Flags: []Flag{
			required("id", "ID", "stable feature id"), required("title", "TEXT", "the product domain the feature covers"),
			optional("description", "TEXT", "what the domain covers"), optional("status", "planned|built", "planned work appears on Roadmap; defaults to built"), optional("milestone", "ID|URN", "optional shared milestone"), optional("priority", "N", "lower positive numbers come first; zero means unranked"), repeatable("label", "ID|URN", "shared feature label", false), optional("augments", "ID|URN", "existing feature this planned feature extends"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "feature set-overview", Status: StatusImplemented, Mutates: true, Writes: []string{"feature-overview"},
		Usage:       "change-saga feature set-overview --feature ID|URN (--text MARKDOWN | --source FILE|-) [--subtext TEXT] [--abstract MARKDOWN] [--json|--quiet] <saga>",
		Summary:     "author the feature's detailed Markdown description, purpose and rationale in a separate report fragment; preserve immutable feature identity",
		Flags:       []Flag{required("feature", "ID|URN", "existing feature"), optional("text", "MARKDOWN", "authored overview; exclusive with source"), optional("source", "FILE|-", "Markdown file or stdin"), optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("abstract", "MARKDOWN", "separate essay abstract; omitted preserves it on edits"), jsonFlag, {Name: "quiet", Description: "suppress successful output"}},
		Positionals: sagaOnly,
	},
	{
		Name: "overview set-pitch", Status: StatusImplemented, Mutates: true, Writes: []string{"overview-pitch"},
		Usage:   "change-saga overview set-pitch (--text TEXT | --source FILE|-) [--json|--quiet] <saga>",
		Summary: "write the overview's elevator pitch as Markdown; until then it is shown as a gap",
		Flags: []Flag{
			optional("text", "TEXT", "the Markdown content; or use --source"), optional("source", "FILE|-", "a Markdown file, or - for standard input"),
			optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("abstract", "MARKDOWN", "separate essay abstract; omitted preserves it on edits"),
			jsonFlag, {Name: "quiet", Description: "suppress successful output"},
		},
		Positionals: sagaOnly,
	},
	{
		Name: "overview set-description", Status: StatusImplemented, Mutates: true, Writes: []string{"overview-description"},
		Usage:   "change-saga overview set-description (--text TEXT | --source FILE|-) [--json|--quiet] <saga>",
		Summary: "write the overview's description, a short essay, as Markdown; until then it is shown as a gap",
		Flags: []Flag{
			optional("text", "TEXT", "the Markdown content; or use --source"), optional("source", "FILE|-", "a Markdown file, or - for standard input"),
			optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("abstract", "MARKDOWN", "separate essay abstract; omitted preserves it on edits"),
			jsonFlag, {Name: "quiet", Description: "suppress successful output"},
		},
		Positionals: sagaOnly,
	},
	{
		Name: "overview set-work-standards", Status: StatusImplemented, Mutates: true, Writes: []string{"overview-work-standards", "definition-of-done-work-kind"},
		Usage:       "change-saga overview set-work-standards (--text TEXT | --source FILE|-) [--kind features|tasks|bugs] [--subtext TEXT] [--abstract MARKDOWN] [--json|--quiet] <saga>",
		Summary:     "write the Definition of Done overview or its fixed Features, Tasks or Bugs workflow essay",
		Flags:       []Flag{optional("kind", "features|tasks|bugs", "work-kind workflow; omit for the Definition of Done overview"), optional("text", "TEXT", "Markdown body; exclusive with source"), optional("source", "FILE|-", "Markdown file or stdin"), optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it"), optional("abstract", "MARKDOWN", "separate abstract; omitted preserves it"), jsonFlag, {Name: "quiet", Description: "suppress successful output"}},
		Positionals: sagaOnly,
	},
	{
		Name: "overview set-technical-design", Status: StatusImplemented, Mutates: true, Writes: []string{"overview-technical-design"},
		Usage:   "change-saga overview set-technical-design (--text TEXT | --source FILE|-) [--page ID] [--title TEXT] [--subtext TEXT] [--abstract MARKDOWN] [--json|--quiet] <saga>",
		Summary: "write the technical-design essay or a supporting page linking the ERD, infrastructure and data-flow whiteboards",
		Flags: []Flag{
			optional("text", "TEXT", "the Markdown content; or use --source"), optional("source", "FILE|-", "a Markdown file, or - for standard input"),
			optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("abstract", "MARKDOWN", "separate essay abstract; omitted preserves it on edits"),
			optional("page", "ID", "supporting page ID; omit for the main essay"), optional("title", "TEXT", "page title on creation"),
			jsonFlag, {Name: "quiet", Description: "suppress successful output"},
		},
		Positionals: sagaOnly,
	},
	{
		Name: "overview set-data-model", Status: StatusImplemented, Mutates: true, Writes: []string{"overview-data-model"},
		Usage:   "change-saga overview set-data-model (--text TEXT | --source FILE|-) [--json|--quiet] <saga>",
		Summary: "write the shared data-model overview as Markdown; each ERD remains an independent document",
		Flags: []Flag{
			optional("text", "TEXT", "the Markdown content; or use --source"), optional("source", "FILE|-", "a Markdown file, or - for standard input"),
			optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("abstract", "MARKDOWN", "separate essay abstract; omitted preserves it on edits"),
			jsonFlag, {Name: "quiet", Description: "suppress successful output"},
		},
		Positionals: sagaOnly,
	},
	{
		Name: "term add", Status: StatusImplemented, Mutates: true, Writes: []string{"term", "term-revision", "term-event"},
		Usage:   "change-saga term add --id ID --name TEXT --definition TEXT [--definition-maturity STATE] [--implementation-evidence STATE] [--alias TEXT...] [--story URN...] [--record URN...] [--ref LOCATION...] [flags] <saga>",
		Summary: "define a term with independent definition maturity and implementation-evidence availability; intent-only terms need no code reference",
		Flags: append([]Flag{required("id", "ID", "stable term id")}, append(termDefinitionFlags(),
			optional("revision", "ID", "initial revision id; defaults to r1"), optional("event", "ID", "initial active-event id; defaults to active"), requestIDFlag, jsonFlag)...),
		Positionals: sagaOnly,
	},
	{
		Name: "term revise", Status: StatusImplemented, Mutates: true, Writes: []string{"term-revision"},
		Usage:   "change-saga term revise --term URN --revision ID --parent URN... --name TEXT --definition TEXT [--definition-maturity STATE] [--implementation-evidence STATE] [--alias TEXT...] [--story URN...] [--record URN...] [--ref LOCATION...] [flags] <saga>",
		Summary: "append a complete term revision including both independent maturity/evidence axes; several --parent values reconcile competing heads",
		Flags: append([]Flag{required("term", "URN", "canonical term URN"), required("revision", "ID", "new revision id"), repeatable("parent", "URN", "current revision head URN", true)},
			append(termDefinitionFlags(), requestIDFlag, jsonFlag)...),
		Positionals: sagaOnly,
	},
	{
		Name: "term set-state", Status: StatusImplemented, Mutates: true, Writes: []string{"term-event"},
		Usage:   "change-saga term set-state --term URN --event ID --parent URN... --state active|retired [--reason TEXT] [flags] <saga>",
		Summary: "retire a term the project no longer uses, or restore it",
		Flags: []Flag{
			required("term", "URN", "canonical term URN"), required("event", "ID", "new lifecycle event id"), repeatable("parent", "URN", "current lifecycle head URN", true),
			required("state", "STATE", "active or retired"), optional("reason", "TEXT", "why the lifecycle changed"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "persona add", Status: StatusImplemented, Mutates: true, Writes: []string{"persona", "persona-revision", "persona-event"},
		Usage:   "change-saga persona add --id ID --name TEXT --description TEXT [--revision r1] [--event active] [flags] <saga>",
		Summary: "add an active persona: someone who gets value from the app, not a tool or agent that operates it; until an accepted story serves it, it is a visible gap",
		Flags: []Flag{
			required("id", "ID", "stable persona id"), required("name", "TEXT", "persona name"), required("description", "TEXT", "who this person is and what value they get from the app"),
			optional("revision", "ID", "initial revision id; defaults to r1"), optional("event", "ID", "initial active-event id; defaults to active"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "persona revise", Status: StatusImplemented, Mutates: true, Writes: []string{"persona-revision"},
		Usage:   "change-saga persona revise --persona URN --revision ID --parent URN... --name TEXT --description TEXT [flags] <saga>",
		Summary: "append a complete persona revision; several --parent values reconcile competing heads",
		Flags: []Flag{
			required("persona", "URN", "canonical persona URN"), required("revision", "ID", "new revision id"), repeatable("parent", "URN", "current revision head URN", true),
			required("name", "TEXT", "complete revised name"), required("description", "TEXT", "complete revised description; keep it a person who gets value from the app"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "persona set-state", Status: StatusImplemented, Mutates: true, Writes: []string{"persona-event"},
		Usage:   "change-saga persona set-state --persona URN --event ID --parent URN... --state active|retired [--reason TEXT] [flags] <saga>",
		Summary: "retire or restore a persona; stories that served only a retired persona become one question: retire them or reassign them",
		Flags: []Flag{
			required("persona", "URN", "canonical persona URN"), required("event", "ID", "new lifecycle event id"), repeatable("parent", "URN", "current lifecycle head URN", true),
			required("state", "STATE", "active or retired"), optional("reason", "TEXT", "why the lifecycle changed"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "flag add", Status: StatusImplemented, Mutates: true, Writes: []string{"flag", "flag-revision", "flag-event"},
		Usage:   "change-saga flag add --id ID --description TEXT --target URN... [--state off|on] [flags] <saga>",
		Summary: "add a feature flag gating stories or whole features; a gated story can be implemented but not enabled",
		Flags: []Flag{
			required("id", "ID", "stable flag id"), required("description", "TEXT", "what the flag gates and why"),
			repeatable("target", "URN", "story or feature URN the flag gates", true), optional("state", "STATE", "off (default) or on"),
			optional("revision", "ID", "initial revision id; defaults to r1"), optional("event", "ID", "initial event id; defaults to the state"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "flag revise", Status: StatusImplemented, Mutates: true, Writes: []string{"flag-revision"},
		Usage:   "change-saga flag revise --flag URN --revision ID --parent URN... --description TEXT --target URN... [flags] <saga>",
		Summary: "append a complete flag revision: its description and every story or feature it gates",
		Flags: []Flag{
			required("flag", "URN", "canonical flag URN"), required("revision", "ID", "new revision id"), repeatable("parent", "URN", "current revision head URN", true),
			required("description", "TEXT", "complete revised description"), repeatable("target", "URN", "story or feature URN the flag gates", true), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "flag set-state", Status: StatusImplemented, Mutates: true, Writes: []string{"flag-event"},
		Usage:   "change-saga flag set-state --flag URN --event ID --parent URN... --state off|on|retired [--reason TEXT] [flags] <saga>",
		Summary: "turn a flag on or off, or retire it; a retired flag gates nothing",
		Flags: []Flag{
			required("flag", "URN", "canonical flag URN"), required("event", "ID", "new lifecycle event id"), repeatable("parent", "URN", "current lifecycle head URN", true),
			required("state", "STATE", "off, on, or retired"), optional("reason", "TEXT", "why the flag changed"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "persona remove", Status: StatusImplemented, Mutates: true, Writes: []string{"persona"},
		Usage:   "change-saga persona remove --persona URN [--dry-run] [--json] <saga>",
		Summary: "delete a persona; list the stories, terms, and Items that now need adjusting",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("persona", "URN", "persona URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "term remove", Status: StatusImplemented, Mutates: true, Writes: []string{"term"},
		Usage:   "change-saga term remove --term URN [--dry-run] [--json] <saga>",
		Summary: "delete a term; list the terms and records that now need adjusting",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("term", "URN", "term URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "flag remove", Status: StatusImplemented, Mutates: true, Writes: []string{"flag"},
		Usage:   "change-saga flag remove --flag URN [--dry-run] [--json] <saga>",
		Summary: "delete a feature flag; list the terms that now need adjusting",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("flag", "URN", "flag URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "citation remove", Status: StatusImplemented, Mutates: true, Writes: []string{"citation", "relation"},
		Usage:   "change-saga citation remove --citation URN [--dry-run] [--json] <saga>",
		Summary: "delete a citation and the relations that named it; list the stories that now need adjusting",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("citation", "URN", "citation URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "prototype remove", Status: StatusImplemented, Mutates: true, Writes: []string{"prototype", "prototype-definition-digest", "prototype-annotation"},
		Usage:   "change-saga prototype remove --prototype URN [--dry-run] [--json] <saga>",
		Summary: "delete a prototype and its annotations",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("prototype", "URN", "prototype URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "quality test-case remove", Status: StatusImplemented, Mutates: true, Writes: []string{"test-case", "relation"},
		Usage:   "change-saga quality test-case remove --test-case URN [--dry-run] [--json] <saga>",
		Summary: "delete a test case, its evidence, and the relations that named it",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("test-case", "URN", "test-case URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "story remove", Status: StatusImplemented, Mutates: true, Writes: []string{"story", "relation", "prototype-annotation", "quality-policy", "coverage-exception"},
		Usage:   "change-saga story remove --story URN [--dry-run] [--json] <saga>",
		Summary: "delete a story and the records that only linked to it; list the slides, test cases, terms, flags, and Items that now need adjusting",
		Flags: []Flag{
			optional("dry-run", "", "report what would be removed and adjusted without writing"),
			jsonFlag,
			required("story", "URN", "story URN or ID"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "story move", Status: StatusImplemented, Mutates: true, Writes: []string{"story"},
		Usage:   "change-saga story move --story URN --feature ID [--json] <saga>",
		Summary: "move a story to another feature; its URN, revisions, and every relation and pin to it are unchanged",
		Flags: []Flag{
			required("story", "URN", "canonical story URN"), featureCreateFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "story add", Status: StatusImplemented, Mutates: true, Writes: []string{"story", "story-content-digest", "story-event"},
		Usage:   "change-saga story add --feature ID --id ID --revision ID --event ID --title TEXT --statement TEXT [--priority TEXT] [flags] <saga>",
		Summary: "create a story identity, its initial complete revision, and its proposed lifecycle event; criteria may wait until behavior is confirmed",
		Flags: []Flag{featureCreateFlag, repeatable("persona", "URN", "persona URN the story serves: the \"As a ...\" of its statement; optional", false),
			required("id", "ID", "stable story id"), required("revision", "ID", "initial revision id"), required("event", "ID", "initial proposed-event id"),
			required("title", "TEXT", "short authored value shown in navigation"), required("statement", "TEXT", "full authored need: As a <persona> I can <value>"), optional("priority", "TEXT", "optional free-text priority the reviewer shows, such as must, should, or could; the tool reads no meaning into it"),
			repeatable("criterion", "ID=STATEMENT", "independent pass/fail acceptance criterion; use only confirmed behavior", false), repeatable("citation", "URN", "citation URN", false),
			optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("overview", "MARKDOWN", "authored detailed overview; empty clears, omitted single-parent revise inherits"), optional("overview-source", "FILE|-", "Markdown file or stdin; exclusive with overview"), requestIDFlag, fromFileFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "story revise", Status: StatusImplemented, Mutates: true, Writes: []string{"story-content-digest"},
		Usage:   "change-saga story revise --story URN --revision ID --parent URN... [--title TEXT] [--statement TEXT] [--priority TEXT] [flags] <saga>",
		Summary: "append a complete story revision; one --parent inherits every field you leave out, several reconcile competing revision heads",
		Flags: []Flag{repeatable("persona", "URN", "persona URN the revised story serves; the parent's personas are kept when omitted", false), featureIDFlag,
			required("story", "URN", "canonical story URN"), required("revision", "ID", "new revision id"), repeatable("parent", "URN", "current revision head URN", true),
			optional("title", "TEXT", "complete revised title; inherited from a single parent when omitted"), optional("statement", "TEXT", "complete revised statement; inherited from a single parent when omitted"), optional("priority", "TEXT", "optional free-text priority; inherited from a single parent when omitted"),
			repeatable("criterion", "ID=STATEMENT", "acceptance criterion; the parent's criteria are kept when omitted", false), repeatable("citation", "URN", "citation URN; the parent's citations are kept when omitted", false),
			optional("edit", "", "edit the complete proposed revision with $EDITOR"), optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("overview", "MARKDOWN", "authored detailed overview; empty clears, omitted single-parent revise inherits"), optional("overview-source", "FILE|-", "Markdown file or stdin; exclusive with overview"), requestIDFlag, fromFileFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "story set-state", Status: StatusImplemented, Mutates: true, Writes: []string{"story-event"},
		Usage:   "change-saga story set-state --story URN --event ID --parent URN... --state STATE [flags] <saga>",
		Summary: "append a story lifecycle event: proposed, accepted, deferred, rejected, or retired; accepted requires every current revision head to have a criterion",
		Flags: []Flag{featureIDFlag,
			required("story", "URN", "canonical story URN"), required("event", "ID", "new lifecycle event id"), repeatable("parent", "URN", "current lifecycle head URN", true),
			required("state", "STATE", "proposed, accepted, deferred, rejected, or retired"), optional("reason", "TEXT", "why the lifecycle changed"),
			requestIDFlag, fromFileFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "story withdraw", Status: StatusImplemented, Mutates: true, Writes: []string{"story-event"},
		Usage:       "change-saga story withdraw --story URN --event ID --parent URN... --reason TEXT [flags] <saga>",
		Summary:     "withdraw a proposed or deferred story through an explicit rejected lifecycle event; accepted intent is refused",
		Flags:       []Flag{featureIDFlag, required("story", "URN", "canonical proposed or deferred story URN"), required("event", "ID", "new rejected lifecycle event id"), repeatable("parent", "URN", "current lifecycle head URN", true), required("reason", "TEXT", "why the proposal is withdrawn"), requestIDFlag, jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "story consolidate", Status: StatusImplemented, Mutates: true, Writes: []string{"story-event", "relation"},
		Usage:       "change-saga story consolidate --duplicate URN --canonical URN --event ID --parent URN... --map FROM=TO... --reason TEXT [--apply] [flags] <saga>",
		Summary:     "preview and explicitly consolidate a duplicate proposal with exhaustive criterion mapping and safe relation replacement",
		Flags:       []Flag{featureIDFlag, required("duplicate", "URN", "duplicate story URN"), required("canonical", "URN", "canonical existing story URN"), required("event", "ID", "new rejected or retired lifecycle event id"), repeatable("parent", "URN", "current duplicate lifecycle head URN", true), repeatable("map", "FROM=TO", "duplicate criterion URN to canonical criterion URN", true), required("reason", "TEXT", "why the proposals are consolidated"), optional("apply", "", "apply the validated preview"), jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "criterion add", Status: StatusImplemented, Mutates: true, Writes: []string{"story-content-digest"},
		Usage:   "change-saga criterion add --story URN --parent REVISION --revision ID --id ID --statement TEXT [flags] <saga>",
		Summary: "write a complete story revision that adds the narrowest independent pass/fail obligation supported by confirmed intent",
		Flags: []Flag{featureIDFlag,
			required("story", "URN", "canonical story URN"), required("parent", "REVISION", "the single current story revision head URN"), required("revision", "ID", "new story revision id"),
			required("id", "ID", "stable criterion id; removed ids can never be reused"), required("statement", "TEXT", "one independent, observable pass/fail obligation"),
			optional("title", "TEXT", "short authored title; empty clears it on revise"), optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("overview", "MARKDOWN", "authored rationale and examples; empty clears it on revise"), optional("overview-source", "FILE|-", "Markdown file or stdin; exclusive with --overview"),
			requestIDFlag, fromFileFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "criterion revise", Status: StatusImplemented, Mutates: true, Writes: []string{"story-content-digest"},
		Usage:   "change-saga criterion revise --story URN --criterion URN --parent REVISION --revision ID (--statement TEXT|--title TEXT|--subtext TEXT|--overview TEXT|--overview-source FILE|--edit) [flags] <saga>",
		Summary: "write a complete story revision that changes one criterion’s statement, title, or overview; its evidence pins become stale",
		Flags: []Flag{featureIDFlag,
			required("story", "URN", "canonical story URN"), required("criterion", "URN", "canonical criterion URN"), required("parent", "REVISION", "the single current story revision head URN"),
			required("revision", "ID", "new story revision id"), optional("statement", "TEXT", "new full pass/fail statement; omitted preserves it"), optional("edit", "", "edit the complete proposed revision with $EDITOR"),
			optional("title", "TEXT", "short authored title; empty clears it on revise"), optional("subtext", "TEXT", "one-line essay subtext; omitted preserves it on edits"), optional("overview", "MARKDOWN", "authored rationale and examples; empty clears it on revise"), optional("overview-source", "FILE|-", "Markdown file or stdin; exclusive with --overview"),
			requestIDFlag, fromFileFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "criterion remove", Status: StatusImplemented, Mutates: true, Writes: []string{"story-content-digest"},
		Usage:   "change-saga criterion remove --story URN --criterion URN --parent REVISION --revision ID --reason TEXT [flags] <saga>",
		Summary: "write a complete story revision that omits one criterion; its id is retired forever",
		Flags: []Flag{featureIDFlag,
			required("story", "URN", "canonical story URN"), required("criterion", "URN", "canonical criterion URN"), required("parent", "REVISION", "the single current story revision head URN"),
			required("revision", "ID", "new story revision id"), required("reason", "TEXT", "why the obligation is removed"),
			requestIDFlag, fromFileFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "citation add", Status: StatusImplemented, Mutates: true, Writes: []string{"citation"},
		Usage:   "change-saga citation add --feature ID --id ID --kind KIND --title TEXT --reference LOCATOR [flags] <saga>",
		Summary: "record an immutable citation that stories, exceptions, and evidence can cite; a story in any feature may cite it",
		Flags: []Flag{{Name: "feature", Value: "ID", Required: true, Description: "feature that stores the citation; its URN names no feature, so a story in any feature may cite it"},
			required("id", "ID", "stable citation id"), required("kind", "KIND", "url, repository_commit, issue, document, or decision"),
			required("title", "TEXT", "citation title"), required("reference", "LOCATOR", "authoritative locator"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "relation add", Status: StatusImplemented, Mutates: true, Writes: []string{"relation"},
		Usage:   "change-saga relation add --feature ID --id ID --type TYPE --from URN --to URN --rationale TEXT [--scope self|descendants] [flags] <saga>",
		Summary: "record one typed, pinned source -> target relation; see relation_matrix for legal endpoints and required pins; omitted revision pins default to the unique current head",
		Flags: []Flag{featureCreateFlag,
			required("id", "ID", "stable relation id"), required("type", "TYPE", "relation type from relation_matrix"),
			required("from", "URN", "source endpoint URN"), required("to", "URN", "target endpoint URN"), required("rationale", "TEXT", "why the endpoints are related"),
			optional("scope", "SCOPE", "v5 only: self (default) or descendants for a deck or slide source"),
			optional("from-definition-digest", "DIGEST", "exact source definition content digest"), optional("to-definition-digest", "DIGEST", "exact target definition content digest"),
			optional("from-content-digest", "DIGEST", "exact source design content digest pin"), optional("to-content-digest", "DIGEST", "exact target design content digest pin"),
			requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "relation repin", Status: StatusImplemented, Mutates: true, Writes: []string{"relation"},
		Usage:   "change-saga relation repin --relation URN --rationale TEXT [--to-definition-digest DIGEST] [--from-definition-digest DIGEST] [--to-content-digest DIGEST] [--from-content-digest DIGEST] [--feature ID] [--json] <saga>",
		Summary: "update current confirmed pins after reassessment; Git preserves prior confirmations; omitted pins default to current content",
		Flags: []Flag{featureIDFlag,
			required("relation", "URN", "canonical relation URN"), required("rationale", "TEXT", "why the relation still holds against the new pins"),
			optional("from-definition-digest", "DIGEST", "exact source definition content digest"), optional("to-definition-digest", "DIGEST", "exact target definition content digest"),
			optional("from-content-digest", "DIGEST", "exact source design content digest to advance to"), optional("to-content-digest", "DIGEST", "exact target design content digest to advance to"),
			jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "relation supersede", Status: StatusImplemented, Mutates: true, Writes: []string{"relation"},
		Usage:       "change-saga relation supersede --relation URN [--feature ID] [--request-id ID] [--json] <saga>",
		Summary:     "retire one active relation; history keeps the record",
		Flags:       []Flag{featureIDFlag, required("relation", "URN", "canonical relation URN"), requestIDFlag, jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "relation status", Status: StatusImplemented, Usage: "change-saga relation status [--relation URN] [--json] <saga>",
		Summary:     "report each relation as current, stale, conflicted, invalid, or superseded from its pins against current heads",
		Flags:       []Flag{optional("relation", "URN", "report one relation"), jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "prototype add-html", Status: StatusImplemented, Mutates: true, Writes: []string{"prototype", "prototype-definition-digest"},
		Usage:   "change-saga prototype add-html --feature ID --id ID --revision ID --title TEXT --source PATH [--state STATE] [flags] <saga>",
		Summary: "copy an HTML prototype into the Saga, for one that does not live in the project; prefer prototype add",
		Flags: []Flag{featureCreateFlag,
			required("id", "ID", "stable prototype id"), required("revision", "ID", "initial revision id"), required("title", "TEXT", "prototype title"),
			required("source", "PATH", "single .html file or directory containing index.html"), optional("state", "STATE", "draft, ready, or retired"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "prototype annotate", Status: StatusImplemented, Mutates: true, Writes: []string{"prototype-annotation"},
		Usage:   "change-saga prototype annotate --prototype URN --id ID --target URN --rationale TEXT --story-content-digest URN (--prototype-definition-digest URN | --prototype-content-digest DIGEST) [selector] [flags] <saga>",
		Summary: "pin one prototype element, text, region, or provider node to a story or criterion revision",
		Flags: []Flag{featureIDFlag,
			required("prototype", "URN", "canonical prototype URN"), required("id", "ID", "stable annotation id"), required("target", "URN", "story or criterion URN"),
			required("rationale", "TEXT", "why this part of the prototype expresses the requirement"), required("story-content-digest", "DIGEST", "exact story content digest"),
			optional("prototype-definition-digest", "DIGEST", "exact prototype definition content digest"), optional("prototype-content-digest", "DIGEST", "exact prototype content digest pin"),
			optional("element-id", "ID", "element selector"), optional("text", "TEXT", "exact text selector"), optional("region", "X,Y,W,H", "normalized region selector"),
			optional("provider-id", "ID", "provider-native node selector"), optional("deep-link", "URL", "provider deep link"), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "deck overview", Status: StatusImplemented, Mutates: true, Writes: []string{"deck"},
		Usage:       "change-saga deck overview (--deck TARGET | --review ID | --plan ID) (--file JSON [--dry-run] | --check) [--json] <saga>",
		Summary:     "author an overview with same-deck slide/Item citations, or check authored every-slide coverage (exit 3 for gaps); overview references never add code coverage",
		Flags:       []Flag{optional("deck", "TARGET", "existing deck ID, path, or URN"), optional("review", "ID", "review whose deck to use"), optional("plan", "ID", "Plan whose deck to use"), optional("file", "JSON", "overview body and annotations JSON"), optional("check", "", "check overview coverage without writing"), optional("dry-run", "", "validate without writing"), jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "add-deck", Status: StatusImplemented, Mutates: true, Writes: []string{"deck"},
		Usage:   "change-saga add-deck (--feature ID [--role ux] | --role onboarding | --role ways-of-working | --feature-theme ID) [flags] <saga> <name>",
		Summary: "create a feature's implementation deck, with --role ux its UX flows deck, or an app onboarding deck or a defined Ways of Working process deck",
		Flags: []Flag{
			optional("feature-theme", "ID|URN", "product theme owning this rationale deck"), optional("feature", "ID", "feature whose implementation or UX deck this is; required for change and ux roles"),
			optional("id", "ID", "stable deck id"), optional("title", "TEXT", "deck title"), optional("role", "ROLE", "change (a feature's implementation deck, the default), ux (a feature's UX flows, shown in its UX section), onboarding (the app's onboarding deck), or ways-of-working (one of the three defined process decks)"),
			optional("feature-qualified-id", "", "generate <feature>--<name> when --id is omitted"),
			optional("rank", "N", "review order"), optional("objective", "TEXT", "one concise reviewer objective"),
		},
		Positionals: []string{"<saga>", "<name>"},
	},
	{
		Name: "revise-deck", Status: StatusImplemented, Mutates: true, Writes: []string{"deck"},
		Usage:   "change-saga revise-deck --deck TARGET [--title TEXT] [--objective TEXT] [--rank N] [--dry-run] [--json] <saga>",
		Summary: "correct a deck's title, objective, or rank in place. Its identity and slides are unchanged. Repeating a revise is a no-op reported as replayed",
		Flags: []Flag{required("deck", "TARGET", "deck path, id, or URN"), optional("title", "TEXT", "deck title"), optional("objective", "TEXT", "one concise reviewer objective"), optional("rank", "N", "non-negative deck order"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "remove-deck", Status: StatusImplemented, Mutates: true, Writes: []string{"deck", "slide", "item", "code-evidence"},
		Usage:   "change-saga remove-deck --deck TARGET [--dry-run] [--json] <saga>",
		Summary: "remove a deck and its content from active design, preserving complete-slide history and assets. Dangling relations are listed",
		Flags: []Flag{required("deck", "TARGET", "deck path, id, or URN"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "revise-slide", Status: StatusImplemented, Mutates: true, Writes: []string{"slide"},
		Usage:   "change-saga revise-slide [--review ID] --slide TARGET [--title TEXT] [--section TEXT] [--intent INTENT] [--layout LAYOUT] [--takeaway TEXT] [--exception-rationale TEXT] [--rank N] [--dry-run] [--json] <saga>",
		Summary: "correct a slide's title, section, intent, layout, takeaway, or rank in place; set-slide-content replaces its visual. Its identity and Items are unchanged",
		Flags: []Flag{optional("review", "ID", "the pull request review whose slide this is"), required("slide", "TARGET", "slide path, id, or URN"), optional("title", "TEXT", "slide title"), optional("section", "TEXT", "section label; empty clears it"), optional("intent", "INTENT", "orient, explain, compare, trace, prove, risk, or conclude"), optional("layout", "LAYOUT", "hero, diagram, before-after, sequence, evidence, risk, or custom"), optional("takeaway", "TEXT", "single reviewer takeaway"), optional("exception-rationale", "TEXT", "reason for a custom layout"), optional("rank", "N", "non-negative review order"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "remove-slide", Status: StatusImplemented, Mutates: true, Writes: []string{"slide", "item", "code-evidence"},
		Usage:   "change-saga remove-slide --slide TARGET [--expected-snapshot SHA256] [--dry-run] [--json] <saga>",
		Summary: "remove a slide and its Items from active design, preserving complete-slide history. Optional expected-snapshot guards against a newer edit; review slides stay protected",
		Flags: []Flag{required("slide", "TARGET", "slide path, id, or URN"), optional("expected-snapshot", "SHA256", "refuse removal if the authoring snapshot changed"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "revise-item", Status: StatusImplemented, Mutates: true, Writes: []string{"item"},
		Usage:   "change-saga revise-item [--review ID] --item URN|ID [--slide TARGET] [--kind KIND] [--label TEXT] [--description TEXT] [selector] [callout flags] [--record URN] [--rank N] [--dry-run] [--json] <saga>",
		Summary: "correct an Item's label, description, kind, selector, callout fields, record, or rank in place. Its identity and code evidence are unchanged",
		Flags: []Flag{optional("review", "ID", "the pull request review whose slide holds the Item"), required("item", "URN|ID", "Item URN, or its id with --slide"), optional("slide", "TARGET", "slide holding the Item when --item is an id"), optional("kind", "KIND", "node, edge, region, transition, statement, risk, metric, example, or callout"), optional("label", "TEXT", "concise reviewer-facing label"), optional("description", "TEXT", "non-visual semantic description"), optional("element-id", "ID", "element selector"), optional("region", "X,Y,W,H", "normalized image region selector"), optional("hotspot", "X,Y,W,H", "on-canvas hit area; empty clears it"), optional("about", "ID", "for callouts, another item on this slide"), optional("body", "TEXT", "callout body"), optional("placement", "PLACEMENT", "top, right, bottom, left, or overlay"), optional("leader", "LEADER", "none, line, or arrow"), optional("record", "URN", "the record the Item points at"), optional("rank", "N", "non-negative item order"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "remove-item", Status: StatusImplemented, Mutates: true, Writes: []string{"item", "code-evidence", "slide"},
		Usage:   "change-saga remove-item --item URN|ID [--slide TARGET] [--dry-run] [--json] <saga>",
		Summary: "delete an Item and its code evidence, and drop it from its slide's reading order. A callout about the Item must be revised or removed first",
		Flags: []Flag{required("item", "URN|ID", "Item URN, or its id with --slide"), optional("slide", "TARGET", "slide holding the Item when --item is an id"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "revise-chapter", Status: StatusImplemented, Mutates: true, Writes: []string{"chapter"},
		Usage:   "change-saga revise-chapter --target TARGET [--title TEXT] [--order N] [--dry-run] [--json] <saga>",
		Summary: "correct a chapter's title or display order in place. Its identity and content are unchanged",
		Flags: []Flag{required("target", "TARGET", "chapter path, id, or URN"), optional("title", "TEXT", "chapter title"), optional("order", "N", "display order"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "remove-chapter", Status: StatusImplemented, Mutates: true, Writes: []string{"chapter", "section", "fragment", "code-evidence"},
		Usage:   "change-saga remove-chapter --target TARGET [--dry-run] [--json] <saga>",
		Summary: "delete a chapter with its sections and fragments. Relations that pointed at them are listed; status reports them stale until superseded",
		Flags: []Flag{required("target", "TARGET", "chapter path, id, or URN"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "revise-section", Status: StatusImplemented, Mutates: true, Writes: []string{"section"},
		Usage:   "change-saga revise-section --target TARGET [--title TEXT] [--order N] [--dry-run] [--json] <saga>",
		Summary: "correct a section's title or display order in place. Its identity and content are unchanged",
		Flags: []Flag{required("target", "TARGET", "section path, id, or URN"), optional("title", "TEXT", "section title"), optional("order", "N", "display order"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "remove-section", Status: StatusImplemented, Mutates: true, Writes: []string{"section", "fragment", "code-evidence"},
		Usage:   "change-saga remove-section --target TARGET [--dry-run] [--json] <saga>",
		Summary: "delete a section with its sections and fragments. Relations that pointed at them are listed; status reports them stale until superseded",
		Flags: []Flag{required("target", "TARGET", "section path, id, or URN"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "revise-fragment", Status: StatusImplemented, Mutates: true, Writes: []string{"fragment"},
		Usage:   "change-saga revise-fragment --target TARGET [--title TEXT] [--order N] [--dry-run] [--json] <saga>",
		Summary: "correct a fragment's title or display order in place. Its identity and content are unchanged",
		Flags: []Flag{required("target", "TARGET", "fragment path, id, or URN"), optional("title", "TEXT", "fragment title"), optional("order", "N", "display order"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "remove-fragment", Status: StatusImplemented, Mutates: true, Writes: []string{"fragment", "code-evidence"},
		Usage:   "change-saga remove-fragment --target TARGET [--dry-run] [--json] <saga>",
		Summary: "delete a fragment with its landmarks and code evidence. Relations that pointed at them are listed; status reports them stale until superseded",
		Flags: []Flag{required("target", "TARGET", "fragment path, id, or URN"),
			optional("dry-run", "", "report what would change without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "cover", Status: StatusImplemented, Mutates: true, Writes: []string{"code-evidence"},
		Usage:   "change-saga cover [flags] [--batch FILE|-] [--dry-run] [--against REV [--head REV]] <saga>",
		Summary: "reference the code a target explains, pinned at a commit, from the smallest target that explains it; a review Item compares its review's own range unless --against is given",
		Flags: []Flag{
			optional("target", "TARGET", "section, fragment, landmark, or Item receiving the evidence"), optional("repo", "PATH", "source checkout when separate"),
			optional("path", "PATH", "repository path"), optional("side", "SIDE", "new (head) or old (merge-base)"), optional("lines", "RANGES", "line ranges such as 4-9,12"),
			optional("changed-lines", "", "reference every changed line of --path and whole files for file events"), optional("file", "", "reference the whole file at --path"),
			optional("commit", "REV", "pin at this revision instead of a comparison side"), optional("note", "TEXT", "author note"),
			optional("name", "NAME", "coverage record filename"), repeatable("ref", "LOCATION", "code location <commit>:<path>[#L<start>[-L<end>]]; the commit may be any revision", false), optional("batch", "FILE|-", "batch request"),
			optional("dry-run", "", "resolve without writing"), jsonFlag, optional("quiet", "", "suppress successful output"),
			optional("allow-repository-mismatch", "", "accept a checkout whose origin differs"), againstFlag, headFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "references", Status: StatusImplemented, Usage: "change-saga references [--stale] [--diff] [--json] [--repo PATH] [--against REV [--head REV]] <saga>",
		Summary: "list every code reference viewed in the comparison: current, remapped, or stale with its reason and diff since the pin",
		Flags: []Flag{
			optional("stale", "", "list only stale references"), optional("diff", "", "include each stale reference's diff since its pin"),
			jsonFlag, optional("repo", "PATH", "source checkout when separate"), optional("allow-repository-mismatch", "", "accept a checkout whose origin differs"),
			againstFlag, headFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "preintegrate", Status: StatusImplemented, Usage: "change-saga preintegrate --ref REF --ref REF [--repo PATH] [--json] <saga>",
		Summary: "read explicit committed refs and report semantic convergence risks without choosing equivalence or changing Git",
		Flags: []Flag{
			repeatable("ref", "REF", "explicit committed Git ref to compare", true), optional("repo", "PATH", "Git repository containing the refs and Saga"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "repin", Status: StatusImplemented, Mutates: true, Writes: []string{"code-evidence", "merge", "sync-cursor", "review"},
		Usage:   "change-saga repin (--onto REV [--branch REV] [--review ID] | --accept-proposed (--record FILE [--reference N] | --target URN | --review ID | --all) [--head REV]) [--dry-run] [--json] [--repo PATH] <saga>",
		Summary: "after a change lands, re-pin evidence references to the landed commit, record the branch's commit messages, and freeze the change's review at its exact base and head; with --accept-proposed, move stale evidence to the range its diff proposes, keeping each note and owner",
		Flags: []Flag{
			optional("onto", "REV", "the commit the change landed as"), optional("branch", "REV", "the branch's last commit when still available"),
			optional("review", "ID", "the landed change's review; defaults to the Saga's only open review; with --accept-proposed, the review whose Items to repair"),
			optional("accept-proposed", "", "accept the proposed range of each stale reference in scope, after reading its diff"),
			optional("record", "FILE", "with --accept-proposed: the evidence_file to repair"),
			optional("reference", "N", "with --accept-proposed and --record: the 1-based reference in that file"),
			optional("target", "URN", "with --accept-proposed: repair the evidence of this target and its descendants"),
			optional("all", "", "with --accept-proposed: repair every stale evidence reference in the Saga, including every open review deck (other pull requests' too); a review whose range cannot be read is skipped and reported"),
			optional("head", "REV", "with --accept-proposed: the commit proposals map to; defaults to HEAD (a review Item uses its review's range)"),
			optional("dry-run", "", "report without writing"), jsonFlag, optional("repo", "PATH", "source checkout when separate"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "sync", Status: StatusImplemented, Mutates: true, Writes: []string{"sync-cursor"},
		Usage:   "change-saga sync --repo PATH [--commit REV] [--json] <saga>",
		Summary: "move a companion Saga's sync cursor to the code commit it now documents",
		Flags: []Flag{
			required("repo", "PATH", "code repository checkout the Saga documents"), optional("commit", "REV", "code commit the Saga now documents; defaults to HEAD"),
			jsonFlag, optional("allow-repository-mismatch", "", "accept a checkout whose origin differs"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "review create", Status: StatusImplemented, Mutates: true, Writes: []string{"review"},
		Usage:   "change-saga review create [--id ID] [--base REV] [--head REF] [--pr N] [--url URL] [--title TEXT] [flags] <saga>",
		Summary: "create the one review of a pull request (or branch): a slide deck viewed from the merge-base of --base and the head it follows; the pull request, base, and id default from gh, origin's default branch, and the branch",
		Flags: []Flag{
			optional("id", "ID", "stable review id; defaults to pr-N for a pull request, else the branch name"), optional("base", "REV", "the revision the pull request merges into; defaults to the pull request's base, else origin's default branch"),
			optional("repo", "PATH", "code checkout when separate"),
			optional("head", "REF", "the ref the review follows as commits are pushed; defaults to the checked-out branch"),
			optional("pr", "N", "pull request number"), optional("url", "URL", "pull request URL"), optional("title", "TEXT", "review title"),
			optional("objective", "TEXT", "what the review deck explains"), optional("deck", "ID", "review deck id; defaults to the review id"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "review follow", Status: StatusImplemented, Mutates: true, Writes: []string{"review"},
		Usage:   "change-saga review follow --review ID --head REF [--json] <saga>",
		Summary: "set the ref an open review follows, usually its pull request's branch, so it never takes a later change for its own",
		Flags: []Flag{
			required("review", "ID", "review id"), required("head", "REF", "the ref the review follows"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "review list", Status: StatusImplemented, Usage: "change-saga review list [--review ID] [--uncovered] [--all] [--repo PATH] [--json] <saga>",
		Summary: "report every review slide's decisions, the head commit each was given at, and whether each is out of date, and how completely each deck covers its review's range; never a verdict",
		Flags: []Flag{optional("review", "ID", "report one review"),
			optional("uncovered", "", "list only reviews whose deck leaves changes of their range uncovered, and only those gaps"),
			optional("all", "", "also print reviews whose change has merged, which the text hides by default; --json always lists every review with its state"),
			optional("repo", "PATH", "code checkout when separate"), jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "review test-plan", Status: StatusImplemented,
		Usage:       "change-saga review test-plan --review ID [--repo PATH] [--json] <saga>",
		Summary:     "select automated tests through changed code and affected stories in this review's range; return test code, recorded commands, reasons and gaps without executing tests; exit 3 when the recorded plan has gaps",
		Flags:       []Flag{required("review", "ID", "review to select tests for"), optional("repo", "PATH", "code checkout when separate"), jsonFlag},
		Positionals: sagaOnly,
	},
	{
		Name: "review refresh-coverage", Status: StatusImplemented, Mutates: true, Writes: []string{"code-evidence", "slide-transaction"},
		Usage:   "change-saga review refresh-coverage --review ID [--accept-proposed [--path P] [--note TEXT]] [--repo PATH] [--dry-run] [--json] <saga>",
		Summary: "refresh a review deck's coverage over its current range: re-pin moved references and whole-file references whose file event persists, report newly changed lines uncovered with their proposed owner (given to it only with --accept-proposed), and report stale references with proposals for judgment",
		Flags: []Flag{
			required("review", "ID", "review id"),
			optional("accept-proposed", "", "give newly changed lines to their proposed owner, the one Item covering their file, after checking its explanation covers them"),
			optional("path", "P", "with --accept-proposed: accept only this file's lines"),
			optional("note", "TEXT", "with --accept-proposed: the added references' note (default: added in <head>)"),
			optional("repo", "PATH", "code checkout when separate"),
			optional("dry-run", "", "report without writing"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "review approve", Status: StatusImplemented, Mutates: true, Writes: []string{"review-approval"},
		Usage:       "change-saga review approve --review ID --slide ID --reviewer-kind human|ai [--body TEXT] [flags] <saga>",
		Summary:     "approve one review slide at the pull request's current head; it goes out of date when the slide or its code changes",
		Flags:       append([]Flag{required("review", "ID", "review id"), required("slide", "ID", "review slide id or URN"), optional("body", "TEXT", "note")}, reviewDecisionFlags...),
		Positionals: sagaOnly,
	},
	{
		Name: "review request-changes", Status: StatusImplemented, Mutates: true, Writes: []string{"review-approval"},
		Usage:       "change-saga review request-changes --review ID --slide ID --reviewer-kind human|ai --body TEXT [flags] <saga>",
		Summary:     "request changes on one review slide at the pull request's current head",
		Flags:       append([]Flag{required("review", "ID", "review id"), required("slide", "ID", "review slide id or URN"), required("body", "TEXT", "what should change")}, reviewDecisionFlags...),
		Positionals: sagaOnly,
	},
	{
		Name: "review withdraw", Status: StatusImplemented, Mutates: true, Writes: []string{"review-approval"},
		Usage:       "change-saga review withdraw --review ID --slide ID --reviewer-kind human|ai [flags] <saga>",
		Summary:     "withdraw your current decision on one review slide",
		Flags:       append([]Flag{required("review", "ID", "review id"), required("slide", "ID", "review slide id or URN"), optional("body", "TEXT", "note")}, reviewDecisionFlags...),
		Positionals: sagaOnly,
	},
	{
		Name: "review comment", Status: StatusImplemented, Mutates: true, Writes: []string{"review-comment"},
		Usage:   "change-saga review comment --review ID (--target SLIDE[/ITEM] | --reply-to ID | --path PATH --line N [--end-line M] [--side new|old] [--target SLIDE[/ITEM]]) --body TEXT --reviewer-kind human|ai [--resolve|--reopen] [flags] <saga>",
		Summary: "comment on a review slide or Item, on lines of the review's diff, or reply to a comment; documentation has no comments",
		Flags: append([]Flag{
			required("review", "ID", "review id"), optional("target", "SLIDE[/ITEM]", "review slide or Item: id, <slide>/<item>, or URN; with --path, defaults to the Item whose code holds the lines, else the review"),
			optional("reply-to", "ID", "comment this replies to"),
			optional("path", "PATH", "comment on lines of this repository path in the review's diff"), optional("line", "N", "with --path, the first line"),
			optional("end-line", "M", "with --path, the last line of a range"), optional("side", "new|old", "with --path, the head's lines (new) or the merge-base's deleted lines (old)"),
			required("body", "TEXT", "Markdown comment"),
			optional("resolve", "", "resolve the thread"), optional("reopen", "", "reopen the thread"),
		}, reviewDecisionFlags...),
		Positionals: sagaOnly,
	},
	{
		Name: "doctor", Status: StatusImplemented, Usage: "change-saga doctor [--json] [<saga>]",
		Summary:     "report executable identity and separate Plan and whole-Saga capabilities; optionally validate every record family without writes",
		Flags:       []Flag{jsonFlag},
		Positionals: []string{"[<saga>]"},
	},
	{
		Name: "compile", Status: StatusImplemented, Usage: "change-saga compile [--inspect|--discard] [--keep N] [--repo PATH --head REV --against REV] [--json] <saga>",
		Summary:     "Compile or inspect a disposable indexed read image outside the authored Saga.",
		Flags:       []Flag{jsonFlag, optional("inspect", "", "validate and describe the current image"), optional("discard", "", "discard compiled generations"), optional("keep", "N", "keep this many newest generations"), optional("audit", "", "include coverage exceptions"), optional("repo", "PATH", "source repository"), optional("head", "REV", "source revision"), optional("against", "REV", "source comparison base")},
		Positionals: sagaOnly,
	},
	{
		Name: "validate", Status: StatusImplemented, Usage: "change-saga validate [--json] [--fix] <saga>",
		Summary:     "check every structural invariant without writing",
		Flags:       []Flag{jsonFlag, optional("fix", "", "add missing stable Markdown heading anchors")},
		Positionals: sagaOnly,
	},
	{
		Name: "status", Status: StatusImplemented, Usage: "change-saga status [--json] [--full] [--repo PATH] [--feature ID] [--against REV [--head REV]] <saga>",
		Summary: "report the review deck's coverage of the change first, then coverage by area (review, implementation, stories, personas, design, quality, health) with counts and lists, stale pins, and ordered next actions; a Saga that holds only reviews is reported review first, without the documentation areas; has no verdict: exits 0 whenever the report can be trusted, 1 when the Saga is malformed or the checkout does not match",
		Flags: []Flag{
			jsonFlag, optional("repo", "PATH", "source checkout when separate"),
			optional("max", "N", "maximum uncovered items in text mode"), optional("allow-repository-mismatch", "", "accept a checkout whose origin differs"),
			optional("feature", "ID", "narrow the report to one feature"), againstFlag, headFlag,
			optional("full", "", "report every documentation area and growth suggestion, even for a Saga that holds only reviews"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "reconcile", Status: StatusImplemented, Usage: "change-saga reconcile --against REV [--head REV] [--repo PATH] [--json [--summary]] [--all] <saga>",
		Summary: "read-only documentation reconciliation queue with independent HEAD currency, baseline debt, review coverage, declared-link impact and typed repair paths; no verdict",
		Flags: []Flag{jsonFlag, required("against", "REV", "comparison baseline"), headFlag, optional("repo", "PATH", "source checkout when separate"), optional("allow-repository-mismatch", "", "accept a checkout whose origin differs"),
			optional("summary", "", "with --json, emit only the summary, opening, and recheck commands"), optional("all", "", "list the tasks of debt that predates this change too")},
		Positionals: sagaOnly,
	},
	{
		Name: "check", Status: StatusImplemented, Usage: "change-saga check --covers AREA[,AREA...] [--json] [--repo PATH] [--feature ID] [--against REV [--head REV]] <saga>",
		Summary: "ask whether the named coverage areas are fully covered in scope; exits 0 when they are, 3 with only those areas' gaps when not, and 1 when the report cannot be trusted",
		Flags: []Flag{
			required("covers", "AREA,...", "coverage areas to ask about: review, implementation, stories, personas, design, quality, health"),
			jsonFlag, optional("repo", "PATH", "source checkout when separate"),
			optional("max", "N", "maximum gaps per area in text mode"), optional("allow-repository-mismatch", "", "accept a checkout whose origin differs"),
			optional("feature", "ID", "narrow the question to one feature"), againstFlag, headFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "spec", Status: StatusImplemented, Usage: "change-saga spec [--json]",
		Summary: "publish resources, relation matrix, command grammar, and invariants",
		Flags:   []Flag{jsonFlag},
	},

	// v5 quality writers.
	{
		Name: "quality test-case add", Status: StatusImplemented, Mutates: true, Writes: []string{"test-case", "test-case-revision", "test-case-event"},
		Usage:   "change-saga quality test-case add [--feature ID] --id ID [--revision r1] [--event proposed] --title TEXT --kind KIND... [--automation MODE] --step JSON... --expected-result TEXT [--precondition TEXT...] [--from FILE|-] [flags] <saga>",
		Summary: "create a test case with its initial complete revision (ordered steps, coverage kinds, automation) and proposed event; link it with a verifies relation",
		Flags: []Flag{optional("feature", "ID", "legacy feature-local placement; default project Quality"),
			required("id", "ID", "stable test-case id"), optional("revision", "ID", "initial revision id; defaults to r1"), optional("event", "ID", "initial proposed-event id"),
			required("title", "TEXT", "test-case title"), repeatable("kind", "KIND", "positive (valid behavior), negative (rejection/recovery), or edge (boundaries); usually one purpose per case", true), optional("automation", "MODE", "legacy case automation hint; default manual"), optional("level", "unit|integration|e2e", "legacy case classification; bank entries establish E2E"),
			repeatable("step", "JSON", `ordered step {"id","action","expected_result","criteria"?:[criterion URN,...]}`, true), required("expected-result", "TEXT", "overall expected result"),
			repeatable("precondition", "TEXT", "ordered precondition", false), fromFileFlag, requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "quality test-case revise", Status: StatusImplemented, Mutates: true, Writes: []string{"test-case-revision"},
		Usage:   "change-saga quality test-case revise --test URN --parent REVISION... --revision ID [definition flags] [--from FILE|-] [flags] <saga>",
		Summary: "append a complete test-case revision; implementation evidence and verifies relations pinned to the parent become stale",
		Flags: []Flag{featureIDFlag,
			required("test", "URN", "canonical test-case URN"), repeatable("parent", "URN", "current revision head URN", true), required("revision", "ID", "new revision id"),
			optional("title", "TEXT", "revised title"), repeatable("kind", "KIND", "positive, negative, or edge", false), optional("level", "unit|integration|e2e", "legacy case hint; automated bank entries establish E2E"), optional("automation", "MODE", "manual, automated, or hybrid"),
			repeatable("step", "JSON", "ordered step", false), optional("expected-result", "TEXT", "overall expected result"), repeatable("precondition", "TEXT", "ordered precondition", false),
			fromFileFlag, requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "quality test-case set-state", Status: StatusImplemented, Mutates: true, Writes: []string{"test-case-event"},
		Usage:   "change-saga quality test-case set-state --test URN --parent EVENT... --state STATE [--event ID] [--reason TEXT] [flags] <saga>",
		Summary: "append a test-case lifecycle event: proposed, active, deprecated, or retired",
		Flags: []Flag{featureIDFlag,
			required("test", "URN", "canonical test-case URN"), repeatable("parent", "URN", "current lifecycle head URN", true),
			required("state", "STATE", "proposed, active, deprecated, or retired"), optional("event", "ID", "new event id"), optional("reason", "TEXT", "why the lifecycle changed"),
			fromFileFlag, requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "quality policy set", Status: StatusImplemented, Mutates: true, Writes: []string{"quality-policy"},
		Usage:   "change-saga quality policy set [--feature ID] --criterion URN --story-content-digest URN --require KIND... --rationale TEXT [--allow MODE...] [--supersedes POLICY...] [--id ID] [flags] <saga>",
		Summary: "record the kinds one criterion revision requires; default positive, negative, and edge; explain omitted kinds in the rationale",
		Flags: []Flag{optional("feature", "ID", "legacy storage; default project Quality"),
			required("criterion", "URN", "canonical criterion URN"), required("story-content-digest", "DIGEST", "exact story content digest"),
			repeatable("require", "KIND", "positive, negative, or edge", true), required("rationale", "TEXT", "why these kinds apply and why any omitted kinds do not"),
			repeatable("allow", "MODE", "allowed automation: manual, automated, or hybrid", false), repeatable("supersedes", "URN", "current policy head this replaces", false),
			optional("id", "ID", "stable policy id"), fromFileFlag, requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "quality evidence add", Status: StatusImplemented, Mutates: true, Writes: []string{"quality-evidence"},
		Usage:   "change-saga quality evidence add --test URN --role ROLE (--code LOCATION... | --verification URN... | --citation URN...) [--test-content-digest URN] [--step ID...] [--supersedes EVIDENCE...] [--id ID] [--batch FILE|-] [flags] <saga>",
		Summary: "record immutable typed evidence for one test revision: test code, the code under test, or execution artifacts",
		Flags: []Flag{featureIDFlag, repeatable("step", "ID", "stable step ID in the pinned test revision; omit for case-level evidence", false),
			required("test", "URN", "canonical test-case URN"), required("role", "ROLE", "test_implementation, implementation_under_test, or execution_artifact"),
			repeatable("code", "LOCATION", "code location <commit>:<path>[#L<start>[-L<end>]]; the commit may be any revision", false), optional("repo", "PATH", "source checkout when separate"), repeatable("verification", "URN", "verification URN", false), repeatable("citation", "URN", "citation URN", false),
			optional("test-content-digest", "DIGEST", "test revision pin; defaults to the unique current head"), repeatable("supersedes", "URN", "evidence this record replaces", false),
			optional("id", "ID", "stable evidence id"), optional("batch", "FILE|-", "batch request; all or none are written"), fromFileFlag, requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "quality run record", Status: StatusImplemented, Mutates: true, Writes: []string{"test-run"},
		Usage:   "change-saga quality run record --test URN --result RESULT --summary TEXT --evidence URN... [--parent RUN...] [--test-content-digest URN] [--command TEXT] [--commit REV] [--id ID] [flags] <saga>",
		Summary: "deprecated compatibility writer for immutable run history; no coverage/readiness effect; command metadata is never executed",
		Flags: []Flag{featureIDFlag,
			required("test", "URN", "canonical test-case URN"), required("result", "RESULT", "passed, failed, blocked, or skipped"),
			required("summary", "TEXT", "what ran and what was observed"), repeatable("evidence", "URN", "current evidence URN", true),
			repeatable("parent", "URN", "current run head URN", false), optional("test-content-digest", "DIGEST", "test revision that ran; defaults to the unique current head"),
			optional("command", "TEXT", "command that ran"), optional("commit", "REV", "code commit the run executed against; defaults to HEAD"),
			optional("repository", "URI", "repository that ran; defaults to the Saga's"), optional("repo", "PATH", "source checkout when separate"),
			optional("id", "ID", "stable run id"), fromFileFlag, requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	// Coverage exceptions are frozen by schema/v5 but have no writer yet; these
	// shapes are published as planned so the loop is visible end to end.
	{
		Name: "coverage-exception add", Status: StatusPlanned, Mutates: true, Writes: []string{"coverage-exception"},
		Usage:   "change-saga coverage-exception add --feature ID --id ID --axis AXIS --criterion URN --story-content-digest URN --rationale TEXT --citation URN... [flags] <saga>",
		Summary: "record an explicit, cited decision that one axis does not apply to one criterion revision; never excuses changed-source accounting",
		Flags: []Flag{featureCreateFlag,
			required("id", "ID", "stable exception id"), required("axis", "AXIS", "prototype, ux, ui, technical, quality, or implementation"),
			required("criterion", "URN", "canonical criterion URN"), required("story-content-digest", "DIGEST", "exact current story revision pin"),
			required("rationale", "TEXT", "why the axis does not apply"), repeatable("citation", "URN", "citation supporting the decision", true), requestIDFlag, jsonFlag,
		},
		Positionals: sagaOnly,
	},
	{
		Name: "coverage-exception supersede", Status: StatusPlanned, Mutates: true, Writes: []string{"coverage-exception"},
		Usage:       "change-saga coverage-exception supersede --exception URN --with URN [flags] <saga>",
		Summary:     "replace one exception decision with another; competing heads are never resolved by timestamp",
		Flags:       []Flag{featureIDFlag, required("exception", "URN", "exception being replaced"), required("with", "URN", "replacing exception"), requestIDFlag, jsonFlag},
		Positionals: sagaOnly,
	},
}

func qualitySelectionFlags(templateOutput bool) []Flag {
	flags := []Flag{optional("bank", "ID|URN", "selected automated test bank"), optional("platform", "ID", "selected platform"), optional("ref", "LOCATION", "source lookup COMMIT:PATH[#LSTART[-LEND]]; exclusive with other selection scopes"), optional("against", "REV", "exact Git base; release ranges use the same comparison"), optional("head", "REV", "explicit comparison head; default HEAD"), optional("story", "ID|URN", "whole-story selection"), optional("criterion", "URN", "whole-story selection from criterion"), optional("review", "ID", "optional review range adapter"), boolean("all", "all current cases"), optional("repo", "PATH", "source checkout"), boolean("json", "machine readable")}
	if templateOutput {
		filtered := []Flag{}
		for _, f := range flags {
			if f.Name != "json" {
				filtered = append(filtered, f)
			}
		}
		flags = filtered
	}
	return flags
}

func boolean(name, description string) Flag { return Flag{Name: name, Description: description} }
