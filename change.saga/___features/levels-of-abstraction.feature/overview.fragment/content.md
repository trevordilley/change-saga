# Levels of abstraction {#levels-of-abstraction}

Readers can explore an architecture from its overview down to its details
without losing the surrounding context. A diagram has named levels of
abstraction, and a visible depth control shows where the reader is.

Zooming in descends toward detail; zooming out returns toward the overview.
As the reader descends, contained diagrams fade in and replace their
containing diagrams in the same region. A diagram can span several levels,
retaining its identity and level of detail while other diagrams unfold around
it. Connections can become visible at different depths to explain more
specific relationships.

The initial interaction study is a standalone HTML prototype. It explores four
editable level names, continuous crossfades, persistent diagrams, and changing
connections. Normal touchpad pinch and Ctrl/Cmd + mouse-wheel zoom drive the
same abstraction depth as the explicit control; ordinary scrolling pans.

This is planned work. The prototype uses example architecture and does not
change Change Saga's diagram format or production renderer. Level thresholds,
camera behavior, and authoring controls remain design questions to evaluate
with the prototype before choosing a production implementation.
