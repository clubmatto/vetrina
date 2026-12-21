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
---

## Twitter

### 1

llama.cpp gives you a model, a context and a sampler. It does not give you a server. We built the missing six parts in Geppetto: the loop, the stream, the cancel, one slot, the gate, and the ledger.

### 2

We called llama.cpp from Go through yzma instead of running llama-server, so every decision stays in our code. The loop applies the GGUF's chat template, tokenizes, prefills, samples, stops at end.

### 3

A warm call took 124ms; the first streamed piece arrived at 60ms. A caller who hangs up after five tokens stops the loop at five instead of fourteen.

### 4

One llama.Context is not safe for concurrent requests. A one-slot queue answered all 16 (median 1.15s, slowest 2.2s). A one-second wait answered 8, returned 429 to 8, and priced the burst at 2,216 prompt and 112 output tokens.

### 5

Not the weights. The shape around them. Read the build: https://matto.club/writing/scaling-ai/building-geppetto/

## LinkedIn

llama.cpp gives you a model, a context and a sampler. It does not give you a server. We built the missing six parts in Geppetto: the loop, the stream, the cancel, one slot, the gate, and the ledger.

We called llama.cpp from Go through yzma instead of running llama-server, so every decision stays in our code. We wrote the inference loop first: the GGUF's chat template (with Qwen3's thinking off), tokenization, prefill, greedy sampling, stopping at end. Then came streaming, cancellation, one slot for the shared context, a bounded wait, and a ledger.

On Qwen3-0.6B, a warm call took 124ms and the first streamed piece arrived at 60ms. A client that hung up after five tokens stopped the loop at five instead of fourteen. Sixteen concurrent requests took a median 1.15s with a one-slot queue. A one-second wait answered eight and returned 429 to eight. The ledger recorded 2,216 prompt tokens, 112 completion tokens, and 576ms average to first token across those eight.

The engine stayed the same. The server around it is ours.

Read the build: https://matto.club/writing/scaling-ai/building-geppetto/
