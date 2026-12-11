package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SurfacePinnedCode SurfaceKind = "pinned-code"

var ErrPinnedCodeProvisional = errors.New("code resolution is provisional")

// PinnedCodeArgs selects an authored owner, never arbitrary source or checkout
// paths. Documentation requests describe the code panel within that inspector;
// its complete inspector is composed by the inspector family.
type PinnedCodeArgs struct {
	Target        string `json:"target,omitempty"`
	Plan          string `json:"plan,omitempty"`
	Task          string `json:"task,omitempty"`
	Reference     int    `json:"reference,omitempty"`
	ContentDigest string `json:"content_digest,omitempty"`
	Interaction   string `json:"interaction,omitempty"`
	Relationship  string `json:"relationship,omitempty"`
	Item          string `json:"item,omitempty"`
	Board         string `json:"board,omitempty"`
	Element       string `json:"element,omitempty"`
	Panel         string `json:"panel,omitempty"`
	Saved         bool   `json:"saved,omitempty"`
}

func (a PinnedCodeArgs) canonicalSurfaceArgs() ([]byte, error) {
	for _, value := range []string{a.Target, a.Plan, a.Task, a.ContentDigest, a.Interaction, a.Relationship, a.Item, a.Board, a.Element, a.Panel} {
		if strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\x00") {
			return nil, fmt.Errorf("invalid code owner selection")
		}
	}
	if a.Reference < 0 {
		return nil, fmt.Errorf("invalid code reference index")
	}
	return json.Marshal(a)
}

func PinnedCodeSurfaceRequest(path string, args PinnedCodeArgs) SurfaceRequest {
	return SurfaceRequest{Kind: SurfacePinnedCode, Representation: RepresentationInspector, LogicalPath: path, CanonicalArgs: args}
}

// PinnedCodeSurfaceInputs owns all source bytes and semantic metadata. The
// comparison member is a summary's native atoms only, never a diff window.
type PinnedCodeSurfaceInputs struct {
	Code                  CapturedCode
	Blobs                 []CapturedCodeBlob
	Title, Target, Commit string
	TaskRow               taskCodeRow
	Diagram               *CapturedDiagramCode
	ReadPanels            []PinnedCodeArgs
	Comparison            *CapturedAttachedCode
	Selections            *CapturedItemSelections
	InventoryVisuals      []requirements.InventoryVisualInputs
}

type CapturedAttachedCode struct {
	Provisional                          bool
	BaseOID, HeadOID, AttributesIdentity string
	Evidence                             []saga.CodeFile
	Matched, Full                        []gitdiff.Atom
}

func (i PinnedCodeSurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	// Keep exact capture provenance in OwnedInputs, but key only typed values
	// consumed by native projection. A new unchanged viewed commit must not
	// invalidate a drawer; rendered stale reasons and labels remain inputs.
	var selections *capturedSelectionRenderInputs
	if i.Selections != nil {
		value := capturedSelectionRenderInputs{View: i.Selections.View}
		for _, selected := range i.Selections.Selected {
			value.Selected = append(value.Selected, selected.nativeRenderInputs())
		}
		selections = &value
	}
	encoded, err := json.Marshal(struct {
		Code                  capturedCodeRenderInputs
		Provisional           bool
		Blobs                 []CapturedCodeBlob
		Title, Target, Commit string
		TaskRow               taskCodeRow
		Diagram               *CapturedDiagramCode
		ReadPanels            []PinnedCodeArgs
		Comparison            *CapturedAttachedCode
		Selections            *capturedSelectionRenderInputs
	}{i.Code.nativeRenderInputs(), pinnedInputsProvisional(i), i.Blobs, i.Title, i.Target, i.Commit, i.TaskRow, i.Diagram, i.ReadPanels, i.Comparison, selections})
	if err != nil {
		return nil, err
	}
	values := []fragmentcache.InputValue{{Name: "pinned-code", Value: encoded}}
	if len(i.InventoryVisuals) > 0 {
		visuals, err := json.Marshal(i.InventoryVisuals)
		if err != nil {
			return nil, err
		}
		values = append(values, fragmentcache.InputValue{Name: "pinned-inventory-visuals", Value: visuals})
	}
	return values, nil
}

// PinnedCodeSurfaceProducer uses the native capture/projection and templates.
// SourceRoot is a borrowed native Git command locator used only in Describe;
// selected callers must pass their callback context with it. Object reads use
// CapturedViewContext.CodeResolver from the original repository instead.
type PinnedCodeSurfaceProducer struct {
	// inventory is paired and borrowed only during capture. Completed specs
	// retain every consumed owned visual check, never the native reader.
	inventory  *requirements.InventoryCapture
	Document   *saga.Saga
	Template   *template.Template
	SourceRoot string
	Range      gitdiff.Range
	// Live requests preserve native provisional diagnostics; complete selected
	// preparation leaves this false and fails on unavailable exact objects.
	AllowUnavailable bool
	live             *app
}

var _ SurfaceProducer = PinnedCodeSurfaceProducer{}
var _ ReadSurfaceCatalog = PinnedCodeSurfaceProducer{}

func (p PinnedCodeSurfaceProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(PinnedCodeArgs)
	if !ok || request.Kind != SurfacePinnedCode || request.Representation != RepresentationInspector || p.Document == nil {
		return SurfaceSpec{}, fmt.Errorf("unsupported pinned code surface")
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if view.SourceCommit != "" {
		p.Range = gitdiff.Range{Head: view.SourceCommit}
		if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison {
			p.Range = gitdiff.Range{Against: view.Snapshot.Comparison.Base, Head: view.Snapshot.Comparison.Head}
		}
	}
	input := PinnedCodeSurfaceInputs{Target: args.Target}
	var refs []coderef.Reference
	subject, pinned, notes := "record", false, false
	switch request.LogicalPath {
	case "/api/reference-code":
		if args != (PinnedCodeArgs{Target: args.Target}) || args.Target == "" {
			return SurfaceSpec{}, fmt.Errorf("invalid reference-code selection")
		}
		var documented []documentedCode
		if p.live != nil {
			_, records, err := p.live.observeGraph(ctx)
			if err != nil {
				return SurfaceSpec{}, err
			}
			documented = records
		} else {
			var err error
			documented, err = p.documentedCode(ctx)
			if err != nil {
				return SurfaceSpec{}, err
			}
		}
		found := false
		for _, record := range documented {
			if record.target == args.Target {
				refs = record.references
				found = true
				break
			}
		}
		if !found && p.live != nil {
			owners, err := p.documentedCode(ctx)
			if err != nil {
				return SurfaceSpec{}, err
			}
			for _, owner := range owners {
				if owner.target == args.Target {
					refs, found = owner.references, true
					break
				}
			}
		}
		if !found {
			return SurfaceSpec{}, &selectionError{status: 404, message: "no documented code for this target"}
		}
	case "/api/target-code":
		if args != (PinnedCodeArgs{Target: args.Target}) || args.Target == "" {
			return SurfaceSpec{}, fmt.Errorf("invalid target-code selection")
		}
		var found bool
		input.Title, found = narrativeTargetTitle(p.Document.Section, args.Target)
		if !found {
			return SurfaceSpec{}, &selectionError{status: 400, message: "unknown narrative target"}
		}
		evidence, err := loadNarrativeEvidence(p.Document, args.Target)
		if err != nil {
			return SurfaceSpec{}, err
		}
		for _, file := range evidence {
			refs = append(refs, file.References...)
		}
		if !p.Range.Observe() {
			a := p.live
			if a == nil {
				a = &app{root: p.Document.Root, sourceDir: p.SourceRoot, rng: p.Range}
			}
			selected, err := a.selectTargetCode(ctx, p.Document, args.Target, "")
			if err != nil {
				return SurfaceSpec{}, err
			}
			if view.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison && (selected.changes.BaseOID != view.Snapshot.Comparison.Base || selected.changes.HeadOID != view.Snapshot.Comparison.Head) {
				return SurfaceSpec{}, fmt.Errorf("native code summary did not preserve selected exact comparison bounds")
			}
			identityRoot, identityErr := gitexec.TopLevel(ctx, p.SourceRoot)
			var identity string
			if identityErr == nil {
				identity, identityErr = gitdiff.ComparisonIdentity(ctx, identityRoot, selected.changes.BaseOID, selected.changes.HeadOID)
			}
			if identityErr != nil && !p.AllowUnavailable {
				return SurfaceSpec{}, fmt.Errorf("required code summary context is unavailable")
			}
			input.Comparison = &CapturedAttachedCode{BaseOID: selected.changes.BaseOID, HeadOID: selected.changes.HeadOID, AttributesIdentity: identity, Provisional: identityErr != nil, Evidence: selected.evidence, Matched: selected.matched, Full: selected.changes.Atoms}
		}
	case "/api/task-code":
		if args != (PinnedCodeArgs{Plan: args.Plan, Task: args.Task, Reference: args.Reference}) {
			return SurfaceSpec{}, fmt.Errorf("invalid task-code selection")
		}
		plan := p.Document.FindPlan(args.Plan)
		if plan == nil {
			return SurfaceSpec{}, &selectionError{status: 404, message: "This Plan no longer exists."}
		}
		task := plan.FindTask(args.Task)
		if task == nil {
			return SurfaceSpec{}, &selectionError{status: 404, message: "This Task no longer exists."}
		}
		if args.Reference >= len(task.Code) {
			return SurfaceSpec{}, &selectionError{status: 404, message: "This Task no longer has that code reference."}
		}
		refs = []coderef.Reference{task.Code[args.Reference]}
		input.Title, input.Target, input.Commit, input.TaskRow = task.Title, task.Target, refs[0].Commit, taskCodeRows(plan, task)[args.Reference]
		subject, pinned, notes = "task", true, true
	case "/api/whiteboard-element":
		var err error
		refs, subject, input, err = p.captureWhiteboardCode(ctx, view, args)
		if err != nil {
			return SurfaceSpec{}, err
		}
		pinned, notes = true, true
	case "/api/diagram-annotation":
		var err error
		refs, subject, input, err = p.captureDiagramCode(ctx, view, args)
		if err != nil {
			return SurfaceSpec{}, err
		}
		pinned, notes = true, true
	case "/api/documentation":
		captured, err := p.codeInventory(view)
		if err != nil {
			return SurfaceSpec{}, err
		}
		inventory := captured.Inventory
		input.InventoryVisuals = captured.Visuals
		pin := saga.DocumentationLink{Target: args.Target, Revision: args.ContentDigest}
		record := inventory.Find(pin.Target)
		if record == nil {
			return SurfaceSpec{}, fmt.Errorf("missing pinned definition")
		}
		revision := record.Revision(pin.Revision)
		if revision == nil {
			return SurfaceSpec{}, fmt.Errorf("missing pinned definition revision")
		}
		evidence := revision.Code
		subject = record.Kind
		pinned = record.Kind == requirements.KindDataEntity
		notes = true
		if args.Interaction != "" && args.Relationship != "" {
			return SurfaceSpec{}, fmt.Errorf("ambiguous code panel")
		}
		if args.Interaction != "" {
			found := false
			for _, edge := range revision.Interactions {
				if edge.ID == args.Interaction {
					evidence = edge.Code
					found = true
					break
				}
			}
			if !found {
				return SurfaceSpec{}, fmt.Errorf("missing pinned interaction")
			}
			subject = "interaction"
			pinned = false
		}
		if args.Relationship != "" {
			found := false
			for _, edge := range revision.Relationships {
				if edge.ID == args.Relationship {
					evidence = edge.Code
					found = true
					break
				}
			}
			if !found {
				return SurfaceSpec{}, fmt.Errorf("missing pinned relationship")
			}
			subject = "relationship"
			pinned = true
		}
		if args.Plan != "" || args.Task != "" || args.Reference != 0 || args.Board != "" || args.Element != "" || args.Panel != "" || args.Saved {
			return SurfaceSpec{}, fmt.Errorf("invalid documentation code selection")
		}
		refs = requirements.References(evidence)
		if args.Relationship == "" && args.Interaction == "" {
			for _, edge := range revision.Interactions {
				input.ReadPanels = append(input.ReadPanels, PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Interaction: edge.ID})
			}
			for _, edge := range revision.Relationships {
				input.ReadPanels = append(input.ReadPanels, PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Relationship: edge.ID})
			}
		}
		if args.Item != "" {
			selected, err := p.captureItemSelections(ctx, view, inventory, pin, args.Item)
			if err != nil {
				return SurfaceSpec{}, err
			}
			input.Selections = selected
		}
	default:
		return SurfaceSpec{}, fmt.Errorf("unsupported pinned code route")
	}
	input.Code = CapturedCode{Subject: subject, Pinned: pinned, Notes: notes}
	if len(refs) > 0 {
		resolver, head, close, err := p.codeContext(ctx, view)
		if err != nil {
			return SurfaceSpec{}, err
		}
		defer close()
		input.Code, err = captureCode(ctx, resolver, head, refs, subject, pinned, notes, !p.AllowUnavailable)
		if err != nil {
			return SurfaceSpec{}, err
		}
	}
	internCapturedBlobs(&input)
	// Marshal-detach all authored slices and atoms before the source lifetime ends.
	encoded, err := json.Marshal(input)
	if err != nil {
		return SurfaceSpec{}, err
	}
	var owned PinnedCodeSurfaceInputs
	if err = json.Unmarshal(encoded, &owned); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, owned, pinnedCodeRenderer(), nil)
}

func (p PinnedCodeSurfaceProducer) codeContext(ctx context.Context, view CapturedViewContext) (codeCaptureResolver, string, func(), error) {
	if view.CodeResolver != nil && view.SagaGitSource.Commit != "" && (p.SourceRoot == "" || !gitexec.UsesReadTree(ctx, p.SourceRoot)) {
		return nil, "", func() {}, fmt.Errorf("selected code capture requires the paired callback context and source root")
	}
	resolver := view.CodeResolver
	close := func() {}
	dir := firstNonEmptyString(view.OriginalSourceRepository, p.SourceRoot)
	if resolver == nil {
		var err error
		resolver, err = coderesolve.New(ctx, dir)
		if err != nil {
			if !p.AllowUnavailable {
				return nil, "", close, fmt.Errorf("required code repository is unavailable")
			}
			return nil, "", close, nil
		}
		close = resolver.Close
	}
	head := view.SourceCommit
	if head == "" {
		var err error
		head, err = resolveCommit(ctx, resolver.Repository(), firstNonEmptyString(p.Range.Head, "HEAD"))
		if err != nil && !p.AllowUnavailable {
			close()
			return nil, "", func() {}, fmt.Errorf("required source view commit is unavailable")
		}
	}
	if !p.AllowUnavailable {
		exists, err := resolver.CommitExists(ctx, head)
		if err != nil || !exists {
			close()
			return nil, "", func() {}, fmt.Errorf("required source view commit %s is unavailable", head)
		}
	}
	if view.CodeResolver != nil && p.SourceRoot != "" && gitexec.UsesReadTree(ctx, p.SourceRoot) {
		native, err := coderesolve.New(ctx, p.SourceRoot)
		if err != nil {
			close()
			return nil, "", func() {}, fmt.Errorf("selected native code resolution context is unavailable")
		}
		previousClose := close
		close = func() { native.Close(); previousClose() }
		return selectedCodeResolver{Resolver: resolver, native: native}, head, close, nil
	}
	return resolver, head, close, nil
}

func (p PinnedCodeSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	input, ok := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
	if !ok || spec.Kind != SurfacePinnedCode {
		return SurfaceResponse{}, fmt.Errorf("invalid pinned code inputs")
	}
	if err := preparePinnedInventoryVisuals(ctx, input.InventoryVisuals); err != nil {
		return SurfaceResponse{}, err
	}
	input.Code.Blobs = input.Blobs
	code := projectCapturedCode(input.Code)
	var selections *itemSelectionsView
	if input.Selections != nil {
		captured := *input.Selections
		captured.Selected = append([]CapturedCode(nil), captured.Selected...)
		for index := range captured.Selected {
			captured.Selected[index].Blobs = input.Blobs
		}
		selections = projectCapturedSelections(captured)
	}
	name := "reference-code"
	var data any = code
	switch spec.LogicalPath {
	case "/api/target-code":
		view := targetCodeView{DOMID: domID(input.Target), Target: input.Target, Title: input.Title}
		if input.Comparison == nil {
			view.ReferenceCount = len(input.Code.References)
			view.Observed = code
		} else {
			c := input.Comparison
			view.Attached = makeAttachedCodeView(input.Title, input.Target, c.Matched, c.Full, c.Evidence)
			if view.Attached != nil {
				view.ChangeCount = view.Attached.ChangeCount
			}
		}
		name, data = "target-code", view
	case "/api/task-code":
		name, data = "task-code", taskCodeView{taskCodeRow: input.TaskRow, Title: input.Title, Target: input.Target, Commit: input.Commit, Observed: code}
	case "/api/documentation":
		name = "documentation-code"
	case "/api/diagram-annotation", "/api/whiteboard-element":
		if input.Diagram == nil {
			return SurfaceResponse{}, fmt.Errorf("missing captured diagram code metadata")
		}
		metadata := input.Diagram
		var scope *diagramERDScope
		if metadata.Scope != nil {
			copy := *metadata.Scope
			copy.Groups = append([]diagramEvidenceGroup(nil), copy.Groups...)
			for index := range copy.Groups {
				copy.Groups[index].Code = code[index : index+1]
			}
			scope = &copy
		}
		name, data = "diagram-annotation-code", diagramAnnotationCodeView{targetCodeView: targetCodeView{DOMID: metadata.DOMID, Target: input.Target, Title: input.Title, ReferenceCount: metadata.ReferenceCount, Observed: code}, Scope: scope, Selections: selections}
	}
	tmpl := p.Template
	if tmpl == nil || spec.LogicalPath == "/api/task-code" {
		tmpl = reviewTemplates
	}
	var body bytes.Buffer
	if err := tmpl.ExecuteTemplate(&body, name, data); err != nil {
		return SurfaceResponse{}, err
	}
	if selections != nil && spec.LogicalPath == "/api/documentation" {
		if err := tmpl.ExecuteTemplate(&body, "item-selections", selections); err != nil {
			return SurfaceResponse{}, err
		}
	}
	response := SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: "text/html; charset=utf-8", Headers: []fragmentcache.Header{{Name: "Cache-Control", Value: "no-store"}}, Body: body.Bytes()}
	if err := ctx.Err(); err != nil {
		return response, err
	}
	if pinnedInputsProvisional(input) {
		response.Completion = SurfaceFailed
		return response, ErrPinnedCodeProvisional
	}
	return response, nil
}

// Code payloads have no hidden Git continuations. Comparison summaries retain
// their file links for the comparison peer, whose family owns those requests.
func (p PinnedCodeSurfaceProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	input, ok := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
	if !ok {
		return nil, fmt.Errorf("invalid pinned code dependencies")
	}
	reads := make([]SurfaceRequest, 0, len(input.ReadPanels)+len(input.InventoryVisuals))
	for _, visual := range input.InventoryVisuals {
		reads = append(reads, InventoryVisualRequest(visual))
	}
	for _, args := range input.ReadPanels {
		reads = append(reads, PinnedCodeSurfaceRequest("/api/documentation", args))
	}
	return reads, ctx.Err()
}

// writePinnedCode uses normal lookup and persistence, with foreground delivery
// and supported Flush completed before the existing nonblocking writer intake.
func (a *app) writePinnedCode(w http.ResponseWriter, r *http.Request, document *saga.Saga, args PinnedCodeArgs) {
	producer := PinnedCodeSurfaceProducer{Document: document, Template: a.template, SourceRoot: a.sourceDir, Range: a.rng, AllowUnavailable: true, live: a}
	preparer := a.liveSurfacePreparer(producer)
	spec, err := preparer.DescribeSurface(r.Context(), CapturedViewContext{}, PinnedCodeSurfaceRequest(r.URL.Path, args))
	if err != nil {
		status := 500
		if selected, ok := err.(*selectionError); ok {
			status = selected.status
		}
		http.Error(w, err.Error(), status)
		return
	}
	// A native provisional diagnostic remains readable, but cannot become an
	// immutable successful cache descriptor. The next demand captures again.
	if pinnedInputsProvisional(spec.OwnedInputs.(PinnedCodeSurfaceInputs)) {
		response, err := producer.RenderSurface(r.Context(), spec)
		if err != nil && !errors.Is(err, ErrPinnedCodeProvisional) {
			http.Error(w, "The code could not be rendered.", 500)
			return
		}
		writeIncrementalHeaders(w, response.MediaType)
		_, _ = w.Write(response.Body)
		return
	}
	ready, err := preparer.PrepareSurface(r.Context(), spec)
	if err != nil {
		http.Error(w, "The code could not be rendered.", 500)
		return
	}
	writeIncrementalHeaders(w, ready.MediaType)
	for _, header := range ready.Headers {
		w.Header().Set(string(header.Name), header.Value)
	}
	if ready.Status != 0 {
		w.WriteHeader(ready.Status)
	}
	n, err := w.Write(ready.Body)
	if err == nil && n == len(ready.Body) && http.NewResponseController(w).Flush() == nil && a.fragmentPersistence != nil {
		if contextKey := a.fragmentPersistence.contextFor(document); contextKey != nil {
			a.fragmentPersistence.trySubmit(preparedNarrativeFragment{Discovery: ready.discovery, DiscoveryStore: ready.discoveryStore, Body: ready.Body, ContentType: ready.MediaType, Descriptor: *ready.descriptor, Entry: &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *contextKey, Surface: spec.Surface, Input: spec.InputFingerprint}})
		}
	}
}

func taskCodeArgs(r *http.Request) (PinnedCodeArgs, error) {
	query := r.URL.Query()
	index, err := strconv.Atoi(query.Get("reference"))
	if err != nil || index < 0 {
		return PinnedCodeArgs{}, fmt.Errorf("This Task no longer has that code reference.")
	}
	return PinnedCodeArgs{Plan: query.Get("plan"), Task: query.Get("task"), Reference: index}, nil
}

// internCapturedBlobs makes repetitions across the definition, containing
// evidence and selected ranges share exactly one complete owned file payload.
func internCapturedBlobs(input *PinnedCodeSurfaceInputs) {
	byDigest := map[fragmentcache.OutputDigest]int{}
	intern := func(code *CapturedCode) {
		indexes := make([]int, len(code.Blobs))
		for index, blob := range code.Blobs {
			target, ok := byDigest[blob.Digest]
			if !ok {
				target = len(input.Blobs)
				input.Blobs = append(input.Blobs, blob)
				byDigest[blob.Digest] = target
			}
			indexes[index] = target
		}
		for index := range code.References {
			if code.References[index].Blob >= 0 {
				code.References[index].Blob = indexes[code.References[index].Blob]
			}
			if code.References[index].SavedBlob >= 0 {
				code.References[index].SavedBlob = indexes[code.References[index].SavedBlob]
			}
		}
		code.Blobs = nil
	}
	intern(&input.Code)
	if input.Selections != nil {
		for index := range input.Selections.Selected {
			intern(&input.Selections.Selected[index])
			intern(&input.Selections.Containing[index])
		}
	}
}

func pinnedInputsProvisional(input PinnedCodeSurfaceInputs) bool {
	if input.Comparison != nil && input.Comparison.Provisional {
		return true
	}
	provisional := func(code CapturedCode) bool {
		if code.Provisional {
			return true
		}
		for _, reference := range code.References {
			if reference.CheckProvisional || reference.AtProvisional || reference.Resolution == "unavailable" {
				return true
			}
		}
		return false
	}
	if provisional(input.Code) {
		return true
	}
	if input.Selections != nil {
		for index := range input.Selections.Selected {
			if provisional(input.Selections.Selected[index]) || provisional(input.Selections.Containing[index]) {
				return true
			}
		}
	}
	return false
}

// Object reads retain the original lifetime-owned resolver; native remapping
// reads selected files/index with the callback's original settings context.
type selectedCodeResolver struct {
	*coderesolve.Resolver
	native *coderesolve.Resolver
}

func (r selectedCodeResolver) Resolve(ctx context.Context, reference coderef.Reference, head string) coderesolve.Resolution {
	return r.native.Resolve(ctx, reference, head)
}

func (r selectedCodeResolver) PrepareReferences(references []coderef.Reference, views ...string) {
	r.native.PrepareReferences(references, views...)
}

func (r selectedCodeResolver) resolutionRepository() string { return r.native.Repository() }

type capturedSelectionRenderInputs struct {
	View     itemSelectionsView
	Selected []capturedCodeRenderInputs
}
