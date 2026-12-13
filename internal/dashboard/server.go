package dashboard

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

//go:embed page.html
var page []byte

// Options says what to show and where to find it.
type Options struct {
	Ledger   string
	Study    string
	Deadline time.Time
	Goal     int
	Credit   string
	// Behind, if set, answers every other path: an earlier dashboard that
	// already owns this address. Its front page moves to /orchid.
	Behind *url.URL
}

// Handler serves the page and the figures behind it.
func Handler(o Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /data.json", func(w http.ResponseWriter, _ *http.Request) {
		snapshot, err := Collect(o.Ledger, o.Study, time.Now(), o.Deadline)
		if err != nil {
			// The reason may name local files, so it stays on this machine.
			http.Error(w, "cannot read the figures", http.StatusInternalServerError)
			return
		}
		snapshot.Goal, snapshot.Credit, snapshot.Older = o.Goal, o.Credit, o.Behind != nil
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(snapshot)
	})
	if o.Behind != nil {
		behind := httputil.NewSingleHostReverseProxy(o.Behind)
		behind.FlushInterval = -1 // pass live streams through as they arrive
		mux.HandleFunc("GET /orchid", func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = "/"
			behind.ServeHTTP(w, r)
		})
		mux.Handle("/", behind)
	}
	return mux
}
