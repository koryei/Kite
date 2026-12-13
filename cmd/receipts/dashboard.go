package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/koryei/receipts/internal/dashboard"
)

// serve runs the dashboard until interrupted.
func serve(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("dashboard", flag.ExitOnError)
	addr := f.String("addr", "127.0.0.1:28790", "address to listen on")
	study := f.String("study", "out/study", "folder of study results")
	until := f.String("deadline", "2026-12-14T02:59:00-05:00", "when the free window closes")
	if err := f.Parse(args); err != nil {
		return err
	}
	deadline, err := time.Parse(time.RFC3339, *until)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: dashboard.Handler(ledgerPath(), *study, deadline), ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	fmt.Printf("Dashboard: http://%s\n", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
