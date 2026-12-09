package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// SurfaceFragmentWrapper is the missing native /api/fragment family. Ordinary
// narrative retains its existing request, input schema, renderer and cache key.
const SurfaceFragmentWrapper SurfaceKind = "fragment-wrapper"

type FragmentWrapperArgs struct {
	Target string `json:"target"`
}

func (a FragmentWrapperArgs) canonicalSurfaceArgs() ([]byte, error) {
	return (NarrativeArgs{Target: a.Target}).canonicalSurfaceArgs()
}
func FragmentWrapperRequest(target string) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceFragmentWrapper, Representation: RepresentationCore, LogicalPath: "/api/fragment", CanonicalArgs: FragmentWrapperArgs{Target: target}}
}

type fragmentWrapperLandmark struct {
	Landmark saga.Landmark
	HasCode  bool
	Item     *saga.ItemManifest
}
type fragmentWrapperInputs struct {
	Fragment  saga.Fragment
	HasCode   bool
	Slide     *saga.SlideManifest
	Diagram   *saga.DiagramSource
	Landmarks []fragmentWrapperLandmark
	Body      []byte
	Notes     []byte
	Stories   *fragmentWrapperStories
	// Actual receipts retain native provenance and deferred checks. Resources
	// keep their independent asset fingerprints; consumed wrapper checks join
	// this parent key. URLs without producer resource receipts are refused.
	Assets []fragmentWrapperAsset
}

func (i fragmentWrapperInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	// Each resource retains its own asset key and expected inputs. Native asset
	// dependency closure can include unconsumed package siblings; changing those
	// must not invalidate wrapper HTML. Entry bytes are already owned in Body.
	// Checks actually performed by this wrapper remain part of its preimage.
	var checks []requirements.InventoryVisualInputs
	for _, asset := range i.Assets {
		if asset.Inputs.InventoryVisual != nil {
			checks = append(checks, *asset.Inputs.InventoryVisual)
		}
	}
	i.Assets = nil
	raw, e := json.Marshal(struct {
		Native fragmentWrapperInputs
		Checks []requirements.InventoryVisualInputs
	}{i, checks})
	return []fragmentcache.InputValue{{Name: "native-fragment-wrapper-v1", Value: raw}}, e
}
func fragmentWrapperRenderer() fragmentcache.Renderer {
	return fragmentcache.Renderer{ID: "native-fragment-wrapper/" + rendererIdentity + "/" + diagram.Renderer, FormatVersion: 1}
}

// Dataset is detached from selected roots and original object readers. Describe
// and hit dependency discovery require no callback, rendering or rediscovery.
type FragmentWrapperDataset struct{ entries []fragmentWrapperInputs }
type FragmentWrapperSurfaceProducer struct {
	Dataset  *FragmentWrapperDataset
	Template *template.Template
	// CaptureReads supplies accepted peer requests such as the native compact
	// deprecation target/children read. It must use captured peer data only.
	CaptureReads func(context.Context, CapturedViewContext, FragmentWrapperArgs) ([]SurfaceRequest, error)
	project      func(fragmentWrapperInputs) (*fragmentView, error)
}

var _ SurfaceProducer = FragmentWrapperSurfaceProducer{}
var _ ReadSurfaceCatalog = FragmentWrapperSurfaceProducer{}

func (d *FragmentWrapperDataset) Producer() FragmentWrapperSurfaceProducer {
	return FragmentWrapperSurfaceProducer{Dataset: d}
}
func (p FragmentWrapperSurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, r SurfaceRequest) (SurfaceSpec, error) {
	if e := ctx.Err(); e != nil {
		return SurfaceSpec{}, e
	}
	a, ok := r.CanonicalArgs.(FragmentWrapperArgs)
	if !ok || r.Kind != SurfaceFragmentWrapper || r.Representation != RepresentationCore || r.LogicalPath != "/api/fragment" {
		return SurfaceSpec{}, fmt.Errorf("unsupported native fragment wrapper selection")
	}
	if _, e := r.canonical(); e != nil {
		return SurfaceSpec{}, e
	}
	if p.Dataset == nil {
		return SurfaceSpec{}, fmt.Errorf("fragment wrapper requires captured dataset")
	}
	for _, entry := range p.Dataset.entries {
		if entry.Fragment.Target != a.Target {
			continue
		}
		raw, e := json.Marshal(entry)
		if e != nil {
			return SurfaceSpec{}, e
		}
		var owned fragmentWrapperInputs
		if e = json.Unmarshal(raw, &owned); e != nil {
			return SurfaceSpec{}, e
		}
		reads, e := owned.reads()
		if e != nil {
			return SurfaceSpec{}, e
		}
		if p.CaptureReads != nil {
			peers, e := p.CaptureReads(ctx, view, a)
			if e != nil {
				return SurfaceSpec{}, e
			}
			reads = append(reads, peers...)
		}
		return NewSurfaceSpec(r, owned, fragmentWrapperRenderer(), reads)
	}
	return SurfaceSpec{}, &selectionError{status: 404, message: "unknown fragment"}
}
func (p FragmentWrapperSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if e := ctx.Err(); e != nil {
		return SurfaceResponse{}, e
	}
	i, ok := spec.OwnedInputs.(fragmentWrapperInputs)
	a, typed := spec.CanonicalArgs.(FragmentWrapperArgs)
	if !ok || !typed || a.Target != i.Fragment.Target || spec.Kind != SurfaceFragmentWrapper || spec.Representation != RepresentationCore || spec.LogicalPath != "/api/fragment" {
		return SurfaceResponse{}, fmt.Errorf("invalid native fragment wrapper inputs")
	}
	for _, asset := range i.Assets {
		if asset.Inputs.InventoryVisual != nil {
			if e := asset.Inputs.InventoryVisual.ValidateRendered(); e != nil {
				return SurfaceResponse{}, e
			}
		}
	}
	project := p.project
	if project == nil {
		project = projectFragmentWrapper
	}
	view, e := project(i)
	if e != nil {
		return SurfaceResponse{}, e
	}
	tmpl := p.Template
	if tmpl == nil {
		tmpl, e = newPageTemplate()
		if e != nil {
			return SurfaceResponse{}, e
		}
	}
	var body bytes.Buffer
	if e = tmpl.ExecuteTemplate(&body, "fragment", view); e != nil {
		// Match renderHTML after the native incremental headers were written;
		// partial template bytes never escape and failures receive no descriptor.
		return SurfaceResponse{Completion: SurfaceFailed, Status: 500, MediaType: "text/plain; charset=utf-8", Body: []byte("The explanation could not be rendered.\n"), Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}, {Name: fragmentcache.HeaderContentTypeOptions, Value: "nosniff"}}}, e
	}
	if e = ctx.Err(); e != nil {
		return SurfaceResponse{}, e
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: body.Bytes(), MediaType: "text/html; charset=utf-8", Status: 200, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}}, nil
}
func projectFragmentWrapper(i fragmentWrapperInputs) (*fragmentView, error) {
	f := i.Fragment
	f.HasCode, f.SlideMeta, f.Diagram = i.HasCode, i.Slide, i.Diagram
	f.Landmarks = nil
	for _, m := range i.Landmarks {
		l := m.Landmark
		l.HasCode, l.ItemMeta = m.HasCode, m.Item
		f.Landmarks = append(f.Landmarks, l)
	}
	view := makeFragmentViewBase(&f, viewScope{})
	var source *diagram.Document
	if len(i.Notes) > 0 {
		if decoded, e := diagram.Decode(i.Notes); e == nil {
			source = &decoded
		}
	}
	applyFragmentContent(view, slideNotesFromSource(source, view.DOMID), i.Body, true)
	if i.Stories != nil {
		if e := i.Stories.decorate(view); e != nil {
			return nil, e
		}
	}
	return view, nil
}
func (p FragmentWrapperSurfaceProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	i, ok := spec.OwnedInputs.(fragmentWrapperInputs)
	if !ok {
		return nil, fmt.Errorf("invalid native fragment wrapper inputs")
	}
	return i.reads()
}
func (p FragmentWrapperSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if p.Dataset == nil || yield == nil {
		return fmt.Errorf("fragment wrapper catalog requires dataset and visitor")
	}
	for _, entry := range p.Dataset.entries {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := yield(CatalogSurface{Request: FragmentWrapperRequest(entry.Fragment.Target), Use: ReadSurfaceUtility}); e != nil {
			return e
		}
	}
	return ctx.Err()
}
func (d *FragmentWrapperDataset) RequestsForNeeds(needs []ProductFragmentWrapperNeed) ([]SurfaceRequest, error) {
	if d == nil {
		return nil, fmt.Errorf("fragment needs require captured dataset")
	}
	var reads []SurfaceRequest
	for _, need := range needs {
		found := false
		for _, entry := range d.entries {
			if entry.Fragment.Target == need.Target && entry.Fragment.MediaType == need.MediaType {
				reads = append(reads, FragmentWrapperRequest(need.Target))
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("uncaptured native fragment wrapper %s (%s)", need.Target, need.MediaType)
		}
	}
	return reads, nil
}
