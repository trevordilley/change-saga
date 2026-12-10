package server

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"testing"
)

// Exercise the exported pure JS boundary against the actual Go admission
// owners, including duplicate representations and non-body alias stubs.
func TestSharedHostedAdmissionRepresentationsPure(t *testing.T) {
	admission, err := sharedHostedAdmission()
	if err != nil {
		t.Fatal(err)
	}
	config, err := json.Marshal(SharedHostedConfig{Adapter: SharedHostedDynamicAdapter, Routes: []SharedHostedRoute{}, Admission: admission})
	if err != nil {
		t.Fatal(err)
	}
	const script = `
 const assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs');
 let fetches=0,normalizations=0;
 const sandbox={fetch(){fetches++;throw Error('unexpected IO');},URL:class{constructor(){normalizations++;throw Error('unexpected normalization');}}};
 vm.runInNewContext(fs.readFileSync(0,'utf8'),sandbox);
 const helper=sandbox.ChangeSagaSharedHosted.representations;
 assert.equal(typeof helper,'function');
 const source=JSON.parse(process.argv[1]);
 function freeze(value){if(value&&typeof value==='object'){Object.values(value).forEach(freeze);Object.freeze(value);}return value;}
 const original=JSON.stringify(source);freeze(source);
 const cases=[
  ['/api/fragment',['read-only-core']],
  ['/api/history',['native-async']],
  ['/api/change',['native-async']],
  ['/api/layers',['json']],
  ['/api/locate',['json']],
  ['/plans/work',['native-full','native-hx-kept-shell','native-hx-replacement-shell','read-only-core']],
  ['/f/sample/nested/image.png',['asset']],
  ['/records/urn:change-saga:test:feature:sample',[]],
  ['/chapters/alpha',[]],
  ['/api/runtime',[]],
  ['/api/fragment?target=sample',[]],
  ['/plans/work/../api/fragment',[]]
 ];
 for(const [path,expected]of cases){
  assert.deepEqual(Array.from(helper(source,path)),expected,path);
  // A caller cannot mutate the immutable Go contract through the result.
  helper(source,path).push('foreign');assert.deepEqual(Array.from(helper(source,path)),expected);
 }
 // Raw path handling remains with the shared resolver: no normalization,
 // selector decoding, mapper or native request validation happens here.
 assert.deepEqual(Array.from(helper(source,'/plans/..')),Array.from(helper(source,'/plans/work')));
 for(const legacy of [undefined,null,{}, {adapter:'shared-hosted-v1'}, {adapter:'shared-hosted-v2'}, {adapter:'static-request-v1'}]){
  if(legacy)Object.defineProperty(legacy,'admission',{get(){throw Error('legacy contract inspected');}});
  assert.equal(helper(legacy,'/api/fragment'),undefined);
 }
 assert.equal(JSON.stringify(source),original);assert.equal(fetches,0);assert.equal(normalizations,0);
 console.log('pure admission representation discovery: actual Go owners, deduplication, legacy isolation and zero IO/normalization passed');
 `
	cmd := exec.CommandContext(t.Context(), "node", "-e", script, string(config))
	cmd.Stdin = bytes.NewReader(sharedHostedProvider)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("representation helper: %v\n%s", err, output)
	}
	t.Log(string(output))
}
