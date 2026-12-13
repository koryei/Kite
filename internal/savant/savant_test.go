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
