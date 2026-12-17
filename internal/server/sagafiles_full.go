package server

import (
	"context"
	"sync"

	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/saga"
)

// sagaFullRead retains one complete validated document. Documentation's key
// skips code evidence, claims and verifications; a full read must also change
// when those files change. Concurrent callers share the same load.
type sagaFullRead struct {
	mutex sync.Mutex
	key   string
	read  *sharedRead[*saga.Saga]
}

// fullDocument is read-only and includes the coverage records a narrative
// read omits. Callers explicitly opt into checking every Saga file.
func (a *app) fullDocument(ctx context.Context) *saga.Saga {
	state := a.sagaState(ctx, true)
	files := a.sagaFilesAt(state)
	key, err := state.filesKey()
	if err != nil {
		return loadFullDocument(a.root)
	}
	full := &files.full
	full.mutex.Lock()
	if full.read == nil || full.key != key {
		full.key, full.read = key, &sharedRead[*saga.Saga]{}
	}
	read := full.read
	full.mutex.Unlock()
	read.once.Do(func() { read.value = loadFullDocument(files.root) })
	return read.value
}

func loadFullDocument(root string) *saga.Saga {
	var compiled *saga.Saga
	if err := livingapp.LoadCachedRecord(context.Background(), root, "saga", &compiled); err == nil {
		return compiled
	}
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		return nil
	}
	return document
}
