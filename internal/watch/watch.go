// Package watch monitors a directory and invokes a handler for each new audio
// file. Writes are debounced so a file is only processed once it stops growing.
package watch

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/ikuruzum/scribed/internal/transcribe"
)

// Handler processes a single audio file discovered in the watched directory.
type Handler func(ctx context.Context, path string)

// debounce is how long a file must be quiescent before it is handled, giving
// slow copies/uploads time to finish writing.
const debounce = 2 * time.Second

// Dir watches dir and calls handler for each new audio file until ctx is done.
func Dir(ctx context.Context, dir string, handler Handler) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	if err := w.Add(dir); err != nil {
		return err
	}
	log.Printf("watching %s for new audio…", dir)

	var mu sync.Mutex
	timers := make(map[string]*time.Timer)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case event, ok := <-w.Events:
			if !ok {
				return nil
			}
			if event.Op&(fsnotify.Create|fsnotify.Write) == 0 {
				continue
			}
			if !transcribe.IsAudio(event.Name) {
				continue
			}
			// (Re)start the debounce timer for this path.
			mu.Lock()
			if t, exists := timers[event.Name]; exists {
				t.Stop()
			}
			path := event.Name
			timers[path] = time.AfterFunc(debounce, func() {
				mu.Lock()
				delete(timers, path)
				mu.Unlock()
				handler(ctx, path)
			})
			mu.Unlock()

		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			log.Printf("watch error: %v", err)
		}
	}
}
