package records

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saintedlama/degubase/internal/infrastructure/events"
	httplib "github.com/saintedlama/degubase/internal/infrastructure/http"
	"github.com/saintedlama/degubase/internal/models"
)

type plainWriter struct {
	header http.Header
	buf    bytes.Buffer
	status int
}

func (w *plainWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *plainWriter) Write(p []byte) (int, error) { return w.buf.Write(p) }
func (w *plainWriter) WriteHeader(status int)      { w.status = status }

func TestStreamRequiresFlusher(t *testing.T) {
	h := &EventHandler{Broker: events.NewBroker()}
	w := &plainWriter{}
	h.Stream(w, httptest.NewRequest(http.MethodGet, "/events", nil))

	if w.status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.status)
	}
}

func streamEvents(t *testing.T, cmdID string, published []events.RowEvent) (*httptest.ResponseRecorder, string) {
	t.Helper()
	broker := events.NewBroker()
	h := &EventHandler{Broker: broker}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx)
	req = req.WithContext(context.WithValue(req.Context(), httplib.CtxTable, &models.Table{ID: 5}))
	if cmdID != "" {
		req.Header.Set("X-Command-Id", cmdID)
	}

	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		h.Stream(w, req)
		close(done)
	}()

	// Publish repeatedly so the events are delivered regardless of when the
	// handler goroutine reaches its subscription.
	for i := 0; i < 40; i++ {
		for _, ev := range published {
			broker.Publish(5, ev)
		}
		time.Sleep(2 * time.Millisecond)
	}

	cancel()
	<-done
	return w, w.Body.String()
}

func TestStreamRowEvent(t *testing.T) {
	w, body := streamEvents(t, "", []events.RowEvent{{
		Type: events.RowEventCreated,
		Row:  &models.Row{ID: 1, TableID: 5},
	}})

	if got := w.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
	for _, want := range []string{"data: ", `"type":"row.created"`, `"row":{"id":1`} {
		if !strings.Contains(body, want) {
			t.Errorf("stream body is missing %q: %s", want, body)
		}
	}
}

func TestStreamDeleteEventPayload(t *testing.T) {
	_, body := streamEvents(t, "", []events.RowEvent{{
		Type:            events.RowEventDeleted,
		ID:              9,
		CommandSourceID: "src",
		CommandID:       "cmd",
	}})

	for _, want := range []string{`"type":"row.deleted"`, `"id":9`, `"command_source_id":"src"`, `"command_id":"cmd"`} {
		if !strings.Contains(body, want) {
			t.Errorf("stream body is missing %q: %s", want, body)
		}
	}
}

func TestStreamSuppressesMatchingCommandEcho(t *testing.T) {
	_, body := streamEvents(t, "cmd-1", []events.RowEvent{{
		Type:      events.RowEventUpdated,
		ID:        3,
		CommandID: "cmd-1",
	}})

	if strings.Contains(body, "row.") {
		t.Errorf("matching command event was not suppressed: %s", body)
	}
}

func TestStreamDeliversOtherCommands(t *testing.T) {
	_, body := streamEvents(t, "cmd-1", []events.RowEvent{{
		Type:      events.RowEventUpdated,
		ID:        3,
		CommandID: "cmd-2",
	}})

	if !strings.Contains(body, `"command_id":"cmd-2"`) {
		t.Errorf("event from another command was not delivered: %s", body)
	}
}
