# chatcli on LongMemEval-S (260 questions)

- Answer model: `claude-sonnet-5-5` (coder one-shot) · judge: `claude-sonnet-5-5` with the official LongMemEval prompts
- Binary sha256 `9224e71b41b20049…` · dataset sha256 `d6f21ea9d60a0d56…` · started 2026-12-25T20:32:14

**Accuracy: 247/260 = 95.0%** (95% CI 91.6%–97.1%) · task-averaged 96.2%

| Type | Pass | Accuracy | 95% CI |
|---|---|---|---|
| knowledge-update | 40/40 | 100.0% | 91.2%–100.0% |
| multi-session | 66/73 | 90.4% | 81.5%–95.3% |
| single-session-assistant | 28/28 | 100.0% | 87.9%–100.0% |
| single-session-preference | 17/18 | 94.4% | 74.2%–99.0% |
| single-session-user | 34/34 | 100.0% | 89.8%–100.0% |
| temporal-reasoning | 62/67 | 92.5% | 83.7%–96.8% |

- Abstention (unanswerable): 12/13
- Cost: $25.99 answering + $0.99 judging · $0.100/question
- Latency: median 15.7s · p90 21.9s · max 30.7s
- Tokens: 81,015 input / 813 output per question (haystack ≈ 115k tokens)
- Tool calls: 3.6/question · date flags used in 29 questions (36 calls) · web in 0
- Evidence surfaced (any evidence session seen): 247/247 · all evidence sessions seen: 242/247
  - passed: 235/235 · failed: 12/12

## Failure taxonomy

- evidence surfaced, wrong answer (reasoning): 11
- answered an unanswerable question: 1
- partial evidence (multi-session aggregation): 1

## Accuracy by haystack size

- 400k-500k chars: 227/238
- 500k-600k chars: 20/22
