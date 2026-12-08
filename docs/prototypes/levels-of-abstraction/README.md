# Levels of abstraction

A standalone HTML interaction study for the planned **Levels of abstraction**
feature. Open `index.html` directly in a browser; no build or server is required.

Pinch a touchpad, or use Ctrl/Cmd + mouse wheel, to zoom through four named
levels. Ordinary scrolling pans, as does dragging the canvas. The +/− buttons,
level stops, and continuous depth slider offer the same navigation. Edit **Name
this level** to rename the current level; names are saved in this browser when
local storage is available. **Fit view** recenters the diagram at the current
depth. Click any diagram to inspect its depth interval.

Containers fade out as their contents appear in the same region. Different
diagrams span different intervals: the storefront and ledger persist from
Systems through Internals, while checkout unfolds twice. Identity spans all
four levels, preserving its position and content while connections change from
domain policy to token checks. Reversing zoom reverses the transitions.

The architecture is illustrative. This is a feel prototype, not an extension
to the Change Saga diagram grammar or renderer. The semantic zoom percentage
expresses depth; the camera applies a smaller physical scale change to keep
the wider architecture in view. There are no network dependencies.

Questions for the next iteration: where transitions should begin, how far a
camera should travel while content changes, and how to author visibility
intervals and connections without overwhelming diagram authors.
