package server

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
)

// layersCache keeps the layers of the current comparison generation. The
// comparison itself is cached by the snapshot; the layers add the Saga at the
// merge-base, so they are derived once per generation.
type layersCache struct {
	mutex sync.Mutex
	key   string
	value *changeview.Layers
	err   error
}

// layersResponse is /api/layers: how the reviewer was opened and, comparing,
// which records the change edited or affected. The page marks those records
// read-only; approvals happen only in the pull request's review.
type layersResponse struct {
	Mode     string   `json:"mode"`
	Against  string   `json:"against,omitempty"`
	Head     string   `json:"head"`
	BaseOID  string   `json:"base_oid,omitempty"`
	HeadOID  string   `json:"head_oid,omitempty"`
	Changed  []string `json:"changed"`
	Affected []string `json:"affected"`
	// DOM maps each Changed and Affected record to its element id, so the
	// page can mark it and quiet everything else.
	DOM map[string]string `json:"dom"`
}

func (a *app) layersFor(ctx context.Context, current *reviewSnapshot) (*changeview.Layers, error) {
	a.layers.mutex.Lock()
	defer a.layers.mutex.Unlock()
	a.cache.mutex.Lock()
	key := current.identity + "\x00" + a.cache.saga
	a.cache.mutex.Unlock()
	if a.layers.key == key && (a.layers.value != nil || a.layers.err != nil) {
		return a.layers.value, a.layers.err
	}
	resolver, err := coderesolve.New(ctx, a.sourceDir)
	if err != nil {
		return nil, err
	}
	defer resolver.Close()
	layers, _, err := changeview.Open(ctx, changeview.OpenOptions{
		SagaRoot: a.root, Document: current.document, Checkout: a.sourceDir,
		Changes: current.changes, Report: current.report, Resolver: resolver,
	})
	if err != nil && ctx.Err() != nil {
		// The request went away while git was running. That is a fact about
		// the request, not the comparison, so the next request derives again.
		return nil, err
	}
	a.layers.key, a.layers.value, a.layers.err = key, nil, err
	if err == nil {
		a.layers.value = &layers
	}
	return a.layers.value, a.layers.err
}

func (a *app) layersAPI(w http.ResponseWriter, r *http.Request) {
	a.writeHistorySurface(w, r, LayersSurfaceRequest())
}

func nativeLayersResponse(rng gitdiff.Range, layers *changeview.Layers) layersResponse {
	response := layersResponse{Mode: rng.Mode(), Against: rng.Against, Head: rng.HeadRevision(), Changed: []string{}, Affected: []string{}, DOM: map[string]string{}}
	if layers != nil {
		response.BaseOID, response.HeadOID = layers.BaseOID, layers.HeadOID
		for _, c := range layers.Changed {
			response.Changed = append(response.Changed, c.URN)
			response.DOM[c.URN] = domID(c.URN)
		}
		for _, c := range layers.Affected {
			response.Affected = append(response.Affected, c.URN)
			response.DOM[c.URN] = domID(c.URN)
		}
	}
	return response
}
func nativeChangeView(layers *changeview.Layers) changeView {
	titles := map[string]string{}
	for _, c := range layers.Changed {
		titles[c.URN] = c.Title
	}
	for _, c := range layers.Affected {
		titles[c.URN] = c.Title
	}
	return changeView{Layers: layers, Titles: titles}
}

// changeView is the Change tab: the three layers of the comparison.
type changeView struct {
	Layers *changeview.Layers
	Titles map[string]string
	// Reviews are the pull request reviews of the compared head. The layers
	// are read-only documentation; approval happens on these review slides.
	Reviews []reviewSummaryView
}

func (a *app) changePage(w http.ResponseWriter, r *http.Request) {
	a.writeHistorySurface(w, r, ChangeSurfaceRequest())
}

// historyView is one record's history in the drawer.
type historyView struct {
	History changeview.History
	Saga    string
}

func (a *app) historyPage(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("target")
	if target == "" {
		http.Error(w, "target is required", http.StatusBadRequest)
		return
	}
	a.writeHistorySurface(w, r, HistorySurfaceRequest(target))
}

// openingLabel describes how the reviewer was opened, for the shell.
func openingLabel(rng gitdiff.Range) string {
	if rng.Observe() {
		return "Observing " + rng.HeadRevision()
	}
	return "Comparing " + rng.HeadRevision() + " against " + rng.Against
}

func shortCommit(value string) string {
	if len(value) > 12 && !strings.ContainsAny(value, "/~^") {
		return value[:12]
	}
	return value
}
