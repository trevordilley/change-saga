package server

import "github.com/twentyideas/changesaga/internal/theme"

// The design tokens come from the theme package's contract: pageStyles
// declares their light values on :root and their dark values for dark mode.
// Only the palette changes between modes: every rule reads through these
// variables, so spacing, type and layout cannot drift apart.
var (
	lightTokens = theme.Declarations("light") + "color-scheme:light"
	darkTokens  = theme.Declarations("dark") + "color-scheme:dark"
)

// pageStyles is the whole renderer stylesheet. The design target is a quiet
// developer tool: system UI type for chrome, monospace for code and code-shaped
// metadata, quiet reading surfaces and hairline separators, and controls that stay
// invisible until the reviewer hovers or focuses the thing they belong to.
var pageStyles = `
.deprecation-panel{margin:0;padding:8px 0;border:0;background:var(--bg);font:13px/1.5 var(--ui);overflow-wrap:anywhere}
.deprecation-panel p{margin:6px 0}.deprecation-panel code{font-size:11px}.deprecation-record>summary{cursor:pointer}.deprecation-record+.deprecation-record{margin-top:10px;padding-top:10px;border-top:1px solid var(--warning-line)}
.deprecation-record[data-deprecation-state="withdrawn"]{opacity:.8}.deprecation-evidence{padding-left:20px}.whiteboard-deprecations:empty{display:none}


.deprecation-badge{display:inline-flex;align-items:center;gap:5px;padding:3px 8px;border:1px solid var(--warning-line);border-radius:4px;background:var(--bg);color:var(--ink);font:12px/1.5 var(--ui);text-decoration:none}
.deprecation-summary{display:inline-flex;margin:4px 0}
.whiteboard-heading .whiteboard-deprecations{position:static;max-width:none;max-height:none;overflow:visible}
.deprecation-marker{position:relative;display:inline-grid;place-items:center;width:22px;height:22px;padding:0;border:1px solid var(--warning-line);border-radius:50%;background:var(--warning-bg);color:var(--ink);font:700 13px/1 var(--ui);z-index:8}
.deprecation-marker[data-deprecation-state="withdrawn"]{background:var(--bg-inset);border-color:var(--line);color:var(--muted)}
.deprecation-marker-layer{position:absolute;inset:0;pointer-events:none;z-index:6;overflow:hidden}
.deprecation-marker-layer .deprecation-marker{position:absolute;pointer-events:auto;transform:translate(-50%,-50%)}
.deprecation-marker[hidden]{display:none}
.deprecation-tooltip{position:fixed;z-index:100;max-width:min(320px,calc(100vw - 16px));padding:8px 10px;border:1px solid var(--line);border-radius:4px;background:var(--bg);color:var(--ink);font:12px/1.5 var(--ui);box-shadow:var(--shadow);overflow-wrap:anywhere}
.deprecation-results{list-style:none;padding:0;margin:16px 0}
.deprecation-results>li{padding:12px 0;border-bottom:1px solid var(--line);overflow-wrap:anywhere}
.deprecation-results p,.deprecation-results small{display:block;margin:5px 0;color:var(--muted)}
.deprecation-results a{display:block;margin-top:7px}
.deprecation-entry-button{display:block;padding:0;border:0;background:transparent;text-align:left;color:var(--ink);font:600 13px/1.5 var(--ui)}
.deprecation-entry-button:hover{text-decoration:underline}
.deprecation-filters{display:flex;gap:12px;flex-wrap:wrap;align-items:end}
.deprecation-filters label{display:grid;gap:4px}
.deprecation-filters input,.deprecation-filters select,.deprecation-filters button{padding:6px;border:1px solid var(--line);border-radius:4px;background:var(--bg)}
.page-deprecations{float:right;margin:12px 20px}
.page-root:has([data-whiteboard-view])>.view>.page-deprecations{display:none}
.deck-viewer-slide .fragment>.deprecation-load{position:absolute;top:8px;right:12px;z-index:9}

.feature-menu{position:relative;flex:none;margin-left:auto}
.feature-menu>summary{display:grid;place-items:center;width:30px;height:30px;list-style:none;border-radius:6px;color:var(--muted);font:700 20px/1 var(--ui);cursor:pointer}
.feature-menu>summary::-webkit-details-marker{display:none}
.feature-menu>summary:hover,.feature-menu[open]>summary{background:var(--bg-inset);color:var(--ink)}
.feature-menu>summary:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
.feature-grouping{position:absolute;right:0;top:calc(100% + 4px);z-index:20;display:grid;gap:3px;width:184px;padding:8px;border:1px solid var(--line);border-radius:10px;background:var(--bg);box-shadow:0 8px 24px #0002;font:13px/1.4 var(--ui)}
.feature-grouping>span{padding:6px 8px;color:var(--muted);font-size:11px;font-weight:600}
.feature-grouping>a{display:flex;align-items:center;gap:8px;padding:8px;border-radius:5px;color:var(--ink);text-decoration:none}
.feature-grouping>a>span{width:12px;color:var(--accent)}
.feature-grouping>a:hover,.feature-grouping>a:focus-visible{background:var(--bg-inset)}



:root{` + lightTokens + `;--sidebar-width:280px}
/* Dark mode. The OS preference decides unless the reviewer has pinned a theme,
   which is why the media rule excuses an explicit light choice. ------------ */
@media (prefers-color-scheme:dark){:root:not([data-theme=light]){` + darkTokens + `}}
:root[data-theme=dark]{` + darkTokens + `}
*{box-sizing:border-box}
html{scroll-behavior:smooth}
body{margin:0;background:var(--bg);color:var(--ink);font:13px/1.55 var(--ui);-webkit-font-smoothing:antialiased}
button,input,textarea,select{font:inherit;color:inherit}
button{cursor:pointer}
a{color:var(--accent)}
:focus-visible{outline:2px solid var(--accent);outline-offset:1px;border-radius:3px}
.icon-sprite{display:block}
.i{width:16px;height:16px;flex:none;display:block}
.ficon{width:14px;height:14px;flex:none}

/* Deck viewer ---------------------------------------------------- */
.slide-present{margin-left:auto;border:1px solid var(--line);border-radius:6px;height:30px;align-self:center;padding-inline:12px}
.slide-thumbnail-list{display:grid;grid-template-columns:minmax(0,1fr);min-width:0;gap:2px}
.slide-section-divider{display:flex;align-items:center;gap:7px;min-width:0;margin:10px 8px 4px;color:var(--muted);font:600 11px/1.3 var(--ui);letter-spacing:.045em;text-transform:uppercase}
.slide-section-divider::after{content:'';height:1px;min-width:12px;flex:1;background:var(--line)}
.slide-thumbnail-card{position:relative;min-width:0;counter-increment:slide-thumbnail;padding:7px 8px 7px 32px;color:var(--ink);border-radius:var(--radius)}
.slide-thumbnail-card::before{content:counter(slide-thumbnail);position:absolute;left:8px;top:10px;width:17px;text-align:right;color:var(--muted);font:11px/1 var(--mono)}
.slide-thumbnail-caption{display:flex;align-items:baseline;gap:6px;min-width:0}
.slide-thumbnail-title{display:block;min-width:0;flex:1;color:inherit;font:12px/1.45 var(--ui);overflow-wrap:anywhere}
.slide-thumbnail-hit{position:absolute;z-index:2;inset:0;width:100%;padding:0;border:0;border-radius:5px;background:transparent}
.slide-thumbnail-hit:hover,.slide-thumbnail-hit:active{background:transparent}
.slide-thumbnail-hit:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
.slide-thumbnail-card:hover{background:var(--bg-inset)}
.slide-thumbnail-card.active{color:var(--accent);background:var(--sel);box-shadow:inset 2px 0 var(--accent)}
.slide-thumbnail-card.active .slide-thumbnail-title{font-weight:600}
.deck-viewer{display:grid;grid-template-rows:minmax(0,1fr) auto;width:100%;height:100%;min-height:0;overflow:hidden;background:#111}
.deck-viewer-canvas{display:grid;place-items:center;container-type:size;width:100%;height:100%;min-width:0;min-height:0}
.sidebar-slide-surface{width:100%;height:100%;min-height:0;background:#111}
.deck-viewer-stage{position:relative;width:min(100%,177.7778cqh);aspect-ratio:16/9;overflow:hidden;background:var(--bg);box-shadow:var(--shadow)}
.deck-viewer-slide{position:absolute;z-index:1;inset:0;overflow:hidden;background:var(--bg)}
.deck-viewer-slide[hidden]{display:none}.deck-viewer-slide.active{display:block}
.deck-viewer-slide .fragment{margin:0;border:0;border-radius:0;height:100%;min-height:100%;background:transparent}
.deck-viewer-slide .fragment-head{position:absolute;z-index:7;right:12px;top:42px;border:0;background:var(--frosted-bg);border-radius:8px}
.deck-viewer-slide .fragment-head::before{content:'Technical slide';align-self:center;padding-left:8px;color:var(--muted);font:600 10px/1 var(--ui);letter-spacing:.025em;text-transform:uppercase}
.deck-viewer-slide[data-deck-role=feature-theme] .fragment-head::before{content:'Theme rationale slide'}
.deck-viewer-slide[data-deck-role=ways-of-working] .fragment-head::before{content:'Process guidance'}
.deck-viewer-slide[data-deck-role=onboarding] .fragment-head::before{content:'Onboarding slide'}
.deck-viewer-slide[data-deck-role=ux] .fragment-head::before{content:'UX flow slide'}
.deck-viewer-slide .fragment-stage{height:100%;min-height:100%;display:grid;place-items:center;padding:0}
.deck-viewer-slide .fragment-frame{width:100%;height:100%;min-height:0;border:0;border-radius:0}
.deck-viewer-slide .fragment-image{display:block;width:100%;height:100%;max-height:none;object-fit:contain}
.deck-viewer-header{position:relative;z-index:9;display:flex;align-items:center;flex-wrap:wrap;gap:8px 16px;width:100%;min-width:0;padding:8px 12px;border-top:1px solid var(--line);background:var(--bg);color:var(--muted)}
.deck-viewer-header>div{display:flex;align-items:baseline;gap:9px;min-width:0}
.deck-viewer-header strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--ink)}
.deck-viewer-header [data-slide-deck-title]{flex:none;font-size:11px;text-transform:uppercase;letter-spacing:.04em}
.deck-viewer-header [data-slide-position]{flex:none;font:11px var(--mono)}
.deck-viewer-controls{position:absolute;z-index:8;inset:0;pointer-events:none}
.slide-step{position:absolute;top:50%;display:grid;place-items:center;width:38px;height:56px;transform:translateY(-50%);border:1px solid var(--line);border-radius:8px;background:var(--frosted-bg);color:var(--ink);box-shadow:var(--shadow);font:34px/1 var(--ui);pointer-events:auto;opacity:.15;transition:opacity .14s,background .14s}
.slide-step:hover,.slide-step:focus-visible{opacity:1;background:var(--bg)}
.slide-step:disabled{visibility:hidden}.slide-step[data-slide-previous]{left:12px}.slide-step[data-slide-next]{right:12px}
.slide-exit-presentation{position:absolute;z-index:10;right:16px;bottom:16px;padding:7px 11px;border:1px solid #ffffff55;border-radius:6px;background:#111b;color:#fff;opacity:0;transition:opacity .15s}
body.presentation-mode{overflow:hidden;background:#000}
body.presentation-mode .workspace-controls,body.presentation-mode .manifest-view,body.presentation-mode .change-view{display:none}
body.presentation-mode .diff-drawer,body.presentation-mode .drawer-backdrop{display:none}
body.presentation-mode .deck-viewer{grid-template-rows:minmax(0,1fr)}
body.presentation-mode .deck-viewer-header{display:none}
body.presentation-mode .deck-viewer-stage{box-shadow:none}
body.presentation-mode .deck-viewer-header,body.presentation-mode .deck-viewer-slide .fragment-head{opacity:0;pointer-events:none}
body.presentation-mode .deck-viewer-slide .landmark-hotspot{display:none}
body.presentation-mode .deck-viewer-stage:hover .slide-step,body.presentation-mode .slide-step:focus-visible{opacity:.6}
body.presentation-mode .deck-viewer-stage:hover .slide-exit-presentation,body.presentation-mode .slide-exit-presentation:focus-visible{opacity:1}
@media(max-width:780px){.deck-viewer-header{padding:8px;gap:6px 10px}.deck-viewer-header strong{display:none}.slide-step{width:30px;height:46px}.slide-step[data-slide-previous]{left:6px}.slide-step[data-slide-next]{right:6px}}

/* Contextual views stay with the sidebar, leaving the whole pane for content. */
.view-tabs{display:flex;flex-direction:column;gap:2px}
.view-tab{display:flex;align-items:center;gap:8px;min-height:32px;border:0;border-radius:var(--radius);padding:6px 10px;background:transparent;color:var(--muted);font-size:12.5px;text-align:left}
.view-tab:hover{color:var(--ink);background:var(--bg-inset)}
.view-tab.active{color:var(--accent);background:var(--sel);font-weight:600}
.workspace-controls-home{flex:none;min-width:0}
.workspace-controls{padding:10px 14px 12px;border-top:1px solid var(--line);background:var(--bg-subtle)}
.workspace-controls .workspace-views-label{margin:0 10px 6px}
.workspace-controls:has(.view-tabs>:only-child) .workspace-views-label,.workspace-controls .view-tabs:has(>:only-child){display:none}
.workspace-controls .slide-present{justify-content:center;margin:6px 0 0;width:100%;height:30px;min-height:30px;border:1px solid var(--line)}
.workspace-status{display:flex;align-items:center;gap:6px;margin-top:8px;min-width:0}
.workspace-status .opening-badge{min-width:0;flex:1;overflow:hidden;text-overflow:ellipsis;margin:0;padding:4px 0;border:0;background:transparent;font-size:10px;line-height:1.4}
.workspace-status .theme-toggle{flex:none;width:28px;height:28px;margin-left:auto}
.workspace-controls-slot{margin:0 -10px calc(-1 * var(--rail-padding-bottom,32px));flex:none;background:var(--bg-subtle)}
.workspace-controls-slot:empty{display:none}
.review-deck-rail:has([data-workspace-controls-slot]){display:flex;flex-direction:column;overflow:hidden}
.review-deck-rail:has([data-workspace-controls-slot])>*{flex-shrink:0}
.review-deck-rail:has([data-workspace-controls-slot])>.review-outline-scroll{min-height:0;overflow:auto;flex:1;padding-bottom:16px}
/* Primary sections stay visible; the contextual outline changes below them. */
.side-tabs{display:grid;gap:3px;padding:0 0 16px;margin:0 14px 12px;border-bottom:1px solid var(--line)}
.side-tab{display:flex;align-items:center;gap:11px;min-height:36px;padding:8px 11px;border:1px solid transparent;border-radius:var(--radius);color:var(--muted);font:550 13px/1.4 var(--ui);text-decoration:none}
.side-tab:hover{color:var(--ink);background:var(--bg-inset)}
.side-tab.current{color:var(--accent);background:var(--sel);border-color:var(--accent-line);font-weight:650}
.side-tab .i{width:16px;height:16px;opacity:.85}
.review-coverage-surface{padding:18px 20px 40px}
.review-coverage-surface .review-coverage{margin-top:8px}
.top-meta{margin-left:auto;color:var(--faint);font:11px var(--mono)}
.top-meta[hidden]{display:none}
.theme-toggle{margin-left:auto;width:30px;height:30px;border-radius:8px}
.theme-toggle:hover{background:var(--panel, rgba(127,127,127,.12));color:var(--ink)}
.theme-toggle .i{width:18px;height:18px}
.theme-toggle>span{display:inline-grid}
.theme-toggle[data-theme-next="light"] .theme-icon-moon,.theme-toggle:not([data-theme-next="light"]) .theme-icon-sun{display:none}

/* Shell ------------------------------------------------------------------ */
.shell{display:grid;grid-template-columns:var(--sidebar-width) minmax(0,1fr);min-height:calc(100vh - var(--top))}
.shell.code-mode{grid-template-columns:280px minmax(0,1fr)}
.shell.surface-mode>.content{display:none}
.shell.tree-hidden{grid-template-columns:0 minmax(0,1fr)}
.sidebar{position:sticky;top:var(--top);height:calc(100vh - var(--top));display:flex;flex-direction:column;overflow:hidden;padding:0;background:var(--bg-subtle);border-right:1px solid var(--line)}
.tree-hidden .sidebar{overflow:hidden;padding-inline:0;border:0}
.sidebar-title{display:flex;align-items:center;gap:7px;padding:8px 4px 16px;margin-bottom:0;color:var(--ink);text-decoration:none;font-weight:650;font-size:15px;border-radius:var(--radius)}
.sidebar-title:hover{background:var(--bg-inset)}
.sidebar-title .i{display:block;width:26px;height:26px;padding:5px;border:1px solid var(--line);border-radius:var(--radius);color:var(--accent);background:var(--bg)}
.sidebar>.sidebar-title,.review-sidebar-header>.sidebar-title{flex:none;margin:0;padding:24px 22px 22px}
.sidebar>#sidebar-tabs{flex:none}
.sidebar>#sidebar-tabs .side-tabs,.review-sidebar-header>.side-tabs{margin-inline:14px}
.saga-side,.code-side{min-height:0;overflow:auto;padding:0 12px 32px;flex:1}
.sidebar-group-label{margin:14px 8px 6px;color:var(--muted);font:650 11px var(--ui);letter-spacing:.07em;text-transform:uppercase}
.side-label{margin:14px 6px 4px;color:var(--faint);font:600 11px var(--ui);letter-spacing:.02em}

/* Documentation navigation tree ------------------------------------------ */
.doc-tree{display:block}
.doc-row{display:flex;align-items:center;min-height:30px;border-radius:var(--radius)}
.doc-row:hover{background:var(--bg-inset)}
.doc-row.current{background:var(--sel)}
.doc-row.current>.doc-link{color:var(--accent);font-weight:600}
.doc-twisty{display:grid;place-items:center;width:20px;height:24px;flex:none;padding:0;border:0;background:transparent;color:var(--faint);border-radius:3px}
.doc-twisty:hover{color:var(--ink)}
.doc-twisty .i{width:13px;height:13px;transition:transform .12s ease}
.doc-twisty[aria-expanded=true] .i{transform:rotate(90deg)}
.doc-twisty.placeholder{visibility:hidden}
/* A row with no icon in a list where others have one reserves the width,
   so every row starts at the same place and none reads as a child. */
.doc-link .icon-placeholder{display:inline-block;visibility:hidden}
.doc-link{min-width:0;flex:1;padding:4px 8px 4px 0;color:var(--ink);text-decoration:none;font-size:13px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.doc-deck{margin-top:3px}
.doc-deck-link{display:flex;align-items:center;gap:6px;border:0;background:transparent;text-align:left;font:inherit;cursor:pointer}
.doc-deck-link .i{width:14px;height:14px;flex:none;color:var(--muted)}
.doc-deck-link[aria-expanded=true]{font-weight:600}
.doc-link[aria-current=page]{color:var(--accent);font-weight:600}
.doc-deck>.doc-children{margin:0 0 8px;padding:7px 0 2px;border-left:0;counter-reset:slide-thumbnail}
.doc-slide-thumbnail{margin:0;min-width:0;counter-increment:slide-thumbnail}
.doc-slide-thumbnail .slide-thumbnail-card{counter-increment:none}
.doc-children{margin-left:12px;border-left:0;padding-left:6px}
.doc-children:has(>.doc-slide-thumbnail){counter-reset:slide-thumbnail}
.doc-children[hidden]{display:none}
.doc-children .doc-link{font-size:12.5px;color:var(--muted)}
.doc-children .doc-row:hover .doc-link{color:var(--ink)}
.doc-requirement>.doc-row>.doc-link{display:flex;align-items:center;gap:6px}
.doc-requirement>.doc-row>.doc-link .i{width:14px;height:14px;flex:none;color:var(--accent)}
.doc-tree>.doc-requirement{margin:5px 0;padding:3px 0;border-block:1px solid var(--line-soft)}
.doc-tree>.doc-requirement>.doc-row{min-height:32px}
.doc-tree>.doc-requirement>.doc-row>.doc-link{font-weight:650}
.doc-requirement .doc-requirement .doc-link .i{width:12px;height:12px;color:var(--faint)}
.doc-group-link{min-width:0;border:0;background:transparent;text-align:left;font:inherit;cursor:pointer}
.doc-group>.doc-row>.doc-link{display:flex;align-items:center;gap:6px}
.doc-group>.doc-row>.doc-link .i{width:14px;height:14px;flex:none;color:var(--muted)}
.doc-tree>.doc-group>.doc-row{min-height:32px}
.doc-tree>.doc-group>.doc-row>.doc-link{font-weight:650}
.doc-static{display:flex;align-items:center;gap:6px;cursor:default}
.doc-gap>.doc-row>.doc-link{color:var(--faint);font-weight:400}
.doc-gap>.doc-row>.doc-link .i{color:var(--faint)}
.doc-note{flex:none;padding:0 8px 0 4px;color:var(--faint);font-size:11px;white-space:nowrap}
.doc-row:has(>.doc-note){flex-wrap:wrap}
.doc-row:has(>.doc-note)>.doc-link{flex:0 0 auto;max-width:calc(100% - 24px)}
.doc-row:has(>.doc-note)>.doc-note{flex:1 0 auto;text-align:right}
/* Documentation titles wrap rather than truncate: a sidebar that cuts a name
   short makes the reader open it to learn what it is. */
.doc-tree .doc-link{white-space:normal;overflow-wrap:anywhere;line-height:1.35}
.doc-tree a.doc-link:has(>.i){display:flex;align-items:flex-start;gap:6px}
.doc-tree a.doc-link>.i{flex:none;width:13px;height:13px;margin-top:2px}

/* Grouped outline: labels establish hierarchy without repeating an icon on every row. */
.doc-tree .doc-link>.i,.doc-tree .doc-link>.icon-placeholder{display:none}
.doc-tree .doc-link{padding-block:6px;line-height:1.4}
.doc-tree>.doc-node>.doc-children{margin-left:0;padding-left:0}
.doc-tree>.doc-node:has(>[data-nav-row="nav-features"]){margin-top:0}
[data-nav-row="nav-features"]>.doc-link,[data-nav-row="nav-roadmap"]>.doc-link{font-size:11px;font-weight:650;letter-spacing:.07em;text-transform:uppercase;color:var(--muted)}
#nav-features>.doc-node>.doc-row>.doc-link{color:var(--ink);font-size:13px;font-weight:550}
#nav-features .doc-feature:has(>.doc-children:not([hidden])){margin-block:6px 12px;padding-block:5px;border-block:1px solid var(--line-soft)}
#nav-features .doc-feature:has(>.doc-children:not([hidden]))>.doc-row>.doc-link{font-weight:650}
#nav-features>.doc-node>.doc-children>.doc-group:not(.doc-feature)>.doc-row>.doc-link{font:600 11px/1.4 var(--ui);letter-spacing:.06em;text-transform:uppercase;color:var(--muted);padding-top:10px}
.doc-tree .doc-row.current>.doc-link,.doc-tree .doc-link[aria-current=page]{color:var(--accent);font-weight:600}
.doc-row.current{box-shadow:inset 2px 0 var(--accent)}

/* The features index -------------------------------------------------------- */
.app-lede{margin:6px 0 0;color:var(--muted);font-size:13px;max-width:60ch}
.app-empty{color:var(--muted)}
.feature-index{display:grid;gap:10px;margin:0;padding:0;list-style:none}
.feature-index-row{padding:12px 14px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg-subtle)}
.feature-index-row.current{border-color:var(--accent-line)}
.feature-index-link{font:650 15px/1.3 var(--ui);color:var(--accent);text-decoration:none}
.feature-index-badge{margin-left:8px;color:var(--faint);font-size:11px}
.feature-index-counts{margin:4px 0 0;color:var(--faint);font:11px var(--mono)}
.feature-index-description{margin:6px 0 0;color:var(--muted);font-size:13px}

.review-detail-heading{margin:22px 0 10px;font:600 14px/1.3 var(--ui)}
.overview-directory{margin:22px 0 0}
.overview-directory h2{margin:0 0 8px;font:600 14px/1.3 var(--ui)}
.overview-parts{display:grid;gap:8px;margin:0;padding:0;list-style:none}
.overview-part{display:flex;flex-wrap:wrap;align-items:baseline;gap:8px;padding:10px 12px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg-subtle)}
.overview-part-link{font:650 14px/1.3 var(--ui);color:var(--accent);text-decoration:none}
.overview-part-link:hover{text-decoration:underline}
.overview-part-count{color:var(--faint);font:11px var(--mono)}
.overview-part-note{flex:1 1 100%;margin:0;color:var(--muted);font-size:12px}
.overview-part.gap .overview-part-note{color:var(--faint)}

/* Directories: the filterable table every section header opens ----------- */
.directory{margin-top:4px}
.directory-filter{display:flex;align-items:center;gap:8px;margin:0 0 10px;max-width:520px}
.directory-search{flex:1;display:flex;align-items:center;gap:8px;min-width:0}
.directory-search-label{color:var(--muted);font:12px var(--ui);white-space:nowrap}
.directory-filter input[type=search]{min-width:0;width:100%;height:36px;padding:0 12px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg);color:var(--ink);font-size:13px}
.directory-filter input[type=search]::-webkit-search-cancel-button{-webkit-appearance:none}
.directory-filter-go{height:36px;padding:0 12px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg-subtle);color:var(--ink);font:13px var(--ui);cursor:pointer}
.directory-filter-go:hover{background:var(--bg-inset)}
.directory-filter-clear{color:var(--muted);font-size:12px;text-decoration:none}
.directory-load{display:inline-block;width:1px;height:1px;vertical-align:top}
.directory-archived{display:inline-flex;align-items:center;gap:4px;flex:none;color:var(--muted);font-size:12px;white-space:nowrap;cursor:pointer}
.directory-filter-clear:hover{color:var(--accent)}
.directory-scroll{max-width:100%;overflow-x:auto;overscroll-behavior-x:contain;background:linear-gradient(to right,var(--bg) 40%,transparent) left/28px 100% no-repeat local,linear-gradient(to left,var(--bg) 40%,transparent) right/28px 100% no-repeat local,radial-gradient(farthest-side at 0 50%,color-mix(in srgb,var(--ink) 16%,transparent),transparent) left/10px 100% no-repeat scroll,radial-gradient(farthest-side at 100% 50%,color-mix(in srgb,var(--ink) 16%,transparent),transparent) right/10px 100% no-repeat scroll}
.directory-table{width:100%;border-collapse:collapse;font:13px/1.45 var(--ui);table-layout:auto}
.directory-table caption{caption-side:top;margin-bottom:6px;color:var(--faint);font:12px var(--ui);text-align:left}
.directory-table th,.directory-table td{padding:12px 14px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top;overflow-wrap:break-word}
.directory-table thead th{position:sticky;top:0;background:var(--bg-subtle);color:var(--muted);font:600 11px/1 var(--ui);letter-spacing:.04em;text-transform:uppercase;white-space:nowrap}
.directory-table tbody th{min-width:18ch;font-weight:600}
.directory-table tbody tr:hover{background:var(--bg-subtle)}
.directory-table tr.current{background:var(--bg-subtle)}
.directory-table tr.current > th{box-shadow:inset 2px 0 0 var(--accent)}
.directory-table .wide{width:45%}
.directory-table .numeric{width:1%;text-align:right;font:12px var(--mono);white-space:nowrap}
.directory-table a{color:var(--accent);text-decoration:none}
.directory-table a:hover{text-decoration:underline}
.directory-note{display:block;color:var(--faint);font:11px var(--ui);margin-top:3px}
.directory-gap{color:var(--faint);font-style:italic}
.directory-none{margin:10px 0 0;color:var(--muted);font-size:13px}
.directory-growth{margin:10px 0 0;max-width:70ch}

/* Changed-file tree ------------------------------------------------------ */
.tree-tools{display:flex;align-items:center;gap:4px;padding:2px 4px 6px}
.tree-search{position:relative;flex:1;display:flex;align-items:center}
.tree-search .i{position:absolute;left:7px;width:13px;height:13px;color:var(--faint);pointer-events:none}
.tree-tools input[type=search]{min-width:0;width:100%;height:26px;padding:0 8px 0 25px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg);font-size:12px}
.tree-tools input[type=search]::-webkit-search-cancel-button{-webkit-appearance:none}
.tree-summary{margin:0 6px 6px;color:var(--faint);font:11px var(--mono)}
.tree-empty{margin:8px 6px;color:var(--muted);font-size:12px}
.file-tree{display:block;max-width:100%;overflow-x:auto;overscroll-behavior-x:contain;scrollbar-width:thin}
.file-tree summary,.file-tree a{display:flex;align-items:center;gap:6px;width:max-content;min-width:100%;min-height:24px;padding:0 6px 0 calc(4px + var(--depth,0) * 12px);border-radius:var(--radius);color:var(--ink);text-decoration:none;font:12px var(--mono);white-space:nowrap}
.file-tree summary{list-style:none;cursor:pointer;color:var(--muted)}
.file-tree summary::-webkit-details-marker{display:none}
.file-tree summary:hover,.file-tree a:hover{background:var(--bg-inset)}
.file-tree .twisty{width:12px;height:12px;flex:none;color:var(--faint);transition:transform .12s ease}
.file-tree details[open]>summary .twisty{transform:rotate(90deg)}
.file-tree .tree-name{min-width:max-content;overflow:visible;text-overflow:clip}
.file-tree .selected{background:var(--sel);box-shadow:inset 2px 0 var(--accent);color:var(--accent);font-weight:600}
.file-tree .reviewed .tree-name{color:var(--muted)}
.file-tree .counts{margin-left:auto;padding-left:8px;color:var(--faint);font:11px var(--mono)}

/* Content ---------------------------------------------------------------- */
.content{width:min(1280px,100%);padding:36px clamp(16px,3vw,40px) 96px}
.shell.slide-mode{height:calc(100vh - var(--top));min-height:0;overflow:hidden}
.shell.slide-mode>.sidebar{position:relative;top:auto;height:100%}
.shell.slide-mode>.content{width:100%;height:100%;padding:0;overflow:hidden}
.shell.slide-mode #view-slides{height:100%}
.code-mode .content{width:100%;padding:0 0 40px}
#page,.page-root,.page-tabs,.page-surfaces{display:contents}
.sr-only{position:absolute;width:1px;height:1px;margin:-1px;padding:0;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap;border:0}
.view{display:none}
.view.active{display:block}
.page-heading{margin:0 0 18px}
.page-heading h1,.page-heading h2{margin:0;font:650 26px/1.25 var(--ui);letter-spacing:-.03em}
.coverage-totals{margin:6px 0 0;color:var(--faint);font:11px var(--mono)}
.coverage-totals .gap{color:var(--red);font-weight:600}
.fragment-placeholder,.section-placeholder{margin:0;padding:8px 10px;color:var(--faint);font:11px var(--mono)}
.breadcrumbs{display:flex;align-items:center;gap:6px;margin:0 0 14px;color:var(--muted);font-size:12px}
.breadcrumbs a{color:var(--muted);text-decoration:none}
.breadcrumbs a:hover{color:var(--accent);text-decoration:underline}
.alert{display:flex;gap:9px;align-items:flex-start;margin:0 0 20px;padding:10px 12px;border:1px solid var(--warning-line);border-left:3px solid var(--amber);border-radius:var(--radius);background:var(--warning-bg);font-size:12.5px}
.alert .i{color:var(--amber);margin-top:1px}
.alert strong{display:block;margin-bottom:2px}
.remaining{margin:0;padding:24px;color:var(--muted);text-align:center;font-size:12.5px}

/* Requirements ---------------------------------------------------------- */
.requirements-page{max-width:940px;margin:0 auto}
.terms-page{max-width:940px;margin:0 auto}
.app-page{display:grid;grid-template-columns:minmax(0,1fr);gap:22px;max-width:940px;margin:0 auto}
.app-page:has(.directory),.terms-page:has(.directory){max-width:none}
.app-page .term-code{overflow-x:auto}
.test-case-page .term-code-list>h3::first-letter{text-transform:uppercase}
.app-page-kind{margin:0 0 4px;color:var(--muted);font:650 11px/1.3 var(--ui);letter-spacing:.04em;text-transform:uppercase}
.app-page-section>h2,.requirement-trace>h2{margin:0 0 10px;color:var(--muted);font:650 12px/1.3 var(--ui);letter-spacing:.04em;text-transform:uppercase}
.app-page-section>h3,.requirement-trace h3{margin:14px 0 6px;font:650 14px/1.3 var(--ui)}
.trace-links{display:grid;gap:8px;margin:0;padding:0;list-style:none}
.trace-links>li{padding:10px 14px;border:1px solid var(--line-soft);border-radius:8px;background:var(--bg);font:14px/1.45 var(--ui)}
.trace-links a{color:var(--accent);text-decoration:none;font-weight:600}
.trace-links a:hover{text-decoration:underline}
.trace-kind{margin-left:6px;padding:1px 7px;border-radius:999px;background:var(--bg-inset);color:var(--muted);font:600 11px var(--ui)}
.trace-note{margin-left:6px;color:var(--muted);font:12px var(--ui)}
.trace-rationale{margin:5px 0 0;color:var(--muted);font:13px/1.5 var(--ui)}
.feature-summary{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:10px;margin:0}
.feature-summary>div{padding:10px 14px;border:1px solid var(--line-soft);border-radius:8px;background:var(--bg-subtle)}
.feature-summary dt{color:var(--muted);font:650 11px/1.3 var(--ui);letter-spacing:.04em;text-transform:uppercase}
.feature-summary dd{margin:4px 0 0;font:600 16px/1.4 var(--ui)}
.feature-summary dd small{color:var(--muted);font:12px var(--ui)}
.test-steps{display:grid;gap:8px;margin:0;padding-left:22px;font:14px/1.5 var(--ui)}
.test-steps p{margin:0}
.test-runs{display:grid;gap:8px;margin:0;padding:0;list-style:none}
.test-run{padding:10px 14px;border:1px solid var(--line-soft);border-left:3px solid var(--line);border-radius:8px;font:14px/1.45 var(--ui)}
.test-run.passed{border-left-color:var(--green)}.test-run.failed{border-left-color:var(--red)}.test-run.blocked,.test-run.skipped{border-left-color:var(--amber)}
.test-run p{margin:5px 0 0}
.requirement-trace{display:grid;gap:4px}
.historical-requirement{display:grid;gap:8px;padding:15px 17px;border:1px solid color-mix(in srgb,var(--red) 45%,var(--line));border-left:5px solid var(--red);border-radius:9px;background:color-mix(in srgb,var(--del-bg) 70%,var(--bg));color:var(--ink)}
.historical-requirement header{display:flex;align-items:baseline;gap:9px}
.historical-requirement header span,.requirement-history-badge{padding:3px 7px;border-radius:999px;background:var(--red);color:#fff;font:750 9px/1.2 var(--ui);letter-spacing:.06em;text-transform:uppercase}
.historical-requirement h2{margin:0;font:700 17px/1.3 var(--ui)}
.historical-requirement p{margin:0;font:13.5px/1.5 var(--ui)}
.historical-requirement-date,.historical-requirement-reason{color:var(--muted)}
.historical-replacements{display:grid;gap:6px;margin-top:2px;padding-top:10px;border-top:1px solid color-mix(in srgb,var(--red) 25%,var(--line-soft))}
.historical-replacements h3{margin:0;font:700 12px/1.3 var(--ui);letter-spacing:.04em;text-transform:uppercase}
.historical-no-replacement{margin-top:2px!important;padding-top:10px;border-top:1px solid color-mix(in srgb,var(--red) 25%,var(--line-soft));font-weight:600!important}
.requirements-feature{margin:0 0 28px}
.requirements-feature-head h2{margin:0 0 4px;font:650 18px/1.3 var(--ui)}
.requirements-feature-head h2 a{color:var(--ink);text-decoration:none}
.requirements-feature-head h2 a:hover{color:var(--accent)}
.requirements-feature-head p{margin:0 0 12px;color:var(--muted);font:13.5px/1.55 var(--ui)}
.observe-coverage-note{margin:0 0 12px;color:var(--muted);font:13px/1.5 var(--ui)}
.observe-coverage-empty{color:var(--muted);font:13px var(--ui)}
.observe-references{display:grid;gap:4px;margin:0 0 10px;padding:0;list-style:none;font:12px var(--mono)}
.observe-references li{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.observe-references .gap{color:var(--red);font:600 12px var(--ui)}
.criterion-page h1{font-size:24px;line-height:1.35}
.criterion-trace{margin-top:8px;font:12.5px/1.45 var(--ui);color:var(--muted)}
.criterion-trace a{color:var(--accent);text-decoration:none}
/* A footnote reads as one: it sits last, stays small, and never competes with
the record's own content for the top of the page. */
.related-reviews{margin:26px 0 0;padding:10px 0 0;border-top:1px solid var(--line)}
.related-reviews h2{margin:0 0 4px;font:600 12px/1.4 var(--ui);letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
.related-reviews ul{list-style:none;margin:0;padding:0;display:flex;flex-wrap:wrap;gap:4px 14px}
.related-reviews li{font:13px/1.5 var(--ui)}
.related-reviews a{color:var(--accent);text-decoration:none}
.related-review-pr,.related-review-state{color:var(--muted);font-size:12px}
.related-reviews-note{margin:5px 0 0;color:var(--muted);font:12px/1.45 var(--ui)}
.terms-lede{margin:0 0 18px;color:var(--muted);font:14px/1.55 var(--ui)}
.terms-list{display:grid;gap:10px;margin:0}
.terms-entry{padding:13px 16px;border:1px solid var(--line);border-radius:9px;background:var(--bg)}
.terms-entry.retired{opacity:.7}
.terms-entry dt{font:650 16px/1.3 var(--ui)}
.terms-entry dt a{color:inherit;text-decoration:none}
.terms-entry dt a:hover{color:var(--accent)}
.terms-entry dt small{margin-left:4px;color:var(--muted);font:500 12px var(--ui)}
.terms-entry dd{margin:6px 0 0;color:var(--muted);font:13.5px/1.55 var(--ui)}
.term-page{display:grid;gap:22px}
.term-page h2,.requirement-terms h2{margin:0 0 8px;color:var(--muted);font:650 12px/1.3 var(--ui);letter-spacing:.04em;text-transform:uppercase}
.term-definition p{max-width:800px;margin:0;font:500 19px/1.5 var(--ui);white-space:pre-line}
.term-state{color:var(--amber);font:600 12px var(--ui)}
.term-links{display:flex;flex-wrap:wrap;gap:7px;margin:0;padding:0;list-style:none}
.term-links li{padding:4px 10px;border:1px solid var(--line-soft);border-radius:999px;background:var(--bg-subtle);font:500 12.5px var(--ui)}
.term-links a{color:var(--accent);text-decoration:none}
.term-empty{margin:0;color:var(--muted);font:13px var(--ui)}
.term-code{margin:0 0 12px;overflow:hidden;border:1px solid var(--line);border-radius:8px;background:var(--bg)}
.term-code.stale{border-color:var(--warning-line)}
.term-code figcaption{display:flex;align-items:center;gap:7px;padding:8px 12px;border-bottom:1px solid var(--line-soft);background:var(--bg-subtle);font:12px var(--ui)}
.term-code figcaption code{font:11.5px var(--mono);overflow-wrap:anywhere}
.term-code-note{margin:0;padding:8px 12px;border-bottom:1px solid var(--line-soft);background:var(--warning-bg);color:var(--amber);font:12.5px/1.45 var(--ui)}
.term-code-lines{width:100%;border-collapse:collapse;font:12.5px/1.6 var(--mono)}
.term-code-lines th{width:1%;padding:0 10px;color:var(--faint);font-weight:400;text-align:right;user-select:none}
.term-code-lines td{padding:0 12px 0 4px;white-space:pre}
.term-code-lines tr.referenced{background:var(--accent-soft)}
.term-code-lines tr.referenced th{color:var(--accent)}
.requirement-terms{margin:0}
.file-terms{margin-top:12px}
.file-terms h3{margin:0 0 6px;color:var(--muted);font:650 11px/1.3 var(--ui);letter-spacing:.04em;text-transform:uppercase}
.requirements-header{margin:0 0 20px;padding-bottom:14px;border-bottom:1px solid var(--line)}
.requirements-header h1,.requirement-story-hero h1{margin:0;color:var(--ink);font:650 28px/1.15 var(--ui);letter-spacing:-.025em}
.requirements-story-list{display:grid;gap:10px}
.requirements-story-card{overflow:hidden;border:1px solid var(--line);border-radius:9px;background:var(--bg);transition:border-color .14s}
.requirements-story-card:hover{border-color:var(--accent-line)}
.requirements-story-card.historical{border-color:color-mix(in srgb,var(--red) 32%,var(--line));background:color-mix(in srgb,var(--del-bg) 35%,var(--bg))}
.requirements-story-card>header{padding:16px 17px 0}
.requirements-story-card>header>div{display:flex;align-items:center;gap:9px;flex-wrap:wrap}
.requirements-story-card h2{margin:0;font:650 17px/1.3 var(--ui)}
.requirements-story-card h2 a{color:inherit;text-decoration:none}
.requirements-story-card h2 a:hover{color:var(--accent)}
.requirement-story-statement{margin:9px 17px 14px;color:var(--muted);font:13.5px/1.55 var(--ui)}
.requirements-criteria-preview{border-top:1px solid var(--line-soft);background:var(--bg-subtle)}
.requirements-criteria-preview>summary{display:flex;align-items:center;gap:6px;padding:9px 15px;list-style:none;color:var(--muted);cursor:pointer;font:600 11px var(--ui)}
.requirements-criteria-preview>summary::-webkit-details-marker{display:none}
.requirements-criteria-preview>summary .twisty{width:12px;height:12px;transition:transform .12s}
.requirements-criteria-preview[open]>summary .twisty{transform:rotate(90deg)}
.requirements-criteria-preview ol{display:grid;gap:5px;margin:0;padding:0 12px 12px;list-style:none}
.requirements-criteria-preview li a{display:grid;grid-template-columns:48px minmax(0,1fr);align-items:baseline;gap:9px;padding:8px 9px;border:1px solid var(--line-soft);border-radius:7px;background:var(--bg);color:inherit;text-decoration:none}
.requirements-criteria-preview li a:hover{border-color:var(--accent-line);background:var(--accent-soft)}
.requirements-criteria-preview li span{color:var(--accent);font:700 9.5px var(--ui);letter-spacing:.05em;text-transform:uppercase}
.requirements-criteria-preview li strong{font:500 12.5px/1.45 var(--ui)}
.requirements-empty{display:grid;gap:4px;padding:30px;border:1px dashed var(--line);border-radius:10px;color:var(--muted);text-align:center}
.requirements-breadcrumbs{display:flex;align-items:center;gap:7px;margin:0 0 18px;color:var(--faint);font-size:12px}
.requirements-breadcrumbs a{color:var(--accent);text-decoration:none}
.requirements-breadcrumbs strong{color:var(--ink)}
.requirement-story-page{display:grid;gap:20px}
.requirement-story-hero{padding-bottom:18px;border-bottom:1px solid var(--line)}
.requirements-conflict{display:flex;align-items:flex-start;gap:8px;padding:10px 12px;border:1px solid var(--warning-line);border-radius:8px;background:var(--warning-bg);color:var(--amber)}
.requirements-conflict .i{margin-top:2px}
.requirement-story-details{overflow:hidden;border:1px solid var(--line-soft);border-radius:8px;background:var(--bg)}
.requirement-story-details>summary{display:flex;align-items:center;gap:7px;padding:11px 14px;list-style:none;color:var(--muted);cursor:pointer;font:650 12px var(--ui)}
.requirement-story-details>summary::-webkit-details-marker{display:none}
.requirement-story-details>summary .twisty{width:13px;height:13px;transition:transform .12s}
.requirement-story-details[open]>summary .twisty{transform:rotate(90deg)}
.requirement-story-details-content{display:grid;gap:10px;padding:0 14px 14px}
.requirement-need>p:last-child{max-width:800px;margin:0;font:500 20px/1.5 var(--ui)}
.requirement-characterization{padding:14px;border:1px solid var(--line-soft);border-radius:7px;background:var(--bg-subtle)}
.requirement-characterization dl{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin:0}
.requirement-characterization dl>div{display:grid;gap:2px;padding-top:9px;border-top:1px solid var(--line-soft)}
.requirement-characterization dt{color:var(--faint);font:700 9px var(--ui);letter-spacing:.06em;text-transform:uppercase}
.requirement-characterization dd{margin:0;color:var(--ink);font:12.5px var(--ui)}
.requirement-characterization dd small{display:block;margin-top:2px;color:var(--muted);font:11px/1.4 var(--ui)}
.requirement-characterization code{font:11px var(--mono)}
.requirement-history-lists{display:grid;grid-template-columns:1fr 1fr;gap:9px}
.requirement-history-lists details{overflow:hidden;border:1px solid var(--line-soft);border-radius:8px;background:var(--bg)}
.requirement-history-lists summary{display:flex;align-items:center;gap:6px;padding:9px 10px;list-style:none;color:var(--muted);cursor:pointer;font:600 11px var(--ui)}
.requirement-history-lists summary::-webkit-details-marker{display:none}
.requirement-history-lists summary .twisty{width:12px;height:12px;transition:transform .12s}
.requirement-history-lists details[open] summary .twisty{transform:rotate(90deg)}
.requirement-history-lists summary span{margin-left:auto;font:10px var(--mono)}
.requirement-history-lists ol{display:grid;gap:1px;margin:0;padding:0 8px 8px;list-style:none}
.requirement-history-lists li{display:grid;gap:3px;min-width:0;padding:8px;border-radius:6px;background:var(--bg-subtle)}
.requirement-history-lists li.current{box-shadow:inset 2px 0 var(--accent);background:var(--accent-soft)}
.requirement-history-lists li strong{font:600 11px var(--ui)}
.requirement-history-lists li p{margin:0;color:var(--muted);font:11px/1.4 var(--ui)}
.requirement-history-lists li code{overflow:hidden;text-overflow:ellipsis;color:var(--faint);font:9.5px var(--mono)}
.requirement-history-lists li time{color:var(--faint);font:9px var(--mono)}
.requirement-criteria>header{margin-bottom:10px}
.requirement-criteria h2{margin:0;font:650 18px/1.3 var(--ui);letter-spacing:-.01em}
.requirement-criteria-list{display:grid;gap:9px}
.requirement-criterion{scroll-margin-top:calc(var(--top) + 14px);padding:14px 15px;border:1px solid var(--line);border-left:4px solid var(--accent-line);border-radius:9px;background:var(--bg);transition:border-color .14s,box-shadow .14s,transform .14s}
.requirement-criterion:hover{border-color:var(--accent-line);transform:translateY(-1px);box-shadow:0 4px 14px #1f232810}
.requirement-criterion.selected{border-color:var(--accent);background:var(--accent-soft);box-shadow:0 0 0 2px color-mix(in srgb,var(--accent) 18%,transparent)}
.requirement-criterion>header{display:flex;align-items:center;gap:12px}
.criterion-label{display:flex;align-items:center;gap:6px;color:var(--accent);font:750 10.5px var(--ui);letter-spacing:.06em;text-decoration:none;text-transform:uppercase}
.requirement-criterion>p{margin:9px 0 0;font:500 14px/1.55 var(--ui)}
.feature-page,.requirement-story-page{max-width:960px}
.feature-page .requirement-need,.authored-overview{margin:0}
.feature-page{gap:28px}
.feature-page .requirements-breadcrumbs{margin-bottom:0}
.feature-page>.reading-details{margin:0}
.authored-overview h2{margin:0 0 20px;font:650 22px/1.3 var(--ui)}
.authored-overview .fragment-markdown{max-width:74ch;font:400 16px/1.8 var(--ui);overflow-wrap:anywhere}
.authored-overview .fragment-markdown p{margin:0 0 1.2em}
.authored-overview .fragment-markdown li{margin:.45em 0}
.authored-overview .fragment{margin:0;padding:0;border:0;background:transparent;box-shadow:none}
.authored-overview .fragment-head{float:right;margin:0 0 8px 16px;min-height:0}
.authored-overview .fragment-markdown h3{font:650 21px/1.4 var(--ui);color:var(--ink);margin:1.4em 0 .6em}
.authored-overview .fragment-markdown h4{font:650 18px/1.4 var(--ui);color:var(--ink);margin:1.4em 0 .6em}
.authored-overview .fragment-markdown h5,.authored-overview .fragment-markdown h6{font:650 16px/1.5 var(--ui);color:var(--ink);margin:1.4em 0 .6em}
.authored-overview .fragment-markdown>:first-child{margin-top:0}
.authored-overview .fragment-markdown>:last-child{margin-bottom:0}
.requirement-story-page{gap:28px}
.requirement-need p{white-space:pre-wrap;overflow-wrap:anywhere}
.feature-page .requirement-need>p:last-child{font-weight:400;font-size:18px;line-height:1.7}
.reading-details{margin:20px 0;border-top:1px solid var(--line-soft);padding-top:16px}
.reading-details>summary{cursor:pointer;color:var(--muted);font:600 15px/1.6 var(--ui)}
.reading-details[open]>summary{margin-bottom:18px;color:var(--ink)}
.requirement-criteria-list{display:block;max-width:78ch;list-style:disc;padding-left:24px;margin:18px 0 0}
.requirement-criteria-list>li{padding:0 0 0 4px;margin:0 0 12px;color:var(--muted)}
.requirement-criterion{padding:0;border:0;border-bottom:1px solid var(--line-soft);border-radius:0;background:transparent;color:var(--ink)}
.requirement-criterion:hover{transform:none;box-shadow:none;border-color:var(--line)}
.requirement-criterion>summary{padding:12px 4px;cursor:pointer;font:500 16px/1.65 var(--ui);overflow-wrap:anywhere;white-space:pre-wrap}
.criterion-title{font:650 17px/1.45 var(--ui);color:var(--ink)}
.criterion-title+.criterion-statement{display:block;margin-top:4px;font-weight:400;color:var(--muted)}
.criterion-details>.authored-overview{margin:0 0 20px}
.requirement-criterion>summary::marker{color:var(--faint);font-size:11px}
.criterion-details{padding:10px 16px 20px;margin-bottom:8px;border-radius:6px;background:var(--bg-subtle)}
.criterion-details .criterion-label{margin:4px 0 18px}
.requirement-criterion:target{outline:2px solid var(--accent);outline-offset:4px}
.reading-details>summary:focus-visible,.requirement-criterion>summary:focus-visible{outline:2px solid var(--accent);outline-offset:3px;border-radius:3px}
.feature-page .feature-stories>li{padding:16px 0}
@media(max-width:640px){.requirement-characterization dl,.requirement-history-lists{grid-template-columns:1fr}.authored-overview .fragment-markdown{font-size:15px}.requirements-breadcrumbs{flex-wrap:wrap}}
/* Product narrative is read in distinct surfaces; secondary detail stays quiet. */
.criterion-page>.authored-overview,.feature-page>.authored-overview,.requirement-story-page>.authored-overview,.feature-page>[data-feature-stories],.requirement-story-page>.requirement-criteria{padding:28px 32px;border:1px solid var(--line-soft);border-radius:16px;background:var(--bg-subtle)}
.criterion-page>.authored-overview>h2,.feature-page>.authored-overview>h2,.requirement-story-page>.authored-overview>h2,.feature-page>[data-feature-stories]>h2,.requirement-story-page>.requirement-criteria>header{margin:0 0 24px;padding-bottom:16px;border-bottom:1px solid var(--line)}
.feature-page>[data-feature-stories]>h2{color:var(--ink);font:650 22px/1.3 var(--ui);letter-spacing:normal;text-transform:none}
.criterion-page>.requirement-need,.requirement-story-page>.requirement-need{padding:24px 28px;border:1px solid var(--accent-line);border-left:3px solid var(--accent);border-radius:12px;background:var(--accent-soft)}
.criterion-page>.requirement-need>p,.requirement-story-page>.requirement-need>p{font-weight:400;line-height:1.65}
.feature-page .feature-stories{gap:14px}
.feature-page .feature-stories>li{padding:18px 20px;border-color:var(--line);border-radius:10px}
.feature-page .feature-stories>li>a{display:inline-block;margin-bottom:6px;font-size:16px}
.feature-page .feature-stories .trace-note{display:block;margin:2px 0 8px}
.requirement-story-page .requirement-criteria-list{margin:0;padding-left:22px}
.requirement-story-page .requirement-criteria-list>li{margin-bottom:10px;padding-left:6px}
.requirement-story-page .requirement-criteria-list>li:last-child{margin-bottom:0}
.requirement-story-page .requirement-criterion>summary{padding:16px 8px}
.requirement-story-page .requirement-criterion[open]{border-bottom-color:transparent}
.requirement-story-page .criterion-details{padding:18px 20px;margin:0 0 14px;border:1px solid var(--line-soft);border-radius:10px;background:var(--bg)}
.feature-page>.reading-details,.requirement-story-page>.reading-details,.requirement-story-page>.requirement-story-details{margin:0;padding:0;border:1px solid var(--line-soft);border-radius:12px;background:var(--bg-subtle)}
.feature-page>.reading-details>summary,.requirement-story-page>.reading-details>summary,.requirement-story-page>.requirement-story-details>summary{padding:18px 22px;margin:0;font-size:14px}
.feature-page>.reading-details[open],.requirement-story-page>.reading-details[open]{padding:0 22px 22px}
.feature-page>.reading-details[open]>summary,.requirement-story-page>.reading-details[open]>summary{margin:0 -22px 16px;border-bottom:1px solid var(--line-soft)}
.requirement-story-page .requirement-story-details-content{padding:4px 22px 22px;gap:18px}
@media(max-width:640px){.criterion-page>.authored-overview,.feature-page>.authored-overview,.requirement-story-page>.authored-overview,.feature-page>[data-feature-stories],.requirement-story-page>.requirement-criteria{padding:20px 18px;border-radius:12px}.criterion-page>.requirement-need,.requirement-story-page>.requirement-need{padding:20px}.feature-page .feature-stories>li{padding:16px}.requirement-story-page .requirement-criteria-list{padding-left:16px}.requirement-story-page .requirement-criterion>summary{padding:14px 2px}}
/* Shared reading surfaces for the surrounding product vocabulary and checks. */
.reading-page{gap:28px;overflow-wrap:anywhere}
.reading-page .requirements-breadcrumbs{margin-bottom:0}
.reading-surface{min-width:0;margin:0;padding:28px 32px;border:1px solid var(--line-soft);border-radius:16px;background:var(--bg-subtle)}
.reading-surface>h2{margin:0 0 24px;padding-bottom:16px;border-bottom:1px solid var(--line);color:var(--ink);font:650 22px/1.3 var(--ui);letter-spacing:normal;text-transform:none}
.reading-lead{min-width:0;margin:0;padding:24px 28px;border:1px solid var(--accent-line);border-left:3px solid var(--accent);border-radius:12px;background:var(--accent-soft)}
.reading-lead>p,.reading-lead>p:last-child{margin:0;max-width:74ch;font:400 20px/1.65 var(--ui);white-space:pre-wrap}
.reading-page>.reading-details{min-width:0;margin:0;padding:0;border:1px solid var(--line-soft);border-radius:12px;background:var(--bg-subtle)}
.reading-page>.reading-details>summary{padding:18px 22px;margin:0;font-size:14px}
.reading-page>.reading-details[open]{padding:0 22px 22px}
.reading-page>.reading-details[open]>summary{margin:0 -22px 16px;border-bottom:1px solid var(--line-soft)}
.reading-page .term-code{overflow-x:auto}
[data-quality-execution-page] .term-code-lines th{white-space:nowrap;overflow-wrap:normal}
.reading-page .term-evidence-status .trace-note{display:block;margin:14px 0 0;line-height:1.6}
.reading-links{display:grid;gap:12px;margin:0;padding:0;list-style:none}
.reading-links>li{padding:16px 20px;border:1px solid var(--line);border-radius:10px;background:var(--bg);font:500 16px/1.6 var(--ui)}
.reading-links a{color:var(--accent);text-decoration:none}
.reading-links a:hover{text-decoration:underline}
.test-walkthrough>h3,.test-outcome>h3{margin:24px 0 12px;font:650 17px/1.4 var(--ui)}
.test-walkthrough>ul{padding-left:24px;font:400 16px/1.8 var(--ui)}
.test-walkthrough .test-steps{gap:16px;padding-left:26px;font:400 16px/1.75 var(--ui)}
.test-walkthrough .test-steps>li{padding:16px 20px;border:1px solid var(--line);border-radius:10px;background:var(--bg)}
.test-walkthrough .test-steps>li::marker{color:var(--muted);font-weight:600}
.test-walkthrough .test-step-result{margin-top:12px;padding-top:12px;border-top:1px solid var(--line-soft);color:var(--muted);font-size:15px}
.test-step-result>span{font-weight:650;color:var(--ink)}
.test-outcome{margin-top:24px;padding:20px 24px;border:1px solid var(--accent-line);border-radius:10px;background:var(--accent-soft)}
.test-outcome>h3{margin:0 0 8px}
.test-outcome>p{margin:0;font:400 16px/1.75 var(--ui);white-space:pre-wrap}
@media(max-width:640px){.reading-surface{padding:20px 18px;border-radius:12px}.reading-lead{padding:20px}.reading-lead>p,.reading-lead>p:last-child{font-size:18px}.test-walkthrough .test-steps{padding-left:22px}.test-walkthrough .test-steps>li{padding:14px}.test-outcome{padding:16px}.reading-surface>h2{font-size:20px}}
.opening-badge{font:600 12px/1 var(--ui);padding:5px 9px;border-radius:999px;border:1px solid var(--line);color:var(--muted);background:var(--bg-subtle);white-space:nowrap;margin-right:8px}
.opening-badge.compare{color:var(--accent);border-color:var(--accent-line);background:var(--accent-soft)}
.layer-quiet{opacity:1;transition:opacity .15s}.layer-quiet:hover,.layer-quiet:focus-within{opacity:1}
.fragment.layer-changed,.section.layer-changed{box-shadow:inset 3px 0 0 var(--accent)}.fragment.layer-affected,.section.layer-affected{box-shadow:inset 3px 0 0 var(--amber)}
a.layer-changed{font-weight:600}a.layer-affected{font-style:italic}
.history-button{color:var(--muted)}
.change-view{position:fixed;z-index:20;inset:var(--top) 0 0 var(--sidebar-width);background:var(--bg);overflow:auto}.change-wrap{max-width:1100px;margin:0 auto;padding:24px 28px 64px;font:14px/1.5 var(--ui);color:var(--ink)}
.change-heading h1{margin:4px 0 6px;font-size:22px}.change-heading p{margin:0;color:var(--muted)}.change-note{color:var(--amber)!important;margin-top:6px!important}
.change-layer{margin-top:28px}.change-layer h2{font-size:17px;margin:0 0 4px;display:flex;gap:8px;align-items:baseline}.change-layer h2 span{color:var(--muted);font-weight:500}.change-layer-hint{color:var(--muted);margin:0 0 12px}
.change-record,.change-code-group{border:1px solid var(--line);border-radius:var(--radius);padding:12px 14px;margin:0 0 10px;background:var(--bg)}
.change-record header,.change-code-group header{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.change-badge{font:600 11px/1 var(--ui);text-transform:uppercase;letter-spacing:.04em;padding:3px 6px;border-radius:4px;background:var(--bg-inset);color:var(--muted)}
.change-badge.added{color:var(--green)}.change-badge.revised,.change-badge.changed{color:var(--accent)}.change-badge.retired{color:var(--red)}.change-badge.affected{color:var(--amber)}
.change-kind{color:var(--faint);font-size:12px}.change-title{font-weight:600;color:var(--ink)}.change-removed{color:var(--red);font-size:12px}
.change-pair{margin:8px 0 0;padding:6px 10px;border-radius:6px;background:var(--accent-soft)}.change-pair.ambiguous{background:var(--warning-bg)}
.before-after{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:10px;margin-top:10px}.before-after h3{font-size:12px;color:var(--muted);margin:0 0 4px;text-transform:uppercase}
.before-after pre,.change-hunk pre{margin:0;padding:8px 10px;background:var(--bg-subtle);border-radius:6px;font:12px/1.45 var(--mono);white-space:pre-wrap;overflow-wrap:anywhere}
.before-after .before pre{background:var(--del-bg)}.before-after .after pre{background:var(--add-bg)}
.change-causes{margin:8px 0 0;padding-left:18px}.change-cause-kind{font:600 11px/1 var(--ui);text-transform:uppercase;color:var(--amber);margin-right:4px}
.change-reasons{list-style:none;margin:10px 0 0;padding:8px 10px;border-left:3px solid var(--line);background:var(--bg-subtle);border-radius:0 6px 6px 0}.change-reasons li+li{margin-top:6px}.change-reasons p,.history-event p{margin:4px 0 0;white-space:pre-wrap;color:var(--muted)}
.change-reason-meta{color:var(--faint);font-size:12px}.change-collapsed{margin:4px 0 0;padding-left:16px}
.change-hunk{margin-top:8px}.change-hunk-path{font:12px var(--mono);color:var(--muted);margin-bottom:3px}.change-line{display:block}.change-line.old{background:var(--del-bg)}.change-line.new{background:var(--add-bg)}
.change-code-group.unreferenced{border-color:var(--warning-line)}
.history-events{padding-left:18px}.history-event{margin:10px 0}.history-open code{font-size:12px;overflow-wrap:anywhere}
@media(max-width:780px){.requirement-characterization dl,.requirement-history-lists{grid-template-columns:1fr}.requirements-criteria-preview li a{grid-template-columns:42px minmax(0,1fr)}}

/* Chapter list ----------------------------------------------------------- */
.chapter-index{margin-top:28px;border-top:1px solid var(--line-soft);padding-top:14px}
.chapter-index>h2{margin:0 0 4px;font:600 12px var(--ui);color:var(--muted)}
.chapter-pages{border-bottom:1px solid var(--line-soft)}
.chapter-pages>.chapter{margin:0;padding:0;border-top:1px solid var(--line-soft)}
.chapter>.chapter-head{min-height:44px;padding:4px 2px}
.chapter-head h2{min-width:0;flex:1;font-size:15px}
.chapter-head h2 a{color:inherit;text-decoration:none}
.chapter-head h2 a:hover{color:var(--accent)}
.chapter-toggle{display:grid;place-items:center;width:26px;height:26px;padding:0;border:0;border-radius:4px;background:transparent;color:var(--faint)}
.chapter-toggle:hover{background:var(--bg-subtle);color:var(--ink)}
.chapter-toggle .twisty{transition:transform .14s ease}
.chapter.open>.chapter-head .chapter-toggle .twisty{transform:rotate(90deg)}
.chapter-body{padding:2px 0 22px 28px}
.chapter-body[hidden]{display:none}

/* Essay: title, subtext, abstract, then unframed prose. */
.essay-subtext{margin:8px 0 0;color:var(--muted);font:400 15px/1.5 var(--ui);max-width:74ch;overflow-wrap:anywhere}
.essay-abstract,.criterion-page>.requirement-need.essay-abstract,.requirement-story-page>.requirement-need.essay-abstract{margin:24px 0 32px;padding:2px 0 2px 20px;border:0;border-left:3px solid var(--accent);border-radius:0;background:transparent;box-shadow:none;max-width:74ch;overflow-wrap:anywhere}
.essay-abstract .fragment-markdown,.essay-abstract>p{font:400 17px/1.7 var(--ui);color:var(--ink)}
.essay-abstract p:first-child{margin-top:0}.essay-abstract p:last-child{margin-bottom:0}
.essay-body,.criterion-page>.authored-overview.essay-body,.feature-page>.authored-overview.essay-body,.requirement-story-page>.authored-overview.essay-body,.reading-surface.essay-body{margin:0;padding:0;border:0;border-radius:0;background:transparent;box-shadow:none;max-width:78ch}
.essay-abstract .fragment,.essay-abstract .fragment.active-fragment,.essay-body .fragment,.essay-body .fragment.active-fragment{margin:0;padding:0;border:0;background:transparent;box-shadow:none}
.essay-body .fragment-markdown{font:400 16px/1.8 var(--ui);max-width:74ch;overflow-wrap:anywhere}
.essay-body .fragment-markdown h3{font:650 22px/1.4 var(--ui);color:var(--ink);margin:1.6em 0 .6em}
.essay-body .fragment-markdown h4{font:650 19px/1.4 var(--ui);color:var(--ink);margin:1.4em 0 .6em}
.essay-body .fragment-markdown>:first-child{margin-top:0}
@media(max-width:640px){.essay-abstract,.criterion-page>.requirement-need.essay-abstract,.requirement-story-page>.requirement-need.essay-abstract{padding-left:14px}.essay-subtext{font-size:14px}.essay-body .fragment-markdown{font-size:15px}}

.essay-subtext.essay-body{margin:8px 0 0}.essay-subtext .fragment-markdown{font:400 15px/1.5 var(--ui);color:var(--muted)}

.feature-plan{display:flex;flex-wrap:wrap;gap:12px 28px;margin:20px 0;color:var(--ink)}.feature-plan dt{font-size:12px;color:var(--muted)}.feature-plan dd{margin:4px 0 0;font-size:14px}
.doc-tree>.doc-node:has(>[data-nav-row="nav-roadmap"]){margin-top:0}
[data-nav-row="nav-roadmap"]>.doc-link{font-size:11px;font-weight:650;letter-spacing:.07em;text-transform:uppercase;color:var(--muted)}
#nav-roadmap>.doc-node>.doc-row>.doc-link{color:var(--ink);font-size:13px;font-weight:550}
#nav-roadmap .doc-feature:has(>.doc-children:not([hidden])){margin-block:6px 12px;padding-block:5px;border-block:1px solid var(--line-soft)}
#nav-roadmap .doc-feature:has(>.doc-children:not([hidden]))>.doc-row>.doc-link{font-weight:650}
#nav-roadmap>.doc-node>.doc-children>.doc-group:not(.doc-feature)>.doc-row>.doc-link{font:600 11px/1.4 var(--ui);letter-spacing:.06em;text-transform:uppercase;color:var(--muted);padding-top:10px}

.doc-tree .doc-feature>.doc-row>.doc-link{color:var(--ink);font-size:13px;font-weight:550;letter-spacing:normal;text-transform:none;padding-block:7px}

/* Sections and fragments ------------------------------------------------- */
.section{scroll-margin-top:calc(var(--top) + 12px);margin:22px 0}
.section .section{margin-left:0;padding-left:14px;border-left:1px solid var(--line-soft)}
.section-head{display:flex;justify-content:space-between;align-items:center;gap:12px}
.section h2{margin:0;font:600 17px/1.35 var(--ui);letter-spacing:-.01em}
.section .section h2{font-size:14.5px;color:var(--muted)}
.section-actions,.fragment-actions{display:flex;align-items:center;gap:2px}
.section-actions>.diff-button,.section-actions>.permalink,.fragment-actions>.diff-button,.fragment-actions>.landmark-menu,.fragment-actions>.permalink{opacity:0;transition:opacity .12s}
.section:hover>.section-actions>.diff-button,.section:hover>.section-actions>.permalink,.section:hover>.section-head>.section-actions>.diff-button,.section:hover>.section-head>.section-actions>.permalink,.section-head:focus-within>.section-actions>.diff-button,.section-head:focus-within>.section-actions>.permalink,.fragment:hover>.fragment-head>.fragment-actions>.diff-button,.fragment:hover>.fragment-head>.fragment-actions>.landmark-menu,.fragment:hover>.fragment-head>.fragment-actions>.permalink,.fragment-head:focus-within>.fragment-actions>.diff-button,.fragment-head:focus-within>.fragment-actions>.landmark-menu,.fragment-head:focus-within>.fragment-actions>.permalink{opacity:1}
.fragment{position:relative;scroll-margin-top:calc(var(--top) + 12px);margin:14px 0;padding:0 0 0 12px;border-left:2px solid transparent;outline:0}
.fragment.active-fragment{border-left-color:var(--active-fragment-line)}
.fragment-head{position:relative;z-index:20;display:flex;justify-content:flex-end;gap:8px;align-items:center;min-height:22px}
.fragment-stage{position:relative;min-height:40px}
.prototype-hero{display:flex;align-items:flex-end;justify-content:space-between;gap:16px}.prototype-open{flex:none;padding:6px 12px;border:1px solid var(--line);border-radius:var(--radius);color:var(--ink);font:600 13px var(--ui);text-decoration:none}.prototype-open:hover{border-color:var(--ink)}.prototype-revisions{display:flex;flex-wrap:wrap;gap:6px;margin:14px 0 0}.prototype-revisions a{padding:2px 8px;border:1px solid var(--line-soft);border-radius:999px;color:var(--muted);font:12px var(--mono);text-decoration:none}.prototype-revisions a[aria-current]{border-color:var(--ink);color:var(--ink)}.prototype-stage{margin:16px 0}.prototype-frame{display:block;width:100%;height:min(78vh,900px);border:1px solid var(--line-soft);border-radius:var(--radius);background:#fff}.prototype-location{color:var(--muted);font:12px var(--ui)}
.fragment-frame{display:block;width:100%;min-height:380px;border:1px solid var(--line-soft);border-radius:var(--radius);background:var(--bg)}
.fragment-image{display:block;max-width:100%;height:auto}
.fragment-markdown{font:14px/1.65 var(--ui);color:var(--ink)}
.fragment-markdown>:first-child{margin-top:0}
.fragment-markdown h1,.fragment-markdown h2,.fragment-markdown h3,.fragment-markdown h4{margin:1.5em 0 .4em;font-weight:600;letter-spacing:-.01em;line-height:1.3}
.fragment-markdown h1{font-size:18px}
.fragment-markdown h2{font-size:16px}
.fragment-markdown h3{font-size:14px}
.fragment-markdown h4{font-size:13px;color:var(--muted)}
.fragment-markdown code{padding:.15em .35em;border-radius:4px;background:var(--bg-inset);font:12px var(--mono)}
.fragment-markdown pre,.plain{overflow:auto;padding:10px 12px;border:1px solid var(--line-soft);border-radius:var(--radius);background:var(--bg-subtle);font:12px/1.5 var(--mono)}
.fragment-markdown pre code{padding:0;background:transparent}
.fragment-markdown blockquote{margin:1em 0;padding-left:12px;border-left:2px solid var(--line);color:var(--muted)}
.fragment-markdown table{border-collapse:collapse;font-size:12.5px}
.fragment-markdown th,.fragment-markdown td{padding:5px 9px;border:1px solid var(--line-soft);text-align:left}
.fragment-markdown th{background:var(--bg-subtle)}
.fragment-markdown .footnote-ref{display:inline-flex;align-items:center;justify-content:center;min-width:1.25em;height:1.25em;margin:0 .08em;padding:0 .25em;border-radius:999px;background:var(--bg-inset);color:var(--muted);font:600 10px/1 var(--mono);text-decoration:none;vertical-align:super}
.fragment-markdown .footnote-ref:hover,.fragment-markdown .footnote-ref:focus-visible{background:var(--footnote-hover-bg);color:var(--accent)}
.fragment-markdown .footnote-ref.diff-citation{background:var(--citation-bg);color:var(--accent);cursor:pointer}
.fragment-markdown .footnotes{margin-top:24px;color:var(--muted);font-size:12.5px}
.fragment-markdown .footnotes hr{height:1px;margin:0 0 10px;border:0;background:var(--line-soft)}
.fragment-markdown .footnotes ol{margin:0;padding-left:24px}
.fragment-markdown .footnotes li{padding:2px 0 2px 4px}
.fragment-markdown .footnotes p{margin:.35em 0}
.fragment-markdown .footnote-backref{color:var(--muted);text-decoration:none}
.fragment-markdown .footnotes .content-landmark-text{background:var(--landmark-bg)}

/* Quiet controls --------------------------------------------------------- */
.btn,button{font:12px var(--ui);border:1px solid transparent;border-radius:var(--radius);padding:4px 9px;background:var(--bg-inset);color:var(--ink)}
.btn:hover,button:hover{background:var(--button-hover)}
.btn-primary{background:var(--primary-bg);border-color:var(--primary-bg);color:var(--primary-ink)}
.btn-primary:hover{background:var(--primary-hover)}
.icon-button{display:inline-grid;place-items:center;width:24px;height:24px;padding:0;border:0;background:transparent;color:var(--muted)}
.icon-button:hover{background:var(--bg-inset);color:var(--ink)}
.icon-button[aria-pressed=true]{background:var(--accent-soft);color:var(--accent)}
.diff-button{display:inline-flex;align-items:center;gap:4px;width:auto;padding:0 6px;font:11px var(--mono)}
.stories-button{display:inline-flex;align-items:center;gap:4px;width:auto;padding:0 6px;font:11px var(--mono)}
.diff-counts{display:inline-flex;gap:5px;font-weight:600}
.diff-counts .add{color:var(--green)}
.diff-counts .del{color:var(--red)}
.permalink{position:relative;display:inline-grid;place-items:center;width:24px;height:24px;padding:0;border:0;background:transparent;color:var(--faint)}
.permalink:hover{background:var(--bg-inset);color:var(--accent)}
.permalink.copied:after{position:absolute;right:0;bottom:calc(100% + 4px);z-index:5;content:'Copied';padding:2px 6px;border-radius:4px;background:var(--copied-bg);color:var(--copied-ink);font:11px var(--ui);white-space:nowrap}
.fragment-heading{display:flex;align-items:center;gap:4px;scroll-margin-top:calc(var(--top) + 12px)}
.fragment-heading .heading-permalink{display:inline-grid;place-items:center;width:22px;height:20px;opacity:0;color:var(--faint);text-decoration:none}
.fragment-heading:hover .heading-permalink,.fragment-heading:focus-within .heading-permalink,.heading-permalink:focus-visible{opacity:1}

/* Landmarks -------------------------------------------------------------- */
.landmark-target{position:absolute;top:0;left:0;width:1px;height:1px;scroll-margin-top:calc(var(--top) + 12px)}
.landmark-menu{position:relative}
.landmark-menu>[data-landmark-menu-toggle]{padding:0;border:0;background:transparent;display:grid;place-items:center;width:24px;height:24px;list-style:none;border-radius:var(--radius);color:var(--muted);cursor:pointer}
.landmark-menu>[data-landmark-menu-toggle]:hover{background:var(--bg-inset);color:var(--ink)}
.landmark-list{position:absolute;z-index:20;right:0;top:calc(100% + 4px);width:min(280px,75vw);padding:4px;background:var(--bg);border:1px solid var(--line);border-radius:var(--radius);box-shadow:var(--shadow)}
.landmark-list>div{display:flex;align-items:center;gap:2px;border-radius:4px}
.landmark-list>div:hover{background:var(--bg-subtle)}
.landmark-list a:first-child{min-width:0;flex:1;padding:5px 7px;color:var(--ink);text-decoration:none;font-size:12.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.content-landmark-region{pointer-events:none;fill:transparent;stroke:transparent;stroke-width:5;vector-effect:non-scaling-stroke}
.content-landmark-region.active{fill:#f2bd4b33;stroke:#d39418}
.content-landmark-active{background:#f2bd4b40;outline:2px solid #d39418}
.landmark-affordance{display:inline-flex;align-items:center;gap:1px;padding:1px;border-radius:var(--radius);background:var(--landmark-affordance-bg);border:1px solid var(--line);box-shadow:var(--shadow);opacity:0;transition:opacity .12s}
.fragment-heading:hover>.landmark-affordance,.fragment-heading:focus-within>.landmark-affordance,.fragment.preview-linked-items .fragment-heading[data-landmark-has-diffs="true"]>.landmark-affordance,.content-landmark-text:hover>.landmark-affordance,.content-landmark-text:focus-within>.landmark-affordance,.fragment.preview-linked-items .content-landmark-text[data-landmark-has-diffs="true"]>.landmark-affordance{opacity:1}
.content-landmark-text{position:relative;display:inline;border-radius:3px;background:transparent;color:inherit}
.content-landmark-text>.landmark-affordance{position:absolute;z-index:4;left:calc(100% + 4px);top:50%;transform:translateY(-50%);white-space:nowrap}
.content-landmark-text.content-landmark-active,.fragment.preview-linked-items .content-landmark-text[data-landmark-has-diffs="true"]{background:#f2bd4b40;outline:2px solid #d39418}
.landmark-hotspot{position:absolute;z-index:3;border:1px solid transparent;border-radius:4px;pointer-events:auto}
.landmark-hotspot[data-landmark-has-diffs="true"],.landmark-hotspot[data-landmark-has-documentation="true"]{cursor:pointer}
.fragment.preview-linked-stories .landmark-hotspot[data-landmark-has-stories="true"]{border-color:#d39418;background:transparent}
.fragment.preview-linked-stories .landmark-hotspot[data-landmark-has-stories="true"]>.landmark-affordance{opacity:1}
.fragment.preview-linked-stories .fragment-heading[data-landmark-has-stories="true"]>.landmark-affordance,.fragment.preview-linked-stories .content-landmark-text[data-landmark-has-stories="true"]>.landmark-affordance{opacity:1}
.fragment.preview-linked-stories .content-landmark-text[data-landmark-has-stories="true"]{background:#f2bd4b40;outline:2px solid #d39418}
@media(hover:none){.landmark-hotspot[data-landmark-has-stories="true"]>.landmark-affordance{opacity:1}}
.story-links{padding:16px}.story-links h2{font-size:18px}.story-links ul{list-style:none;padding:0}.story-links li{border-bottom:1px solid var(--line);padding:14px 0}.story-links p{margin:6px 0}.story-link-status{font-size:12px;border:1px solid var(--line);border-radius:4px;padding:2px 6px;margin-left:6px}.story-link-status:not([data-status="current"]){font-weight:700}.story-links-legacy{border-top:2px solid var(--line);margin-top:20px;padding-top:12px}
.landmark-hotspot>.landmark-affordance{position:absolute;right:3px;top:3px}
.landmark-hotspot:hover,.landmark-hotspot:focus-within,.landmark-hotspot.active,.fragment.preview-linked-items .landmark-hotspot[data-landmark-has-diffs="true"]{border-color:#d39418;background:transparent}
.landmark-hotspot:hover>.landmark-affordance,.landmark-hotspot:focus-within>.landmark-affordance,.landmark-hotspot.active>.landmark-affordance,.fragment.preview-linked-items .landmark-hotspot[data-landmark-has-diffs="true"]>.landmark-affordance{opacity:1}
.element-note-hotspot{z-index:2;pointer-events:auto}
.element-note-hotspot.element-note-inner{z-index:4}
.landmark-hotspot.callout-hotspot{pointer-events:none;border-color:transparent;background:transparent}
.landmark-hotspot.callout-hotspot>.landmark-affordance{display:none}
.element-note-trigger{position:absolute;left:3px;bottom:3px;z-index:5;display:grid;place-items:center;width:24px;height:24px;padding:3px;border:1px solid var(--line);border-radius:50%;background:var(--bg);color:var(--muted);pointer-events:auto;cursor:help;opacity:0;transition:opacity .15s ease}
.landmark-hotspot:hover>.element-note-trigger,.landmark-hotspot:focus-within>.element-note-trigger,.element-note-trigger[aria-expanded="true"]{opacity:1}
@media(hover:none){.element-note-trigger{opacity:1}}
@media(prefers-reduced-motion:reduce){.element-note-trigger{transition:none}}
.element-note-trigger:hover,.element-note-trigger:focus-visible{color:var(--ink);border-color:var(--accent)}
.element-note-trigger:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
.element-note-trigger.surprise-note-trigger{opacity:1;color:var(--amber);border-color:var(--warning-line);background:var(--warning-bg)}
.element-note-actions{display:flex;position:static;opacity:1;margin-top:8px}
.element-note-actions>.permalink{display:none}
.callout-mark{display:inline-flex;align-items:center;padding:0 2px;color:var(--amber)}
.callout-button,.callout-button:hover{color:var(--amber)}
.element-note-popover{position:fixed;z-index:60;pointer-events:auto;left:0;top:0;box-sizing:border-box;width:max-content;max-width:min(22rem,calc(100vw - 16px));max-height:min(60vh,28rem);overflow:auto;padding:10px 12px;background:var(--bg);color:var(--ink);border:1px solid var(--line);border-radius:8px;box-shadow:var(--shadow);font-size:13px;line-height:1.45;text-align:left}
.element-note-popover.pinned{pointer-events:auto}.element-note-popover[hidden]{display:none}
.drawer-element-note{margin:12px 16px 0;padding:10px 12px;border:1px solid var(--line);border-radius:6px;background:var(--bg-subtle);font-size:13px;line-height:1.45}
.element-note>*{margin:0}.element-note>*+*{margin-top:6px}
.element-note-label{font-weight:600}.element-note-description{color:var(--muted)}
.element-note-body{padding-left:8px;border-left:3px solid var(--amber)}
/* Inline diagrams share the note surface and use a paint-only focus affordance. */
.diagram-affordance{position:fixed;z-index:55;display:flex;align-items:center;gap:3px;min-height:28px}.diagram-affordance[hidden]{display:none}.diagram-affordance>.landmark-affordance{opacity:1}.diagram-affordance>.element-note-trigger{position:static;opacity:1;flex:none}.diagram-affordance[aria-busy=true]::after{content:'…';padding:4px;background:var(--bg);color:var(--muted)}
.diagram-interaction{cursor:pointer}
.diagram-interaction-active,.diagram-interaction:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
[data-whiteboard-interacting="true"] .diagram-interaction{outline:none}
.diagram-note-text{white-space:pre-wrap}
/* Each edge owns its base opacity; source-frame opacity already gates it. */
[data-diagram-kind="edge"],[data-diagram-kind="connection"]{--diagram-abstraction-opacity:1;transition:opacity .12s}
[data-diagram-trace="muted"]{opacity:calc(var(--diagram-abstraction-opacity,1)*.07)}
[data-diagram-trace="active"]{opacity:var(--diagram-abstraction-opacity,1)}
[data-diagram-trace="active"] [data-diagram-line]{stroke-width:calc(var(--diagram-edge-width,2px)*2)}
@media(prefers-reduced-motion:reduce){[data-diagram-kind="edge"],[data-diagram-kind="connection"]{transition:none}}
.element-note>*+.element-note-markdown{padding-top:6px;border-top:1px solid var(--line)}
.element-note-markdown>:first-child{margin-top:0}.element-note-markdown>:last-child{margin-bottom:0}
.element-note-markdown p,.element-note-markdown ul,.element-note-markdown ol{margin:0 0 6px}.element-note-markdown ul,.element-note-markdown ol{padding-left:18px}
.element-note-markdown code{padding:0 3px;border-radius:3px;background:var(--bg-subtle);font:12px var(--mono)}
.review-item-note{margin:0 16px;padding:10px 12px;border:1px solid var(--line);border-radius:6px;background:var(--bg-subtle)}

/* Dialogs, drawers, composers -------------------------------------------- */
.diff-drawer{position:fixed;z-index:80;inset:var(--top) 0 0 auto;width:min(1100px,92vw);background:var(--bg);border-left:1px solid var(--line);box-shadow:-12px 0 40px #1f23281f;transform:translateX(105%);transition:transform .2s ease;display:flex;flex-direction:column}
.diff-drawer.open{transform:none}
.drawer-backdrop{position:fixed;z-index:70;inset:var(--top) 0 0;background:#1f232833;display:none}
.drawer-backdrop.open{display:block}
.drawer-head{min-height:38px;display:flex;align-items:center;gap:8px;padding:5px 10px;border-bottom:1px solid var(--line);background:var(--bg)}
.drawer-head strong{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font:600 12.5px var(--ui)}
.drawer-head .icon-button{margin-left:auto}
.drawer-body{overflow:auto;padding-bottom:60px;background:var(--bg)}
.diff-drawer[data-drawer-mode=reference] .drawer-body{padding:16px 20px 60px}
.drawer-body [data-test-evidence-detail]{padding:16px 20px}
.drawer-body [data-test-evidence-detail]>h2{margin-top:0}
.diff-drawer[data-drawer-mode=fragment] .drawer-body{padding:10px clamp(16px,4vw,54px) 72px}
.diff-drawer[data-drawer-mode=fragment] .fragment{max-width:980px;margin:0 auto;padding-left:0}
.diff-drawer[data-drawer-mode=fragment] .fragment.active-fragment{border-left-color:transparent}
.diff-drawer[data-drawer-mode=history]{width:min(620px,92vw)}
.diff-drawer[data-drawer-mode=stories]{width:min(520px,92vw)}
.diff-drawer[data-drawer-mode=deprecations]{width:min(440px,92vw)}
.diff-drawer[data-drawer-mode=history] .drawer-body{padding-bottom:0}
.history-drawer-surface{min-height:100%}
.drawer-body .file-head{top:0}
.drawer-body .diff-column-head{top:38px}

/* Linked code (drawer contents) ------------------------------------------ */
.attached-code-summary{display:flex;align-items:center;gap:10px;padding:7px 12px;border-bottom:1px solid var(--line-soft);background:var(--bg-subtle);color:var(--muted);font:11px var(--mono)}
.attached-code-scope{margin-left:auto;color:var(--faint);font-family:var(--ui)}
.attached-file-list{padding:8px 10px}
.attached-file{margin:6px 0;border:1px solid var(--line);border-radius:var(--radius);overflow:hidden;background:var(--bg)}
.attached-file>summary{display:flex;align-items:center;gap:8px;padding:7px 10px;list-style:none;cursor:pointer}
.attached-file>summary::-webkit-details-marker{display:none}
.attached-file>summary:hover{background:var(--bg-subtle)}
.attached-file>summary .twisty{width:12px;height:12px;flex:none;color:var(--faint);transition:transform .12s}
.attached-file[open]>summary .twisty{transform:rotate(90deg)}
.attached-file-main{display:flex;min-width:0;flex:1;flex-direction:column}
.attached-file-main code{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font:600 12px var(--mono)}
.attached-file-note{overflow:hidden;color:var(--muted);font-size:12px;text-overflow:ellipsis;white-space:nowrap}
.attached-file-note.missing{color:var(--amber)}
.attached-file-counts{margin-left:auto;color:var(--faint);font:11px var(--mono);white-space:nowrap}
.attached-file>.diff-surface{border-top:1px solid var(--line-soft);overflow:auto}
.review-file-diff-actions{display:flex;align-items:center;gap:8px;padding:5px 10px;background:var(--bg-subtle);color:var(--faint);font:11px var(--mono);border-bottom:1px solid var(--line-soft)}
.review-file-diff-actions a{display:inline-flex;align-items:center;gap:4px;margin-left:auto;color:var(--accent);text-decoration:none}
.attached-file .diff-column-head{position:static!important;top:auto!important}
.attached-file .diff-row.linked-evidence{box-shadow:inset 3px 0 var(--accent)}
.attached-file .diff-row.linked-evidence .line-no:first-child{color:var(--accent)}
.diff-surface.loading [data-file-diff-rows]>:not([data-diff-placeholder]){opacity:.55}
.manifest-file-diff.loading [data-manifest-diff-rows]>:not([data-diff-placeholder]){opacity:.55}
.diff-placeholder{margin:0;padding:8px 10px;color:var(--faint);font:11px var(--mono)}

/* Code workspace --------------------------------------------------------- */
.tool-divider{width:1px;height:18px;margin:0 3px;background:var(--line)}
.code-toolbar{position:sticky;top:var(--top);z-index:6;display:flex;align-items:center;gap:2px;padding:5px clamp(8px,1.4vw,14px);background:var(--bg);border-bottom:1px solid var(--line)}
.code-toolbar .spacer{flex:1}
.code-toolbar .metric{color:var(--faint);font:11px var(--mono);padding-right:6px}
.code-workspace{display:grid;grid-template-columns:minmax(0,1fr) minmax(240px,300px);gap:0;align-items:start}
.code-workspace.related-hidden{grid-template-columns:minmax(0,1fr) 0}
.code-workspace.related-hidden .related-saga{visibility:hidden;overflow:hidden;padding:0;border:0}
.code-main{min-width:0}
.related-saga{position:sticky;top:calc(var(--top) + 35px);max-height:calc(100vh - var(--top) - 35px);overflow:auto;padding:10px 12px;border-left:1px solid var(--line)}
.related-head{display:flex;align-items:center;gap:6px;margin-bottom:6px}
.related-head h2{margin:0;font:600 11px var(--ui);letter-spacing:.02em;color:var(--muted)}
.related-head .icon-button{margin-left:auto}
.related-chapter{border-top:1px solid var(--line-soft);padding-top:8px;margin-top:8px}
.related-chapter:first-of-type{border-top:0;margin-top:0;padding-top:0}
.related-chapter-link{display:block;color:var(--muted);text-decoration:none;font:11px var(--mono)}
.related-chapter h3.related-chapter-link{margin:0;text-transform:uppercase;letter-spacing:.035em}
.related-chapter-link:hover{color:var(--accent)}
.related-group-items{display:grid;gap:10px}
.related-fragment{display:block;margin-top:6px;padding:6px 8px;border-radius:var(--radius);background:var(--bg-subtle);color:var(--ink);text-decoration:none}
.related-fragment:hover{background:var(--sel)}
.related-fragment strong{display:block;font-size:12.5px}
.related-fragment span{display:block;margin-top:2px;color:var(--muted);font-size:11.5px;line-height:1.45}
.related-slide{display:block;margin-top:7px;color:var(--ink);text-decoration:none}
.related-slide-preview{display:block;aspect-ratio:16/9;overflow:hidden;border:2px solid var(--line);border-radius:5px;background:var(--bg);box-shadow:0 1px 2px #1f23281f;transition:border-color .12s,box-shadow .12s}
.related-slide-preview iframe,.related-slide-preview img{display:block;width:100%;height:100%;border:0;object-fit:contain;pointer-events:none}
.related-slide-caption{display:flex;align-items:center;gap:5px;margin-top:5px}
.related-slide-caption strong{min-width:0;flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12.5px}
.related-slide>small{display:block;margin-top:2px;color:var(--muted);font:10.5px var(--mono)}
.related-slide:hover .related-slide-preview{border-color:var(--accent);box-shadow:0 0 0 1px var(--accent)}
.related-saga>p{color:var(--muted);font-size:12px}

/* Diff surface ----------------------------------------------------------- */
.file-diff{scroll-margin-top:calc(var(--top) + 36px);margin:0;background:var(--code-bg)}
.file-head{position:sticky;top:calc(var(--top) + 35px);z-index:5;display:flex;align-items:center;gap:8px;padding:6px clamp(8px,1.4vw,14px);background:var(--bg-subtle);border-bottom:1px solid var(--line)}
.file-head code{font:600 12.5px var(--mono);overflow-wrap:anywhere}
.file-head .counts{margin-left:auto;font:11px var(--mono);color:var(--faint)}
.diff-surface{overflow:auto;background:var(--code-bg)}
.diff-column-head{display:none;grid-template-columns:1fr 1fr;position:sticky;top:calc(var(--top) + 68px);z-index:4;min-width:640px;background:var(--bg-subtle);color:var(--muted);border-bottom:1px solid var(--line-soft);font:10px var(--mono);letter-spacing:.04em;text-transform:uppercase}
.diff-column-head span{padding:3px 10px}
.diff-lines{min-width:640px}
.diff-row{display:grid;grid-template-columns:46px 46px 18px minmax(240px,1fr) 58px;align-items:start;min-height:20px;font:12px/1.5 var(--mono);position:relative;background:var(--code-bg)}
.diff-row[hidden]{display:none}
.diff-row.context{color:var(--ink)}
.diff-row.new{background:var(--add-bg);box-shadow:inset 2px 0 var(--add-line)}
.diff-row.old{background:var(--del-bg);box-shadow:inset 2px 0 var(--del-line)}
.diff-row.event{background:var(--bg-subtle);color:var(--muted)}
.diff-row.selected{outline:2px solid var(--accent);outline-offset:-2px;z-index:1}
.line-no{display:block;padding:1px 8px;text-align:right;color:var(--faint);user-select:none;background:var(--code-gutter);border-right:1px solid var(--line-soft)}
.diff-row.new .line-no{background:var(--add-gutter)}
.diff-row.old .line-no{background:var(--del-gutter)}
.sign{padding:1px 4px;color:var(--muted);text-align:center;user-select:none}
.code-line{padding:1px 10px;white-space:pre;overflow:visible;tab-size:4}
.context-expander{display:grid;grid-template-columns:auto minmax(180px,1fr) auto;align-items:stretch;width:100%;padding:0;background:var(--bg-inset);color:var(--accent);border-block:1px solid var(--line-soft);font:11px var(--mono)}
.context-expander button{min-height:26px;padding:3px 10px;border:0;border-radius:0;background:transparent;color:inherit;font:inherit}
.context-expander button:hover,.context-expander button:focus-visible{background:var(--accent-soft)}
.context-expander .context-expand-all{grid-column:2}
.context-expander button[data-context-expand=down]{grid-column:1;grid-row:1}
.context-expander button[data-context-expand=up]{grid-column:3;grid-row:1}
.diff-surface[data-layout=split] .diff-column-head{display:grid}
.diff-surface[data-layout=split] .diff-lines{display:grid;grid-template-columns:minmax(320px,1fr) minmax(320px,1fr);align-items:stretch}
.diff-surface[data-layout=split] .diff-row{grid-template-columns:46px 46px 18px minmax(180px,1fr);grid-column:auto}
.diff-surface[data-layout=split] .diff-row.context,.diff-surface[data-layout=split] .diff-row.event,.diff-surface[data-layout=split] .context-expander{grid-column:1/-1}
.diff-surface[data-layout=split] .diff-row.old{grid-column:1}
.diff-surface[data-layout=split] .diff-row.new{grid-column:2}
.tok-keyword{color:var(--syntax-keyword)}
.tok-string{color:var(--syntax-string)}
.tok-number{color:var(--syntax-number)}
.tok-comment{color:var(--syntax-comment)}
.tok-type{color:var(--syntax-type)}
.tok-property{color:var(--syntax-property)}
.tok-punctuation{color:var(--syntax-punctuation)}
.replacement{display:none;grid-column:1/-1}

/* Deferred review surfaces ---------------------------------------------- */
.surface-placeholder{display:flex;min-height:240px;align-items:center;justify-content:center;flex-direction:column;gap:7px;padding:28px;color:var(--muted);text-align:center;font-size:12.5px}
.surface-placeholder strong{color:var(--ink);font-size:14px}
.surface-placeholder.compact{min-height:120px;padding:18px 8px}
.surface-placeholder.error{color:var(--red)}
.surface-placeholder.error strong{color:var(--red)}
.surface-placeholder .btn-primary{margin-top:6px}
.page-loading{position:fixed;top:calc(var(--top) + 12px);left:50%;transform:translateX(-50%);z-index:60;display:flex;align-items:center;gap:8px;padding:6px 14px;border:1px solid var(--line);border-radius:999px;background:var(--bg);color:var(--muted);font:13px var(--ui);box-shadow:0 4px 14px #1f23281f}.page-loading[hidden]{display:none}.page-loading .surface-spinner{width:14px;height:14px}
.surface-spinner{width:18px;height:18px;border:2px solid var(--line);border-top-color:var(--accent);border-radius:50%;animation:surface-spin .8s linear infinite}
@keyframes surface-spin{to{transform:rotate(360deg)}}
[data-surface-next]{display:flex;margin:14px auto;padding:6px 12px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg);color:var(--accent);font:600 12px var(--ui);text-decoration:none}
[data-surface-next]:hover,[data-surface-next]:focus-visible{border-color:var(--accent);background:var(--accent-soft)}
[data-surface-next][aria-busy=true]{cursor:progress;opacity:.65}

/* Coverage view ---------------------------------------------------------- */
.manifest-view{position:fixed;z-index:20;inset:var(--top) 0 0 var(--sidebar-width);background:var(--bg);overflow:auto}
.manifest-wrap{width:min(1180px,100%);margin:auto;padding:0 clamp(12px,2.5vw,28px) 64px}
.manifest-tools{position:sticky;top:0;z-index:4;display:flex;gap:8px;align-items:center;padding:8px 0;background:var(--toolbar-bg);backdrop-filter:blur(6px);border-bottom:1px solid var(--line-soft)}
.manifest-modes{display:flex;gap:2px;padding:2px;border-radius:var(--radius);background:var(--bg-inset)}
.manifest-modes button{background:transparent;color:var(--muted);padding:3px 9px;font-size:12px}
.manifest-modes button[aria-pressed=true]{background:var(--bg);color:var(--ink);box-shadow:0 1px 2px #1f232826}
.manifest-tools .manifest-metric{color:var(--faint);font:11px var(--mono)}
.manifest-tools .tree-search{max-width:280px;margin-left:auto;flex:1}
.manifest-tools input{min-width:0;width:100%;height:26px;padding:0 8px 0 25px;border:1px solid var(--line);border-radius:var(--radius);background:var(--bg);font-size:12px}
.manifest-alert{display:flex;gap:9px;align-items:flex-start;margin:12px 0;padding:10px 12px;border:1px solid var(--danger-line);border-left:3px solid var(--red);border-radius:var(--radius);background:var(--danger-bg);font-size:12.5px}
.manifest-alert .i{color:var(--red);margin-top:1px}
.manifest-alert strong{display:block;margin-bottom:2px}
.manifest-panel{padding-top:6px}
.mtree{padding:2px 0}
.mtree details{display:block}
.mtree summary{display:flex;align-items:center;gap:6px;min-height:24px;padding:0 8px 0 calc(6px + var(--depth,0) * 13px);list-style:none;cursor:pointer;border-radius:var(--radius);color:var(--muted);font:12px var(--mono)}
.mtree summary::-webkit-details-marker{display:none}
.mtree summary:hover{background:var(--bg-subtle)}
.mtree .twisty{width:12px;height:12px;flex:none;color:var(--faint);transition:transform .12s}
.mtree details[open]>summary .twisty{transform:rotate(90deg)}
.manifest-file{border-bottom:1px solid var(--line-soft)}
.manifest-file>summary{color:var(--ink)}
.manifest-file>summary .mfile-name{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.manifest-file.has-gap>summary{background:var(--danger-bg)}
.manifest-file.has-gap>summary .mfile-name{color:var(--red)}
.manifest-file-stats{margin-left:auto;padding-left:10px;color:var(--faint);font:11px var(--mono);white-space:nowrap}
.manifest-file-stats .gap{color:var(--red);font-weight:600}
.manifest-file-detail{margin-left:calc(20px + var(--depth,0) * 13px);border-left:1px solid var(--line-soft)}
.manifest-file-diff{max-height:min(54vh,620px);overflow:auto;border-block:1px solid var(--line-soft)}
.manifest-file-diff .diff-lines{min-width:580px}
.manifest-file-diff .diff-row{grid-template-columns:46px 46px 18px minmax(240px,1fr) 0}
.manifest-map-heading{padding:5px 10px;border-bottom:1px solid var(--line-soft);background:var(--bg-subtle);color:var(--faint);font:600 10px var(--ui);letter-spacing:.045em;text-transform:uppercase}
.manifest-file-detail>.manifest-rows{padding-left:0}
.manifest-rows{padding-left:calc(20px + var(--depth,0) * 13px);border-left:0}
.manifest-row{display:grid;grid-template-columns:minmax(220px,.85fr) minmax(280px,1.15fr);border-top:1px solid var(--line-soft)}
.manifest-row.unmapped{background:var(--danger-bg)}
.manifest-range{display:grid;grid-template-columns:62px minmax(0,1fr);align-items:center;gap:8px;padding:5px 10px;color:var(--ink);text-decoration:none}
.manifest-range:hover{background:var(--sel)}
.manifest-range>span{color:var(--muted);font:11px var(--mono)}
.manifest-range small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--faint);font:11px var(--ui)}
.manifest-owners{display:flex;align-items:center;gap:5px;flex-wrap:wrap;padding:4px 10px;border-left:1px solid var(--line-soft)}
.manifest-owners>a{display:inline-flex;align-items:center;gap:5px;max-width:100%;padding:2px 7px;border:1px solid var(--line);border-radius:99px;background:var(--bg);color:var(--ink);text-decoration:none;font-size:11.5px}
.manifest-owners>a:hover{border-color:var(--accent);color:var(--accent)}
.manifest-owners>a .i{width:12px;height:12px;color:var(--faint)}
.manifest-owners>a strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:500}
.manifest-owners>a small{color:var(--faint)}
.manifest-owners>a.manifest-slide-owner{display:grid;grid-template-columns:72px minmax(0,1fr);gap:7px;padding:3px;border-radius:5px}
.manifest-slide-preview,.manifest-target-slide-preview{display:block;aspect-ratio:16/9;overflow:hidden;border:1px solid var(--line);border-radius:3px;background:var(--bg)}
.manifest-slide-preview iframe,.manifest-slide-preview img,.manifest-target-slide-preview iframe,.manifest-target-slide-preview img{display:block;width:100%;height:100%;border:0;object-fit:contain;pointer-events:none}
.manifest-slide-copy{display:grid;min-width:0;align-content:center}
.manifest-owners>a .manifest-slide-copy strong,.manifest-owners>a .manifest-slide-copy small{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.manifest-owner-missing,.manifest-gap{color:var(--red);font-size:11.5px}
.manifest-target-title{display:flex;min-width:0;align-items:baseline;gap:7px}
.manifest-target-title strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font:500 12.5px var(--ui)}
.manifest-target-title small{color:var(--faint);font:11px var(--mono)}
.manifest-target{border-bottom:1px solid var(--line-soft)}
.manifest-target>summary{color:var(--ink)}
.manifest-target-slide-preview{width:64px;flex:none}
.manifest-target-files{padding-left:20px}
.manifest-target-file{border-top:1px solid var(--line-soft)}
.manifest-target-file>summary{padding-left:8px;color:var(--ink)}
.manifest-target-file>summary code{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font:11.5px var(--mono)}
.manifest-target-file-detail{margin-left:20px;border-left:1px solid var(--line-soft)}
.manifest-target-links{display:flex;align-items:center;gap:5px;min-height:30px;padding:4px 8px;border-top:1px solid var(--line-soft);color:var(--faint);font:11px var(--ui)}
.manifest-target-links>a{padding:2px 6px;border:1px solid var(--line);border-radius:99px;color:var(--muted);text-decoration:none;font:11px var(--mono)}
.manifest-target-links>a:hover{border-color:var(--accent);color:var(--accent)}
.manifest-target-links .manifest-full-diff{display:inline-flex;align-items:center;gap:4px;margin-left:auto;border:0;color:var(--accent);font-family:var(--ui)}
.manifest-target-links .manifest-full-diff .i{width:12px;height:12px}
.manifest-open-saga{display:inline-flex;align-items:center;gap:5px;padding:6px 10px;color:var(--accent);text-decoration:none;font-size:12px}
.manifest-empty,.manifest-filter-empty{padding:18px;color:var(--muted);text-align:center;font-size:12.5px}
.manifest-orphans{margin-top:20px;padding-top:14px;border-top:1px solid var(--line)}
.manifest-orphans h2{margin:0;font:600 13px var(--ui)}
.manifest-orphans>p{margin:2px 0 8px;color:var(--muted);font-size:12px}
.manifest-orphan{display:flex;align-items:center;gap:8px;margin-top:6px;padding:8px 10px;border:1px solid var(--danger-line);border-radius:var(--radius);background:var(--danger-bg);font-size:12.5px}
.manifest-orphan>.i{color:var(--red);flex:none}
.manifest-orphan strong,.manifest-orphan small{display:block}
.manifest-orphan small{color:var(--muted);font-size:11.5px}
.manifest-orphan a{margin-left:auto;color:var(--accent);text-decoration:none;white-space:nowrap}

/* History ---------------------------------------------------------------- */
.activity-wrap{width:100%;padding:20px 16px 72px}
.activity-heading{display:flex;align-items:flex-end;justify-content:space-between;gap:24px;padding-bottom:18px;border-bottom:1px solid var(--line)}
.activity-heading .eyebrow{margin:0 0 2px;color:var(--faint);font:600 10px var(--mono);letter-spacing:.08em;text-transform:uppercase}
.activity-heading h1{margin:0;font-size:25px;line-height:1.2;letter-spacing:-.025em}
.activity-heading p:not(.eyebrow){margin:5px 0 0;color:var(--muted);font-size:13px}

/* Responsive ------------------------------------------------------------- */
@media(max-width:1050px){
.code-workspace{grid-template-columns:1fr}
.related-saga{position:static;max-height:none;border-left:0;border-top:1px solid var(--line)}
.code-workspace.related-hidden{grid-template-columns:1fr}
.diff-surface[data-layout=split] .diff-lines{display:block}
.diff-surface[data-layout=split] .diff-row{grid-template-columns:46px 46px 18px minmax(240px,1fr) 58px}
.diff-surface[data-layout=split] .diff-row,.diff-surface[data-layout=split] .diff-row.old,.diff-surface[data-layout=split] .diff-row.new{grid-column:auto}
.diff-surface[data-layout=split] .diff-column-head{display:none}
}
@media(max-width:780px){
.workspace-controls{padding:8px 12px}
.workspace-controls .workspace-views-label{display:none}
.workspace-controls .view-tabs{flex-direction:row;flex-wrap:wrap;gap:3px}
.workspace-controls .view-tab{padding:6px 8px;min-height:30px;font-size:12px}
.review-deck-rail .workspace-controls .view-tabs{flex-direction:column;flex-wrap:nowrap}
.workspace-controls-slot{margin-inline:-6px;--rail-padding-bottom:24px}
.workspace-status{margin-top:4px}
.side-tab{padding:8px 0;font-size:12px}
.side-tabs{display:flex;flex-wrap:wrap;gap:3px;padding-bottom:10px;margin-inline:12px}.side-tab{min-height:32px;padding:6px 8px;font-size:12px;gap:6px}.side-tab .i{width:14px;height:14px}
.shell,.shell.code-mode{display:block}
.shell.surface-mode{min-height:0}
.manifest-view,.change-view{position:static}
.shell.slide-mode{display:grid;grid-template-columns:min(210px,42vw) minmax(0,1fr)}
.shell.slide-mode>.sidebar{max-height:none}
.sidebar{position:static;height:auto;max-height:42vh;padding:0}
.sidebar>.sidebar-title,.review-sidebar-header>.sidebar-title{padding:12px 16px 8px}
.sidebar>#sidebar-tabs .side-tabs,.review-sidebar-header>.side-tabs{margin-inline:16px}
.saga-side,.code-side{padding:0 8px 16px}
.shell.code-mode .sidebar{position:fixed;z-index:25;top:var(--top);bottom:0;left:0;width:min(300px,86vw);max-height:none;height:auto;box-shadow:12px 0 30px #1f232826;transform:none;transition:transform .18s}
.shell.code-mode.tree-hidden .sidebar{transform:translateX(-105%);padding:8px}
.content{padding:16px 12px 90px}
.code-mode .content{padding:0 0 40px}
.chapter-body{padding-left:10px}
.section .section{padding-left:8px}
.file-head{top:calc(var(--top) + 35px);flex-wrap:wrap}
.drawer-body .file-head{top:0}
.code-toolbar{overflow-x:auto}
.diff-row{grid-template-columns:38px 38px 16px minmax(200px,1fr) 52px}
.code-toolbar .metric{display:none}
.attached-file>summary{align-items:flex-start;flex-wrap:wrap}
.attached-file-note{white-space:normal}
.attached-file-counts{width:100%;margin-left:26px}
.manifest-tools{align-items:stretch;flex-direction:column}
.manifest-tools .tree-search{max-width:none;margin:0}
.manifest-row{grid-template-columns:1fr}
.manifest-owners{border-left:0;border-top:1px solid var(--line-soft)}
.manifest-target-files{padding-left:8px}
.manifest-target-links{align-items:flex-start;flex-wrap:wrap}
.manifest-target-links .manifest-full-diff{width:100%;margin-left:0}
.activity-wrap{padding:20px 12px 64px}
.activity-heading{align-items:flex-start;flex-direction:column;gap:8px}
.diff-drawer{width:100vw}
}

.diff-drawer[data-drawer-mode=documentation] .drawer-body{padding:14px 20px 60px}
.documentation-explanation { overflow-wrap:anywhere; }
.documentation-prose { white-space:pre-wrap; }
.documentation-diagram { display:block; width:100%; max-width:430px; height:auto; }
.documentation-explanation .term-code { overflow-x:auto; }
.documentation-explanation .term-code-lines th { white-space:nowrap; overflow-wrap:normal; min-width:3ch; }
.documentation-explanation button { cursor:pointer; max-width:100%; overflow-wrap:anywhere; }
.documentation-members { display:flex; gap:12px; flex-wrap:wrap; padding-left:20px; }
` + deckOverviewStyles + slideViewedStyles
