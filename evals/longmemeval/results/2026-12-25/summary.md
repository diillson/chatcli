# chatcli on LongMemEval-S (500 questions)

- Answer model: `claude-sonnet-5-5` (coder one-shot) · judge: `claude-sonnet-5-5` with the official LongMemEval prompts
- Binary sha256 `9224e71b41b20049…` · dataset sha256 `d6f21ea9d60a0d56…` · started 2026-12-25T20:32:14

**Accuracy: 480/500 = 96.0%** (95% CI 93.9%–97.4%) · task-averaged 97.1%

| Type | Pass | Accuracy | 95% CI |
|---|---|---|---|
| knowledge-update | 78/78 | 100.0% | 95.3%–100.0% |
| multi-session | 122/133 | 91.7% | 85.8%–95.3% |
| single-session-assistant | 56/56 | 100.0% | 93.6%–100.0% |
| single-session-preference | 29/30 | 96.7% | 83.3%–99.4% |
| single-session-user | 70/70 | 100.0% | 94.8%–100.0% |
| temporal-reasoning | 125/133 | 94.0% | 88.6%–96.9% |

- Abstention (unanswerable): 28/30
- Cost: $49.05 answering + $1.88 judging · $0.098/question
- Latency: median 15.2s · p90 21.3s · max 40.8s
- Tokens: 79,420 input / 772 output per question (haystack ≈ 115k tokens)
- Tool calls: 3.4/question · date flags used in 53 questions (61 calls) · web in 0
- Evidence surfaced (any evidence session seen): 470/470 · all evidence sessions seen: 458/470
  - passed: 452/452 · failed: 18/18

## Failure taxonomy

- evidence surfaced, wrong answer (reasoning): 16
- answered an unanswerable question: 2
- evidence surfaced but model said it is not there: 1
- partial evidence (multi-session aggregation): 1

## Accuracy by haystack size

- 400k-500k chars: 431/449
- 500k-600k chars: 49/51
