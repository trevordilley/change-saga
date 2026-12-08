# Remove obsolete local fragment generations

Keep the new local store from retaining every old rendering generation forever. This is the user's requested cleanup of stale local fragments. It changes disposable cache storage, not authored Saga content or shared publications.

## Concrete change

Add a simple per-Saga generation retention setting, starting with three retained local contexts to match the existing derived-cache convention. This is an implementation default for review, not a human-supplied disk-size target. Preserve the currently served context and any context the local worker is writing. Retire older/incompatible local surface indexes after a successful new-generation write, then remove object files no retained local entry references. Use one background persistence/cleanup owner; do not create a separate collector daemon, distributed lease service or sophisticated LRU engine.

An older commit is not inherently invalid. Evicting its local copy simply means it can be regenerated or downloaded if selected again. Because multiple retained entries can name identical bytes, deleting one entry must not delete an object another retained view still uses. Keep active reads coherent and leave current staging writes alone. Never scan or delete outside the fragment store root, and make no remote delete calls.

Generation-count retention is a straightforward first bound. Record actual bytes on the representative fixture; a configurable byte quota can be added later if measurements require it. Do not invent a numerical performance/disk guarantee from this default.

## Dependencies and walkthrough

Depends on `reuse-and-warm-fragments`. See Cache cost/recovery and Local work sequence. It addresses Initial Assumption `bounded-cache-cost` and Expectation `outside-authored-history`. The existing comparison/coverage store remains separate and unchanged.

## Verification and completion

Prepare more contexts than the retention count and verify the current plus permitted recent contexts remain. Use a byte object referenced by two retained entries, remove one index and verify the other still reads it. A removed generation must regenerate correctly when selected again. Confirm no active/staging write is removed and all authored Saga files are byte-identical before/after cleanup.

Run focused store/cleanup tests and repeat the local restart demonstration from the integration Task. The manager inspects the retained-context list and actual stored byte count before the local checkpoint. No remote retention policy, authentication work or complete-site export is included.
