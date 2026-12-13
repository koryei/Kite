package savant

import "sync"

// Gate keeps requests inside the service's limits on how many may run at once
// and how many input tokens may be in flight. Every client that shares a key
// should share a gate.
type Gate struct {
	MaxRequests int
	MaxTokens   int

	mu       sync.Mutex
	freed    *sync.Cond
	requests int
	tokens   int
}

// NewGate returns a gate with the given limits.
func NewGate(requests, tokens int) *Gate {
	g := &Gate{MaxRequests: requests, MaxTokens: tokens}
	g.freed = sync.NewCond(&g.mu)
	return g
}

// enter waits for room, and returns the function that gives it back. A request
// larger than the whole allowance is let through on its own.
func (g *Gate) enter(tokens int) func() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for g.requests > 0 && (g.requests >= g.MaxRequests || g.tokens+tokens > g.MaxTokens) {
		g.freed.Wait()
	}
	g.requests++
	g.tokens += tokens
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.requests--
		g.tokens -= tokens
		g.freed.Broadcast()
	}
}
