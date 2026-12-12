package grammar

// Whiteboards use the shared diagram source but own editable current documents.
var whiteboardCommands = []Command{
	{Name: "whiteboard export", Status: StatusImplemented, Usage: "change-saga whiteboard export --id ID [--level ID] --output FILE.svg <saga>", Summary: "export one deterministic authored level without changing the board or its exact source pins; defaults to initial/first", Flags: []Flag{required("id", "ID", "stable whiteboard identity"), optional("level", "ID", "root level ID; defaults to authored initial/first"), required("output", "FILE.svg", "destination SVG file")}, Positionals: sagaOnly},
	{Name: "whiteboard abstraction edit", Status: StatusImplemented, Mutates: true, Writes: []string{"whiteboard"}, Usage: "change-saga whiteboard abstraction edit --id ID --expected-content-digest DIGEST --from FILE|- [--dry-run] [--json] <saga>", Summary: "atomically apply shared level/range/expansion/map operations to one digest-pinned whiteboard; dry run resolves without writes", Flags: []Flag{required("id", "ID", "stable whiteboard identity"), required("expected-content-digest", "DIGEST", "observed exact content digest"), required("from", "FILE|-", "shared diagram operation array"), {Name: "dry-run", Description: "validate without writing"}, jsonFlag}, Positionals: sagaOnly},
	{
		Name: "whiteboard publish", Status: StatusImplemented, Mutates: true,
		Writes:  []string{"whiteboard"},
		Usage:   "change-saga whiteboard publish --id ID [--name TITLE] [--repo PATH] --from FILE|- <saga>",
		Summary: "publish the complete current technical-design whiteboard with exact source pins, including native prototype nodes; Git records its history",
		Flags: []Flag{
			required("id", "ID", "whiteboard document identity"),
			optional("name", "TITLE", "authored board title"),
			required("from", "FILE|-", "complete shared diagram.Document JSON; evidence accepts a commit-ish and omitted digest, pinned on publish"),
			optional("repo", "PATH", "source checkout when separate"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "whiteboard get", Status: StatusImplemented,
		Usage:   "change-saga whiteboard get --id ID [--focus PATH] <saga>",
		Summary: "return complete whiteboard diagram source for editing, or one focused appearance; to read a board, prefer whiteboard describe",
		Flags: []Flag{
			required("id", "ID", "whiteboard document identity"),
			optional("focus", "PATH", "element instance path"),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "whiteboard describe", Status: StatusImplemented,
		Usage:   "change-saga whiteboard describe --id ID [--level ID] [--inside PATH] [--view outline|full] [--focus PATH] [--format text|json] [--story URN]... [--intent proposed|implemented|unspecified]... <saga>",
		Summary: "read a whiteboard as a progressive outline of concepts across levels (open, then drill in with --level or --inside), or every representation with --view full",
		Flags: []Flag{
			required("id", "ID", "whiteboard document identity"),
			optional("level", "ID", "outline only what is painted at this abstraction level"),
			optional("inside", "PATH", "outline one element's whole inside across every level"),
			optional("view", "outline|full", "outline (text default) or full (JSON default, every representation with geometry)"),
			optional("focus", "PATH", "element instance path"), optional("format", "text|json", "output format; defaults to text"),
			repeatable("story", "URN", "match any selected story; includes criterion and record links", false),
			repeatable("intent", "proposed|implemented|unspecified", "match any selected effective intent; inherited from enclosing groups or frames", false),
		},
		Positionals: sagaOnly,
	},
	{
		Name: "whiteboard check", Status: StatusImplemented,
		Usage:   "change-saga whiteboard check --id ID [--focus PATH] [--json] <saga>",
		Summary: "validate the current whiteboard and its exact source pins",
		Flags: []Flag{
			required("id", "ID", "whiteboard document identity"),
			optional("focus", "PATH", "also verify this instance path resolves"), jsonFlag,
		},
		Positionals: sagaOnly,
	},
}

func init() { commands = append(commands, whiteboardCommands...) }

func init() {
	for _, op := range []string{"list", "assign-role", "unassign-role", "rename", "archive", "restore"} {
		c := Command{Name: "whiteboard " + op, Status: StatusImplemented, Positionals: sagaOnly, Flags: []Flag{jsonFlag}, Usage: "change-saga whiteboard " + op, Summary: "inspect whiteboard metadata"}
		if op != "list" {
			c.Mutates = true
			c.Writes = []string{"whiteboard-metadata"}
			c.Flags = append(c.Flags, required("id", "ID", "stable whiteboard identity"), optional("expected-snapshot", "HASH", "observed metadata snapshot"), Flag{Name: "dry-run", Description: "validate without writing"})
			c.Usage += " --id ID"
			c.Summary = "update presentation metadata without changing identity or pinned source content"
		}
		switch op {
		case "assign-role":
			c.Flags = append(c.Flags, required("role", "erd|infrastructure|data-flows|architecture", "technical design role"), required("expect", "ID|URN|none", "observed role owner; use a URN for a board literally named none"), Flag{Name: "move", Description: "explicitly move the selected board from its previous role; requires --expected-snapshot"})
			c.Usage += " --role erd|infrastructure|data-flows|architecture --expect ID|URN|none [--move]"
		case "unassign-role":
			c.Flags = append(c.Flags, required("role", "erd|infrastructure|data-flows|architecture", "role currently owned by this board"))
			c.Usage += " --role erd|infrastructure|data-flows|architecture"
		case "rename":
			c.Flags = append(c.Flags, required("name", "TITLE", "new display title"))
			c.Usage += " --name TITLE"
		case "archive":
			c.Summary = "hide an unassigned board from discovery while preserving direct links, sources and history"
		case "restore":
			c.Summary = "restore an archived board to discovery without assigning a role"
		}
		if op != "list" {
			c.Usage += " [--expected-snapshot HASH] [--dry-run]"
		}
		c.Usage += " [--json] <saga>"
		commands = append(commands, c)
	}
}
