package server

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"

	"github.com/twentyideas/changesaga/internal/gitexec"
)

// Live follows the native server's working tree. Pinned/historical openings
// and delivered Plans offer no Live control. Static renderers leave LiveURL empty.
func (a *app) planLiveAvailable(r *http.Request) bool {
	return a.rng.HeadRevision() == "HEAD" && r.URL.Query().Get("revision") == "" && r.URL.Query().Get("content_digest") == ""
}

// Plan templates are outside the shell template source; include their exact
// renderer too when validating the fragment across binary restarts.
var planTasksRendererIdentity = contentETag([]byte(rendererIdentity + planTemplateSource))

// Reuse native freshness, including uncommitted edits, before loading/rendering
// any Plan data. The full fingerprint includes the review records compared by
// the Tasks view. Review landing state also follows refs outside HEAD. Neither
// a source commit nor a ref update changes authored Task state.
func (a *app) planTasksETag(r *http.Request) (string, error) {
	state := a.sagaState(r.Context(), true)
	files, err := state.filesKey()
	if err != nil {
		return "", err
	}
	refs, _ := gitexec.RefsDigest(r.Context(), a.sourceDir)
	return contentETag([]byte(files + "\x00" + state.sourceHead + "\x00" + refs + "\x00" + r.PathValue("id") + "\x00" + planTasksRendererIdentity)), nil
}

func (a *app) planTasksView(w http.ResponseWriter, r *http.Request, etag string) (*planPageView, []PrepareResult) {
	view, stories, ready := a.planPageFor(w, r)
	if view == nil {
		return nil, nil
	}
	view.Reviews, view.Comparison, view.Unplanned = a.planComparison(r, view.Saga, view.Plan, ready)
	essays, prepared, err := a.prepareLivePlanEssays(r.Context(), view.Plan)
	if err != nil {
		http.Error(w, "The Plan essays could not be rendered.", http.StatusInternalServerError)
		return nil, nil
	}
	view.TaskBoard = planTaskBoardWithEssays(view.Plan, stories, ready, nil, essays)
	if view.TaskBoard.Board == "" {
		// Keep the same camera surface when the first Task appears or the last
		// disappears. No authored state or empty Task is manufactured.
		view.TaskBoard.Board = template.HTML(`<svg data-plan-board-drawing class="plan-board" viewBox="0 0 800 400" role="group" aria-label="No tasks yet" xmlns="http://www.w3.org/2000/svg"></svg>`)
	}
	if a.planLiveAvailable(r) && !view.Plan.Delivered() {
		view.LiveURL = planHref(view.Plan.ID) + "/tasks-state"
		view.LiveETag = etag
		view.LiveOn = r.URL.Query().Get("live") == "1"
	}
	return view, prepared
}

// planTasksLive is one bounded conditional read, not an activity stream. A
// matching validator does only the existing freshness walk, with no Saga load,
// comparison, template render or browser rebuild.
func (a *app) planTasksLive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	if !a.planLiveAvailable(r) {
		http.Error(w, "Live updates are unavailable for this opening.", http.StatusGone)
		return
	}
	etag, err := a.planTasksETag(r)
	if err != nil {
		http.Error(w, "The Plan could not be checked.", http.StatusInternalServerError)
		return
	}
	if r.Header.Get("If-None-Match") == etag {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	view, prepared := a.planTasksView(w, r, etag)
	if view == nil {
		return
	}
	var body bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&body, "plan-tasks", view); err != nil {
		http.Error(w, fmt.Sprintf("The Plan could not be rendered: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("ETag", etag)
	n, err := w.Write(body.Bytes())
	if err == nil && n == body.Len() && http.NewResponseController(w).Flush() == nil {
		a.submitNativePrepared(view.Saga, prepared...)
	}
}

// Keep the refresh logic local to Plan Tasks and the existing page scope.
const planLiveJavaScript = `
  function preparePlanLive(root) {
    const surface = q('[data-plan-tasks][data-plan-live-url]', root);
    if (!surface) return;
    const controls = q('[data-plan-live-controls]', surface);
    const toggle = q('[data-plan-live-toggle]', controls), status = q('[data-plan-live-status]', controls);
    const signal = pageScope.signal;
    let enabled = toggle.getAttribute('aria-pressed') === 'true';
    let etag = surface.dataset.planLiveEtag, timer = 0, request = null, pageHidden = false;
    const active = () => enabled && !pageHidden && !signal.aborted && surface.isConnected;
    function say(message, error = false) {
      if (status.textContent !== message) status.textContent = message;
      status.toggleAttribute('data-plan-live-error', error);
    }
    function stop() { clearTimeout(timer); timer = 0; request?.abort(); }
    function schedule() { if (active()) timer = setTimeout(check, 2000); }
    function setEnabled(value) {
      enabled = value;
      stop();
      toggle.setAttribute('aria-pressed', String(value));
      toggle.textContent = value ? 'Live on' : 'Live off';
      say(value ? 'Following this server’s Plan state' : 'Updates paused');
      const url = new URL(location.href);
      if (value) url.searchParams.set('live', '1'); else url.searchParams.delete('live');
      history.replaceState(history.state, '', url);
      // If Off aborted a read, its finally schedules the new read after it
      // settles. There is never more than one request for this page.
      if (value && !request) void check();
    }
    function finish(message, error = false) {
      setEnabled(false); toggle.disabled = true; say(message, error);
    }
    toggle.addEventListener('click', () => setEnabled(!enabled), {signal});
    signal.addEventListener('abort', stop, {once:true});
    addEventListener('pagehide', () => { pageHidden = true; stop(); }, {signal});
    addEventListener('pageshow', event => {
      pageHidden = false;
      if (event.persisted) void check();
    }, {signal});

    // Remember only reading state; fresh markup always comes from the server.
    // Summary labels and semantic data/href attributes survive title/state edits.
    function readingState(container) {
      const details = qa('details', container).map(node => ({label:q('summary', node)?.textContent, open:node.open, top:node.scrollTop}));
      const focused = container.contains(document.activeElement) ? document.activeElement : null;
      let findFocus = () => null;
      if (focused) {
        const peers = qa(focused.localName, container), index = peers.indexOf(focused);
        findFocus = () => qa(focused.localName, container)[index];
        const identity = [...focused.attributes].find(attr => attr.name === 'href' || attr.name.startsWith('data-'));
        if (identity) findFocus = () => qa('[' + identity.name + ']', container).find(node => node.getAttribute(identity.name) === identity.value);
        else if (focused.matches('summary')) {
          const label = focused.textContent;
          findFocus = () => qa('summary', container).find(node => node.textContent === label);
        }
      }
      const top = container.scrollTop, left = container.scrollLeft;
      return () => {
        const remaining = [...details];
        for (const node of qa('details', container)) {
          const index = remaining.findIndex(item => item.label === q('summary', node)?.textContent);
          if (index >= 0) { const saved = remaining.splice(index, 1)[0]; node.open = saved.open; node.scrollTop = saved.top; }
        }
        container.scrollTop = top; container.scrollLeft = left;
        if (focused && document.activeElement !== focused) {
          const target = focused.isConnected ? focused : findFocus() || q('[data-whiteboard-viewport]', surface) || toggle;
          if (focused.hasAttribute('tabindex')) target.setAttribute('tabindex', focused.getAttribute('tabindex'));
          target.focus({preventScroll:true});
        }
      };
    }
    function update(next) {
      // Task code endpoints use stable URLs. Reuse native state invalidation
      // so an operator's new code pin is not served from the shell's old cache.
      forgetResponses();
      const restore = readingState(surface);
      const selected = q('.plan-selected[data-plan-node]', surface)?.dataset.planNode;
      const scroll = {x:scrollX, y:scrollY};
      const oldHead = q('.plan-tasks-head', surface), newHead = q('.plan-tasks-head', next);
      // Keep the toggle itself, including keyboard focus and the pending read.
      const newControls = q('[data-plan-live-controls]', newHead);
      if (newControls) newControls.replaceWith(controls); else newHead.append(controls);
      const oldTitle = q('h1', oldHead).textContent, title = q('h1', newHead).textContent;
      oldHead.replaceWith(newHead);
      // The kept shell also names this Plan. Update its label without replacing
      // navigation nodes, their expansion state or keyboard focus.
      if (title !== oldTitle) {
        const path = surface.dataset.planLiveUrl.slice(0, -'/tasks-state'.length);
        const link = qa('.sidebar a.doc-link').find(link => link.getAttribute('href') === path);
        if (link) {
          for (const child of link.childNodes) if (child.nodeType === Node.TEXT_NODE) child.textContent = title;
          link.title = title;
          q('[data-doc-twisty]', link.parentElement)?.setAttribute('aria-label', 'Toggle ' + title);
        }
        const prefix = oldTitle + ' work plan';
        if (document.title.startsWith(prefix)) document.title = title + ' work plan' + document.title.slice(prefix.length);
      }
      const board = q('[data-plan-board]', surface), drawing = q('[data-plan-board-drawing]', board);
      const newBoard = q('[data-plan-board]', next), newDrawing = q('[data-plan-board-drawing]', newBoard);
      const box = newDrawing.viewBox.baseVal;
      const bounds = {x:box.x, y:box.y, width:box.width, height:box.height};
      drawing.replaceChildren(...newDrawing.childNodes);
      drawing.setAttribute('class', newDrawing.getAttribute('class'));
      drawing.setAttribute('aria-label', newDrawing.getAttribute('aria-label'));
      board.setAttribute('aria-label', newBoard.getAttribute('aria-label'));
      board.dispatchEvent(new CustomEvent('plan:board-updated', {detail:bounds}));
      // Replace canonical drawer templates and the empty-state message.
      qa(':scope > template, :scope > .app-empty', surface).forEach(node => node.remove());
      for (const node of qa(':scope > template, :scope > .app-empty', next)) {
        if (node.matches('.app-empty')) board.before(node); else surface.append(node);
      }
      if (selected) {
        const node = qa('[data-plan-node]', drawing).find(node => node.dataset.planNode === selected);
        if (node) markPlanPath(node);
      }
      const drawerNode = planDrawerShown && qa('[data-plan-drawer]', surface).find(node => node.dataset.planDrawer === planDrawerShown.id);
      if (drawerNode) drawerOpener = drawerNode;
      const drawer = q('.diff-drawer.open.plan-node-drawer .drawer-body');
      if (drawer && planDrawerShown && q(':scope > .plan-drawer', drawer)) {
        const template = document.getElementById(planDrawerShown.id);
        if (template) {
          const restoreDrawer = readingState(drawer);
          drawer.replaceChildren(template.content.cloneNode(true));
          highlightCode(drawer);
          const opener = drawerNode;
          // Do not reopen the drawer or move focus during an automatic update.
          if (opener) { drawerOpener = opener; planDrawerShown.title = opener.dataset.planDrawerTitle || 'Plan'; q('#review-drawer-title').textContent = planDrawerShown.title; }
          restoreDrawer();
        } else closeDrawer();
      }
      restore();
      scrollTo(scroll.x, scroll.y);
    }
    async function check() {
      clearTimeout(timer); timer = 0;
      if (!active() || request) return;
      const controller = new AbortController();
      request = controller;
      let timedOut = false;
      const timeout = setTimeout(() => { timedOut = true; controller.abort(); }, 10000);
      try {
        const response = await fetch(surface.dataset.planLiveUrl, {
          signal:controller.signal, cache:'no-store', headers:{'If-None-Match':etag}
        });
        if (!active() || controller.signal.aborted) return;
        if (response.status === 404) {
          // A branch switch or ordinary record move can temporarily hide the
          // Plan. Stop polling, but let the reader retry without reloading.
          setEnabled(false);
          say('This Plan is missing — updates stopped. Turn Live on to retry', true);
          return;
        }
        if (response.status === 410) {
          finish('Live updates are unavailable for this opening — updates stopped', true);
          return;
        }
        if (response.status !== 304) {
          if (!response.ok) throw new Error('update failed');
          const html = await response.text();
          if (!active() || controller.signal.aborted) return;
          const fragment = document.createElement('template'); fragment.innerHTML = html;
          const next = q('[data-plan-tasks]', fragment.content);
          if (!next || next.dataset.plan !== surface.dataset.plan) throw new Error('invalid Plan response');
          update(next);
          etag = response.headers.get('ETag') || '';
          surface.dataset.planLiveEtag = etag;
          if (!next.dataset.planLiveUrl) {
            finish('Plan delivered — updates stopped'); return;
          }
        }
        say('Following this server’s Plan state');
      } catch (error) {
        if (active() && (!controller.signal.aborted || timedOut)) say('Updates disconnected — retrying', true);
      } finally {
        clearTimeout(timeout);
        request = null;
        schedule();
      }
    }
    if (enabled) void check();
  }
`
