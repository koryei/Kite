package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/koryei/receipts/internal/dashboard"
)

// serve runs the dashboard until interrupted.
func serve(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("dashboard", flag.ExitOnError)
	addr := f.String("addr", "127.0.0.1:28790", "address to listen on")
	study := f.String("study", "out/study", "folder of study results")
	until := f.String("deadline", "2026-12-14T02:59:00-05:00", "when the free window closes")
	goal := f.Int("goal", 0, "tokens to aim for, shown as a progress bar")
	credit := f.String("credit", "", "footer line naming who runs this")
	behind := f.String("behind", "", "address of another dashboard to serve on every other path")
	if err := f.Parse(args); err != nil {
		return err
	}
	deadline, err := time.Parse(time.RFC3339, *until)
	if err != nil {
		return err
	}
	options := dashboard.Options{Ledger: ledgerPath(), Study: *study, Deadline: deadline, Goal: *goal, Credit: *credit}
	if *behind != "" {
		if options.Behind, err = url.Parse(*behind); err != nil {
			return err
		}
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: dashboard.Handler(options), ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	fmt.Printf("Dashboard: http://%s\n", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
