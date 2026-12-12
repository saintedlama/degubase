package events_test

import (
	"testing"

	"github.com/saintedlama/degubase/internal/infrastructure/events"
	"github.com/saintedlama/degubase/internal/models"
)

func TestPublishDeliversOnlyToTableSubscribers(t *testing.T) {
	b := events.NewBroker()
	tableSub := b.Subscribe(1)
	otherTableSub := b.Subscribe(2)

	row := &models.Row{ID: 7, TableID: 1}
	b.Publish(1, events.RowEvent{
		Type:      events.RowEventCreated,
		Row:       row,
		ID:        7,
		CommandID: "cmd-1",
	})

	select {
	case ev := <-tableSub:
		if ev.Type != events.RowEventCreated {
			t.Errorf("Type = %q, want %q", ev.Type, events.RowEventCreated)
		}
		if ev.TableID != 1 {
			t.Errorf("TableID = %d, want 1", ev.TableID)
		}
		if ev.Row != row {
			t.Errorf("Row = %p, want %p", ev.Row, row)
		}
		if ev.ID != 7 {
			t.Errorf("ID = %d, want 7", ev.ID)
		}
		if ev.CommandID != "cmd-1" {
			t.Errorf("CommandID = %q, want %q", ev.CommandID, "cmd-1")
		}
	default:
		t.Fatal("table subscriber did not receive event")
	}

	select {
	case ev := <-otherTableSub:
		t.Fatalf("unexpected event for other table: %+v", ev)
	default:
	}
}

func TestSubscribeAllReceivesEveryTable(t *testing.T) {
	b := events.NewBroker()
	all := b.SubscribeAll()

	b.Publish(1, events.RowEvent{Type: events.RowEventCreated})
	b.Publish(2, events.RowEvent{Type: events.RowEventUpdated})

	for _, wantTable := range []int64{1, 2} {
		select {
		case ev := <-all:
			if ev.TableID != wantTable {
				t.Errorf("TableID = %d, want %d", ev.TableID, wantTable)
			}
		default:
			t.Fatalf("all-subscriber did not receive event for table %d", wantTable)
		}
	}
}

func TestUnsubscribeClosesChannelAndStopsDelivery(t *testing.T) {
	b := events.NewBroker()
	ch := b.Subscribe(3)

	b.Unsubscribe(3, ch)

	if _, ok := <-ch; ok {
		t.Fatal("channel should be closed after unsubscribe")
	}

	// Publishing to a table without subscribers must not panic.
	b.Publish(3, events.RowEvent{Type: events.RowEventDeleted})
}

func TestUnsubscribeKeepsSiblingSubscribers(t *testing.T) {
	b := events.NewBroker()
	ch1 := b.Subscribe(1)
	ch2 := b.Subscribe(1)

	b.Unsubscribe(1, ch1)
	b.Unsubscribe(1, make(chan events.RowEvent))  // unknown channel is ignored
	b.Unsubscribe(99, make(chan events.RowEvent)) // unknown table is ignored

	b.Publish(1, events.RowEvent{Type: events.RowEventUpdated})

	select {
	case ev := <-ch2:
		if ev.TableID != 1 {
			t.Errorf("TableID = %d, want 1", ev.TableID)
		}
	default:
		t.Fatal("remaining subscriber did not receive event")
	}

	if _, ok := <-ch1; ok {
		t.Fatal("unsubscribed channel should be closed")
	}
}

func TestPublishDropsEventsWhenSubscriberIsFull(t *testing.T) {
	b := events.NewBroker()
	ch := b.Subscribe(1)

	// The per-table buffer is 16; publishing more must not block.
	for i := 0; i < 100; i++ {
		b.Publish(1, events.RowEvent{Type: events.RowEventCreated, ID: int64(i)})
	}

	if got, want := len(ch), cap(ch); got != want {
		t.Errorf("buffered events = %d, want %d", got, want)
	}
}

func TestConcurrentPublishAndUnsubscribe(t *testing.T) {
	b := events.NewBroker()
	ch := b.Subscribe(1)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ {
			b.Publish(1, events.RowEvent{Type: events.RowEventUpdated, ID: int64(i)})
		}
	}()

	b.Unsubscribe(1, ch)
	<-done
}
