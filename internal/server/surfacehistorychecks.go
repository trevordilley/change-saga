package server

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/requirements"
)

// Keep all expected snapshot inputs in the owning spec; emit a canonical
// request once only when every occurrence expects the same native check.
// A logical selector cannot silently choose one incompatible historical value.
func historyInventoryVisualRequests(visuals []requirements.InventoryVisualInputs) ([]SurfaceRequest, error) {
	expected := map[string][]byte{}
	var requests []SurfaceRequest
	for _, visual := range visuals {
		request := InventoryVisualRequest(visual)
		canonical, err := request.canonical()
		if err != nil {
			return nil, err
		}
		inputs, err := json.Marshal(visual)
		if err != nil {
			return nil, err
		}
		key := string(canonical)
		if previous, found := expected[key]; found {
			if !bytes.Equal(previous, inputs) {
				return nil, fmt.Errorf("ambiguous native inventory visual selector %s: incompatible captured expectations for %s at %s", request.LogicalPath, visual.Target, visual.Revision)
			}
			continue
		}
		expected[key] = inputs
		requests = append(requests, request)
	}
	return requests, nil
}
