package server

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitdiff"
)

func TestAppJavaScriptReviewSurfaceUsesNativeSelectors(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	source := strings.Replace(appJavaScript, "})();", "globalThis.reviewStateTest={reviewSurfaceURL};})();", 1)
	for _, prefix := range []string{"", "/repo", "/org/repo", "/reviews"} {
		t.Run(prefix, func(t *testing.T) {
			prelude := fmt.Sprintf(`const assert=require('node:assert/strict'),prefix=%q,origin='http://fixture.test';
const surfaces={code:{dataset:{surfaceHref:origin+prefix+'/reviews/pr-7/code'}},manifest:{dataset:{surfaceHref:origin+prefix+'/reviews/pr-7/coverage'}},change:{dataset:{surfaceHref:origin+prefix+'/api/change'}}};
globalThis.document={querySelector:s=>surfaces[s.match(/^\[data-review-surface="([^"]+)"\]$/)?.[1]]||null,querySelectorAll:()=>[],addEventListener:()=>{},body:{dataset:{}}};
globalThis.location={href:origin+prefix+'/reviews/pr-7?view=code&file=queue.go&ref=saved-pin&mode=saga#saved',pathname:prefix+'/reviews/pr-7',search:'?view=code&file=queue.go&ref=saved-pin&mode=saga',hash:'#saved'};
globalThis.history={pushState(){}};globalThis.addEventListener=()=>{};globalThis.innerWidth=1400;
if(prefix)globalThis.ChangeSagaStaticNavigation={unprefix:value=>value.replace(origin+prefix+'/',origin+'/')};
`, prefix)
			checks := `
const before=location.href;
assert.equal(reviewStateTest.reviewSurfaceURL('code').search,'?file=queue.go&ref=saved-pin');
assert.equal(reviewStateTest.reviewSurfaceURL('manifest').search,'');
assert.equal(reviewStateTest.reviewSurfaceURL('change').search,'');
surfaces.manifest.dataset.surfaceHref=origin+prefix+'/api/coverage?scope=documented';
assert.equal(reviewStateTest.reviewSurfaceURL('manifest').search,'?scope=documented&mode=saga');
const explicit=origin+prefix+'/api/coverage-file?file=other.go&cursor=exact';
assert.equal(reviewStateTest.reviewSurfaceURL('manifest',explicit).href,explicit);
assert.equal(location.href,before,'tab reads must retain original browser selection');
`
			name := filepath.Join(t.TempDir(), "review-state.cjs")
			if err := os.WriteFile(name, []byte(prelude+source+checks), 0600); err != nil {
				t.Fatal(err)
			}
			if log, err := exec.CommandContext(t.Context(), node, name).CombinedOutput(); err != nil {
				t.Fatalf("native review selectors: %v\n%s", err, log)
			}
		})
	}
}

func TestReviewCoverageIgnoresCodeTabState(t *testing.T) {
	f := savedHistoryFixture(t)
	a, _ := reviewApp(t, f.serverReviewFixture, gitdiff.Range{Against: f.base, Head: f.head})
	mux := newMux(a)
	read := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("native %s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	plain := read("/reviews/pr-7/coverage")
	state := read("/reviews/pr-7/coverage?file=queue.go&ref=saved-pin&mode=saga")
	if !bytes.Equal(plain.Body.Bytes(), state.Body.Bytes()) || !reflect.DeepEqual(plain.Header(), state.Header()) {
		t.Fatal("ignored Code Diff state changed native coverage response")
	}
}
