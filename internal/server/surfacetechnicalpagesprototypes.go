package server

import (
	"context"
	"net/url"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

func (s *technicalCaptureSources) capturePrototypes(ctx context.Context, inputs diagram.CompositionInputs) ([]technicalPrototypeInputs, error) {
	composition, err := inputs.Resolve()
	if err != nil {
		return nil, err
	}
	reader := &app{root: s.selected.SagaRoot, sourceDir: s.selected.SourceRoot, rng: gitdiff.Range{Head: s.selected.View.SourceCommit}}
	assetSelections := map[string][]technicalPrototypeAssetSelection{}
	var assetError error
	captured, err := captureWhiteboardPrototypes(ctx, s.document.Manifest.ID, composition,
		func() (prototypes.Document, string) { return reader.prototypeDocument(s.document.Manifest.ID) },
		func(document *prototypes.Document, target, revision string) (*prototypes.Prototype, *prototypes.Revision, error) {
			return document.ResolvePinAt(target, revision, s.selected.View.SagaGitSource)
		}, func(ctx context.Context, document prototypes.Document, prototype prototypes.Prototype, revision prototypes.Revision) prototypePageView {
			source := reader.prototypeSourceView(ctx, document, prototype, revision)
			if source.Unavailable != "" {
				return source
			}
			digest, _ := currentrecord.Digest(revision)
			target, _ := prototypes.PrototypeURN(document.SagaID, prototype.Identity.ID)
			external, err := capturePrototypePackageAssets(ctx, s.selected, s.document, document, prototype, revision, func(pkg, logical, file string, data []byte, origin AssetSourceIdentity, provenance AssetProvenance) error {
				path := (&url.URL{Path: logical}).EscapedPath()
				args := AssetArgs{Package: pkg, File: file}
				request := assetRequest(SurfaceAsset, path, args)
				input := authoredAssetInputs(assetMediaType(file, data), data, origin, provenance)
				input.ResourceURL = path
				s.assets.Assets = append(s.assets.Assets, CapturedAsset{Request: request, Inputs: input, ResourceURL: path})
				assetSelections[target+digest] = append(assetSelections[target+digest], technicalPrototypeAssetSelection{Path: path, Args: args})
				return nil
			})
			if err != nil {
				assetError = err
			}
			if external != nil {
				s.assets.ExternalLinks = append(s.assets.ExternalLinks, *external)
			}
			return source
		})
	if err != nil {
		return nil, err
	}
	if assetError != nil {
		return nil, assetError
	}
	for i := range captured {
		e := captured[i].Element
		captured[i].Assets = assetSelections[e.Source.Target+e.Source.Revision]
	}
	return captured, nil
}
