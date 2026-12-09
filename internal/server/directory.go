package server

import (
	"net/http"
	"strconv"
	"strings"
)

// Every section of the reviewer is a place a reader can open, and most of
// those places are a directory: the table of what the section holds. Terms,
// personas, feature flags, features, and reviews are all read the same way, so
// they are all built the same way here.
//
// A directory is a real table with real headers, rendered by the server. A
// reader with no JavaScript gets that table and a filter that submits ?q= and
// comes back filtered; a reader with JavaScript gets the same table and types
// into the same field, which hides the rows that do not match without a round
// trip. Both filters read one thing — the text the row already shows — so the
// two paths can never disagree about what matches.
//
// A directory counts and never scores. A cell says how many stories a feature
// holds, never whether that is enough; a place nothing has been authored into
// yet states the growth and names the command that acts on it, the way the
// sidebar's gap rows do.

// directoryView is one such table.
type directoryView struct {
	// ID names the table's DOM node, so the filter field can control it.
	ID    string
	Title string
	Lede  string
	// Action is where the plain filter submits: the directory's own path.
	Action string
	// Query is the filter already applied, echoed back into the field.
	Query string
	// Label names the filter field for a reader who cannot see the table.
	Label string
	// Noun and Nouns are what the rows are, for the caption's count.
	Noun    string
	Nouns   string
	Columns []directoryColumn
	Rows    []directoryRow
	// Total is how many rows there are before the filter.
	Total int
	// Empty states the growth when nothing has been authored here yet, and
	// Command is what an author runs to make the first one.
	Empty   string
	Command string
	// ArchivedNoun names the rows a directory sets aside, such as reviews
	// whose change has merged. They are hidden until a reader searches for
	// them or asks for them with ShowArchived.
	ArchivedNoun string
	ShowArchived bool
}

// directoryColumn is one heading. Numeric marks a column of counts, which are
// set flush right and never carry a verdict. Wide marks the one column that
// takes whatever width is left, so a table of short values does not squeeze
// the sentence a reader is actually here to read.
type directoryColumn struct {
	Title   string
	Numeric bool
	Wide    bool
}

// directoryRow is one record. Text is everything the row shows, which is what
// both filters read. A row the filter rules out is hidden rather than dropped,
// so the reader who submitted that filter can still widen it: the hidden
// attribute already does the hiding for a browser running no JavaScript, and
// leaves app.js the whole table to filter over for one that does.
type directoryRow struct {
	Key     string
	Current bool
	Hidden  bool
	// Archived marks a row set aside by default. A current row is never
	// set aside: it is the record this reader was opened to.
	Archived bool
	// Load is where the row's pending cells are read from once the row is
	// in view, so a row set aside costs nothing until it is shown. Its
	// trigger sits beside the row's first cell rather than around the row,
	// so the row's links keep the page's own htmx target.
	Load  string
	Cells []directoryCell
	Text  string
}

// directoryCell is one value: a word, a link, or a stated gap. Note is the
// smaller second line a cell sometimes carries, such as a record's id beneath
// its title.
type directoryCell struct {
	Text    string
	Href    string
	Note    string
	Numeric bool
	// Gap marks a cell that states growth rather than a value, so it reads
	// as an absence and not as a failure.
	Gap bool
	// Target is the record's URN, kept so the reviewer's own links can find
	// a row the way they find any other node.
	Target string
	// ID names the cell's element, so a value read later can replace it.
	ID string
	// Pending marks a value still being read: it shows a spinner, and its
	// row's Load replaces it.
	Pending bool
}

// pendingCell is a value read after the page, named so it can be replaced.
func pendingCell(id string) directoryCell { return directoryCell{ID: id, Pending: true} }

func textCell(text string) directoryCell { return directoryCell{Text: text} }

func linkCell(text, href string) directoryCell {
	return directoryCell{Text: text, Href: href}
}

func countCell(count int) directoryCell {
	return directoryCell{Text: strconv.Itoa(count), Numeric: true}
}

// gapCell states what is not there yet. It is a fact about the record, in the
// same voice the sidebar uses for a place nothing fills.
func gapCell(note string) directoryCell { return directoryCell{Text: note, Gap: true} }

// listCell joins several values into one cell, or states the gap when there
// are none.
func listCell(values []string, empty string) directoryCell {
	if len(values) == 0 {
		return gapCell(empty)
	}
	return textCell(strings.Join(values, ", "))
}

// addRow appends one row and records the text both filters match on.
func (view *directoryView) addRow(row directoryRow) {
	var text []string
	for _, cell := range row.Cells {
		if cell.Text != "" {
			text = append(text, cell.Text)
		}
		if cell.Note != "" {
			text = append(text, cell.Note)
		}
	}
	row.Text = strings.Join(text, " ")
	view.Rows = append(view.Rows, row)
	view.Total++
}

// apply runs the server-side filter. It is the same comparison app.js makes:
// a case-insensitive match on the text the row shows. With no filter an
// archived row stays hidden unless the reader asked for archived rows; any
// filter searches them too, since a reader typing is looking for one record.
func (view *directoryView) apply(query string) {
	view.Query = strings.TrimSpace(query)
	needle := strings.ToLower(view.Query)
	for index := range view.Rows {
		row := &view.Rows[index]
		if needle != "" {
			row.Hidden = !strings.Contains(strings.ToLower(row.Text), needle)
			continue
		}
		row.Hidden = row.setAside(view.ShowArchived)
	}
}

// setAside reports whether an unfiltered directory hides row.
func (row directoryRow) setAside(showArchived bool) bool {
	return row.Archived && !row.Current && !showArchived
}

// Archived is how many rows the directory sets aside by default.
func (view directoryView) Archived() int {
	count := 0
	for _, row := range view.Rows {
		if row.Archived && !row.Current {
			count++
		}
	}
	return count
}

// ArchivedHidden is how many archived rows are hidden with no filter.
func (view directoryView) ArchivedHidden() int {
	if view.Query != "" || view.ShowArchived {
		return 0
	}
	return view.Archived()
}

// Matches is how many rows are in view under the current filter.
func (view directoryView) Matches() int {
	matches := 0
	for _, row := range view.Rows {
		if !row.Hidden {
			matches++
		}
	}
	return matches
}

// Caption is the table's own name and its count: how many rows a reader is
// looking at, and of how many, and how many archived rows are set aside.
// app.js rewrites it as a reader types.
func (view directoryView) Caption() string {
	if view.Query != "" {
		return strconv.Itoa(view.Matches()) + " of " + strconv.Itoa(view.Total) + " " + view.Nouns
	}
	shown := view.Total - view.ArchivedHidden()
	noun := view.Nouns
	if shown == 1 {
		noun = view.Noun
	}
	caption := strconv.Itoa(shown) + " " + noun
	if hidden := view.ArchivedHidden(); hidden > 0 {
		caption += " · " + strconv.Itoa(hidden) + " " + view.ArchivedNoun + " hidden"
	}
	return caption
}

// Filtered reports whether a filter is applied right now.
func (view directoryView) Filtered() bool { return view.Query != "" || view.ShowArchived }

// directoryShowArchived reads whether a plain browser asked for archived rows.
func directoryShowArchived(r *http.Request) bool { return r.URL.Query().Get("archived") == "show" }

// directoryQuery reads the filter a plain browser submitted.
func directoryQuery(r *http.Request) string { return r.URL.Query().Get("q") }

// directoryTemplates render a directory. They are parsed into both template
// sets, because the reviews index is rendered by the review templates and is
// a directory like any other.
const directoryTemplates = `{{/* A directory: the table of what a section holds. The server renders every
row, so a reader with no JavaScript gets the whole table and a filter that
submits ?q= and comes back filtered. app.js then hides the non-matching rows
as that same field is typed into. Both filters read data-directory-text, which
is the text the row already shows.

A table can need more width than a phone has, and a mobile browser would widen
the whole page to fit it. The table scrolls sideways inside its own region
instead, so every column stays readable without hiding one. That region is a
named, focusable landmark so a keyboard reader can scroll it too. */}}
{{define "directory-page"}}<section class="app-page directory-page" data-directory-page="{{.ID}}"><nav class="requirements-breadcrumbs" aria-label="{{.Title}} breadcrumb"><strong>{{.Title}}</strong></nav><header class="page-heading"><h1>{{.Title}}</h1>{{if .Lede}}<p class="app-lede">{{.Lede}}</p>{{end}}</header>{{template "directory" .}}</section>{{end}}

{{define "directory"}}<div class="directory" data-directory="{{.ID}}" data-directory-noun="{{.Noun}}" data-directory-nouns="{{.Nouns}}" data-directory-total="{{.Total}}"{{if .ArchivedNoun}} data-directory-archived-noun="{{.ArchivedNoun}}"{{end}}>{{if .Total}}<form class="directory-filter" method="get" action="{{.Action}}" role="search"><label class="directory-search"><span class="directory-search-label">{{.Label}}</span><input type="search" name="q" value="{{.Query}}" aria-controls="{{.ID}}-table" autocomplete="off" spellcheck="false" data-directory-filter></label>{{if .Archived}}<label class="directory-archived"><input type="checkbox" name="archived" value="show"{{if .ShowArchived}} checked{{end}} data-directory-archived> Show {{.Archived}} {{.ArchivedNoun}}</label>{{end}}<button type="submit" class="directory-filter-go" data-directory-submit>Filter</button><a class="directory-filter-clear" href="{{.Action}}"{{if not .Filtered}} hidden{{end}}>Clear</a></form><div class="directory-scroll" role="region" aria-label="{{.Title}}" tabindex="0" data-directory-scroll><table class="directory-table" id="{{.ID}}-table"><caption data-directory-caption>{{.Caption}}</caption><thead><tr>{{range .Columns}}<th scope="col"{{if .Numeric}} class="numeric"{{else if .Wide}} class="wide"{{end}}>{{.Title}}</th>{{end}}</tr></thead><tbody data-directory-rows>{{range .Rows}}{{$row := .}}<tr{{if .Current}} class="current"{{end}}{{if .Hidden}} hidden{{end}} data-directory-row="{{.Key}}"{{if .Archived}} data-directory-archived-row{{end}} data-directory-text="{{.Text}}">{{range $index, $cell := .Cells}}{{if $index}}<td{{with $cell.ID}} id="{{.}}"{{end}}{{if $cell.Numeric}} class="numeric"{{end}}{{if $cell.Target}} data-directory-target="{{$cell.Target}}"{{end}}>{{template "directory-cell" $cell}}</td>{{else}}<th scope="row"{{if $cell.Target}} data-directory-target="{{$cell.Target}}"{{end}}>{{template "directory-cell" $cell}}{{with $row.Load}}<span class="directory-load" hx-get="{{.}}" hx-trigger="intersect once" hx-target="this" hx-swap="none" data-directory-load aria-hidden="true"></span>{{end}}</th>{{end}}{{end}}</tr>{{end}}</tbody></table></div><p class="directory-none" data-directory-none{{if or .Matches (not .Query)}} hidden{{end}} role="status">Nothing matches this filter.</p>{{else}}<p class="app-empty directory-growth">{{.Empty}}{{if .Command}} Run <code>{{.Command}}</code> to add the first one.{{end}}</p>{{end}}</div>{{end}}

{{define "directory-cell"}}{{if .Pending}}<span class="directory-pending" role="status" aria-label="Loading"><span class="surface-spinner" aria-hidden="true"></span></span>{{else if .Href}}<a href="{{.Href}}">{{.Text}}</a>{{else if .Gap}}<span class="directory-gap">{{.Text}}</span>{{else}}{{.Text}}{{end}}{{if .Note}} <small class="directory-note">{{.Note}}</small>{{end}}{{end}}
`
