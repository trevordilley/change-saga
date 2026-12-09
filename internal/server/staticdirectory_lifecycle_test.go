package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppJavaScriptStaticDirectoryLifecycle(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	source := strings.Replace(appJavaScript, "})();", "globalThis.directoryLifecycleTest={prepareDirectories};})();", 1)
	for _, prefix := range []string{"/", "/repo/", "/org/repo/", "/reviews/"} {
		t.Run(prefix, func(t *testing.T) {
			prelude := fmt.Sprintf(`const assert=require('node:assert/strict'),events=[],prefix=%q;
globalThis.document={querySelector:()=>null,querySelectorAll:()=>[],addEventListener:()=>{},body:{dataset:{}}};
globalThis.location={href:'http://fixture.test'+prefix+'features?q=Core&q=Other#saved',pathname:prefix+'features',search:'?q=Core&q=Other',hash:'#saved'};
globalThis.history={pushState(){}};globalThis.addEventListener=()=>{};globalThis.innerWidth=1400;
globalThis.ChangeSagaStaticNavigation={unprefix:value=>{events.push(['unprefix',value]);return value.replace('http://fixture.test'+prefix,'http://fixture.test/')}};
globalThis.SagaStaticDirectories={activate:options=>events.push(['activate',options]),mount:(root,filter)=>events.push(['mount',root,filter])};
`, prefix)
			checks := `
events.length=0;
const first={querySelectorAll:()=>[],matches:()=>false},next={querySelectorAll:()=>[],matches:()=>false};
directoryLifecycleTest.prepareDirectories(first);
assert.equal(events[0][0],'unprefix');
assert.equal(events[1][0],'activate');
assert.deepEqual(events[1][1],{logicalURL:'/features?q=Core&q=Other#saved',representation:'native-full',root:first});
assert.equal(events[2][0],'mount');assert.equal(events[2][1],first);assert.equal(typeof events[2][2],'function');
location.href='http://fixture.test'+prefix+'reviews?q=Saved';
directoryLifecycleTest.prepareDirectories(next);
assert.deepEqual(events[4][1],{logicalURL:'/reviews?q=Saved',representation:'native-full',root:next});
assert.equal(events[5][1],next);assert.equal(events[5][2],events[2][2]);
// Leaving a directory must also reach activation, so the adapter clears its
// previous DOM/URL selection instead of filtering an unrelated page.
location.href='http://fixture.test'+prefix+'plans/reading';
directoryLifecycleTest.prepareDirectories(first);
assert.equal(events[7][1].logicalURL,'/plans/reading');
delete globalThis.SagaStaticDirectories;
const count=events.length;
directoryLifecycleTest.prepareDirectories(next);
assert.equal(events.length,count,'ordinary pages must not invoke static integration');
`
			name := filepath.Join(t.TempDir(), "directory-lifecycle.cjs")
			if err := os.WriteFile(name, []byte(prelude+source+checks), 0600); err != nil {
				t.Fatal(err)
			}
			if log, err := exec.CommandContext(t.Context(), node, name).CombinedOutput(); err != nil {
				t.Fatalf("native directory lifecycle: %v\n%s", err, log)
			}
		})
	}
}
