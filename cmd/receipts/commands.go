package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/koryei/receipts/internal/audit"
	"github.com/koryei/receipts/internal/bench"
	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/history"
	"github.com/koryei/receipts/internal/report"
	"github.com/koryei/receipts/internal/synth"
)

func scan(_ context.Context, args []string) error {
	o := newOptions("scan")
	show := o.flags.String("show", "", "write exactly what would be sent to this file")
	paths, err := o.parse(args)
	if err != nil {
		return err
	}
	f, err := o.load(paths)
	if err != nil {
		return err
	}
	describe(f)
	fmt.Printf("Sending it would cost about $%.2f at list price.\n", float64(f.Tokens)*0.10/1e6)
	if *show != "" {
		return os.WriteFile(*show, []byte(f.Text()), 0o600)
	}
	return nil
}

func runAudit(ctx context.Context, args []string) error {
	o := newOptions("audit")
	out := o.flags.String("out", "out", "folder for the report")
	skip := o.flags.Bool("no-cross-examine", false, "skip the second pass that argues against each finding")
	apply := o.flags.String("apply", "", "add the rules to this instructions file, such as CLAUDE.md")
	paths, err := o.parse(args)
	if err != nil {
		return err
	}
	f, err := o.load(paths)
	if err != nil {
		return err
	}
	client, err := o.client()
	if err != nil {
		return err
	}
	describe(f)
	start := time.Now()
	result, err := audit.Run(ctx, client, f, !*skip)
	if err != nil {
		return err
	}
	if err := save(*out, f, result); err != nil {
		return err
	}
	fmt.Printf("%d findings, %d thrown out, $%.3f, %s\n", len(result.Findings), len(result.Rejected), result.Usage.Cost(), time.Since(start).Round(time.Second))
	for _, x := range result.Findings {
		fmt.Printf("  %-14s %s -> %s  %s\n", x.Type, x.Setup.ID, x.Proof.ID, x.Title)
	}
	fmt.Println("Report:", filepath.Join(*out, "report.html"))
	if *apply == "" || len(result.Findings) == 0 {
		return nil
	}
	return applyRules(*apply, report.Rules(result.Findings))
}

// applyRules writes the rules into an instructions file and shows them, because
// whatever goes in there will steer the agent from now on.
func applyRules(path, rules string) error {
	current, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(path, []byte(report.Apply(string(current), rules)), 0o644); err != nil {
		return err
	}
	fmt.Printf("\nAdded to %s. Read these before your agent does:\n\n%s", path, rules)
	return nil
}

// save writes the report page, the raw findings and the rules.
func save(dir string, f *casefile.File, result audit.Result) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := create(filepath.Join(dir, "report.html"), func(w io.Writer) error { return report.HTML(w, f, result) }); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "findings.json"), result); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "RULES.md"), []byte(report.Rules(result.Findings)), 0o600)
}

func create(path string, fill func(io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(fill(file), file.Close())
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func ask(ctx context.Context, args []string) error {
	o := newOptions("ask")
	rest, err := o.parse(args)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return errors.New(`usage: receipts ask [PATH...] "question"`)
	}
	f, err := o.load(rest[:len(rest)-1])
	if err != nil {
		return err
	}
	client, err := o.client()
	if err != nil {
		return err
	}
	describe(f)
	reply, err := audit.Ask(ctx, client, f, rest[len(rest)-1]+"\n\nAnswer from the case file only, and cite event ids.")
	if err != nil {
		return err
	}
	fmt.Println(strings.TrimSpace(reply.Text))
	fmt.Fprintf(os.Stderr, "$%.3f (%d of %d input tokens from cache)\n", reply.Usage.Cost(), reply.Usage.Details.Cached, reply.Usage.Prompt)
	return nil
}

func demo(_ context.Context, args []string) error {
	o := newOptions("demo")
	out := o.flags.String("out", "out/demo", "folder to write")
	sessions := o.flags.Int("sessions", 60, "number of sessions")
	tokens := o.flags.Int("tokens", 1_500_000, "rough size of the history; at least about 500000")
	perType := o.flags.Int("faults", 4, "faults of each of the four kinds")
	decoys := o.flags.Int("decoys", 2, "look-alikes of each kind that are not faults")
	seed := o.flags.Uint64("seed", 1, "random seed")
	if _, err := o.parse(args); err != nil {
		return err
	}
	sessions_, truth, err := synth.Generate(synth.Options{Sessions: *sessions, Tokens: *tokens, PerType: *perType, Decoys: *decoys, Seed: *seed})
	if err != nil {
		return err
	}
	dir := filepath.Join(*out, "history")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, s := range sessions_ {
		path := filepath.Join(dir, fmt.Sprintf("session-%03d.jsonl", s.Number))
		if err := create(path, func(w io.Writer) error { return history.Write(w, s) }); err != nil {
			return err
		}
	}
	fmt.Printf("Wrote %d sessions to %s with %d planted faults and %d decoys.\n", len(sessions_), dir, len(truth.Faults), len(truth.Decoys))
	return writeJSON(filepath.Join(*out, "truth.json"), truth)
}

func runBench(ctx context.Context, args []string) error {
	o := newOptions("bench")
	dir := o.flags.String("demo", "out/demo", "folder written by receipts demo")
	window := o.flags.Int("window", 128_000, "context of the short model being imitated")
	only := o.flags.String("strategies", strings.Join(bench.Strategies, ","), "which to run")
	if _, err := o.parse(args); err != nil {
		return err
	}
	var truth synth.Truth
	data, err := os.ReadFile(filepath.Join(*dir, "truth.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &truth); err != nil {
		return err
	}
	f, err := o.load([]string{filepath.Join(*dir, "history")})
	if err != nil {
		return err
	}
	client, err := o.client()
	if err != nil {
		return err
	}
	describe(f)
	client.Notify = func(s string) { fmt.Fprintln(os.Stderr, time.Now().Format("15:04:05"), s) }
	table := "| Strategy | Requests | History seen | Found | Recall | Precision | Decoys reported | Cost |\n|---|---|---|---|---|---|---|---|\n"
	for _, name := range strings.Split(*only, ",") {
		row, err := bench.Compare(ctx, client, f, truth, name, *window)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		s := row.Score
		line := fmt.Sprintf("| %s | %d | %s | %d/%d | %.0f%% | %.0f%% | %d/%d | $%.2f |\n", row.Strategy, row.Requests, report.Count(row.Seen), s.Found, s.Planted, 100*s.Recall(), 100*s.Precision(), s.Decoys, len(truth.Decoys), row.Cost)
		table += line
		fmt.Print(line, fmt.Sprintf("    by type: %v, %s\n", s.ByType, row.Took.Round(time.Second)))
		if err := save(filepath.Join(*dir, "result-"+name), f, row.Result); err != nil {
			return err
		}
	}
	fmt.Print("\n" + table)
	return os.WriteFile(filepath.Join(*dir, "bench-"+strings.ReplaceAll(*only, ",", "-")+".md"), []byte(table), 0o600)
}
