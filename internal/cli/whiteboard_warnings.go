package cli

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type whiteboardWarning struct {
	Element string `json:"element"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Reporting only: notes can contain Markdown links, autolinks, references, HTML,
// or plain URLs. Inspect URLs independently of their Markdown presentation and
// never rewrite notes or infer a code selector from a repository URL.
var whiteboardNoteURLs = regexp.MustCompile("https?://[^\\s<>\\\"`]+")

func whiteboardNoteWarnings(doc diagram.Document, repository string) []whiteboardWarning {
	remote := repository
	if strings.HasPrefix(remote, "git@") {
		remote = "https://" + strings.Replace(strings.TrimPrefix(remote, "git@"), ":", "/", 1)
	}
	source, _ := url.Parse(strings.TrimSuffix(remote, ".git"))
	warnings := []whiteboardWarning{}
	for _, e := range doc.Elements {
		for _, raw := range whiteboardNoteURLs.FindAllString(e.Note, -1) {
			link, err := url.Parse(strings.TrimRight(raw, ").,;]"))
			if err != nil {
				continue
			}
			known := false
			switch strings.ToLower(link.Hostname()) {
			case "github.com", "gitlab.com", "bitbucket.org":
				known = len(strings.Split(strings.Trim(link.Path, "/"), "/")) >= 2
			}
			if source != nil && source.Host != "" && strings.EqualFold(link.Host, source.Host) && (link.Path == source.Path || strings.HasPrefix(link.Path, strings.TrimSuffix(source.Path, "/")+"/")) {
				known = true
			}
			if !known {
				continue
			}
			warnings = append(warnings, whiteboardWarning{Element: e.ID, Code: "repository_link_in_note", Message: "Repository link in note: pin exact code in this element's evidence so it opens in the drawer and becomes stale when code changes. Notes remain valid; no link was rewritten."})
			break
		}
	}
	return warnings
}

// Intent is an authored claim, independent of story lifecycle. These mismatches
// are prompts to reassess, never validation errors or automatic state changes.
func whiteboardIntentWarnings(description diagram.CompositionDescription, records requirements.Document) []whiteboardWarning {
	warnings := []whiteboardWarning{}
	seen := map[string]bool{}
	for _, i := range append(description.Elements, description.Connections...) {
		if seen[i.Path] || len(i.Stories) == 0 {
			continue
		}
		seen[i.Path] = true
		allUnbuilt, allAccepted := true, true
		for _, target := range i.Stories {
			parts := strings.Split(target, ":")
			story := records.FindStory(parts[4])
			if parts[2] != records.SagaID || story == nil || story.CurrentLifecycle == nil || story.LifecycleConflict() {
				allUnbuilt = false
				allAccepted = false
				continue
			}
			state := story.CurrentLifecycle.State
			allUnbuilt = allUnbuilt && (state == requirements.StateProposed || state == requirements.StateDeferred || state == requirements.StateRejected)
			allAccepted = allAccepted && state == requirements.StateAccepted
		}
		if i.Intent == "implemented" && allUnbuilt {
			warnings = append(warnings, whiteboardWarning{Element: i.Path, Code: "implemented_only_unbuilt_stories", Message: "Implemented element links only proposed, deferred or rejected stories; reassess its intent or story links."})
		}
		if i.Intent == "proposed" && allAccepted && len(i.Element.Evidence)+len(i.Element.Selections) > 0 {
			warnings = append(warnings, whiteboardWarning{Element: i.Path, Code: "proposed_accepted_with_evidence", Message: "Proposed element links only accepted stories and carries code evidence; reassess whether it is implemented."})
		}
	}
	return warnings
}
