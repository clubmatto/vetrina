---
title: "Building Geppetto: an inference server in five versions"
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

A model is a file. A file cannot answer HTTP. So we built Geppetto: a one-job model server that turns a git diff into a commit message.

### 2

The engine is llama.cpp on a laptop. On top of it, five versions: the contract, the stream, the cancel, the gate, and the ledger.

### 3

v1: one request type, one response type, one prompt. v2: send tokens while the model writes them. v3: stop when the caller hangs up.

### 4

v4: one request at a time, with a bounded wait. v5: count tokens and time, so every request has a receipt.

### 5

On Qwen3-0.6B: a warm call at 170ms; first token at 90ms; a canceled request stopped at 7 tokens instead of 14; a 16-request burst answered 6 and returned 429 to 10.

### 6

A production server has auth, quotas, retries, and fairness. Geppetto has none of that. It has the shape: one endpoint, one model, one slot, a ledger.

Read the build: https://matto.club/writing/scaling-ai/building-geppetto/

## LinkedIn

A model is a file. A file cannot answer HTTP. So we built Geppetto: a tiny model server with one job, turning a git diff into a commit message.

The engine is llama.cpp on a laptop. The interesting part is the layer around it. We build that layer five times: a contract, a stream, a cancel, a gate, and a ledger.

v1 gives one request and one response a type and a prompt. v2 streams tokens while the model writes them. v3 stops when the caller hangs up. v4 lets one request through and gives the rest a bounded wait and a 429. v5 counts tokens and time for every request.

On Qwen3-0.6B, a warm call was about 170ms. After streaming, the first token came at 90ms. A canceled request stopped after 7 tokens instead of 14. In a 16-request burst, 6 got an answer and 10 got a 429.

The server is not a production system. It is the shape of one: contract, stream, cancellation, admission, numbers.

Read how it works: https://matto.club/writing/scaling-ai/building-geppetto/
