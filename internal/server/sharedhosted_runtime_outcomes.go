package server

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Derived outcome records share the cancellable pass and conditional publisher.
// Native bodies retain the existing 64-unit limit. No outcomes/body queue or
// second native scheduler is retained; incomplete parent delivery retries.
func (r *sharedHostedRuntime) outcome(ctx context.Context, capture func() (SharedHostedNativeObservation, error)) error {
	observation, err := capture()
	if err != nil {
		return err
	}
	out, err := r.preparer.PrepareSharedHostedNativeOutcome(ctx, r.view.Snapshot, r.projection, observation)
	if err != nil {
		return err
	}
	if err = r.persist(ctx, out.Artifacts()); err != nil {
		return err
	}
	publication, err := NewSharedHostedNativeOutcomePublication(r.view.Snapshot, r.projection, out, sharedHostedRuntimeKey)
	if err != nil {
		return err
	}
	return r.publish(ctx, publication)
}

func (r *sharedHostedRuntime) anchors(ctx context.Context) error {
	return r.outcome(ctx, func() (SharedHostedNativeObservation, error) {
		return CaptureSharedHostedAnchorIndex(ctx, r.native.capture.selected, r.native.capture.document)
	})
}

func (r *sharedHostedRuntime) observingAbsence(ctx context.Context, spec SurfaceSpec) error {
	return r.outcome(ctx, func() (SharedHostedNativeObservation, error) {
		return CaptureSharedHostedObservingAbsence(ctx, r.native.capture.selected, spec)
	})
}

// Record/chapter aliases are navigation metadata. Observe only native links
// actually emitted by a completed native body, never discover another page's
// body or enumerate a complete history graph to publish an unrelated page.
func (r *sharedHostedRuntime) aliases(ctx context.Context, result PrepareResult) error {
	if result.Asset != nil || !strings.HasPrefix(result.MediaType, "text/html") || r.native.capture.document == nil {
		return ctx.Err()
	}
	root, err := html.Parse(bytes.NewReader(result.Body))
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var failures []error
	var visit func(*html.Node) error
	visit = func(node *html.Node) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if node.Type == html.ElementNode && (node.Data == "a" || node.Data == "area") {
			for _, attr := range node.Attr {
				if attr.Key != "href" {
					continue
				}
				u, parseErr := url.Parse(attr.Val)
				if parseErr != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(attr.Val, "/") {
					continue
				}
				path := u.EscapedPath()
				if !strings.HasPrefix(path, recordLinkPrefix) && !strings.HasPrefix(path, "/chapters/") || seen[path] {
					continue
				}
				seen[path] = true
				err := r.outcome(ctx, func() (SharedHostedNativeObservation, error) {
					return CaptureSharedHostedRecordRedirect(ctx, r.native.capture.selected, r.native.capture.document, path)
				})
				if errors.Is(err, errSharedReconcileYield) || ctx.Err() != nil {
					return err
				}
				if err != nil && len(failures) < 8 {
					failures = append(failures, err)
				}
			}
		}
		if node.Type == html.ElementNode && node.Data == "template" {
			return nil
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	err = visit(root)
	return errors.Join(append(failures, err)...)
}
