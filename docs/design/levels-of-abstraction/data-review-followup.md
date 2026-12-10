# Independent data and CLI review follow-up

Claude reviewed ebdeeb93 through 888d2b7e read-only and reported findings in
message `2f18689c-37d7-4b0d-aaf8-ed2cba433958`. Its CLI experiments used a
disposable Saga copy, which was deleted. The implementation agent reproduced
the concrete issues with focused tests before correcting them.

| Finding | Disposition |
| --- | --- |
| Focused abstraction command accepts unrelated shared operations | Fixed. The requirements boundary rejects every operation outside the shared abstraction vocabulary before editing. CLI tests verify move/remove/update rejection, in dry run and real execution, with all Saga file hashes unchanged. General saved-slide editing retains its wider vocabulary. |
| General add/update silently discard null abstraction metadata | Fixed at raw operation decoding and patching. Null metadata and nested nulls fail explicitly. Empty element metadata is omitted on edit writes, matching clear operations; ordinary reads and authored source pins are unchanged. |
| Suppressed legacy paint and its connections report effective membership | Fixed. Presented anchor membership applies suppression, endpoint and source gates. Structural overlap validation deliberately remains lenient for legacy adoption. A derived diagnostic explains a connection suppressed by its endpoint/source frame. Directly suppressed connections retain their existing visibility diagnostic. Static output and presented membership are checked together. |
| Static export lacks level context | Fixed. Explicit and default exports include the selected authored level name in their SVG title. Existing stored slide/ERD rendering is unchanged; the title adjustment is in the external export adapter. |
| Clone ignores decoding errors | Hardened. Marshal/decode errors propagate before editing instead of silently returning an empty copy. The invalid in-memory abstraction-version case is covered by a failing-then-passing test; no production caller constructing it was identified. |
| Reorder/replacement semantics are not explained | Clarified in installed guidance, CLI help and the shared contract. Omitted `before` appends a moved level, including zoom-only edits. `range-set` replaces both bounds; omitted bounds become unbounded. Behavior is preserved. |
| Generic remove cascade omits expansion dependencies | No cascade policy change. The caller's final validation rejects dangling expansion references, and a final-valid batch can repair them explicitly. The focused command now rejects generic remove entirely. No implicit semantic deletions are introduced. |
| Describe exposes mutable scene references | Retracted by the reviewer. Successful results already marshal/unmarshal through JSON before return, detaching scene references. A marshal-error return can contain the original references, but validation makes that practically unreachable; the reviewer does not treat it as a finding and supplied no valid-composition reproduction. |
| Historical projection errors can look like missing pins | Reviewer explicitly scoped this as pre-existing/unverified, with no reproduction or concrete new-feature regression. Not changed by this correction; no exhaustive malformed-history claim is made. |
| Unicode-whitespace and case-folded-key parity | Reviewer explicitly scoped these notes as pre-existing/unverified, with no reproduction or concrete new-feature regression. No read normalization or exhaustive schema/runtime parity claim is made. |

The reviewer closed the Describe concern and clarified the two remaining
hypotheses in message `96d6e6b1-63d8-4b50-8a49-f84ff0bfea36`. This changes the
review disposition, not runtime code or the scope of the tests already run.

The new focused tests failed before correction for unrelated-operation writes,
null/empty metadata, clone failure, effective membership and missing export title.
After correction, the focused diagram/requirements/CLI suites passed
(0.473s / 0.895s / 2.301s). The full diagram, requirements and Saga packages
passed (0.710s / 35.388s / 1.832s). The first broad CLI run exposed an old help
expectation and a packaging mismatch caused by editing the guide during the
run. The expectation was updated, the guide frozen and a clean CLI rerun queued.
The clean full CLI rerun then passed (106.133s), including the installed-skill
packaging, routing and command checks. Focused server checks passed (8.666s).
Whole-Saga validation retained zero errors and exactly the same 269 warning
records as the baseline. Every appended code pin matches its committed bytes.

The core correction is committed in `e639f352`; `872ab637` avoids a duplicate
endpoint diagnostic when the connection itself is directly suppressed. Exact
implementation references are appended on the owning Tasks. No existing source
pin, human statement, assumption assessment or checkpoint pass is replaced.
Acceptance remains unpassed, the Plan remains at 22/24 Tasks done, and
independent-Saga merge scope remains unconfirmed. The remaining manual input
and review limitations are distinct from these code/CLI checks.
