package server

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
)

func TestPublicationSnapshotUsesCommitPolicyAcrossJobs(t *testing.T) {
	selection, repo, old, future := selectedFixture(t)
	selection.ReviewRanges = []SelectedRange{{ID: "saved", Base: old, Head: future, Exact: true}}
	oldDigest, _ := currentrecord.Digest(map[string]string{"title": "Old history"})
	var key fragmentcache.ContextKey
	var identity string
	for run := range 2 {
		err := ReadPublicationSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			if !gitexec.IsCommittedReadTree(ctx, selected.SourceRoot) {
				t.Fatal("publication uses mutable native settings")
			}
			got, err := selected.View.Snapshot.Key()
			if err != nil {
				return err
			}
			if run == 0 {
				key, identity = got, selected.View.AttributesIdentity
				// None of these edits change the selected commit or its inputs.
				serverGit(t, repo, "config", "diff.algorithm", "patience")
				writeServerFile(t, filepath.Join(repo, ".git", "info", "attributes"), "*.txt -diff\n")
				writeServerFile(t, filepath.Join(repo, "nested", ".gitattributes"), "*.txt -diff\n")
				t.Setenv("GIT_DIFF_OPTS", "--unified=99")
			} else if got != key || selected.View.AttributesIdentity != identity {
				t.Fatal("placement or live settings changed committed publication identity")
			}
			if err := selected.ValidateSourceInputs(ctx); err != nil {
				return err
			}
			attrs, err := gitexec.CommandContext(ctx, "-C", selected.SourceRoot, "check-attr", "diff", "--", "nested/data.txt").Output()
			if err != nil || !strings.Contains(string(attrs), "diff: custom") {
				t.Fatalf("lost committed attributes: %s %v", attrs, err)
			}
			history, err := currentrecord.FindGitContentAt(selected.View.SagaGitSource, "___inventory/entry.story", oldDigest)
			if err != nil || history.Commit != old {
				t.Fatalf("committed history unavailable: %+v %v", history, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSharedWatchCommittedObserverIgnoresCheckoutAndSettingsChanges(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	observe := a.sharedCommitObserver()
	before, err := observe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	serverGit(t, a.sourceDir, "update-ref", "refs/heads/unrelated", before.Selection.SourceRevision)
	serverGit(t, a.sourceDir, "config", "diff.algorithm", "patience")
	writeServerFile(t, filepath.Join(first, "content.md"), "A captured story.\n\nCommitted observer update.\n")
	after, err := observe(t.Context())
	if err != nil || after.Identity != before.Identity || !reflect.DeepEqual(after.Selection, before.Selection) {
		t.Fatalf("uncommitted state queued another publication job: %+v %v", after, err)
	}
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Real committed observer update")
	after, err = observe(t.Context())
	if err != nil || after.Identity == before.Identity || after.Selection.SagaRevision == before.Selection.SagaRevision {
		t.Fatalf("real commit did not queue a new publication job: %+v %v", after, err)
	}
}
