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
image: /assets/writing/scaling-ai.png
image_width: 2400
image_height: 1260
---

A few weeks ago we closed our series
[How coding agents work](/writing/how-coding-agents-work/). It was a great
journey for us at Club Matto, and we are grateful to everyone who read along.

We are back with a question we dare to call even more primitive. In the age of
AI we talk about models, inference and GPUs all the time. But as programmers we
experience AI as a normal platform: providers give you endpoints which you
then integrate into your programs. Yes, there is more text involved than in the
average JSON exchange, but still, just an API, right?

That question intrigued us: Is it just an API? Then why is it so hard to run
at scale? Why do you need so many GPUs? Also, what is a model, really? How do
you run one?

This convinced us to take on a new journey we are calling "Scaling AI". We want
to answer all these questions with enough details that you can say "all right I
get it now". Since it's a large and fast-moving topic, expect a long series :)

We start with the simplest possible question: what is a model, really?

## A model is a file

A language model is a function. Text goes in, a probability distribution over
the next token comes out. Unlike the programs we write, it is not a sequence of
instructions. It is a set of numbers. Qwen3-0.6B, the model we will use
throughout this series, has 596 million of them.[^qwen]

Those numbers are the parameters, also called weights. Each one is stored at
some precision. fp16 keeps 16 bits, or two bytes, per number, so our model in
fp16 would be about 1.2 GB. Quantization stores each weight in fewer bits
instead, so the same model takes less memory and less disk, at some cost in
accuracy. At 8 bits it is 604 MiB. A 70B model in fp16 is about 140 GB, which
is why the first question about a model is how much memory it needs, not how
much disk it takes.

The parameters are grouped into tensors and saved in a file. A tensor is one
named array of weights: a name, a shape and a type. The Qwen3-0.6B checkpoint
has 310 of them. The embedding table is 151,936 rows by 1,024 columns, one
attention projection is 1,024 by 2,048, and a normalization vector is just
1,024 numbers. Two formats matter:

- **Safetensors** stores the raw tensors plus a small JSON header that says
  where each one starts. It is memory-mappable, so a loader can point at the
  file instead of copying it, and large checkpoints are split into shards.
  Quantization is not part of the format: you pick fp16, fp8 or int4 when you
  load.
- **GGUF** is a single file. It packs the weights, the tokenizer, the chat
  template and the quantization metadata into one container, which is why the
  llama.cpp world can run a model from one download. Quantization is baked in: a
  Q4_K_M file is already compressed, and the runtime does not get to choose the
  precision.[^formats]

Next to the weights there is a config: the number of layers, the hidden size,
the number of attention heads, the context length. It is the wiring diagram. A
checkpoint without it is a bag of matrices with no idea how they connect.

For this series we use Qwen3-0.6B in Q8_0: 604 MiB, 28 layers, a hidden size of
1,024, and 40,960 tokens of context. Safetensors is the usual choice when a
fleet of GPUs shares the work. GGUF is the usual choice when the model has to
fit on one machine, laptop included. We will come back to why in another post
soon enough, for now the point is: a model on disk is data, not a program.

## How a model works

Nearly every chat model you can call is a decoder-only transformer. The name
comes from the 2017 paper that introduced the architecture.[^attention] Text
becomes tokens, tokens become vectors, a stack of blocks refines those vectors,
and a final layer scores every token in the vocabulary.

Qwen3-0.6B is our instance of that design. Every number below is this model's.
A larger model runs the same steps with more layers and bigger matrices.

Take a sentence anyone can finish: `The capital of France is`. Here is the
whole trip it takes through the model.

![Six stages from a sentence to a sampled token: text, token IDs, embedding vectors, 28 blocks, logits, the next token. A dashed loop runs from the sampled token back into the blocks, and a KV cache sits under them.](/assets/writing/scaling-ai-pipeline.png)

Read it left to right.

1. **Text.** The sentence you typed. It is the only stage where you can see
   text.
2. **Tokens.** The tokenizer splits the sentence and returns one integer per
   piece: `785 6722 315 9625 374`. Five words, five tokens, and every token but
   the first carries its own leading space.
3. **Embedding.** Each integer is an index into a table with one row per token
   in the vocabulary, 151,936 rows for our model. Row 785 is a vector of 1,024
   numbers, and those five vectors travel through the rest of the model.
4. **Blocks.** The vectors enter a stack of 28 blocks, each with its own
   weights. Every block runs attention over the positions, then a feed-forward
   network on each position.
5. **Logits.** The vector at the last position goes through one final linear
   layer, a matrix multiplication, that scores all 151,936 tokens. Softmax
   turns those scores into probabilities.
6. **Next token.** Sampling picks one token from the distribution, here
   ` Paris`, and the loop appends it and runs the model again.

That loop is the whole model. It also comes with a lot of new words, from
embedding to softmax. The dashed box under the blocks is the KV cache, and it
is why the second run costs little more than the first. The next sections
expand the two stages that carry the weight, the tokenizer and the block, and
then the loop itself.

## It speaks in tokens

The tokenizer is the only part of the pipeline that sees your text. It turns
text into a list of integers, each one an index into a vocabulary. For our
model that vocabulary has 151,936 entries.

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
frequent pairs,[^bpe] so common words become one token and rare ones are split
into pieces. This is why "token" and "word" are not the same unit, and why
context windows, prices and caches are all counted in tokens.

## Inside a block

A block is attention followed by a feed-forward network. Here is one.

![One transformer block: attention and feed-forward, with an x 28 badge for the depth and a KV cache under attention.](/assets/writing/scaling-ai-block.png)

Attention lets every token read the tokens before it. The feed-forward network
is the other half: linear layers with a nonlinearity between them, applied to
each position separately. No token talks to another. The model stacks 28 of
these blocks, and each block has its own weights. 28 is our model's depth: a
design choice, not a law. Bigger models stack more, and the depth is one of the
numbers in the config.

## One token at a time

![Prefill sends the whole prompt through in one pass. Decode sends one token at a time, and loops back for each new token.](/assets/writing/scaling-ai-phases.png)

A request, one call from a client, is not one forward pass. The prompt goes
through the model in one pass, all tokens at once, and produces the first
output token. That is prefill. After that, every new token is its own pass, and
one more token comes out. That is decode.

Decode also needs a record of everything before it. Attention would otherwise
recompute the keys and values of every previous token at every step, so the
runtime stores them. That is the KV cache.[^kv] For our model it is about 112
KiB per token, and it grows with every token and every conversation.

This is of course quite a big topic in itself and we'll come back to it in a
later post of this series.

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

## Notes

[^qwen]:
    Yang et al., [Qwen3 Technical Report](https://arxiv.org/abs/2505.09388), 2025. Every number in this post about the model comes from that report and
    from the released weights.

[^formats]:
    The [safetensors
    documentation](https://huggingface.co/docs/safetensors) and the [GGUF
    specification](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md).

[^attention]:
    Vaswani et al., [Attention Is All You
    Need](https://arxiv.org/abs/1706.03762), 2017.

[^bpe]:
    Sennrich, Haddow and Birch, [Neural Machine Translation of Rare Words
    with Subword Units](https://arxiv.org/abs/1508.07909), 2016. GPT-2
    introduced the byte-level variant used here: [Language Models are
    Unsupervised Multitask
    Learners](https://cdn.openai.com/better-language-models/language_models_are_unsupervised_multitask_learners.pdf), 2019.

[^kv]:
    Two tensors, keys and values, times 28 layers, times 8 KV heads, times
    128 numbers per head, times 2 bytes each: 114,688 bytes, or 112 KiB per
    token.
