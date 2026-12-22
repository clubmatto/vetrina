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
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/building-geppetto-a-model-server-in-six-parts.png
---

## Twitter

### 1

A model is a file. A file cannot answer HTTP. So we called llama.cpp as a library from Go and built the server around it: Geppetto, a model server that turns a git diff into a commit message.

### 2

The loop is ours. The model computation is llama.cpp's. We apply the chat template, tokenize, call Decode for a forward pass that leaves a logit per vocabulary token, sample greedily, stop at end. Qwen3-0.6B: 277 prompt tokens, 14 out.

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

A model is a file. A file cannot answer HTTP. So we called llama.cpp as a library from Go and built the server around it: Geppetto, a model server that turns a git diff into a commit message.

We used yzma to call llama.cpp in-process. No llama-server, no second process. llama.cpp runs the model: a forward pass applies the weights to the context and leaves a logit for every vocabulary token; a sampler picks one. Our code owns the loop around that: render the GGUF's chat template with Qwen3's thinking off, tokenize the diff, prefill, sample greedily, stop at end. Then come the stream, cancellation, one context's single slot, a one-second admission gate, and the ledger.

On Qwen3-0.6B a warm call took 124ms; the first streamed piece arrived at 60ms. A client that left after five tokens stopped the loop at five instead of fourteen. A 16-request burst answered all sixteen (median 1.15s, slowest 2.2s). With a one-second wait, eight answered and eight got a 429. The ledger showed 2,216 prompt tokens, 112 completion tokens, and 576ms average to first token.

The server is not a production system. It is the shape of one.

Read how it works: https://matto.club/writing/scaling-ai/building-geppetto/
