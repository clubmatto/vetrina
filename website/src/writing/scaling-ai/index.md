---
title: "What's a model?"
description: You have a 604 MiB file of numbers. It does not run, it has no API,
  and it has no idea what a user is. Part one of Scaling AI opens the box.
date: 2026-12-08
tags:
  - ai
  - inference
series: scaling-ai
series_index: true
---

You have a model file. Now what?

The file is 604 MiB of numbers. It does not run, it has no API, and it has no
idea what a "user" is. Turning it into something a client can call is the part
most tutorials skip.

Scaling AI is about that part: the layer between a checkpoint and a service. We
built the agent side already, in
[Pinocchio](/writing/how-coding-agents-work/building-pinocchio/); now we serve
the model side.

The question we keep coming back to:

> So I have a model. How do I make an API to serve it? And what about scale?

One rule: every number in this series is measured on the laptop we wrote it on
(an M1 Max with 64 GB of memory) or cited. No hand-waving about the cloud.

:::note[TL;DR]
A model is a file of numbers, plus a tokenizer and a template. Running it is a
forward pass, and the forward pass has two phases with opposite bottlenecks:
prefill is compute-bound, decode is memory-bandwidth-bound. The KV cache, not the
weights, is usually what limits how many conversations a machine can serve at once.
:::

## A model is a file

A language model is a function. Text goes in, a probability distribution over the
next token comes out. What makes it unusual is that the function is not written as
code. It is written as numbers: 596 million of them for the model we use in this
series, Qwen3-0.6B.

The count is the easy part. Each number is stored at some precision. In fp16, two
bytes per number, the model is about 1.2 GB. Quantize the weights to 8 bits and the
same model is 604 MiB on disk. A 70B model in fp16 is about 140 GB, which is why
the size of a model is usually a memory problem, not a disk problem.

The numbers are grouped into tensors and saved in a file. Two formats matter for
inference. Safetensors stores the raw tensors plus a small JSON header with names,
shapes and data types. It is memory-mappable, so a loader can point at the file
instead of copying it, and large checkpoints are usually split into shards.
Safetensors stores precision, not quantization: you pick fp16, fp8 or int4 when you
load.

GGUF is a single file. It packs the weights, the tokenizer, the chat template and
the quantization metadata into one container, which is why the llama.cpp world can
run a model from one download. Quantization is baked in: a Q4_K_M file is already
compressed, and the runtime does not get to choose the precision.

Next to the weights there is a config: the number of layers, the hidden size, the
number of attention heads, the context length. It is the wiring diagram. A
checkpoint without it is a bag of matrices with no idea how they connect.

For this series we use Qwen3-0.6B in Q8_0: 604 MiB, 28 layers, 40,960 tokens of
context. Which format suits which machine is a question for part three. For now the
point is simpler: a model on disk is data, not a program.

## It speaks tokens

The model never sees text. The tokenizer turns it into a list of integers, each one
an index into a vocabulary of 151,936 entries.

Here is the sentence we would use to open this article:

```text
So I have a model. What is it, actually?
```

Nine words. Twelve tokens:

```text
  4416 -> 'So'         358 -> ' I'          614 -> ' have'
   264 -> ' a'        1614 -> ' model'       13 -> '.'
  3555 -> ' What'      374 -> ' is'         432 -> ' it'
    11 -> ','         3520 -> ' actually'    30 -> '?'
```

The leading spaces belong to the tokens. ` actually` is one token, `model` is one,
the question mark is its own. The tokenizer starts from bytes and merges frequent
pairs, so common words become one token and rare ones are split into pieces. This
is why "token" and "word" are not the same unit, and why context windows, prices and
KV caches are all counted in tokens.

## The forward pass

Each token ID selects a row from an embedding matrix of 1,024 numbers. Those
vectors then go through 28 identical blocks. Each block has two parts: attention,
where every token looks at the tokens before it, and a small feed-forward network
that transforms each position on its own. Residual connections carry the signal
around both.

Attention is the part that matters here. Each token produces a query, a key and a
value. The query is compared with the keys of all previous tokens, the comparison
becomes a set of weights, and the weights are applied to the values. That is how
information moves between positions. A causal mask means a token can only look
backwards, never forwards.

At the end, a linear layer produces one score for every entry in the vocabulary.
Those scores are the logits. Softmax turns them into probabilities, and the runtime
picks one token. That token is appended to the input, and the whole thing runs
again.

For "The capital of France is", our model gives this distribution:

| token      | probability |
| ---------- | ----------- |
| ` Paris`   | 64.9%       |
| ` the`     | 2.6%        |
| ` located` | 2.6%        |
| ` ...`     | 1.6%        |
| ` ____`    | 1.3%        |

Five candidates cover 73% of the mass. Greedy decoding takes ` Paris`. Temperature
divides the logits before the softmax, which flattens or sharpens the distribution;
top-p cuts the tail. All of it is sampling from the same 151,936-way distribution.

Nothing in that list is a fact the model looks up. It is pattern completion: the
weights encode that this sentence is usually followed by that token.

## Two phases, two bottlenecks

A request is not one forward pass. It is a prefill, then a decode loop.

Prefill processes the prompt. All tokens at once, in parallel, which is what a GPU
is good at. Our laptop prefills about 5,200 tokens per second, so a 1,000-token
prompt costs about 0.2 seconds. The output is the first token and a populated KV
cache.

Decode produces the rest, one token at a time. Each step runs a forward pass for a
single new token, attends to everything before it, and produces the next
distribution. Our laptop decodes at about 162 tokens per second, so a 500-token
answer takes about 3 seconds.

The phases have opposite bottlenecks. Prefill is compute-bound: many tokens, matrix
multiplications, arithmetic units busy. Decode is memory-bandwidth-bound: one token,
the whole model, and the arithmetic units mostly waiting for weights to arrive. That
asymmetry explains most of what follows in this series, from why batching helps to
why a GPU can look busy and still be slow.

## The second model in memory

Attention needs the keys and values of every previous token. Recomputing them at
every step would be quadratic work, so the runtime stores them. That is the KV
cache.

Its size is arithmetic. For Qwen3-0.6B:

```text
2 (key and value)
x 28 layers
x 8 KV heads
x 128 dimensions per head
x 2 bytes (fp16)
= 114,688 bytes per token
~ 112 KiB per token
```

At 8,192 tokens of context that is 0.94 GB. At 32,768 tokens it is 3.8 GB, for a
model whose weights are 604 MiB. Eight conversations at 8k context need about
7.5 GB of cache.

This is the first sighting of the thing that limits serving. The weights are fixed
and shared by every request. The cache grows with every conversation and every
token in it.

## The template

The model has no idea what a "user" is. Roles are a convention, and the chat
template encodes that convention as text. For Qwen3 it looks like this:

```text
<|im_start|>system
You are a helpful assistant.<|im_end|>
<|im_start|>user
What is a model?<|im_end|>
<|im_start|>assistant
```

The template ships with the model, in the tokenizer config or in the GGUF
metadata, and the runtime applies it before tokenization. If you have ever wondered
why the same weights behave differently in two tools, the template is one of the
reasons.

## What a model is not

It has no memory. Every request starts from the tokens you send, and nothing
carries over unless you send the conversation again. It has no tools, no safety
layer, and no idea who is asking. It is not an API. It is a function that maps a
sequence of tokens to a distribution over the next one, and something has to sit in
front of it.

## Next

So a model is a file, a tokenizer, a template, and a runtime state that grows with
context. The next question is practical: what program do we point at this file?

Part two answers it the way we answer most questions, by building the smallest
version ourselves: **Building Geppetto, a model server in five versions**. After
that, the machine it runs on, the batching that keeps it busy, the cache that limits
it, and the moment when the right answer is somebody else's API.
