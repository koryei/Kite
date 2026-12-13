# Benchmark

**Question:** does reading the whole history in one request find more than the
usual ways of coping with a small context?

## Method

`kite demo` writes a made-up coding history: 60 sessions, about 1.5 million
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
23. Neither table below uses those.

## Results

The study plants the same faults in histories of 0.8 to 2.8 million tokens. All
four methods have run on the same 11 of them (seeds 301 to 303), which is the
fair comparison. These are the figures at 6 PM EST on December 13:

| Method | Faults found | Reports that were right |
|---|---|---|
| Whole history | **164/176 (93%)** | **164/169 (97%)** |
| Chunks with notes | 131/176 (74%) | 131/218 (60%) |
| Keyword search | 91/176 (52%) | 91/117 (78%) |
| Separate chunks | 40/176 (23%) | 40/159 (25%) |

Reading everything has run far more often: **92 runs on 34 histories, finding
1358 of 1472 faults (92%), with 98% of reports right.** The middle run found 15
of 16, 36 runs found all 16, and the worst found 6. When it misses, it mostly
stays quiet: it reports fewer things, not wrong ones.

## The first held-out test

Seeds 51, 67 and 79, about 1.5 million tokens each, run once after the last
change to the instructions:

| Method | Seed 51 | Seed 67 | Seed 79 | Total found | Reports that were right | Look-alikes reported |
|---|---|---|---|---|---|---|
| Whole history | 16/16 | 16/16 | 16/16 | 48/48 | 100% | 0/24 |
| Chunks with notes | 12/16 | 11/16 | 9/16 | 32/48 | 55% | 2/24 |
| Keyword search | 10/16 | 9/16 | 9/16 | 28/48 | 85% | 5/24 |
| Separate chunks | 3/16 | 4/16 | 4/16 | 11/48 | 24% | 3/24 |

The perfect score there was luck as much as skill. Ten runs that followed found
only 81%, partly because of a bug: the quote check threw out true findings whose
line number was one or two off. That is fixed, and every number in the first
section was measured afterwards, on new histories.

Cost per 1.5M-token history at list price: about $0.23 for the whole history,
$0.03 for keyword search, $0.32 for separate chunks and $0.35 for chunks with
notes. Five questions over the same history are cheap because all but the first
is served from the prompt cache. Chunks with notes also needs 56 requests, one
after another, and took 20 to 33 minutes.

## What this does not show

- **The test is easier than real life.** Synthetic histories are tidier than
  real ones, and planted faults are clearer than many real mistakes. Expect to
  miss things on real histories.
- The faults come from a small set of templates, written by the same people who
  wrote the program.
- A better retrieval system than keyword search would likely do better.
- The other methods have run on far fewer histories than reading everything.

## Run it yourself

```bash
kite demo -out out/seed51 -seed 51
kite bench -demo out/seed51
```

The histories are identical every time for a given seed. Model answers are not.
