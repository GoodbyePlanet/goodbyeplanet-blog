---
title: "Prompt Caching: What Gets Reused, What You Pay For"
date: 2026-12-27
draft: true
tags: [ AI, LLM, Prompt Caching, Inference ]
authors:
  - Nemanja
---

{{< themeimg src="prompt-caching.jpg" alt="Click to zoom" >}}

**Prompt caching** is an LLM optimization technique that saves intermediate state for the beginning of a prompt, so the model doesn't have to recompute it when later requests start the same way. API providers offer discounted rates for those reused tokens, and responses can start sooner.

The confusing part is that this is saved work reused at two levels. The **KV cache** avoids recomputing earlier tokens while the model generates a reply. **Prompt caching** makes that state reusable across separate requests. Let's see what each one is and where it sits.

### Reading and writing: prefill and decode

When a request reaches the model, it works in two phases.

**Prefill** is the reading phase. Your whole prompt is already there, so the model can process its tokens in parallel rather than waiting for them to arrive one by one. This produces the state used to generate the first output token.

Prefill contributes to **time to first token (TTFT)**, the wait before the response starts. Queueing, network overhead and, for reasoning models, reasoning before visible output can add to that wait.

**Decode** is the writing phase. In ordinary autoregressive generation, the model can't write token 5 before token 4 exists, so it continues one token at a time. That phase largely sets your output tokens per second.

The split matters because either phase can dominate: a short prompt with a long answer is mostly decode, while a huge prompt with a short answer can be mostly prefill. I've walked through both in [why output tokens cost more than input tokens](https://blog.goodbyeplanet.dev/post/input-vs-output-token-costs/). **Prompt caching saves repeated prefill work; it doesn't turn a new answer into a cached reply.**

### The KV cache: saved work that lives outside the model

The model's weights don't remember your previous request. Any conversation history or reusable inference state has to be supplied or managed by the software running it.

The **key-value cache**, or **KV cache**, stores intermediate results so the model can reuse earlier work as it generates new tokens.

To pick the next token, the model uses information from earlier tokens. Without caching, a straightforward implementation would reprocess the growing sequence for every new token. Instead, as tokens pass through its attention layers, the serving software saves two kinds of vectors—lists of numbers:

- A **Key**: information used to determine how relevant this token is to another token.
- A **Value**: information that attention can pull from this token.

Each token can attend to itself and earlier tokens, but not future ones. For a fixed prefix and model configuration, adding more tokens therefore doesn't require those earlier KV states to be recomputed.

Prefill builds the KV state for the prompt. During decode, the model reuses the stored state and extends it as it processes newly generated tokens.

The **KV cache** is that collection of saved vectors across the attention layers. During generation, the active cache usually lives in GPU memory, alongside the weights. Between requests, serving systems may retain or offload reusable state rather than keeping everything in the same GPU memory allocation.[^1]

### Keeping that cache alive between requests

Prompt caching lets a later request reuse that saved state. If the new request starts with the same **prefix**, and an eligible matching cache entry is available, the provider skips prefill for the cached portion. Any uncached suffix still gets processed, and the answer is generated again.

So a cached prompt is not a cached reply. Ask the same question twice and you can get two different answers, even when both requests reuse cached input.

A prefix is the beginning of the model's input. Here's a simplified chat request:

```text
System: You are the support bot for Acme.
Rules: answer in under 50 words.
User: How do I return an item?
```

If the next request repeats the system message and rules, then puts a different question at the bottom, that beginning is potentially reusable. This tiny example illustrates matching; actual caching also requires the prefix to meet the provider's minimum cacheable length and other eligibility rules.[^1]<sup>,</sup>[^2]

Why only the prefix? Because a token's state depends on its position and preceding context. Change something near the top, and the previously cached state from that point onward is no longer reusable.

The match is exact, not semantic: “use the existing validation helper” and “reuse our validation helper” say the same thing to us, but they aren't the same token sequence. The provider matches the input the model actually receives, including message structure and tool definitions—not just the text you type. Images and relevant request settings can also affect cache reuse.[^1]<sup>,</sup>[^2]

### What happens on a cache miss

A request doesn't have to be all hit or all miss. The provider may reuse a shorter cached prefix and process the rest normally.

A **full cache miss** means no eligible cached prefix was found, so none of the prompt's prefill work can be reused. The model processes the whole input, which usually means a longer TTFT than an otherwise comparable cache hit. Tokens are then billed at the applicable ordinary-input or cache-write rate.

The usual prefix-breaking culprits are a timestamp on line 1, a tool list that changes mid-chat, retrieved documents that change per request, or editing an older message. Each can prevent reuse from the changed point onward, though an earlier eligible prefix may still hit.

An exact match is necessary, but it isn't always sufficient. The entry must also be available under the provider's retention and routing rules. A repeated prompt isn't a guarantee of a cache hit.[^1]

### The money side

A cache read is billed at a fraction of the normal input rate. Some providers and models also charge a premium to write new cache entries. Anthropic's five-minute cache uses a 1.25× write rate, while its standard read rate is 0.1×, with lower read multipliers on some models. OpenAI also charges a write premium on GPT-5.6 and later, with rates depending on the selected lifetime and model.[^1]<sup>,</sup>[^2]

Let's price 20 requests that all start with the same 50,000-token prefix—a system prompt plus a few reference files, say.

We'll use a **hypothetical base input price of $1 per million tokens**, with Anthropic's standard five-minute multipliers:

- Ordinary input: **$1.00 per million tokens**
- Cache write: **$1.25 per million tokens**
- Cache read: **$0.10 per million tokens**

The write rate is **1.25× total**, not an extra 1.25× added to ordinary input. For the hit scenario, assume the requests arrive one after another, with the cached prefix available for every follow-up.

There are three ways those 20 requests can go:

| Scenario | Calculation | Cost |
|---|---|---|
| **Caching off: 20 plain requests** | | |
| 1 request, prefix prefilled (1×) | 50,000 × $1.00 / 1,000,000 | $0.05 |
| **Sum: 20 requests** | **20 × $0.05** | **$1.00** |
| **Caching on, every request misses: 20 writes** | | |
| 1 request, prefilled and written (1.25× total) | 50,000 × $1.25 / 1,000,000 | $0.0625 |
| **Sum: 20 requests** | **20 × $0.0625** | **$1.25** |
| **Caching on, 1 miss then 19 hits** | | |
| Request 1, miss → cache write (1.25× total) | 50,000 × $1.25 / 1,000,000 | $0.0625 |
| Requests 2–20, hit → cache read (0.1×) | 19 × 50,000 × $0.10 / 1,000,000 | $0.095 |
| **Sum: 20 requests** | **$0.0625 + $0.095** | **$0.1575** |

Three totals to compare: **$1.00** with caching off, **$1.25** when every request writes and nothing reads, and **$0.16** when one write is followed by 19 hits. The hit run is roughly 84% cheaper than no caching; the all-miss run is 25% more expensive because it pays the write premium 20 times for a cache nobody ever reads.

That's the catch: caching pays when the same prefix is reused while the entry remains eligible. If the prefix changes every time or the entry expires between requests, nothing hits. **Where cache writes carry a premium, caching content that is never reused can increase your bill.**

The table covers only the repeated prefix. Any uncached suffix and output tokens are billed separately.

The following diagram shows the same simplified example: either the entire reusable prefix hits or none of it does.

{{< mermaid >}}
flowchart TB
    classDef cache fill:#d7f5e0,stroke:#2f855a,color:#1b4332
    classDef fresh fill:#fff4d6,stroke:#b7791f,color:#1f2937
    classDef write fill:#e8eefc,stroke:#3b5bdb,color:#1f2937
    classDef answer fill:#f3f0ff,stroke:#6741d9,color:#1f2937

    R["New request<br/>stable prefix + new question"]:::fresh
    C[("Cached prefix KV state<br/>5-minute lifetime")]:::cache

    R --> L{"Eligible cached prefix available?<br/>exact prefix match"}
    C -.->|"lookup"| L

    L -->|"full prefix hit"| H1["Reuse prefix KV state<br/>0.1x input rate for cached tokens"]:::cache
    H1 --> H2["Prefill the uncached suffix<br/>ordinary input rate"]:::fresh

    L -->|"no reusable prefix"| M1["Prefill the input and cache the prefix<br/>1.25x TOTAL input rate for written tokens<br/>ordinary input rate for uncached suffix"]:::write
    M1 -.->|"available for later requests"| C

    H2 --> D["Generate a new answer<br/>output tokens billed separately"]:::answer
    M1 --> D
    D --> O["Fresh response"]:::answer
{{< /mermaid >}}

*Illustrative Anthropic five-minute-cache pricing using the standard 0.1× read multiplier. Partial hits are omitted.*

### Conclusion

Prompt caching gives you a practical way to reduce repeated input work. You can't choose the provider's GPUs, but you can choose a prompt layout that makes reuse possible: stable instructions, tools and reference documents first, followed by content that changes per request.

---

#### Sources

*Documentation checked December 24, 2026. Prices, eligibility thresholds and API controls can change.*

[^1]: [OpenAI — Prompt caching guide](https://developers.openai.com/api/docs/guides/prompt-caching) — KV-state reuse, exact prefix matching, model-specific pricing, retention and routing.
[^2]: [Anthropic — Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching) — cache lifetimes, pricing multipliers, minimum cacheable lengths and cache availability.
