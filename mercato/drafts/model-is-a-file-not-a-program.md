---
title: "A model is a file, not a program"
platforms:
  - twitter
  - linkedin
topics:
  - ai
  - inference
image: https://github.com/clubmatto/vetrina/blob/main/website/src/assets/writing/scaling-ai-pipeline.png
publish_date: 2026-12-10
---

## Twitter

### 1

A language model looks like software and is nothing like it. There is no code
inside, no branches, no functions to call. It is a set of numbers.

Qwen3-0.6B, the model we use in our series: 596 million of them.

### 2

Each number is a parameter, or weight, stored at some precision. fp16 spends two
bytes on each one, so that model would be 1.2 GB. At 8 bits it is 604 MiB.

### 3

The first question about a model is not how much disk it takes. It is how much
memory it needs. A 70B model in fp16 is about 140 GB.

### 4

The weights are grouped into tensors: a name, a shape and a type. Saved to a
file, those tensors are a checkpoint. Ours has 310. The embedding table alone is
151,936 rows by 1,024 columns, one row per token in the vocabulary.

### 5

Next to the weights sits a config: layers, hidden size, attention heads, context
length. It is the wiring diagram. A checkpoint without it is a bag of matrices
with no idea how they connect.

### 6

Something still has to load this file, run it, and answer HTTP. That is the rest
of the series.

### 7

We wrote about what a model actually is:
https://matto.club/writing/scaling-ai/

## LinkedIn

A language model looks like software and is nothing like it. There is no code
inside, no branches, no functions to call. It is a set of numbers.

Qwen3-0.6B, the model we use throughout our Scaling AI series, is 596 million of
them. Each number is a weight, stored at some precision. fp16 spends two bytes
per number, so about 1.2 GB. At 8 bits it is 604 MiB. That is why the first
question about a model is how much memory it needs, not how much disk it takes.

The weights are grouped into tensors, each with a name, a shape and a type.
Saved to a file, those tensors are a checkpoint, and this one has 310 of them.
The embedding table alone is 151,936 rows by 1,024 columns, one row per token in
the vocabulary.

Next to the weights there is a config: layers, hidden size, attention heads,
context length. It is the wiring diagram. A checkpoint without it is a bag of
matrices with no idea how they connect.

A model on disk is data, not a program. Something still has to load it and answer
HTTP.

Read it here: https://matto.club/writing/scaling-ai/
