package inventory

import "testing"

func TestCanReserve(t *testing.T) {
	// OnHand 100, Reserved 80 -> Available 20
	if !CanReserve(100, 80, 20, false) {
		t.Fatal("expected exact available stock (20) to be reservable")
	}
	if CanReserve(100, 80, 21, false) {
		t.Fatal("expected oversell (21 > 20) to be blocked when negative stock is disallowed")
	}
	if !CanReserve(100, 80, 25, true) {
		t.Fatal("expected reservation to pass when negative stock is explicitly allowed")
	}
}
