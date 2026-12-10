package server

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
)

// One byte factory serves pending and Ready. Query/hash are preserved by the
// existing entry-v3 handoff from the actual original browser URL.
func sharedHostedEntryBytes(projection SharedHostedProjection, request StaticRequest) (string, []byte, error) {
	if request.Representation != RepresentationFull {
		return "", nil, ErrSharedHostedPublication
	}
	if _, err := request.Key(); err != nil {
		return "", nil, err
	}
	file, err := staticEntryFile(request.Path)
	if err != nil {
		return "", nil, err
	}
	config := projection.Requests.Config
	launcher := config.BasePath + staticNavigationNamespace + string(projection.Context)[strings.LastIndex(string(projection.Context), ":")+1:] + "/index.html"
	if projection.Navigation.Launcher.Path != launcher {
		return "", nil, fmt.Errorf("hosted launcher differs from captured context")
	}
	fallback := url.URL{Path: launcher}
	q := fallback.Query()
	q.Set(StaticEntryRequestParameter, request.Path)
	fallback.RawQuery = q.Encode()
	entry := StaticEntry{LogicalURL: request.Path, Target: launcher, Prefix: strings.TrimSuffix(config.BasePath, "/")}
	var body bytes.Buffer
	if err = staticEntryTemplate.Execute(&body, struct {
		StaticEntry
		Fallback string
	}{entry, fallback.String()}); err != nil {
		return "", nil, err
	}
	return config.BasePath + file, body.Bytes(), nil
}
func (p SurfacePreparer) prepareSharedHostedEntry(ctx context.Context, projection SharedHostedProjection, request StaticRequest) (*StaticRequestArtifact, error) {
	path, body, err := sharedHostedEntryBytes(projection, request)
	if err != nil {
		return nil, err
	}
	artifact, err := p.prepareSharedHostedArtifact(ctx, projection.Requests.Config.BasePath, "entry", path, body, "text/html; charset=utf-8")
	return &artifact, err
}
