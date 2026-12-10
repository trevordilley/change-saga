package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html"
)

func sharedAssertNativeFullResources(t *testing.T, body []byte, resources map[string]bool) {
	t.Helper()
	lower := bytes.ToLower(body)
	if !bytes.Contains(lower, []byte("<html")) || !bytes.Contains(lower, []byte("<head")) || !bytes.Contains(lower, []byte("<body")) {
		t.Fatal("early artifact is not actual native FULL HTML")
	}
	tokens := html.NewTokenizer(bytes.NewReader(body))
	scripts := 0
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			if err := tokens.Err(); err != io.EOF {
				t.Fatal(err)
			}
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := tokens.Token()
		attrs := map[string]string{}
		for _, a := range tag.Attr {
			attrs[a.Key] = a.Val
		}
		ref := ""
		if tag.Data == "script" && attrs["src"] != "" {
			ref = attrs["src"]
			scripts++
		}
		if tag.Data == "link" && attrs["rel"] == "stylesheet" {
			ref = attrs["href"]
		}
		if ref == "" {
			continue
		}
		u, err := url.Parse(ref)
		if err != nil {
			t.Fatal(err)
		}
		if u.IsAbs() || u.Host != "" {
			t.Fatalf("native FULL depends on uncaptured external resource %s", ref)
		}
		if !resources[u.EscapedPath()] {
			t.Errorf("native FULL resource was not conditionally accepted before held owner: %s", ref)
		}
	}
	if scripts == 0 {
		t.Fatal("native FULL fixture did not exercise actual shell script resources")
	}
}

func TestSharedReconcileEarlyNativeFullAndAssetsBeforeHeldOwner(t *testing.T) {
	for _, family := range []string{"product", "technical"} {
		t.Run(family, func(t *testing.T) {
			a, _, _ := watchNarrativeFixture(t)
			remote := newWatchS3()
			resources := map[string]bool{}
			var full []byte
			fullReady, fonts := 0, 0
			held := make(chan struct{})
			release := make(chan struct{})
			var once atomic.Bool
			hold := func(ctx context.Context) error {
				if !once.CompareAndSwap(false, true) {
					return nil
				}
				close(held)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			hooks := &sharedNativeCaptureHooks{}
			if family == "product" {
				hooks.product = func(ctx context.Context, s SelectedSnapshot, r SurfaceRequest, related *relatedReviewIndex) (ProductPageContent, error) {
					if err := hold(ctx); err != nil {
						return ProductPageContent{}, err
					}
					return CaptureSelectedProductPage(ctx, s, r, related)
				}
			} else {
				hooks.technical = func(ctx context.Context, s SelectedSnapshot, newness *technicalNewness) (*TechnicalPageDataset, error) {
					if err := hold(ctx); err != nil {
						return nil, err
					}
					return CaptureSelectedTechnicalPages(ctx, s, newness)
				}
			}
			ctx, cancel := context.WithCancel(context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, hooks))
			defer cancel()
			a.sharedWatch = &sharedWatchHooks{publish: remote.publish(a.shared), unitReady: func(_ context.Context, v CapturedViewContext, spec SurfaceSpec, result PrepareResult) error {
				key, _ := v.Snapshot.Key()
				entry, _ := fragmentcache.SharedEntryKey(key, spec.Surface)
				remote.mu.Lock()
				_, accepted := remote.objects[entry]
				remote.mu.Unlock()
				if !accepted {
					t.Error("unitReady preceded native origin acceptance")
				}
				if result.Asset != nil && sharedNativeInfrastructureRequest(spec.SurfaceRequest) {
					resources[result.Asset.ResourceURL] = true
					if result.Asset.Provenance == AssetNativeFont {
						fonts++
					}
				}
				if spec.Kind == SurfacePageShell && spec.Representation == RepresentationFull {
					args := spec.CanonicalArgs.(PageShellArgs)
					if args.Page.LogicalPath != "/" {
						t.Error("unexpected early full page")
					}
					fullReady++
					full = append([]byte(nil), result.Body...)
				}
				return nil
			}}
			selection := watchObserved(t, a)
			done := make(chan error, 1)
			go func() { done <- a.prepareSharedSelection(ctx, selection) }()
			watchReceive(t, held)
			if fullReady != 1 || len(full) == 0 || fonts < 2 {
				cancel()
				close(release)
				watchReceive(t, done)
				t.Fatalf("held %s owner blocked actual FULL/assets: full=%d fonts=%d", family, fullReady, fonts)
			}
			sharedAssertNativeFullResources(t, full, resources)
			close(release)
			if err := watchReceive(t, done); err != nil {
				t.Fatal(err)
			}
			t.Logf("actual native FULL + %d native infrastructure resources accepted before held %s acquisition; fonts=%d", len(resources), family, fonts)
		})
	}
}

func TestSharedReconcileEarlyNativeAssetFailureLeavesFullHostingPending(t *testing.T) {
	a, first, _ := watchNarrativeFixture(t)
	writeServerFile(t, filepath.Join(first, "assets/___secret/private.css"), "reserved")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Fail actual native asset inventory")
	remote := newWatchS3()
	prose, fullPending, infra := 0, 0, 0
	a.sharedWatch = &sharedWatchHooks{publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
		if err := remote.publish(a.shared)(ctx, c, d, b); err != nil {
			return err
		}
		if d.Surface.Representation == "narrative-html" {
			prose++
		}
		return nil
	}, unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, result PrepareResult) error {
		if result.Asset != nil && sharedNativeInfrastructureRequest(spec.SurfaceRequest) {
			infra++
		}
		if spec.Kind == SurfacePageShell && spec.Representation == RepresentationFull {
			fullPending++
			if infra == 0 {
				return ErrSurfaceNotCompleted
			}
		}
		return nil
	}}
	err := a.prepareSharedSelection(t.Context(), watchObserved(t, a))
	if err == nil || !strings.Contains(err.Error(), "capture native assets") || !errors.Is(err, ErrSurfaceNotCompleted) || prose != 2 || fullPending != 1 || infra != 0 {
		t.Fatal("failed asset inventory invented hosted readiness or lost prose", err, prose, fullPending, infra)
	}
	t.Log("actual asset-owner failure preserved prose; native FULL origin artifact did not establish hosted readiness without resources")
}
