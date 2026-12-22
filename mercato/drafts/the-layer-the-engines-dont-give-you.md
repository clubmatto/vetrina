---
title: "The layer the engines don't give you"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-23
topics:
  - ai
  - scaling-ai
  - inference
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/the-layer-the-engines-dont-give-you.png
---

## Twitter

### 1

llama.cpp gives you a model, a context and a sampler. It also ships llama-server. We built our own server around the library: Geppetto's loop, stream, hangup, one slot, gate, and ledger.

### 2

llama.cpp runs the model; a forward pass leaves a logit for every vocabulary token. We called the library from Go through yzma, not llama-server, and wrote the loop around it: template, tokenize, prefill, greedy sample, stop at end.

### 3

A warm call took 124ms; the first streamed piece arrived at 60ms. A caller who hangs up after five tokens stops the loop at five instead of fourteen.

### 4

One llama.Context is not safe for concurrent requests. A one-slot queue answered all 16 (median 1.15s, slowest 2.2s). A one-second wait answered 8, returned 429 to 8, and priced the burst at 2,216 prompt and 112 output tokens.

### 5

Not the weights. The shape around them. Read the build: https://matto.club/writing/scaling-ai/building-geppetto/

## LinkedIn

llama.cpp gives you the model computation and ships llama-server. We built the layer around the library: Geppetto's loop, the stream, the hangup, one slot, the gate, and the ledger.

We reach llama.cpp in process through yzma, a Go binding around its C API. llama.cpp runs the model: a forward pass applies the weights to the context and leaves a logit for every vocabulary token; a sampler picks one. Our code owns the loop around that: render the GGUF's chat template with Qwen3's thinking off, call the tokenizer, prefill, sample greedily, stop at end. Then came streaming, cancellation, one slot for the shared context, a bounded wait, and a ledger.

On Qwen3-0.6B, a warm call took 124ms and the first streamed piece arrived at 60ms. A client that hung up after five tokens stopped the loop at five instead of fourteen. Sixteen concurrent requests took a median 1.15s with a one-slot queue. A one-second wait answered eight and returned 429 to eight. The ledger recorded 2,216 prompt tokens, 112 completion tokens, and 576ms average to first token across those eight.

The engine stayed the same. The server around it is ours.

Read the build: https://matto.club/writing/scaling-ai/building-geppetto/
