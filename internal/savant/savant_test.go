package savant

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCompleteRetriesAndReadsTheStream(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch calls {
		case 1:
			w.WriteHeader(http.StatusTooManyRequests)
		case 2: // cut off before the end marker
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"half\"}}]}\n\n")
		default:
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n")
			io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":1000000,\"completion_tokens\":0}}\n\ndata: [DONE]\n\n")
		}
	}))
	defer server.Close()
	c := &Client{BaseURL: server.URL, Key: "test", Model: "m", Backoff: time.Millisecond}
	reply, err := c.Complete(context.Background(), Request{})
	if err != nil || reply.Text != "hello" || calls != 3 {
		t.Fatalf("reply %q, calls %d, err %v", reply.Text, calls, err)
	}
	if reply.Usage.Cost() != 0.10 {
		t.Errorf("cost = %v", reply.Usage.Cost())
	}
}

func TestCompleteGivesUpOnASilentConnection(t *testing.T) {
	calls := 0
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.(http.Flusher).Flush()
			<-release // say nothing
			return
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	defer close(release)
	c := &Client{BaseURL: server.URL, Key: "test", Model: "m", Backoff: time.Millisecond, Stall: 100 * time.Millisecond}
	if _, err := c.Complete(context.Background(), Request{}); err != nil || calls != 2 {
		t.Fatalf("calls %d, err %v", calls, err)
	}
}

func TestGateHoldsBackWhatWouldNotFit(t *testing.T) {
	g := NewGate(2, 100)
	first := g.enter(80)
	entered := make(chan struct{})
	go func() {
		defer g.enter(50)()
		close(entered)
	}()
	select {
	case <-entered:
		t.Fatal("80 + 50 tokens must not run together")
	case <-time.After(50 * time.Millisecond):
	}
	first()
	<-entered
}
