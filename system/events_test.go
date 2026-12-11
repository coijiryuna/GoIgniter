package system

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestEventDispatcher_ListenAndDispatch(t *testing.T) {
	dispatcher := NewEventDispatcher()
	received := make(chan string, 1)

	dispatcher.Listen("test.event", func(e Event) {
		received <- e.Name
	})

	dispatcher.Dispatch(Event{Name: "test.event"})

	select {
	case name := <-received:
		if name != "test.event" {
			t.Errorf("expected test.event, got %s", name)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("handler not called")
	}
}

func TestEventDispatcher_DispatchWithData(t *testing.T) {
	dispatcher := NewEventDispatcher()
	var receivedData any

	dispatcher.Listen("data.event", func(e Event) {
		receivedData = e.Data
	})

	testData := map[string]string{"key": "value"}
	dispatcher.Dispatch(Event{Name: "data.event", Data: testData})

	if receivedData == nil {
		t.Error("data not received")
		return
	}
	data, ok := receivedData.(map[string]string)
	if !ok || data["key"] != "value" {
		t.Errorf("unexpected data: %v", receivedData)
	}
}

func TestEventDispatcher_DispatchWithContext(t *testing.T) {
	dispatcher := NewEventDispatcher()
	var receivedCtx context.Context

	dispatcher.Listen("context.event", func(e Event) {
		receivedCtx = e.Context
	})

	ctx := context.WithValue(context.Background(), "testKey", "testValue")
	dispatcher.Dispatch(Event{Name: "context.event", Context: ctx})

	if receivedCtx == nil {
		t.Error("context not received")
		return
	}
	val := receivedCtx.Value("testKey")
	if val != "testValue" {
		t.Errorf("context value mismatch: %v", val)
	}
}

func TestEventDispatcher_MultipleHandlers(t *testing.T) {
	dispatcher := NewEventDispatcher()
	callCount := 0
	var mu sync.Mutex

	handler := func(e Event) {
		mu.Lock()
		callCount++
		mu.Unlock()
	}

	dispatcher.Listen("multi.event", handler)
	dispatcher.Listen("multi.event", handler)
	dispatcher.Listen("multi.event", handler)

	dispatcher.Dispatch(Event{Name: "multi.event"})

	time.Sleep(10 * time.Millisecond)

	mu.Lock()
	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
	mu.Unlock()
}

func TestEventDispatcher_ListenOnce(t *testing.T) {
	dispatcher := NewEventDispatcher()
	callCount := 0

	dispatcher.ListenOnce("once.event", func(e Event) {
		callCount++
	})

	dispatcher.Dispatch(Event{Name: "once.event"})
	dispatcher.Dispatch(Event{Name: "once.event"})
	dispatcher.Dispatch(Event{Name: "once.event"})

	time.Sleep(10 * time.Millisecond)

	if callCount != 1 {
		t.Errorf("expected 1 call, got %d", callCount)
	}
}

func TestEventDispatcher_HasListeners(t *testing.T) {
	dispatcher := NewEventDispatcher()

	if dispatcher.HasListeners("empty.event") {
		t.Error("expected no listeners for empty event")
	}

	dispatcher.Listen("has.event", func(e Event) {})

	if !dispatcher.HasListeners("has.event") {
		t.Error("expected listeners for has.event")
	}
}

func TestEventDispatcher_ListenerCount(t *testing.T) {
	dispatcher := NewEventDispatcher()

	if dispatcher.ListenerCount("count.event") != 0 {
		t.Error("expected 0 listeners")
	}

	dispatcher.Listen("count.event", func(e Event) {})
	dispatcher.Listen("count.event", func(e Event) {})
	dispatcher.Listen("count.event", func(e Event) {})

	if dispatcher.ListenerCount("count.event") != 3 {
		t.Errorf("expected 3 listeners, got %d", dispatcher.ListenerCount("count.event"))
	}
}

func TestEventDispatcher_RemoveListener(t *testing.T) {
	dispatcher := NewEventDispatcher()
	id := dispatcher.Listen("remove.event", func(e Event) {})
	dispatcher.Listen("remove.event", func(e Event) {})

	if dispatcher.ListenerCount("remove.event") != 2 {
		t.Error("expected 2 listeners initially")
	}

	removed := dispatcher.RemoveListener("remove.event", id)
	if !removed {
		t.Error("expected listener to be removed")
	}

	if dispatcher.ListenerCount("remove.event") != 1 {
		t.Error("expected 1 listener after removal")
	}

	removed = dispatcher.RemoveListener("remove.event", id)
	if removed {
		t.Error("expected false when removing non-existent handler")
	}
}

func TestEventDispatcher_ClearListeners(t *testing.T) {
	dispatcher := NewEventDispatcher()

	dispatcher.Listen("clear.event", func(e Event) {})
	dispatcher.Listen("clear.event", func(e Event) {})

	dispatcher.ClearListeners("clear.event")

	if dispatcher.ListenerCount("clear.event") != 0 {
		t.Error("expected 0 listeners after clear")
	}

	if dispatcher.HasListeners("clear.event") {
		t.Error("expected no listeners after clear")
	}
}

func TestEventDispatcher_ClearAllListeners(t *testing.T) {
	dispatcher := NewEventDispatcher()

	dispatcher.Listen("event1", func(e Event) {})
	dispatcher.Listen("event2", func(e Event) {})
	dispatcher.Listen("event3", func(e Event) {})

	dispatcher.ClearAllListeners()

	if dispatcher.ListenerCount("event1") != 0 {
		t.Error("event1 should have 0 listeners")
	}
	if dispatcher.ListenerCount("event2") != 0 {
		t.Error("event2 should have 0 listeners")
	}
	if dispatcher.ListenerCount("event3") != 0 {
		t.Error("event3 should have 0 listeners")
	}
}

func TestEventDispatcher_DispatchModelEvent(t *testing.T) {
	dispatcher := NewEventDispatcher()
	var receivedData ModelEventData

	dispatcher.Listen(EventModelCreating, func(e Event) {
		if data, ok := e.Data.(ModelEventData); ok {
			receivedData = data
		}
	})

	model := struct{ Name string }{"Test"}
	data := ModelEventData{
		Model:   model,
		Table:   "users",
		ID:      1,
		Changes: map[string]any{"name": "Test"},
	}

	dispatcher.DispatchModelEvent(EventModelCreating, data)

	if receivedData.Table != "users" {
		t.Errorf("expected table users, got %s", receivedData.Table)
	}
	if receivedData.ID != 1 {
		t.Errorf("expected ID 1, got %v", receivedData.ID)
	}
	if receivedData.Changes["name"] != "Test" {
		t.Error("changes not passed correctly")
	}
}

func TestDefaultDispatcher_ConvenienceFunctions(t *testing.T) {
	DefaultDispatcher.ClearAllListeners()

	received := make(chan string, 1)

	Listen("default.test", func(e Event) {
		received <- e.Name
	})

	Dispatch(Event{Name: "default.test"})

	select {
	case name := <-received:
		if name != "default.test" {
			t.Errorf("expected default.test, got %s", name)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("handler not called via default dispatcher")
	}

	ListenOnce("default.once", func(e Event) {
		received <- "once"
	})

	Dispatch(Event{Name: "default.once"})
	Dispatch(Event{Name: "default.once"})

	select {
	case <-received:
	case <-time.After(50 * time.Millisecond):
		t.Error("once handler not called")
	}

	select {
	case <-received:
		t.Error("once handler called twice")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestEventDispatcher_ConcurrentDispatch(t *testing.T) {
	dispatcher := NewEventDispatcher()
	callCount := 0
	var mu sync.Mutex

	dispatcher.Listen("concurrent.event", func(e Event) {
		mu.Lock()
		callCount++
		mu.Unlock()
	})

	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				dispatcher.Dispatch(Event{Name: "concurrent.event"})
			}
			done <- struct{}{}
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	mu.Lock()
	if callCount != 1000 {
		t.Errorf("expected 1000 calls, got %d", callCount)
	}
	mu.Unlock()
}