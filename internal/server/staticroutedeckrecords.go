package server

import (
	"encoding/json"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// The native overview consumes typed DeckOverview annotations/body, stable
// deck/slide/Item identities and private Item.HasCode. Capture these alongside
// the established section/fragment private metadata before the authored codec
// intentionally drops runtime fields. No projected Markdown/HTML is retained.
func captureStaticDeckRecords(document *saga.Saga, records requirements.Document) ([]byte, error) {
	sections, fragments := captureProductSections(document)
	ownedDocument := *document
	ownedDocument.Root = ""
	raw := productRaw{Document: &ownedDocument, Records: records, Sections: sections, Fragments: fragments}
	for _, deck := range document.DocumentationDecks() {
		for _, slide := range deck.Slides {
			for _, item := range slide.Items {
				raw.Items = append(raw.Items, productItemState{Target: item.Target, HasCode: item.HasCode})
			}
		}
	}
	raw.Native = captureProductRecords(raw)
	raw.Records.Root = ""
	raw.Records.Features = append([]applayout.Feature{}, raw.Records.Features...)
	for i := range raw.Records.Features {
		raw.Records.Features[i].Dir = ""
	}
	return json.Marshal(raw)
}
func decodeStaticDeckRecords(data []byte) (productRaw, error) {
	var raw productRaw
	if err := json.Unmarshal(data, &raw); err != nil {
		return raw, err
	}
	raw.Native.restore(&raw)
	restoreProductSections(raw.Document, raw.Sections, raw.Fragments)
	states := map[string]bool{}
	for _, item := range raw.Items {
		states[item.Target] = item.HasCode
	}
	for _, deck := range raw.Document.DocumentationDecks() {
		for _, slide := range deck.Slides {
			for _, item := range slide.Items {
				item.HasCode = states[item.Target]
			}
		}
	}
	return raw, nil
}
