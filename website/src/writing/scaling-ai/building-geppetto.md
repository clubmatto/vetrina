---
title: "Building Geppetto, a model server in six parts"
description: "A model is a file, and a file cannot answer HTTP. We call llama.cpp from Go and build the server around it: the loop, the stream, the hangup, one slot, a gate, and a ledger."
date: 2026-12-22
draft: true
tags:
  - ai
  - inference
series: scaling-ai
---

In the first post of [Scaling AI](/writing/scaling-ai/) we ended with a file and
a question. Qwen3-0.6B was 604 MiB of weights, a tokenizer and a config. What
program do you point at it?

One practical answer is [llama.cpp](https://github.com/ggml-org/llama.cpp). It
loads the weights and runs the model. The project also ships `llama-server`,
which puts an HTTP API in front of all that. You start it, send a message, and
get an answer.

Practical answers aren't always the best way to learn. The question this post
starts from is the next one: how do you serve a model over HTTP? We want to
know what a model server is made of, so we'll build this one ourselves. We call
it **Geppetto**, the woodcarver from [Building
Pinocchio](/writing/how-coding-agents-work/building-pinocchio/). The model is
the wood. Geppetto carves answers out of it for us.

To have something real to build around, Geppetto gets one small job: turn a
git diff into a commit message. People write commit messages all day, and a
diff is ordinary text in and a short line of text out. It is useful enough to
keep, and small enough that every part below sees the same 277-token prompt
and the same 14-token answer. That is the constant the six parts are measured
against: when a number changes, the only thing that changed is our code.

Geppetto listens on `127.0.0.1:8081`. `POST /v1/commit` takes a JSON body with
one field, `diff`, and answers with a JSON object containing `message`. A body
without a diff is a 400, and so is a diff that does not fit the context. If the
model can't produce an answer, it is a 502. That is the contract for the first
part; later parts change the shape of the response, never the request. A call
may look like this:

```text
$ curl -s localhost:8081/v1/commit -H 'content-type: application/json' \
    --data-binary @commit.json
{"message":"footnotes: Add footnote plugin to handle footnotes in markdown."}
```

We'll build six parts. The first three make a single answer work: the loop, the
stream, the hangup. The last three make it a service: one at a time, the gate,
and the ledger.

## The loop

We reach llama.cpp through [yzma](https://github.com/hybridgroup/yzma), a Go
binding that calls its C API. It uses purego, so there is no CGo and no second
process. The program loads llama.cpp's shared libraries, the model and a
context. The context is the workspace where a prompt is evaluated and its tokens
are appended. Here's how it looks:

{% codefile "writing/geppetto/loop/main.go" "engine" %}

`YZMA_LIB` points at the llama.cpp libraries and `GEPPETTO_MODEL` at the GGUF.
`ModelLoadFromFile` opens the file, `InitFromModel` creates the context with an
8,192-token window, and `ModelGetVocab` and `ModelChatTemplate` return the
vocabulary and the chat template that came in the GGUF. We ask for all layers on
the GPU.

The context is state. The KV cache from the previous prompt lives in it, so we
call `MemoryClear` before every request. Skip the clear and the last prompt's
tokens are still in the workspace.

A request has one field, `diff`. The model does not see JSON. It sees a system
message and a user message, and the template from the GGUF turns those into the
text the model was trained to read:

{% codefile "writing/geppetto/loop/main.go" "template" %}

`template.ApplyWithOptions` is yzma's Jinja renderer. We set `EnableThinking` to
false because Qwen3 opens a reasoning block by default. We tried it the other
way first: all 64 tokens went into the `<think>` block and the reply never
became a commit message. The switch inserts an empty `<think>` block before the
assistant's turn. A commit message is not a reasoning task.[^template]

Now the loop. `llama.Tokenize` turns the prompt into 277 token ids. We clear the
context, hand the whole prompt to `llama.Decode`, and ask the sampler for one
token. If it is the end-of-sequence token, we stop. If it is not, we turn it
into bytes with `TokenToPiece`, emit them, feed the token back with `Decode`,
and go again. Sampling is greedy, which is what temperature 0 would ask for. We
stop after 64 tokens if the model has not said end.

{% codefile "writing/geppetto/loop/main.go" "loop" %}

This is the pipeline from [the first
post](/writing/scaling-ai/#one-token-at-a-time), now as code: `Tokenize` is the
tokenizer at work, the first `Decode` is the prefill pass, and every one-token
`Decode` after that is a decode pass.

![Prefill sends the whole prompt through in one pass. Decode sends one token at a time, and loops back for each new token.](/assets/writing/scaling-ai-phases.png)

The caller never sees half a UTF-8 rune. A token can end in the middle of one,
so the loop holds the incomplete tail until the next token finishes it.
That is what `completePrefix` does. The only other branch is the stop token: it
is sampled, it is counted, and it produces no text.

The message is 13 token pieces: `foot`, `notes`, `:`, ` Add`, ` footnote`,
` plugin`, ` to`, ` handle`, ` foot`, `notes`, ` in`, ` markdown`, `.`. The
loop counts one more, the end token it samples before stopping, so the prompt
is 277 tokens and the answer is 14. That message is the one in the curl
response above.

The handler turns the loop into that contract. It decodes the body, calls the
loop, glues the pieces together and writes one JSON object:

{% codefile "writing/geppetto/loop/main.go" "handler" %}

One request, one answer. After a warm-up, a call takes 124 ms on this laptop,
measured as the median of three. The caller gets nothing until all 14 tokens
have been sampled.

## The stream

The loop has every token the moment it samples it. In the first part we hide
that inside `emit` until the whole answer is ready. The caller waits 124 ms and
then receives all 13 pieces of text at once. Waiting for a whole answer is fine
when it is short. For a longer one, the caller wants to see it as it's written.
Streaming is how we give it to them.

The loop is the same. `emit`, which used to append to a `strings.Builder`, now
writes a small JSON event and flushes it. The diff is all in the handler:

{% diff "writing/geppetto/loop/main.go" "writing/geppetto/stream/main.go" %}

Nothing inside `generate` changes. Three things make the new handler work:

1. The response is `text/event-stream`. Each event is a `data: {"text":"foot"}`
   line followed by a blank line.
2. `http.Flusher` is called after every event. Flushing is the part that turns
   buffered bytes into a response the caller can read now.
3. `X-Accel-Buffering: no` tells a reverse proxy not to wait for the whole
   answer either.

The first piece reaches the caller at 60 ms. The last arrives at 133 ms, about
where the blocking call ended. We send 13 text events and then `data: [DONE]`.
The 14th sampled token is the end token, so it has no text to send.

Streaming buys 64 ms on the first token. It costs a few milliseconds at the
end. On a larger model the wait before the first token is longer, and so is the
gap between holding a completed answer and letting the caller read it.

Here is the same request against both builds. Times are milliseconds since the
request was sent. The clip is one run; the numbers above are medians.

<div class="ds-terminal__body ds-terminal__gif">
  <video autoplay loop muted playsinline class="theme-light" aria-label="Blocking and streaming Geppetto requests, with the time each piece of the answer arrives">
    <source src="/assets/vhs/geppetto/timing-light.mp4" type="video/mp4">
  </video>
  <video autoplay loop muted playsinline class="theme-dark" aria-label="Blocking and streaming Geppetto requests, with the time each piece of the answer arrives">
    <source src="/assets/vhs/geppetto/timing-dark.mp4" type="video/mp4">
  </video>
</div>

## The hangup

A stream also gives the caller a way out. Say a client reads five events and
closes the connection. The stream version never looks at the request context.
Our loop happily samples the other nine tokens and calls `emit` into a socket
nobody is reading. We counted it: with the client gone after five events, the
loop still sampled all 14 tokens.

Go cancels `r.Context()` when the client disconnects. We pass that context into
`generate` and check it once per token. We also start checking the error from
writing an event: a broken pipe is the first hint that the caller left.

{% diff "writing/geppetto/stream/main.go" "writing/geppetto/cancel/main.go" %}

After the change, the same client (five events, then close) left a log line
saying `client left: prompt=277 sampled=5`. The loop checked the context before
sampling token six. In four runs it sampled exactly five.

The check runs between steps, not inside one. A `Decode` already in progress has
to finish before the loop notices the context is canceled. On this model that
takes a few milliseconds. On a slower model the stop waits for the current
token, and a cancel during the prompt's prefill waits for the prefill too: the
check runs in Go, so it cannot interrupt a `Decode` already inside llama.cpp.

Five tokens were already on the wire. The loop stopped before a sixth: the
whole loop is in the same process, and the check is right before the next
`SamplerSample`.

## One at a time

So far we have only handled one request at a time. `net/http` does not work
that way: it starts a goroutine for every request. Two handlers can then call
`Decode` on the same `llama.Context`. That context is not safe for concurrent
use. The two requests would write the same KV cache, clear each other's state
and read each other's counters. llama.cpp does not put a lock in front of that
for us.

We have to enforce one caller at a time. Rejecting the second request would be
wrong: nothing is wrong with it, it just arrived while the context was busy.
It should wait. A buffered channel with room for one is the slot. A request
enters by sending to it, and the handler defers the receive that lets the next
one in. The `select` also takes the request context, so a caller who leaves
while waiting can get out without ever taking the slot.

{% diff "writing/geppetto/cancel/main.go" "writing/geppetto/queue/main.go" %}

We then send sixteen copies of the same diff at once. All sixteen get an
answer. The median request takes 1.15 seconds and the slowest 2.2 seconds. We
did not shed any work; the slot turned a burst into a line. With one context,
that line is the server.

There is a second thing here. A caller at the back of the line hears nothing.
They do not learn that the server is busy until their turn finally arrives. The
slot fixed the context; it did nothing about the wait.

## The gate

Without a limit, the queue is a promise to wait. The slowest of our sixteen
callers waits 2.2 seconds before hearing anything. We would rather tell them
the server is busy while they can still retry. So we put an edge on the queue:
a request waits at most one second for the slot. If the timer wins, the server
writes `429 Too Many Requests` with `Retry-After: 1` and leaves the line.

{% diff "writing/geppetto/queue/main.go" "writing/geppetto/gate/main.go" %}

In a burst of sixteen, eight got a message and eight got a 429. In three runs
the split was the same every time. The refusals arrived at 1.0 seconds, the
edge we set. The slowest success took 1.1 seconds.

We picked one second. You can pick another number. What matters is that the
queue now has an edge: a caller finds out the server is busy while they are
still willing to retry, instead of discovering it after a long silence.

## The ledger

We have been quoting numbers from outside the program: a stopwatch in the
terminal, the number of SSE events. The loop already knows both token counts.
`len(tokens)` is the prompt; the counter in the sample loop is the completion.
Now we give every finished request a receipt and keep a running total.

{% codefile "writing/geppetto/ledger/main.go" "ledger" %}

Timing starts when the handler starts. The clock to the first token stops after
the first event has been flushed. The total stops before the receipt is
written. The last event before `[DONE]` now carries a small JSON object:

```text
data: {"prompt_tokens":277,"completion_tokens":14,"ttft_ms":98,"total_ms":169}
```

The log gets one line per finished request, and `GET /stats` returns the
running totals and averages. After the same sixteen-request burst, where eight
got through, it said:

```json
{
  "commits": 8,
  "prompt_tokens": 2216,
  "completion_tokens": 112,
  "avg_ttft_ms": 576,
  "avg_total_ms": 650
}
```

Eight commits are eight times 277 prompt tokens and eight times 14 completion
tokens. The average time to the first token is 576 ms because the clock starts
before the gate, so it includes waiting for a slot. The 650 ms average is the
whole request up to the receipt.

One thing the ledger does not count is the eight requests the gate rejected. A
real deployment would. It is the first thing we would add to this part.

## Six parts, one table

| Part | Change            | Measurement                                          |
| ---- | ----------------- | ---------------------------------------------------- |
| 1    | the loop          | 277 prompt tokens, 14 out, 124 ms                    |
| 2    | SSE streaming     | first piece at 60 ms, last at 133 ms                 |
| 3    | request context   | 5 tokens sampled instead of 14 when the call is cut  |
| 4    | one slot          | 16 of 16 answered, median 1.15 s, slowest 2.2 s      |
| 5    | a one-second wait | 8 of 16 answered, 8 got a 429; slowest success 1.1 s |
| 6    | usage and timings | 8 commits: 2,216 prompt, 112 out, 576 ms to first    |

Every number is from one laptop: an M1 Max with 64 GB of memory, running
Qwen3-0.6B Q8_0 with an 8,192-token context and one context. The context was
cleared before every request. Single-request timings are medians of three after
a warm-up request. The burst numbers are single runs. The queue and gate bursts
gave the same result three times in a row.[^setup]

## Geppetto ain't real

A production model server has authentication, per-customer quotas, retries,
fairness between users, structured errors, a model registry and logs that do
not contain customer data. Geppetto has none of that. It has one endpoint, one
model, one context, one slot and a ledger.

What it does have is the shape. Someone has to own the contract, the stream,
the cancellation, the admission decision and the numbers. None of those
decisions is in the weights. They are the difference between a model and an
API, and now the loop between them is ours too.

We made one context because we wanted one number at a time, not because the
model demands it. Before we can change that, we have to understand the machine
underneath: what a GPU is, why a laptop can run this at all, and what the
machine is doing during those 124 milliseconds.

## Next

The next post is about the shape of the machine. After that we'll look at what
the single slot is doing, and why making it busy with more than one request is
its own problem.

## Notes

[^template]:
    Qwen3's [model card](https://huggingface.co/Qwen/Qwen3-0.6B) documents the
    thinking mode and the `enable_thinking` switch. The template we actually
    apply is the one stored in the GGUF. yzma's
    `llama.ChatApplyTemplate` is a heuristic helper that recognizes built-in
    formats, not a Jinja renderer; `yzma/pkg/template` is the path that renders
    the template from the GGUF.

[^setup]:
    Measured on an M1 Max with 64 GB of memory, yzma 1.33.0 and llama.cpp
    b12359, with Qwen3-0.6B Q8_0, an 8,192-token context and all layers on the
    GPU. The context was cleared before each request; no prompt was reused from
    cache. One warm-up request was discarded. A client-visible millisecond
    count includes HTTP and JSON.
