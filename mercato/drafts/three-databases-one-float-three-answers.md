---
title: "Three databases, one float, three answers"
platforms:
  - twitter
  - linkedin
publish_date: 2026-12-30
topics:
  - db-diff
  - floats
image: https://github.com/clubmatto/vetrina/blob/main/assets/posts/three-databases-one-float-three-answers.png
---

## Twitter

### 1

PostgreSQL, MySQL, and ClickHouse store the same float and print it three different ways: `1e20`, `1e+20`, `100000000000000000000`. The digits agree; the formatting does not.

### 2

DB Diff compares stored values, not display text. For floats it encodes the IEEE 754 bit pattern. No engine's idea of how to write a number gets a vote.

### 3

MySQL had a second problem. `CAST(x AS BINARY)` formats the double as decimal text first, returning bytes for `1.5`, not the 64 bits of 1.5. So the bits are rebuilt with exact arithmetic.

### 4

What remains is real: MySQL normalizes -0.0 to 0.0, and cannot store NaN or Inf. DB Diff reports those differences because the stored bytes differ.

### 5

Check out DB Diff: https://matto.club/products/db-diff/

## LinkedIn

PostgreSQL, MySQL, and ClickHouse can store the same float and print it three different ways: 1e20 is 1e+20 in PostgreSQL, 1e20 in MySQL, and 100000000000000000000 in ClickHouse. A diff cannot compare that text and call it data.

DB Diff compares the value by encoding the IEEE 754 bit pattern instead. No engine's formatting gets in the way.

MySQL posed the second problem: CAST(x AS BINARY) goes through decimal text. The bits have to be rebuilt with exact arithmetic, and now the codec does that.

Two real differences remain: MySQL normalizes -0.0 to 0.0, and cannot store NaN or Inf. DB Diff reports those as a difference, because the stored bytes really differ.

Check it out: https://matto.club/products/db-diff/
