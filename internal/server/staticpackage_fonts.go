package server

// Font receipts are process-local, sealed composition inputs. Validate every
// supplied receipt against the complete owned native set before scheme filtering
// or any packaging lookup. Unselected variants cannot hide invalid provenance.
func validateStaticPackageFonts(completed []PrepareResult, fonts []StaticFontResource, basePath string) (map[string][]byte, map[string]StaticFontResource, error) {
	assets := map[AssetArgs][]PrepareResult{}
	for _, source := range completed {
		assets[source.Asset.Selection] = append(assets[source.Asset.Selection], source)
	}
	content, err := validateStaticDocumentFonts(assets, fonts, basePath)
	if err != nil {
		return nil, nil, err
	}
	receipts := map[string]StaticFontResource{}
	for _, receipt := range fonts {
		receipt.Result = cloneStaticPackageResult(receipt.Result)
		receipts[receipt.sourceSurface.Target] = receipt
	}
	return content, receipts, nil
}
