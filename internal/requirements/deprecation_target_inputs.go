package requirements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/saga"
)

// DeprecationTargetInputs retains the native reads consumed by target health
// and related-code inspection without a root, resolver or rendered SVG.
type DeprecationTargetReadFailure struct{ Domain, Reason string }

// DeprecationCompositionInputs pairs native source closure and render options.
// Rendering remains deferred until after the owning surface key is checked.
type DeprecationCompositionInputs struct {
	diagram.CompositionInputs
	Options diagram.Options
}

type DeprecationTargetInputs struct {
	Failures     []DeprecationTargetReadFailure
	Visuals      []InventoryVisualInputs
	Compositions []DeprecationCompositionInputs
}

// DeprecationTargetCapture uses the ordinary Observe/RelatedCode algorithms.
// Its only change is deferring native inventory consistency rendering.
type DeprecationTargetCapture struct {
	targets *DeprecationTargets
	source  currentrecord.GitSource
	ctx     context.Context
	inputs  DeprecationTargetInputs
	err     error
}

func NewDeprecationTargetCapture(root, sagaID string, source currentrecord.GitSource) *DeprecationTargetCapture {
	return NewDeprecationTargetCaptureContext(context.Background(), root, sagaID, source)
}

// NewDeprecationTargetCaptureContext pairs the original exact Git source with
// callback-owned current files. Inputs must be detached before that read scope
// closes. No ref resolution or comparison is started here.
func NewDeprecationTargetCaptureContext(ctx context.Context, root, sagaID string, source currentrecord.GitSource) *DeprecationTargetCapture {
	if ctx == nil {
		ctx = context.Background()
	}
	c := &DeprecationTargetCapture{source: source, ctx: ctx}
	c.targets = &DeprecationTargets{Root: root, SagaID: sagaID, capture: c}
	if e := ctx.Err(); e != nil {
		c.err = e
	} else if !filepath.IsAbs(source.Repository) || !coderef.ValidCommit(source.Commit) {
		c.err = fmt.Errorf("captured deprecation targets require an exact original GitSource")
	} else if _, e := os.Stat(root); e != nil {
		c.err = e
	}
	return c
}

// Read methods forward to the sole native algorithms. Authoring Pin is not
// exposed by the deferred reader; ordinary DeprecationTargets.Pin stays strict.
func (c *DeprecationTargetCapture) Observe(pin DeprecationTarget) DeprecationTargetHealth {
	return c.targets.Observe(pin)
}
func (c *DeprecationTargetCapture) RelatedCode(target string) ([]saga.CodeFile, error) {
	return c.targets.RelatedCode(target)
}
func (r *DeprecationTargets) captureContext() error {
	if r.capture == nil {
		return nil
	}
	if e := r.capture.ctx.Err(); e != nil {
		r.capture.err = e
	}
	return r.capture.err
}

func (r *DeprecationTargets) beginCaptureRead() error {
	if e := r.captureContext(); e != nil {
		return e
	}
	if r.capture == nil {
		return nil
	}
	info, e := os.Stat(r.Root)
	if e != nil {
		return r.capture.failure("root", e, true)
	}
	if !info.IsDir() {
		return r.capture.failure("root", fmt.Errorf("captured Saga root is not a directory"), true)
	}
	return nil
}

// A stable authored-data failure is native readable health, not successful
// metadata. OS/Git/context failures and required visual closure stay ineligible.
func (c *DeprecationTargetCapture) failure(domain string, err error, required bool) error {
	if err == nil {
		return nil
	}
	if e := c.ctx.Err(); e != nil {
		c.err = e
		return e
	}
	var pathError *os.PathError
	var gitError *exec.ExitError
	if required || errors.As(err, &pathError) || errors.As(err, &gitError) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		c.err = err
	}
	fact := DeprecationTargetReadFailure{Domain: domain, Reason: err.Error()}
	found := false
	for _, previous := range c.inputs.Failures {
		found = found || previous == fact
	}
	if !found {
		c.inputs.Failures = append(c.inputs.Failures, fact)
	}
	return err
}
func (r *DeprecationTargets) readFailure(domain string, err error) error {
	if r.capture == nil {
		return err
	}
	return r.capture.failure(domain, err, false)
}
func (r *DeprecationTargets) readNarrative() (*saga.Saga, saga.Validation, error) {
	if e := r.captureContext(); e != nil {
		return nil, saga.Validation{}, e
	}
	doc, validation, e := saga.LoadNarrative(r.Root)
	if e != nil {
		return nil, validation, r.readFailure("narrative", e)
	}
	if e := r.captureContext(); e != nil {
		return nil, validation, e
	}
	return doc, validation, nil
}

// whiteboardHistory and AuditPins read the selected current/legacy files only;
// neither discovers Git. Saved digest/source reads exclusively use the exact
// retained GitSource through LoadWhiteboardWithOptions/CaptureInventory below.
func (r *DeprecationTargets) currentWhiteboardHistory(id string) (map[string]WhiteboardRevision, []string, error) {
	if e := r.captureContext(); e != nil {
		return nil, nil, e
	}
	revisions, heads, e := whiteboardHistory(r.Root, r.SagaID, id)
	if e != nil {
		return nil, nil, r.readFailure("whiteboard", e)
	}
	if e := r.captureContext(); e != nil {
		return nil, nil, e
	}
	return revisions, heads, nil
}
func (r *DeprecationTargets) currentPinDigest(pin string) (string, error) {
	if e := r.captureContext(); e != nil {
		return "", e
	}
	pins, e := currentrecord.AuditPins(r.Root)
	if e != nil {
		return "", r.readFailure("legacy-pins", e)
	}
	digest, e := pins.Resolve(pin)
	if e != nil {
		return "", r.readFailure("legacy-pins", e)
	}
	if e := r.captureContext(); e != nil {
		return "", e
	}
	return digest, nil
}
func (c *DeprecationTargetCapture) Inputs() (DeprecationTargetInputs, error) {
	if e := c.targets.captureContext(); e != nil {
		return DeprecationTargetInputs{}, e
	}
	b, e := json.Marshal(c.inputs)
	if e != nil {
		return DeprecationTargetInputs{}, e
	}
	var owned DeprecationTargetInputs
	e = json.Unmarshal(b, &owned)
	return owned, e
}
func (r *DeprecationTargets) loadInventory() error {
	if e := r.captureContext(); e != nil {
		return e
	}
	if r.inventory != nil {
		return nil
	}
	if r.capture == nil {
		inventory, e := LoadInventory(r.Root, r.SagaID)
		if e != nil {
			return e
		}
		r.inventory = &inventory
		return nil
	}
	captured, e := CaptureInventory(r.Root, r.SagaID, r.capture.source)
	if e != nil {
		var phase *InventoryCaptureError
		required := !errors.As(e, &phase) || phase.Phase != InventoryCaptureMetadata
		return r.capture.failure("inventory", e, required)
	}
	if e := r.captureContext(); e != nil {
		return e
	}
	r.inventory = &captured.Inventory
	r.capture.inputs.Visuals = append(r.capture.inputs.Visuals, captured.Visuals...)
	return nil
}
func (r *DeprecationTargets) whiteboardComposition(id string) (*diagram.Composition, error) {
	if e := r.captureContext(); e != nil {
		return nil, e
	}
	if r.capture == nil {
		board, e := LoadResolvedWhiteboard(r.Root, r.SagaID, id, "")
		if e != nil {
			return nil, e
		}
		return board.Composition, nil
	}
	board, e := LoadWhiteboardWithOptions(r.Root, r.SagaID, id, "", LoadOptions{GitSource: &r.capture.source})
	if e != nil {
		return nil, r.readFailure("whiteboard", e)
	}
	if e := r.captureContext(); e != nil {
		return nil, e
	}
	if board == nil {
		return nil, fmt.Errorf("whiteboard is missing")
	}
	if e = r.loadInventory(); e != nil {
		return nil, e
	}
	composition, e := resolveInventoryComposition(r.Root, r.inventory, board.Document, nil)
	if e != nil {
		return nil, r.capture.failure("whiteboard-composition", e, true)
	}
	inputs, e := composition.CaptureInputs()
	if e != nil {
		return nil, r.capture.failure("whiteboard-composition", e, true)
	}
	r.capture.inputs.Compositions = append(r.capture.inputs.Compositions, DeprecationCompositionInputs{CompositionInputs: inputs, Options: diagram.Options{Title: board.Name}})
	for _, source := range inputs.Sources {
		pin := DocumentationLink{Target: source.Reference.Target, Revision: source.Reference.Revision}
		revision := r.inventory.Pinned(pin)
		if revision == nil {
			e = fmt.Errorf("required deprecation source %s at %s is unavailable", pin.Target, pin.Revision)
			return nil, r.capture.failure("whiteboard-source", e, true)
		}
		if revision.Visual != nil {
			visual, e := CaptureInventoryVisual(r.Root, r.inventory, pin.Target, pin.Revision)
			if e != nil {
				return nil, r.capture.failure("whiteboard-visual", e, true)
			}
			r.capture.inputs.Visuals = append(r.capture.inputs.Visuals, visual)
		}
	}
	if e := r.captureContext(); e != nil {
		return nil, e
	}
	return composition, nil
}
