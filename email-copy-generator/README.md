# emailcopy — on-brand email copy from briefs

Give it a **brand voice guide** (Markdown) and a **campaign brief** (TOML); it returns a
ready-to-review email: three subject lines, preheader, headline, body, CTA text, notes on
how the brand guide was applied, and a list of things a human should check before sending.

Built on the Claude API (`anthropic` Python SDK) with Claude Opus 5.5.

## Setup

```bash
cd email-copy-generator
python -m venv .venv && source .venv/bin/activate
pip install -e ".[dev]"
ant auth login        # or: export ANTHROPIC_API_KEY=...
```

## Use

```bash
emailcopy briefs/example-brief.toml --brand brands/example-brand.md
emailcopy briefs/example-brief.toml --brand brands/example-brand.md -n 3 -o drafts.md
emailcopy briefs/example-brief.toml --brand brands/example-brand.md --json
```

Options: `-n/--variants` (each draft takes a different angle), `--json`, `-o/--out`,
`--effort low|medium|high|xhigh|max` (default `medium`), `--model`.

From Python:

```python
from emailcopy import Brief, EmailCopyGenerator

gen = EmailCopyGenerator.from_file("brands/example-brand.md")
draft = gen.generate(Brief.from_toml("briefs/example-brief.toml"))
print(draft.to_markdown())
```

## Writing a brief

See `briefs/example-brief.toml`. Required: `campaign`, `goal`, `audience`, `call_to_action`.
Optional: `key_messages`, `offer` (used verbatim), `cta_url`, `email_type`, `length`
(short/medium/long), `must_include`, `avoid`, `notes`.

## Writing a brand guide

See `brands/example-brand.md` (a fictional brand). The more concrete it is — words to use
and avoid, punctuation and emoji rules, sign-off, claims policy — the more on-brand the output.

## How it works

- One Messages API call per draft, using structured outputs (`messages.parse` with a
  Pydantic `EmailDraft` model), so the result is always valid, typed JSON.
- The instructions + brand guide form the system prompt with `cache_control`, so repeat
  briefs for the same brand read it from the prompt cache. Keep per-request data out of it.
- Server-side refusal fallback (`fallbacks: "default"`, beta `server-side-fallback-2026-07-01`)
  is on: if a safety classifier declines a brief, the API retries it on a fallback model.
  If the whole chain declines, the tool reports it instead of printing an empty email.
- The prompt forbids invented stats, testimonials and deadlines; anything that needs a
  human check is listed under "Check before sending".

## Tests

```bash
pytest        # offline; the API client is stubbed
```
