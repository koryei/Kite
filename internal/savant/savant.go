// Package savant talks to SubQ's Savant model through its chat completions API.
package savant

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Message is one chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is one question for the model.
type Request struct {
	Messages []Message
	CacheKey string // requests sharing a long prefix should share this
}

// Usage counts the tokens a request was billed for.
type Usage struct {
	Prompt     int `json:"prompt_tokens"`
	Completion int `json:"completion_tokens"`
	Details    struct {
		Cached int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// Add accumulates another request's usage.
func (u *Usage) Add(o Usage) {
	u.Prompt += o.Prompt
	u.Completion += o.Completion
	u.Details.Cached += o.Details.Cached
}

// Cost is the list price in dollars.
func (u Usage) Cost() float64 {
	fresh := u.Prompt - u.Details.Cached
	return (float64(fresh)*0.10 + float64(u.Details.Cached)*0.01 + float64(u.Completion)*0.50) / 1e6
}

// Reply is the model's answer.
type Reply struct {
	Text  string
	Usage Usage
}

// Client calls the API with a single key.
type Client struct {
	BaseURL string
	Key     string
	Model   string
	Effort  string // "low", "high" or "max"
	Notify  func(string)
	HTTP    *http.Client
	Backoff time.Duration // first wait before a retry
	Stall   time.Duration // longest silence before a request is given up
	Gate    *Gate         // optional; shared by every client using one key
	// Observe, if set, is told when each request starts and ends.
	Observe func(Event)
}

// Event is a request starting or ending, for whoever is keeping count.
type Event struct {
	ID      string
	Status  string // "start", "ok" or "error"
	Usage   Usage
	Elapsed time.Duration
}

var requests atomic.Int64

// A busy service is normal when running at the limit, so try for several minutes
// and never wait more than a minute between tries.
const (
	attempts   = 12
	longestGap = time.Minute
)

// defaultStall is generous: a very large request can be quiet for minutes while
// the model reads it.
const defaultStall = 10 * time.Minute

// observed runs one attempt inside the gate and reports it.
func (c *Client) observed(ctx context.Context, req Request) (Reply, error, time.Time) {
	if c.Gate != nil {
		size := 0
		for _, m := range req.Messages {
			size += len(m.Content) / 4
		}
		defer c.Gate.enter(size)()
	}
	start := time.Now()
	id := fmt.Sprintf("%d-%d", start.UnixNano(), requests.Add(1))
	c.report(Event{ID: id, Status: "start"})
	reply, err := c.once(ctx, req)
	status := "ok"
	if err != nil {
		status = "error"
	}
	c.report(Event{ID: id, Status: status, Usage: reply.Usage, Elapsed: time.Since(start)})
	return reply, err, start
}

func (c *Client) report(e Event) {
	if c.Observe != nil {
		c.Observe(e)
	}
}

// retryable marks a failure worth trying again, and how long to wait first.
type retryable struct {
	err  error
	wait time.Duration
}

func (r retryable) Error() string { return r.err.Error() }

// Complete asks once, waiting and retrying when the service is busy.
func (c *Client) Complete(ctx context.Context, req Request) (Reply, error) {
	wait := c.Backoff
	if wait == 0 {
		wait = 5 * time.Second
	}
	for attempt := 1; ; attempt++ {
		reply, err, start := c.observed(ctx, req)
		if err == nil && c.Notify != nil {
			c.Notify(fmt.Sprintf("answered after %s (%d input tokens, %d cached)", time.Since(start).Round(time.Second), reply.Usage.Prompt, reply.Usage.Details.Cached))
		}
		var again retryable
		if err == nil || !errors.As(err, &again) || attempt == attempts {
			return reply, err
		}
		pause := max(min(wait, longestGap), again.wait)
		if c.Notify != nil {
			c.Notify(fmt.Sprintf("%v; retrying in %s", err, pause.Round(time.Second)))
		}
		select {
		case <-ctx.Done():
			return Reply{}, ctx.Err()
		case <-time.After(pause):
		}
		wait *= 2
	}
}

func (c *Client) once(ctx context.Context, req Request) (Reply, error) {
	payload := map[string]any{
		"model":          c.Model,
		"messages":       req.Messages,
		"stream":         true,
		"stream_options": map[string]bool{"include_usage": true},
	}
	if c.Effort != "" {
		payload["reasoning_effort"] = c.Effort
	}
	if req.CacheKey != "" {
		payload["prompt_cache_key"] = req.CacheKey
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Reply{}, err
	}
	// A dead connection can stay open for ever, so silence ends the request.
	stall := cmp.Or(c.Stall, defaultStall)
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(stall, cancel)
	defer timer.Stop()
	alive := func() { timer.Reset(stall) }
	// gaveUp turns our own cancellation into a failure worth retrying.
	gaveUp := func(err error) error {
		if requestCtx.Err() != nil && ctx.Err() == nil {
			return retryable{err: fmt.Errorf("savant: nothing received for %s", stall)}
		}
		return err
	}
	httpReq, err := http.NewRequestWithContext(requestCtx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.Key)
	httpReq.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return Reply{}, gaveUp(retryable{err: err})
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Reply{}, statusError(resp)
	}
	reply, err := readStream(resp.Body, alive)
	if err != nil {
		return Reply{}, gaveUp(err)
	}
	return reply, nil
}

// statusError describes a refusal, marking busy and server errors as retryable.
func statusError(resp *http.Response) error {
	detail, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
	err := fmt.Errorf("savant returned %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
		return err
	}
	seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
	return retryable{err: err, wait: time.Duration(seconds) * time.Second}
}

// readStream joins the streamed pieces. A stream that stops before its end
// marker is a failure, never a short answer.
func readStream(r io.Reader, alive func()) (Reply, error) {
	var reply Reply
	var text strings.Builder
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1<<16), 16<<20)
	for scanner.Scan() {
		alive()
		data, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			reply.Text = text.String()
			return reply, nil
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				Finish string `json:"finish_reason"`
			} `json:"choices"`
			Usage *Usage `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Error != nil {
			return Reply{}, retryable{err: errors.New("savant: " + chunk.Error.Message)}
		}
		if chunk.Usage != nil {
			reply.Usage = *chunk.Usage
		}
		for _, choice := range chunk.Choices {
			text.WriteString(choice.Delta.Content)
			if choice.Finish == "length" {
				return Reply{}, errors.New("savant: the answer was cut off at the output limit")
			}
		}
	}
	err := scanner.Err()
	if err == nil {
		err = errors.New("the stream ended early")
	}
	return Reply{}, retryable{err: fmt.Errorf("savant: %w", err)}
}
