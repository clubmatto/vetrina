---
title: "Building Geppetto, a model server in six parts"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-22
topics:
  - ai
  - scaling-ai
  - inference
---

## Twitter

### 1

A model is a file. A file cannot answer HTTP. So we called llama.cpp from Go and built the rest ourselves: Geppetto, a model server that turns a git diff into a commit message.

### 2

The loop is ours: apply the chat template, tokenize, prefill, sample greedily, stop at end. On Qwen3-0.6B it takes 277 prompt tokens and returns 14.

### 3

A warm call took 124ms. Streaming put the first piece on screen at 60ms. A caller who hung up after five tokens stopped the loop at five rather than fourteen.

### 4

One llama.Context is not safe for concurrent requests. A one-slot queue serialized sixteen of them: median 1.15s, slowest 2.2s. A one-second wait answered 8 and returned 429 to 8.

### 5

The ledger counts tokens and time. After that burst: 8 commits, 2,216 prompt tokens, 112 completion tokens, 576ms average to first token.

### 6

A production server has auth, quotas, retries and fairness. Geppetto has none of that. It has the shape: a loop, stream, cancellation, admission and numbers.

Read the build: https://matto.club/writing/scaling-ai/building-geppetto/

## LinkedIn

A model is a file. A file cannot answer HTTP. So we called llama.cpp from Go and built the rest ourselves: Geppetto, a model server that turns a git diff into a commit message.

We used yzma to call llama.cpp in-process, so there is no llama-server and no second process. Our code owns the loop: render the GGUF's chat template with Qwen3's thinking off, tokenize the diff, prefill, sample greedily, stop at end. Around it we build a stream, a cancellation path, one context's single slot, a one-second admission gate, and a ledger for tokens and time.

On Qwen3-0.6B a warm call took 124ms; the first streamed piece arrived at 60ms. A client that left after five tokens stopped the loop at five instead of fourteen. A 16-request burst answered all sixteen in a median 1.15s (slowest 2.2s). With a one-second wait, eight answered and eight got a 429. The ledger then showed 2,216 prompt tokens, 112 completion tokens, and 576ms average to first token.

The server is not a production system. It is the shape of one.

Read how it works: https://matto.club/writing/scaling-ai/building-geppetto/
