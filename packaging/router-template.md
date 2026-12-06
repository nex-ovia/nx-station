# CLAUDE.md

This file is only a router. It holds no rules.

Before acting, read every file in `rules/` that matches the task:

- `rules/*.toml`: one rule set per file. Each rule has an `id`, a `when` (what it applies to) and a `do` (what to do).
- If no rule file matches, say so and ask. Do not invent a rule.
- If two rules conflict, the more specific file wins; state the conflict.

Keep this file short. Add rules as new `rules/*.toml` files, not here.
