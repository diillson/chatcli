# LongMemEval regression check: `2026-12-25` against `2026-11-22`

| | Base | New | Gained | Lost | Sign test p |
|---|---|---|---|---|---|
| All questions | 481/500 = 96.2% (94.1–97.6%) | 480/500 = 96.0% (93.9–97.4%) | 6 | 7 | 1.00 |
| Development half | 235/240 = 97.9% (95.2–99.1%) | 233/240 = 97.1% (94.1–98.6%) | 0 | 2 | 0.50 |
| Validation half | 246/260 = 94.6% (91.2–96.8%) | 247/260 = 95.0% (91.6–97.1%) | 6 | 5 | 1.00 |

| Type | Base | New | of |
|---|---|---|---|
| knowledge-update | 77 | 78 | 78 |
| multi-session | 124 | 122 | 133 |
| single-session-assistant | 55 | 56 | 56 |
| single-session-preference | 28 | 29 | 30 |
| single-session-user | 70 | 70 | 70 |
| temporal-reasoning | 127 | 125 | 133 |
| abstention (across types) | 29 | 28 | 30 |
| task-averaged accuracy | 96.5% | 97.1% | |

| Per question | Base | New |
|---|---|---|
| Cost, answer + judge (US$) | 0.102 | 0.102 |
| Input tokens | 78,619 | 79,420 |
| Output tokens | 807 | 772 |
| Tool calls | 3.5 | 3.4 |
| Median seconds | 19.1 | 15.2 |
| Evidence surfaced | 470/470 | 470/470 |
| Run health | exit 0: 500; errors 0; empty answers 0 | exit 0: 500; errors 0; empty answers 0 |

## Lost (passed in the base, failed in the new run): 7

| Question | Half | Type | Evidence sessions seen |
|---|---|---|---|
| `80ec1f4f_abs` | development | multi-session | 3/3 |
| `71017277` | development | temporal-reasoning | 1/1 |
| `37f165cf` | validation | multi-session | 2/2 |
| `88432d0a` | validation | multi-session | 4/4 |
| `gpt4_2f8be40d` | validation | multi-session | 3/3 |
| `eac54add` | validation | temporal-reasoning | 1/2 |
| `gpt4_45189cb4` | validation | temporal-reasoning | 3/3 |

## Gained (failed in the base, passed in the new run): 6

| Question | Half | Type | Evidence sessions seen |
|---|---|---|---|
| `830ce83f` | validation | knowledge-update | 2/2 |
| `d851d5ba` | validation | multi-session | 4/4 |
| `gpt4_ab202e7f` | validation | multi-session | 5/5 |
| `778164c6` | validation | single-session-assistant | 1/1 |
| `75832dbd` | validation | single-session-preference | 1/1 |
| `gpt4_e414231f` | validation | temporal-reasoning | 2/2 |
