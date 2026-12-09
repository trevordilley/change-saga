package server

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

// A prototype is the fourth reading surface beside essays, decks, and
// whiteboards: an interactive HTML app a reader runs rather than reads. Its
// page frames one revision and lists the annotations that pin parts of it to
// stories and criteria. The app itself is served from /p/, on the same opaque
// sandboxed origin as an interactive slide, so it runs its own scripts but
// cannot reach the reviewer that frames it, even when opened in its own tab.

func prototypeHref(id string) string { return "/prototypes/" + url.PathEscape(id) }

// prototypeFileHref is where one revision's files are served. Relative links
// inside the app resolve beneath it, so its own assets load as authored.
func prototypeFileHref(id, revision, entry string) string {
	return "/p/" + url.PathEscape(id) + "/" + url.PathEscape(revision) + "/" + entry
}

type prototypePageView struct {
	ID        string
	Target    string
	Title     string
	State     string
	FeatureID string
	Feature   traceLink
	Conflict  bool
	// FrameURL is the sandboxed app; OpenURL opens the same app in its own
	// tab. Both are empty for a prototype that lives outside the Saga.
	FrameURL string
	OpenURL  string
	// ExternalURL is a prototype hosted elsewhere, shown as a link out.
	ExternalURL string
	// Location and Commit say where a repository-backed prototype lives.
	Location string
	Commit   string
	// Stale says why a repository-backed prototype no longer matches its pin.
	Stale       string
	Unavailable string
	Annotations []prototypeAnnotationView
}

type prototypeAnnotationView struct {
	ID         string
	Rationale  string
	Selector   string
	Target     traceLink
	Revision   string
	OnRevision bool
}

func (a *app) prototypePage(ctx context.Context, graph *appGraph, sagaID, id, requested string) (*prototypePageView, error) {
	document, note := a.prototypeDocument(sagaID)
	if note != "" {
		return nil, fmt.Errorf("The prototypes %s.", note)
	}
	return makePrototypePage(graph, document, sagaID, id, requested, func(p prototypes.Prototype, r prototypes.Revision) prototypeSourceInputs {
		return a.capturePrototypeSource(ctx, document, p, r)
	}, document.ResolvePin)
}

func makePrototypePage(graph *appGraph, document prototypes.Document, sagaID, id, requested string, sourceInputs func(prototypes.Prototype, prototypes.Revision) prototypeSourceInputs, resolvePin func(string, string) (*prototypes.Prototype, *prototypes.Revision, error)) (*prototypePageView, error) {
	prototype := document.Find(id)
	if prototype == nil {
		return nil, errAppPageNotFound
	}
	target, _ := prototypes.PrototypeURN(sagaID, id)
	view := &prototypePageView{ID: id, Target: target, Title: id, FeatureID: prototype.Feature, Conflict: prototype.RevisionConflict()}
	if prototype.Feature != "" {
		view.Feature = graph.link(applayout.FeatureURN(sagaID, prototype.Feature))
	}
	current := ""
	if prototype.CurrentRevision != nil {
		current = prototype.CurrentRevision.ID
	}
	selected := current
	var pinError error
	if requested != "" {
		if !currentrecord.ValidDigest(requested) {
			return nil, fmt.Errorf("use a Git commit to view historical documentation")
		}
		var pinned *prototypes.Revision
		prototype, pinned, pinError = resolvePin(target, requested)
		if pinError == nil {
			selected = pinned.ID
		} else {
			selected = ""
			view.Unavailable = "The exact saved prototype is unavailable. Nothing was substituted."
		}
	}
	if revision := prototype.Revision(selected); revision != nil {
		view.Title, view.State = revision.Title, string(revision.State)
		source := projectPrototypeSource(*prototype, *revision, sourceInputs(*prototype, *revision))
		view.FrameURL, view.OpenURL, view.ExternalURL = source.FrameURL, source.OpenURL, source.ExternalURL
		view.Location, view.Commit, view.Stale, view.Unavailable = source.Location, source.Commit, source.Stale, source.Unavailable
	} else if pinError == nil {
		view.Unavailable = "Legacy prototype content is ambiguous. Preserve the files in Git and select complete current content explicitly."
	}
	selectedURN, _ := prototypes.RevisionURN(sagaID, id, selected)
	for _, annotation := range document.Annotations {
		if annotation.Prototype != target {
			continue
		}
		row := prototypeAnnotationView{
			ID: annotation.ID, Rationale: annotation.Rationale, Selector: prototypeSelectorLabel(annotation.Selector),
			Target: graph.link(annotation.Target), OnRevision: annotation.PrototypeRevision == "" || annotation.PrototypeRevision == selectedURN,
		}
		if selectedRevision := prototype.Revision(selected); annotation.PrototypeContentDigest != "" {
			row.OnRevision = selectedRevision != nil && annotation.PrototypeContentDigest == selectedRevision.Source.ContentDigest
			row.Revision = annotation.PrototypeContentDigest
		}
		if revision := annotation.PrototypeRevision; revision != "" {
			row.Revision = revision
		}
		view.Annotations = append(view.Annotations, row)
	}
	return view, nil
}

// prototypeSelectorLabel names the part of the app an annotation points at.
func prototypeSelectorLabel(selector prototypes.Selector) string {
	switch selector.Kind {
	case prototypes.SelectorElement:
		return "#" + selector.ElementID
	case prototypes.SelectorText:
		return "“" + selector.ExactText + "”"
	case prototypes.SelectorRegion:
		if region := selector.Region; region != nil {
			return fmt.Sprintf("region %.0f%%, %.0f%%", region.X*100, region.Y*100)
		}
		return "region"
	case prototypes.SelectorProvider:
		return "provider node " + selector.ProviderID
	}
	return string(selector.Kind)
}

// prototypeFile serves one file of one prototype revision. The response
// carries the authored-content policy, whose sandbox directive gives it an
// opaque origin wherever it loads: framed in the page or opened in its own
// tab, the app's scripts run but can neither read the reviewer nor call it.
func (a *app) prototypeFile(w http.ResponseWriter, r *http.Request) {
	index, validation, err := a.sagaFiles(r.Context()).mutation()
	if err != nil || !validation.Valid {
		http.Error(w, "The saga could not be loaded. Run change-saga validate for details.", http.StatusInternalServerError)
		return
	}
	document, note := a.prototypeDocument(index.Manifest.ID)
	if note != "" {
		http.Error(w, "The prototypes "+note+".", http.StatusInternalServerError)
		return
	}
	prototype := document.Find(r.PathValue("prototype"))
	if prototype == nil {
		http.NotFound(w, r)
		return
	}
	revisionID := r.PathValue("revision")
	revision := prototype.Revision(revisionID)
	if strings.HasPrefix(revisionID, "sha256-") {
		target, _ := prototypes.PrototypeURN(document.SagaID, prototype.Identity.ID)
		var err error
		prototype, revision, err = document.ResolvePin(target, "sha256:"+strings.TrimPrefix(revisionID, "sha256-"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	if revision == nil {
		http.NotFound(w, r)
		return
	}
	if err := document.CheckFiles(*prototype, *revision); err != nil {
		http.NotFound(w, r)
		return
	}
	rel := path.Clean("/" + r.PathValue("path"))[1:]
	if rel == "" || hasReservedPart(filepath.FromSlash(rel)) {
		http.Error(w, "invalid prototype path", http.StatusBadRequest)
		return
	}
	switch revision.Source.Kind {
	case prototypes.SourceHTML:
		a.servePrototypePackageFile(w, r, document, *prototype, revision.ID, rel)
	case prototypes.SourceRepo:
		// The package is read as pinned, from its commit, so a revision shows
		// what it recorded even after the files move on.
		data, ok := prototypes.ReadRepoFile(r.Context(), a.sourceDir, revision.Source, rel)
		if !ok {
			http.NotFound(w, r)
			return
		}
		writePrototypeFile(w, r, rel, data, time.Time{})
	default:
		http.NotFound(w, r)
	}
}

// servePrototypePackageFile serves a file stored inside the revision's
// html/ package. The package is digest-checked when it loads, so its bytes
// are the ones the revision pinned.
func (a *app) servePrototypePackageFile(w http.ResponseWriter, r *http.Request, document prototypes.Document, prototype prototypes.Prototype, revisionID, rel string) {
	if rel != "html" && !strings.HasPrefix(rel, "html/") {
		http.NotFound(w, r)
		return
	}
	dir, err := document.RevisionDir(prototype, revisionID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	root := filepath.Join(dir, "html")
	full := filepath.Join(dir, filepath.FromSlash(rel))
	realRoot, rootErr := filepath.EvalSymlinks(root)
	realPath, pathErr := filepath.EvalSymlinks(full)
	if rootErr != nil || pathErr != nil {
		http.NotFound(w, r)
		return
	}
	if within, err := filepath.Rel(realRoot, realPath); err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		http.Error(w, "prototype file escapes its package", http.StatusForbidden)
		return
	}
	data, err := os.ReadFile(realPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(realPath)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	writePrototypeFile(w, r, realPath, data, info.ModTime())
}

func writePrototypeFile(w http.ResponseWriter, r *http.Request, name string, data []byte, modified time.Time) {
	w.Header().Set("Content-Security-Policy", authoredContentPolicy)
	if contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, filepath.Base(name), modified, bytes.NewReader(data))
}

// The full page and in-canvas node share source selection, disclosures and URLs.
func (a *app) prototypeSourceView(ctx context.Context, document prototypes.Document, prototype prototypes.Prototype, revision prototypes.Revision) prototypePageView {
	return projectPrototypeSource(prototype, revision, a.capturePrototypeSource(ctx, document, prototype, revision))
}

// prototypeSourceInputs owns native availability observations, not rendered framing.
type prototypeSourceInputs struct {
	PackageUnavailable, RepoUnavailable bool
	RepoStale                           string
}

func (a *app) capturePrototypeSource(ctx context.Context, document prototypes.Document, prototype prototypes.Prototype, revision prototypes.Revision) prototypeSourceInputs {
	return a.capturePrototypeSourceAt(ctx, document, prototype, revision, "HEAD")
}

func (a *app) capturePrototypeSourceAt(ctx context.Context, document prototypes.Document, prototype prototypes.Prototype, revision prototypes.Revision, head string) prototypeSourceInputs {
	inputs := prototypeSourceInputs{PackageUnavailable: document.CheckFiles(prototype, revision) != nil}
	if revision.Source.Kind == prototypes.SourceRepo && !inputs.PackageUnavailable {
		_, ok := prototypes.ReadRepoFile(ctx, a.sourceDir, revision.Source, revision.Source.RepoEntry())
		inputs.RepoUnavailable = !ok
		if ok {
			inputs.RepoStale = prototypes.RepoStaleness(ctx, a.sourceDir, revision.Source, head)
		}
	}
	return inputs
}

func projectPrototypeSource(prototype prototypes.Prototype, revision prototypes.Revision, inputs prototypeSourceInputs) prototypePageView {
	view := prototypePageView{}
	if prototype.CurrentRevision == nil {
		view.Stale = "Current prototype content is ambiguous."
	} else {
		current, _ := currentrecord.Digest(*prototype.CurrentRevision)
		pinned, _ := currentrecord.Digest(revision)
		if current != pinned {
			view.Stale = "Stale reference: this is the exact saved prototype; the registered prototype has changed."
		}
		if prototype.CurrentRevision.State == prototypes.StateRetired {
			view.Stale += " The registered prototype is retired."
		}
	}
	if revision.State == prototypes.StateRetired {
		view.Stale += " This saved prototype is retired."
	}
	if inputs.PackageUnavailable {
		view.Unavailable = "The saved prototype package is missing or unsafe. Nothing was substituted."
		return view
	}
	switch revision.Source.Kind {
	case prototypes.SourceHTML:
		view.FrameURL = prototypeFileHref(prototype.Identity.ID, revision.ID, revision.Source.Entrypoint)
	case prototypes.SourceRepo:
		view.Location, view.Commit = revision.Source.Entrypoint, shortCommit(revision.Source.Commit)
		if inputs.RepoUnavailable {
			view.Unavailable = "The exact repository source is missing. Nothing was substituted."
			return view
		}
		view.FrameURL = prototypeFileHref(prototype.Identity.ID, revision.ID, revision.Source.RepoEntry())
		if stale := inputs.RepoStale; stale != "" {
			view.Stale += " " + stale
		}
	case prototypes.SourceExternal:
		view.ExternalURL = revision.Source.URL
	case prototypes.SourceEmbed:
		view.ExternalURL = revision.Source.FallbackURL
	default:
		view.Unavailable = "This prototype source cannot be shown here."
	}
	view.OpenURL = view.FrameURL
	view.Stale = strings.TrimSpace(view.Stale)
	return view
}
