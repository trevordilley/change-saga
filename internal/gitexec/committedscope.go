package gitexec

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

type committedPolicyKey struct{}
type committedPolicyScope struct {
	mu     sync.Mutex
	closed bool
	sealed bool
	inputs map[string]*committedInputs
}

// SealCommittedPolicyScope retains opening inputs after the job's required
// selections resolve. An unsuccessful opening remains retryable after a fetch.
func SealCommittedPolicyScope(ctx context.Context) {
	if s, ok := ctx.Value(committedPolicyKey{}).(*committedPolicyScope); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.sealed = !s.closed
	}
}

func CommittedPolicyScopeSealed(ctx context.Context) bool {
	s, ok := ctx.Value(committedPolicyKey{}).(*committedPolicyScope)
	if !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sealed && !s.closed
}

type committedInputs struct {
	executable, objects string
	env                 []string
	remotes, refs       []byte
}

// BeginCommittedPolicyScope captures repository inputs once for an entire job,
// including later bounded passes. It holds no trees, readers or source handles.
// A new selected commit gets a new scope; materialization remains disposable.
func BeginCommittedPolicyScope(ctx context.Context) (context.Context, func()) {
	if _, ok := ctx.Value(committedPolicyKey{}).(*committedPolicyScope); ok {
		return ctx, func() {}
	}
	s := &committedPolicyScope{inputs: map[string]*committedInputs{}}
	return context.WithValue(ctx, committedPolicyKey{}, s), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closed = true
		s.inputs = nil
	}
}

func committedInputsFor(ctx context.Context, original string) (*committedInputs, error) {
	s, _ := ctx.Value(committedPolicyKey{}).(*committedPolicyScope)
	if s == nil {
		return captureCommittedInputs(ctx, original)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !s.closed {
		if inputs := s.inputs[original]; inputs != nil {
			return inputs, nil
		}
	}
	inputs, err := captureCommittedInputs(ctx, original)
	if err == nil && ctx.Err() == nil && !s.closed {
		s.inputs[original] = inputs
	}
	return inputs, err
}

func captureCommittedInputs(ctx context.Context, original string) (*committedInputs, error) {
	exe, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return nil, err
	}
	opening := os.Environ()
	inputs := &committedInputs{executable: exe}
	for _, entry := range opening {
		if !strings.HasPrefix(entry, "GIT_") {
			inputs.env = append(inputs.env, entry)
		}
	}
	inputs.env = append(inputs.env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_ATTR_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_SAGA_RENDER_POLICY="+CommittedPolicy)
	// These opening queries deliberately target the original repository, even
	// when another repository's owned read tree is already in the context.
	query := func(args ...string) ([]byte, error) {
		c := exec.CommandContext(ctx, exe, append([]string{"-C", original}, args...)...)
		c.Env = opening
		return c.Output()
	}
	objects, err := query("rev-parse", "--git-path", "objects")
	if err != nil {
		return nil, err
	}
	inputs.objects = strings.TrimSpace(string(objects))
	if !filepath.IsAbs(inputs.objects) {
		inputs.objects = filepath.Join(original, inputs.objects)
	}
	inputs.remotes, err = query("config", "--null", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		if failure, ok := err.(*exec.ExitError); !ok || failure.ExitCode() != 1 {
			return nil, err
		}
	}
	inputs.refs, err = query("for-each-ref", "--format=%(refname) %(objectname)")
	if err != nil {
		return nil, err
	}
	return inputs, ctx.Err()
}
