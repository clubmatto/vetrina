---
title: "What's a model?"
description: An API is all we see of AI. This series goes the other way, from a
  checkpoint on disk to a service that survives traffic.
date: 2026-12-09
draft: true
tags:
  - ai
  - inference
series: scaling-ai
series_index: true
---

A few weeks ago we closed our series
[How coding agents work](/writing/how-coding-agents-work/). It was a great
journey for us at Club Matto, and we are grateful to everyone who read along.

We are back with a question we dare to call even more primitive. In the age of
AI we talk about models, inference and GPUs all the time. But as programmers we
experience AI as a normal platform: providers give you endpoints, and it is just
an API. Yes, there is more text involved than in the average JSON exchange, but
still, just an API, right?

That is what got us. Is it just an API? Then why is it so hard to run at scale?
Why do you need so many GPUs? Also, what is a model, really? How do you run one?

These questions convinced us to take on a new journey we are calling Scaling AI.
We start with the simplest possible question: what is a model, really?

## A model is a file

A language model is a function. Text goes in, a probability distribution over
the next token comes out. Unlike the programs we write, it is not a sequence of
instructions. It is a set of numbers. Qwen3-0.6B, the model we will use
throughout this series, has 596 million of them.

Those numbers are the parameters, also called weights. Each one is stored at
some precision. fp16 means 16 bits, or two bytes, per number, so the model is
about 1.2 GB. Quantize to 8 bits and the same model is 604 MiB on disk. A 70B
model in fp16 is about 140 GB, which is why model size is usually a memory
problem, not a disk problem.

The parameters are grouped into tensors and saved in a file. Two formats matter:

- **Safetensors** stores the raw tensors plus a small JSON header with names,
  shapes and data types. It is memory-mappable, so a loader can point at the
  file instead of copying it, and large checkpoints are split into shards.
  Quantization is not part of the format: you pick fp16, fp8 or int4 when you
  load.
- **GGUF** is a single file. It packs the weights, the tokenizer, the chat
  template and the quantization metadata into one container, which is why the
  llama.cpp world can run a model from one download. Quantization is baked in: a
  Q4_K_M file is already compressed, and the runtime does not get to choose the
  precision.

Next to the weights there is a config: the number of layers, the hidden size,
the number of attention heads, the context length. It is the wiring diagram. A
checkpoint without it is a bag of matrices with no idea how they connect.

For this series we use Qwen3-0.6B in Q8_0: 604 MiB, 28 layers, 40,960 tokens of
context. Safetensors is the usual choice when a fleet of GPUs shares the work.
GGUF is the usual choice when the model has to fit on one machine, laptop
included. We will come back to why.

For now the point is simpler: a model on disk is data, not a program.

## The whole trip

![Six stages from a sentence to a sampled token: text, token IDs, embedding vectors, 28 blocks, logits, the next token. A dashed loop runs from the sampled token back into the blocks, and a KV cache sits under them.](/assets/writing/scaling-ai-pipeline.png)

One picture, the whole series. A sentence becomes tokens, tokens become vectors,
the vectors go through 28 blocks, and the model turns the last vectors into a
score for every token in the vocabulary. Pick one, append it, run again. Most of
what follows is about making that loop fast and cheap when many people use it at
once.

Here are the pieces, one line each:

| piece        | what it is                                                    |
| ------------ | ------------------------------------------------------------- |
| token        | the unit of text, turned into an integer ID by the tokenizer  |
| tensor       | a multi-dimensional array; the weights are stored as tensors  |
| fp16         | 16-bit floating point, two bytes per number                   |
| embedding    | a lookup table that turns a token ID into a vector            |
| block        | one transformer layer: attention, then a feed-forward network |
| attention    | the step where every token reads the tokens before it         |
| linear layer | a matrix multiplication that projects vectors                 |
| logits       | one raw score per vocabulary entry                            |
| softmax      | the function that turns scores into probabilities             |
| forward pass | one trip through the model, from token IDs to a distribution  |
| KV cache     | keys and values attention already computed, kept for reuse    |

## It speaks tokens

The model never sees text. The tokenizer turns text into a list of integers,
each one an index into a vocabulary of 151,936 entries.

Take the title of this article:

| id   | token    |
| ---- | -------- |
| 3838 | `What`   |
| 594  | `'s`     |
| 264  | ` a`     |
| 1614 | ` model` |
| 30   | `?`      |

Three words, five tokens. The apostrophe splits the first word, and the space
before `a` belongs to the token. The tokenizer starts from bytes and merges
frequent pairs, so common words become one token and rare ones are split into
pieces. This is why "token" and "word" are not the same unit, and why context
windows, prices and caches are all counted in tokens.

## One block, 28 times

![One transformer block: attention and feed-forward, with an x 28 badge for the depth and a KV cache under attention.](/assets/writing/scaling-ai-block.png)

A block has two parts. Attention lets every token read the tokens before it; a
feed-forward network then transforms each position on its own. The model stacks
28 of these blocks, and each block has its own weights. 28 is this model's
depth: a design choice, not a law. Bigger models stack more.

## One token at a time

![Prefill sends the whole prompt through in one pass. Decode sends one token at a time, and loops back for each new token.](/assets/writing/scaling-ai-phases.png)

A request, one call from a client, is not one forward pass. The prompt goes
through the model in one pass, all tokens at once, and produces the first output
token. That is prefill. After that, each new token is its own pass over the
model, and its own token produced. That is decode.

Decode also needs a record of everything before it. Attention would otherwise
recompute the keys and values of every previous token at every step, so the
runtime stores them. That is the KV cache. For this model it is about 112 KiB
per token, and it grows with every token and every conversation.

Hold on to that cache. It comes back when we talk about memory.

## What a model is not

A model is a function and nothing else. It keeps no memory between calls: every
request starts from the tokens you send, and nothing carries over unless you
send the conversation again. It has no tools, no safety layer, and no idea who
is asking. It is not an API. Something has to sit in front of it.

## Next

So a model is a file, a tokenizer, and a runtime state that grows for as long as
a call lasts. The next question is practical: what program do we point at this
file?

The next post answers it the way we answer most questions, by building the
smallest version ourselves. After that: the machine it runs on, the batching
that keeps it busy, the cache that limits it, and the moment when the right
answer is somebody else's API.
