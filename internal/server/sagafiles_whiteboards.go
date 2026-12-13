package server

import (
	"sync"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
)

// sagaBoards is every whiteboard read the server makes from one fingerprint
// of the Saga's files: the board list and metadata, each saved board, each
// board resolved against the snapshot's inventory, the current boards'
// Items, and each board's page view. Each is read once per fingerprint, on
// first use, and concurrent readers wait for that one read. No page loads a
// board, or the inventory a board resolves against, on its own.
type sagaBoards struct {
	mutex sync.Mutex

	idsOnce sync.Once
	ids     []string
	idsErr  error

	metadata map[string]*sharedRead[requirements.WhiteboardMetadata]
	saved    map[string]*sharedRead[*requirements.WhiteboardRevision]
	resolved map[string]*sharedRead[*requirements.ResolvedWhiteboard]
	items    map[string]*sharedRead[[]*saga.Item]
	// views are named boards' page views, keyed by source head, Saga, board
	// and revision: evidence staleness resolves against the source head.
	views map[string]*sharedRead[*whiteboardView]
}

// sharedRead is one value read once for a snapshot.
type sharedRead[T any] struct {
	once  sync.Once
	value T
	err   error
}

// sharedValue is table's value for key, built once. With no fingerprint
// nothing is kept and every call builds afresh. A failed build is forgotten
// when keepErr is false, so the next caller tries again.
func sharedValue[T any](files *sagaFiles, table *map[string]*sharedRead[T], key string, keepErr bool, build func() (T, error)) (T, error) {
	if files.fingerprint == "" {
		return build()
	}
	boards := &files.boards
	boards.mutex.Lock()
	if *table == nil {
		*table = map[string]*sharedRead[T]{}
	}
	entry := (*table)[key]
	if entry == nil {
		entry = &sharedRead[T]{}
		(*table)[key] = entry
	}
	boards.mutex.Unlock()
	entry.once.Do(func() {
		entry.value, entry.err = build()
		if entry.err != nil && !keepErr {
			boards.mutex.Lock()
			if (*table)[key] == entry {
				delete(*table, key)
			}
			boards.mutex.Unlock()
		}
	})
	return entry.value, entry.err
}

// boardIDs is every board directory's ID, sorted. Callers only read it.
func (files *sagaFiles) boardIDs() ([]string, error) {
	if files.fingerprint == "" {
		return requirements.ListWhiteboardIDs(files.root)
	}
	files.boards.idsOnce.Do(func() {
		files.boards.ids, files.boards.idsErr = requirements.ListWhiteboardIDs(files.root)
	})
	return files.boards.ids, files.boards.idsErr
}

// boardMetadata is the boards' roles, names and archive flags. Callers only
// read it.
func (files *sagaFiles) boardMetadata(sagaID string) (requirements.WhiteboardMetadata, error) {
	return sharedValue(files, &files.boards.metadata, sagaID, true, func() (requirements.WhiteboardMetadata, error) {
		return requirements.LoadWhiteboardMetadata(files.root, sagaID)
	})
}

// board is a saved board, as requirements.LoadWhiteboard reads it: the
// current content when revision is empty, else the content with that digest.
// The current content is a pure function of the files. A digest the current
// content does not match is looked up in Git, which the fingerprint does not
// cover, so only content found there is kept: it is addressed by its digest
// and cannot change. The caller gets its own copy of the revision; the
// document inside it is shared and only read.
func (files *sagaFiles) board(sagaID, id, revision string) (*requirements.WhiteboardRevision, error) {
	keepErr := !currentrecord.ValidDigest(revision)
	value, err := sharedValue(files, &files.boards.saved, sagaID+"\x00"+id+"\x00"+revision, keepErr, func() (*requirements.WhiteboardRevision, error) {
		if !keepErr {
			if current, err := files.board(sagaID, id, ""); err == nil && current != nil && whiteboardContentDigestMatches(*current, revision) {
				return current, nil
			}
		}
		return requirements.LoadWhiteboard(files.root, sagaID, id, revision)
	})
	if err != nil || value == nil {
		return nil, err
	}
	copied := *value
	return &copied, nil
}

// whiteboardContentDigestMatches is LoadWhiteboard's test that the current
// content is the content a digest names.
func whiteboardContentDigestMatches(current requirements.WhiteboardRevision, revision string) bool {
	digest, err := currentrecord.Digest(current)
	return err == nil && digest == revision
}

// resolvedBoard is a saved board's composition and SVG, resolved against this
// snapshot's inventory. It is nil when the board does not exist. The caller
// gets its own copy of the result; its composition and SVG are shared and
// only read.
func (files *sagaFiles) resolvedBoard(sagaID, id, revision string) (*requirements.ResolvedWhiteboard, error) {
	keepErr := !currentrecord.ValidDigest(revision)
	value, err := sharedValue(files, &files.boards.resolved, sagaID+"\x00"+id+"\x00"+revision, keepErr, func() (*requirements.ResolvedWhiteboard, error) {
		saved, err := files.board(sagaID, id, revision)
		if err != nil || saved == nil {
			return nil, err
		}
		inventory, err := files.inventory(sagaID)
		if err != nil {
			return nil, err
		}
		return requirements.ResolveWhiteboard(files.root, *saved, &inventory)
	})
	if err != nil || value == nil {
		return nil, err
	}
	copied := *value
	return &copied, nil
}

// currentBoardItems is every current, unarchived board's semantic Items, as
// requirements.CurrentWhiteboardItems reads them. Callers only read them.
func (files *sagaFiles) currentBoardItems(sagaID string) ([]*saga.Item, error) {
	return sharedValue(files, &files.boards.items, sagaID, true, func() ([]*saga.Item, error) {
		ids, err := files.boardIDs()
		if err != nil {
			return nil, err
		}
		metadata, err := files.boardMetadata(sagaID)
		if err != nil {
			return nil, err
		}
		return requirements.CurrentWhiteboardItemsOf(sagaID, ids, metadata, func(id string) (*requirements.WhiteboardRevision, error) {
			return files.board(sagaID, id, "")
		}), nil
	})
}

// projectSlideLinks projects document's complete-slide and whiteboard
// criterion links into records, reading the boards through this snapshot.
func (files *sagaFiles) projectSlideLinks(document *saga.Saga, records *requirements.Document) error {
	if document == nil {
		return semanticgraph.ProjectSlideCriterionLinks(document, records)
	}
	return semanticgraph.ProjectSlideCriterionLinksWith(document, records, func() ([]*saga.Item, error) {
		return files.currentBoardItems(document.Manifest.ID)
	})
}

// deprecationTargets observes deprecation targets under root against this
// snapshot's inventory and boards. Each call is a new value, for one
// observation.
func (files *sagaFiles) deprecationTargets(root, sagaID string) *requirements.DeprecationTargets {
	return &requirements.DeprecationTargets{Root: root, SagaID: sagaID,
		Inventory: func() (requirements.Inventory, error) { return files.inventory(sagaID) },
		Board:     func(id string) (*requirements.ResolvedWhiteboard, error) { return files.resolvedBoard(sagaID, id, "") },
	}
}

// boardView builds a board's page view once for this snapshot and key.
// Concurrent requests for the same board wait for one build. Callers receive
// their own copy of the view's fields.
func (files *sagaFiles) boardView(key string, build func() *whiteboardView) *whiteboardView {
	view, _ := sharedValue(files, &files.boards.views, key, true, func() (*whiteboardView, error) {
		return build(), nil
	})
	if view == nil {
		return nil
	}
	copied := *view
	return &copied
}
