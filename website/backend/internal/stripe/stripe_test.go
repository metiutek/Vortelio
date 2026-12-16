package stripe

import (
	"context"
	"github.com/stripe/stripe-go/v76"
	"testing"
)

func TestSubscriptionFailures(t *testing.T) {
	event := stripe.Event{Data: &stripe.EventData{Raw: []byte(`{"metadata":{"uid":"u1"},"status":"incomplete"}`)}}
	if err := processSubscription(context.Background(), event, false); err != nil {
		t.Fatal("incomplete checkout should not write a plan")
	}
	if err := processSubscription(context.Background(), event, true); err == nil {
		t.Fatal("missing Firestore should trigger retry")
	}
	if planFromSub(stripe.Subscription{}) != "" {
		t.Fatal("missing items must not grant access")
	}
}

func TestAlreadyProcessed(t *testing.T) {
	// Reset shared state for a deterministic test.
	processedMu.Lock()
	processedEvents = map[string]struct{}{}
	processedMu.Unlock()

	if alreadyProcessed("evt_1") {
		t.Fatal("first delivery of evt_1 should not be marked processed")
	}
	markProcessed("evt_1")
	if !alreadyProcessed("evt_1") {
		t.Fatal("retried delivery of evt_1 should be deduped")
	}
	if alreadyProcessed("evt_2") {
		t.Fatal("first delivery of evt_2 should not be marked processed")
	}
}

func TestAlreadyProcessedBound(t *testing.T) {
	processedMu.Lock()
	processedEvents = map[string]struct{}{}
	processedMu.Unlock()

	// Fill past the bound; the map should reset rather than grow unbounded.
	for i := 0; i < 10002; i++ {
		markProcessed(string(rune(i)) + "x")
	}
	processedMu.Lock()
	n := len(processedEvents)
	processedMu.Unlock()
	if n > 10001 {
		t.Fatalf("processedEvents grew unbounded: %d entries", n)
	}
}
