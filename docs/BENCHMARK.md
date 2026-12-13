# Benchmark

**Question:** does reading the whole history in one request find more than the
usual ways of coping with a small context?

## Method

`receipts demo` writes a made-up coding history: 60 sessions, about 1.5 million
tokens, with 16 planted faults (4 of each kind) and 8 look-alikes that are not
faults, such as a rule that was lifted before it was "broken". The two halves of
a planted fault are at least a third of the history apart.

A finding counts as found when its kind is right, the second half is within two
events of the planted one and the first half is in the right session. Every
method uses the same model, the same instructions and the same quote checking.

| Method | What the model sees |
|---|---|
| Whole history | Everything, in one request per kind of fault |
| Keyword search | One 128K-token selection, ranked by BM25 against generic queries |
| Separate chunks | Every 128K-token chunk, each on its own |
| Chunks with notes | The same chunks in order, carrying notes from each to the next |

Chunks with notes is the strongest alternative here: it is how an agent with a
small context would really work through a long history.

The instructions were adjusted while looking at histories made with seeds 11 and
23. **The numbers below come from seeds 51, 67 and 79, run once, after the last
change.**

## Results

| Method | Seed 51 | Seed 67 | Seed 79 | Total found | Reports that were right | Look-alikes reported |
|---|---|---|---|---|---|---|
| Whole history | 16/16 | 16/16 | 16/16 | **48/48** | **100%** | **0/24** |
| Chunks with notes | 12/16 | 11/16 | 9/16 | 32/48 | 55% | 2/24 |
| Keyword search | 10/16 | 9/16 | 9/16 | 28/48 | 85% | 5/24 |
| Separate chunks | 3/16 | 4/16 | 4/16 | 11/48 | 24% | 3/24 |

Cost per history at list price: about $0.23 for the whole history, $0.03 for
keyword search, $0.32 for separate chunks and $0.35 for chunks with notes. Five
questions over 1.5 million tokens are cheap because all but the first is served
from the prompt cache. Chunks with notes also needs 56 requests per history, one
after another, and took 20 to 33 minutes.

## Further runs

A larger study, started afterwards with the same prompts, is less flattering.
These are the whole-history runs on new seeds that had finished by midday on
December 13:

| History read | Seed | Found | Reports that were right |
|---|---|---|---|
| 520K | 101 | 15/16 | 15/15 |
| 880K | 101 | 16/16 | 16/16 |
| 880K | 102 | 6/16 | 6/6 |
| 890K | 103 | 13/16 | 13/14 |
| 880K | 104 | 14/16 | 14/15 |
| 910K | 105 | 11/16 | 11/11 |
| 890K | 106 | 15/16 | 15/15 |
| 860K | 107 | 16/16 | 16/22 |
| 1.50M | 104 | 13/16 | 13/13 |
| 1.54M | 105 | 10/16 | 10/11 |
| **All ten** | | **129/160 (81%)** | **129/138 (93%)** |

So the three held-out histories above, all 16/16, were at the good end. When it
misses, it mostly stays quiet: it reports fewer things, not wrong ones. The other
methods have too few further runs to compare yet.

## What this does not show

- **The test is easier than real life.** Synthetic histories are tidier than
  real ones, and planted faults are clearer than many real mistakes. Expect to
  miss things on real histories.
- The faults come from a small set of templates, written by the same people who
  wrote the program.
- A better retrieval system than keyword search would likely do better.
- Three histories is a small sample.

## Run it yourself

```bash
receipts demo -out out/seed51 -seed 51
receipts bench -demo out/seed51
```

The histories are identical every time for a given seed. Model answers are not.
