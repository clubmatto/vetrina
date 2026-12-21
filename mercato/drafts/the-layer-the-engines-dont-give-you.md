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

An inference engine already answers, streams, queues, and reports metrics. The layer it leaves to you is the contract: what a request is, when a caller hears from you, and what you count.

### 2

We built that layer five times in Geppetto. v1: the contract. v2: the stream. v3: the cancel. v4: the gate. v5: the ledger.

### 3

Same model throughout. v1 took 170ms. v2 put the first token on screen at 90ms. v3 stopped a canceled request at 7 tokens instead of 14.

### 4

v4 answered 6 of 16 requests and returned 429 to the rest in under a second. v5 turned every request into prompt tokens, completion tokens, ttft, and total time.

### 5

Not the weights. The shape around them. Read the build: https://matto.club/writing/scaling-ai/building-geppetto/

## LinkedIn

An inference engine already answers, streams, queues, and reports metrics. The layer it leaves to you is the contract: what a request is, what a good answer looks like, when a caller hears from you, and what you count.

We built that layer five times in Geppetto. v1 made one request and one response into a type and a prompt. v2 streamed the tokens. v3 stopped when the caller hung up. v4 let one request through at a time, with a one-second wait and a 429 for everyone else. v5 counted tokens and time.

The engine stayed the same. The contract around it is the service.

At 16 simultaneous requests, six got an answer and ten got a 429. A canceled request stopped at seven tokens instead of fourteen. A warm request took 170ms; the first streamed token arrived at 90ms.

Read the build: https://matto.club/writing/scaling-ai/building-geppetto/
