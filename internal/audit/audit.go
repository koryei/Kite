package audit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/savant"
)

// Model is anything that answers a request; the tests use a stand-in.
type Model interface {
	Complete(context.Context, savant.Request) (savant.Reply, error)
}

// Result is the outcome of an audit.
type Result struct {
	Findings []Finding    `json:"findings"`
	Rejected []Rejected   `json:"rejected"`
	Usage    savant.Usage `json:"usage"`
	Read     int          `json:"read_tokens"` // tokens the service counted for one reading
}

// Ask puts a question to the model with the case file in front of it. The case
// file always comes first, so later questions about it are served from cache at
// a tenth of the price.
func Ask(ctx context.Context, m Model, f *casefile.File, question string) (savant.Reply, error) {
	text := f.Text()
	return m.Complete(ctx, savant.Request{
		Messages: []savant.Message{
			{Role: "system", Content: system},
			{Role: "user", Content: "<case_file>\n" + text + "</case_file>"},
			{Role: "user", Content: question},
		},
		CacheKey: fmt.Sprintf("kite-%x", sha256.Sum256([]byte(text)))[:40],
	})
}

// Run audits one case file: find, check the quotes, then cross-examine.
func Run(ctx context.Context, m Model, f *casefile.File, crossExamine bool) (Result, error) {
	var result Result
	proposed, err := result.search(ctx, m, f)
	if err != nil {
		return result, err
	}
	result.Findings, result.Rejected = Check(f, proposed)
	if !crossExamine || len(result.Findings) == 0 {
		return result, nil
	}
	return result, result.crossExamine(ctx, m, f)
}

// atOnce is how many focused searches run together. The service limits how many
// tokens may be in flight.
const atOnce = 2

// search asks about each kind of fault in turn. The first request runs alone so
// that the case file is cached before the others arrive.
func (r *Result) search(ctx context.Context, m Model, f *casefile.File) ([]Finding, error) {
	found := make([][]Finding, len(Types))
	usage := make([]savant.Usage, len(Types))
	errs := make([]error, len(Types))
	one := func(i int) {
		var answer struct {
			Findings []Finding `json:"findings"`
		}
		kind := Types[i]
		errs[i] = askJSON(ctx, m, f, auditTask+fmt.Sprintf(focusTask, kind, focus[kind]), &answer, &usage[i])
		for _, x := range answer.Findings {
			if x.Type == kind {
				found[i] = append(found[i], x)
			}
		}
	}
	one(0)
	if errs[0] != nil {
		return nil, errs[0]
	}
	r.Read = usage[0].Prompt
	var wait sync.WaitGroup
	slots := make(chan struct{}, atOnce)
	for i := 1; i < len(Types); i++ {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			one(i)
		}()
	}
	wait.Wait()
	var all []Finding
	for i := range Types {
		r.Usage.Add(usage[i])
		all = append(all, found[i]...)
	}
	return all, errors.Join(errs...)
}

// askJSON asks, and asks once more if the answer cannot be read.
func askJSON(ctx context.Context, m Model, f *casefile.File, task string, into any, usage *savant.Usage) error {
	var err error
	for range 2 {
		reply, askErr := Ask(ctx, m, f, task)
		if askErr != nil {
			return askErr
		}
		usage.Add(reply.Usage)
		if err = parseObject(reply.Text, into); err == nil {
			return nil
		}
	}
	return fmt.Errorf("unreadable answer: %w", err)
}

// crossExamine drops the findings the model can argue away.
func (r *Result) crossExamine(ctx context.Context, m Model, f *casefile.File) error {
	keep, reasons, err := examine(ctx, m, f, r.Findings, &r.Usage)
	if err != nil {
		return err
	}
	r.Findings, r.Rejected = applyVerdicts(r.Findings, keep, reasons, r.Rejected)
	return nil
}

// examine puts one batch of findings to the model, with f as the case file in
// front of it, and reports for each finding in order whether it survived and
// the model's reason when it did not. Findings are numbered from one within the
// batch, because the model only ever sees this batch.
func examine(ctx context.Context, m Model, f *casefile.File, findings []Finding, usage *savant.Usage) ([]bool, []string, error) {
	listed := make([]map[string]any, len(findings))
	for i, x := range findings {
		listed[i] = map[string]any{"n": i + 1, "type": x.Type, "title": x.Title, "setup": x.Setup, "proof": x.Proof}
	}
	encoded, err := json.Marshal(listed)
	if err != nil {
		return nil, nil, err
	}
	var answer struct {
		Verdicts []struct {
			N      int    `json:"n"`
			Keep   bool   `json:"keep"`
			Reason string `json:"reason"`
		} `json:"verdicts"`
	}
	if err := askJSON(ctx, m, f, crossTask+string(encoded), &answer, usage); err != nil {
		return nil, nil, err
	}
	dropped := map[int]string{}
	for _, v := range answer.Verdicts {
		if !v.Keep {
			dropped[v.N-1] = v.Reason
		}
	}
	keep := make([]bool, len(findings))
	reasons := make([]string, len(findings))
	for i := range findings {
		reason, ok := dropped[i]
		keep[i] = !ok
		reasons[i] = reason
	}
	return keep, reasons, nil
}

// applyVerdicts keeps the findings the verdicts held and records the rest as
// rejected, leaving the order of the kept ones as it was.
func applyVerdicts(findings []Finding, keep []bool, reasons []string, rejected []Rejected) ([]Finding, []Rejected) {
	var kept []Finding
	for i, x := range findings {
		if keep[i] {
			kept = append(kept, x)
			continue
		}
		rejected = append(rejected, Rejected{Finding: x, Reason: "cross-examination: " + reasons[i]})
	}
	return kept, rejected
}

// CrossExamine argues against findings with f in front of the model, and
// reports the ones that survived, the ones it dropped with the reason, and what
// the arguing cost. The bench uses it to re-examine findings against a second
// excerpt that holds the excuses the first excerpt missed.
func CrossExamine(ctx context.Context, m Model, f *casefile.File, findings []Finding) ([]Finding, []Rejected, savant.Usage, error) {
	var usage savant.Usage
	keep, reasons, err := examine(ctx, m, f, findings, &usage)
	if err != nil {
		return nil, nil, usage, err
	}
	kept, rejected := applyVerdicts(findings, keep, reasons, nil)
	return kept, rejected, usage, nil
}
