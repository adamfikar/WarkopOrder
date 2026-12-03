package realtime

import (
	"sync"
	"testing"
)

func TestBrokerConcurrentPublish(t *testing.T) {
	b := NewBroker()
	ch1 := b.subscribe()
	ch2 := b.subscribe()
	defer b.unsubscribe(ch1)
	defer b.unsubscribe(ch2)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.Publish("order.created", "ord-123")
		}()
	}
	wg.Wait()

	if len(ch1) != 20 || len(ch2) != 20 {
		t.Fatalf("expected 20 events on both subscribers, got %d and %d", len(ch1), len(ch2))
	}
}
