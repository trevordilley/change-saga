package server

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestStaticNavigationOwnedProjectionAndNormalReopen(t *testing.T) {
	manifest, requests, shells, _ := staticHTMXFixture(t, "/org/repo/")
	htmx, err := (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), requests, shells)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := (SurfacePreparer{}).PrepareStaticDirectories(t.Context(), manifest, requests.Config.BasePath)
	if err != nil {
		t.Fatal(err)
	}
	owner := fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	root := t.TempDir()
	cache, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Store: cache}
	projection, err := p.PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Directory: &directory})
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []StaticRequestArtifact{projection.Initializer, projection.Bootstrap, projection.Launcher} {
		if !staticHTMXCompletedReceipt(artifact.Result) {
			t.Fatal("missing completed packaging result")
		}
		if _, err = p.EnsurePersist(t.Context(), manifest.Context, artifact.Result); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := fragmentcache.Open(root, owner)
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	p.Cache = narrativeLookupFunc(func(k fragmentcache.InputKey, s fragmentcache.Surface, r fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		f, ok := reopened.Lookup(k, s, r)
		if ok {
			hits++
		}
		return f, ok
	})
	again, err := p.PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Directory: &directory})
	if err != nil || hits != 3 || !bytes.Equal(again.Launcher.Result.Body, projection.Launcher.Result.Body) {
		t.Fatal("normal same-owner reopen reuse failed", err, hits)
	}
	// Unrelated VCS context is absent from the packaging projection input.
	manifest.Context, _ = surfaceContext("elsewhere").Key()
	independent, err := p.PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Directory: &directory})
	if err != nil || independent.Initializer.Result.descriptor.Input != projection.Initializer.Result.descriptor.Input {
		t.Fatal("unrelated context entered launcher key", err)
	}
	if projection.Launcher.Path == requests.Config.Entries[0].ObjectURL {
		t.Fatal("launcher overwrote native object placement")
	}
}

func TestStaticNavigationRejectsEditedPrerequisiteBeforeLookup(t *testing.T) {
	manifest, requests, shells, _ := staticHTMXFixture(t, "/repo/")
	htmx, err := (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), requests, shells)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := (SurfacePreparer{}).PrepareStaticDirectories(t.Context(), manifest, "/repo/")
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		t.Fatal("invalid prerequisite reached packaging cache")
		return fragmentcache.Fragment{}, false
	})}
	for _, name := range []string{"request-body", "request-metadata", "htmx-body", "htmx-descriptor", "directory-body", "directory-receipt", "directory-path", "launcher"} {
		t.Run(name, func(t *testing.T) {
			r, h, d := requests, htmx, directory
			options := StaticNavigationOptions{Directory: &d}
			switch name {
			case "request-body":
				r.Bootstrap.Result.Body = append(bytes.Clone(r.Bootstrap.Result.Body), ' ')
			case "request-metadata":
				r.Initializer.Result.Status = 201
			case "htmx-body":
				h.Initializer.Result.Body = append(bytes.Clone(h.Initializer.Result.Body), ' ')
			case "htmx-descriptor":
				copy := *h.Bootstrap.Result.descriptor
				copy.Renderer.ID = "foreign"
				h.Bootstrap.Result.descriptor = &copy
			case "directory-body":
				d.Result.Body = append(bytes.Clone(d.Result.Body), ' ')
			case "directory-receipt":
				d.Result.Body = append(bytes.Clone(d.Result.Body), ' ')
				d.Result.OutputDigest = fragmentcache.DigestOutput(d.Result.Body)
				copy := *d.Result.descriptor
				copy.Output = d.Result.OutputDigest
				d.Result.descriptor = &copy
				d.Path = r.Config.BasePath + "_saga/static-directories/" + strings.TrimPrefix(string(d.Result.OutputDigest), "sha256:") + ".js"
			case "directory-path":
				d.Path = "/repo/not-the-artifact.js"
			case "launcher":
				options.LauncherPath = r.Config.Entries[0].ObjectURL
			}
			if _, err := p.PrepareStaticNavigation(t.Context(), r, h, options); err == nil {
				t.Fatal("edited prerequisite admitted")
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.PrepareStaticNavigation(ctx, requests, htmx, StaticNavigationOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled preparation", err)
	}
}
