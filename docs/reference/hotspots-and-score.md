# Hotspots and score

Do hotspots (how often a file changes x how complex it is) and a 1-10 score point at files that later get fixes?
Tested in December 2026. We chose everything on caddy and cli, then ran hugo and prometheus once.
0.5 is random, 1.0 is perfect (AUC).

| Final test | Score | Hotspot | Changes only | Lines of code |
|---|---|---|---|---|
| hugo, 2024-12 to 2025-12 | 0.757 | 0.838 | 0.802 | 0.837 |
| hugo, 2025-12 to the tested commit | 0.746 | 0.793 | 0.761 | 0.811 |
| prometheus, 2024-12 to 2025-12 | 0.778 | 0.830 | 0.798 | 0.824 |
| prometheus, 2025-12 to the tested commit | 0.826 | 0.821 | 0.788 | 0.866 |

- **The score** did worse than lines of code in all four. About half of the files have no problems and share the score 10.
- **Hotspots** were about equal to lines of code in three, and clearly worse in one. They beat changes alone in all four.
- So neither predicts bugs better than file size does. A hotspot still says something size doesn't: where we often work in complex code.
- repowise reports the same for its own score: 0.737 against 0.742 for file size.
- With our first formula one small problem gave 5.5, and a half-done split lowered the score. A small cost per
  problem, plus how far it is over the limit, worked better.

Limits: four Go repos, and an estimated 35-45% of the fixes were missed, as we only read commit subjects.
