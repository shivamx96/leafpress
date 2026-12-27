package server

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestWatchEventsDrainsDuringRebuild(t *testing.T) {
	// Simulate the Windows backend waiting for a burst of events and an
	// error to be delivered before it can acknowledge a watch update.
	w := &fsnotify.Watcher{Events: make(chan fsnotify.Event, 50), Errors: make(chan error)}
	defer close(w.Errors)
	events := watchEvents(w)
	timeout := time.After(5 * time.Second)
	const count = 200
	for i := range count {
		select {
		case w.Events <- fsnotify.Event{Name: strconv.Itoa(i), Op: fsnotify.Write}:
		case <-timeout:
			t.Fatal("blocked sending an event while rebuild was busy")
		}
	}
	select {
	case w.Errors <- errors.New("simulated watcher error"):
	case <-timeout:
		t.Fatal("blocked reporting an error during a rebuild")
	}
	for i := range count {
		select {
		case event := <-events:
			if event.Name != strconv.Itoa(i) {
				t.Fatalf("got %q at position %d", event.Name, i)
			}
		case <-timeout:
			t.Fatal("lost events after rebuild")
		}
	}
	close(w.Events)
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("unexpected trailing event")
		}
	case <-timeout:
		t.Fatal("event queue did not stop when watcher closed")
	}
}
