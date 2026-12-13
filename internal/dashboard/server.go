package dashboard

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"time"
)

//go:embed page.html
var page []byte

// Handler serves the page and the figures behind it.
func Handler(ledgerFile, studyDir string, deadline time.Time) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /data.json", func(w http.ResponseWriter, _ *http.Request) {
		snapshot, err := Collect(ledgerFile, studyDir, time.Now(), deadline)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snapshot)
	})
	return mux
}
