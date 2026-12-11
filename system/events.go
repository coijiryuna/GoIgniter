package system

import (
	"context"
	"sync"
	"sync/atomic"
)

// Event represents an event with a name and payload.
type Event struct {
	Name   string
	Data   any
	Context context.Context
}

// EventHandler is a function that handles an event.
type EventHandler func(event Event)

// listenerEntry holds a handler with a unique ID for comparison.
type listenerEntry struct {
	id      uint64
	handler EventHandler
}

// EventDispatcher manages event listeners and dispatches events.
type EventDispatcher struct {
	mu          sync.RWMutex
	listeners   map[string][]listenerEntry
	nextID      uint64
}

// NewEventDispatcher creates a new event dispatcher.
func NewEventDispatcher() *EventDispatcher {
	return &EventDispatcher{
		listeners: make(map[string][]listenerEntry),
	}
}

// Listen registers an event handler for the given event name.
func (d *EventDispatcher) Listen(eventName string, handler EventHandler) uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	id := atomic.AddUint64(&d.nextID, 1)
	d.listeners[eventName] = append(d.listeners[eventName], listenerEntry{id: id, handler: handler})
	return id
}

// ListenOnce registers a one-time event handler for the given event name.
func (d *EventDispatcher) ListenOnce(eventName string, handler EventHandler) uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	id := atomic.AddUint64(&d.nextID, 1)
	var wrapper EventHandler
	wrapper = func(event Event) {
		handler(event)
		d.mu.Lock()
		handlers := d.listeners[eventName]
		for i, entry := range handlers {
			if entry.id == id {
				d.listeners[eventName] = append(handlers[:i], handlers[i+1:]...)
				break
			}
		}
		d.mu.Unlock()
	}
	d.listeners[eventName] = append(d.listeners[eventName], listenerEntry{id: id, handler: wrapper})
	return id
}

// Dispatch sends an event to all registered handlers.
func (d *EventDispatcher) Dispatch(event Event) {
	d.mu.RLock()
	handlers := d.listeners[event.Name]
	d.mu.RUnlock()

	for _, entry := range handlers {
		entry.handler(event)
	}
}

// DispatchSync sends an event and waits for all handlers to complete.
func (d *EventDispatcher) DispatchSync(event Event) {
	d.Dispatch(event)
}

// HasListeners checks if there are any listeners for the given event name.
func (d *EventDispatcher) HasListeners(eventName string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.listeners[eventName]) > 0
}

// ListenerCount returns the number of listeners for the given event name.
func (d *EventDispatcher) ListenerCount(eventName string) int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.listeners[eventName])
}

// RemoveListener removes a specific handler for an event by ID.
func (d *EventDispatcher) RemoveListener(eventName string, id uint64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	handlers := d.listeners[eventName]
	for i, entry := range handlers {
		if entry.id == id {
			d.listeners[eventName] = append(handlers[:i], handlers[i+1:]...)
			return true
		}
	}
	return false
}

// ClearListeners removes all listeners for an event.
func (d *EventDispatcher) ClearListeners(eventName string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.listeners, eventName)
}

// ClearAllListeners removes all listeners for all events.
func (d *EventDispatcher) ClearAllListeners() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.listeners = make(map[string][]listenerEntry)
}

// Model event names
const (
	EventModelCreating = "model.creating"
	EventModelCreated  = "model.created"
	EventModelUpdating = "model.updating"
	EventModelUpdated  = "model.updated"
	EventModelDeleting = "model.deleting"
	EventModelDeleted  = "model.deleted"
	EventModelSaving   = "model.saving"
	EventModelSaved    = "model.saved"
)

// ModelEventData contains data for model events.
type ModelEventData struct {
	Model   any
	Table   string
	ID      any
	Changes map[string]any
	Query   string
}

// DispatchModelEvent dispatches a model event with standard data.
func (d *EventDispatcher) DispatchModelEvent(eventName string, data ModelEventData) {
	d.Dispatch(Event{
		Name: eventName,
		Data: data,
	})
}

// DefaultDispatcher is the global event dispatcher instance.
var DefaultDispatcher = NewEventDispatcher()

// Listen is a convenience function to register a handler on the default dispatcher.
func Listen(eventName string, handler EventHandler) {
	DefaultDispatcher.Listen(eventName, handler)
}

// ListenOnce is a convenience function to register a one-time handler on the default dispatcher.
func ListenOnce(eventName string, handler EventHandler) {
	DefaultDispatcher.ListenOnce(eventName, handler)
}

// Dispatch is a convenience function to dispatch an event on the default dispatcher.
func Dispatch(event Event) {
	DefaultDispatcher.Dispatch(event)
}

// DispatchSync is a convenience function to dispatch an event synchronously on the default dispatcher.
func DispatchSync(event Event) {
	DefaultDispatcher.DispatchSync(event)
}