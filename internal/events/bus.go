package events

import (
	"sync"
)

// Subscriber is a function that receives events
type Subscriber func(*Event)

// Bus is a simple pub/sub event bus
type Bus struct {
	mu          sync.RWMutex
	subscribers map[string]Subscriber
	eventChan   chan *Event
	done        chan struct{}
	workerWg    sync.WaitGroup
}

const numWorkers = 4

// NewBus creates a new event bus
func NewBus(bufferSize int) *Bus {
	if bufferSize <= 0 {
		bufferSize = 1000
	}

	b := &Bus{
		subscribers: make(map[string]Subscriber),
		eventChan:   make(chan *Event, bufferSize),
		done:        make(chan struct{}),
	}

	// Start a fixed pool of workers instead of unbounded goroutines
	for i := 0; i < numWorkers; i++ {
		b.workerWg.Add(1)
		go b.worker()
	}
	return b
}

// Subscribe adds a subscriber to the bus
func (b *Bus) Subscribe(id string, fn Subscriber) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subscribers[id] = fn
}

// Unsubscribe removes a subscriber from the bus
func (b *Bus) Unsubscribe(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subscribers, id)
}

// Publish sends an event to all subscribers
func (b *Bus) Publish(event *Event) {
	select {
	case b.eventChan <- event:
	case <-b.done:
	}
}

// PublishNew creates and publishes a new event
func (b *Bus) PublishNew(eventType EventType, sessionID string, data interface{}) error {
	event, err := NewEvent(eventType, sessionID, data)
	if err != nil {
		return err
	}
	b.Publish(event)
	return nil
}

// worker processes events from the channel
func (b *Bus) worker() {
	defer b.workerWg.Done()
	for {
		select {
		case event := <-b.eventChan:
			b.mu.RLock()
			subs := make([]Subscriber, 0, len(b.subscribers))
			for _, fn := range b.subscribers {
				subs = append(subs, fn)
			}
			b.mu.RUnlock()
			// Call subscribers synchronously within the worker
			for _, fn := range subs {
				fn(event)
			}
		case <-b.done:
			return
		}
	}
}

// Close shuts down the event bus
func (b *Bus) Close() {
	close(b.done)
	b.workerWg.Wait()
}

// SubscriberCount returns the number of active subscribers
func (b *Bus) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subscribers)
}
