"""Command line: emailcopy --brand brands/x.md briefs/y.toml"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

import anthropic

from .generator import DEFAULT_EFFORT, DEFAULT_MODEL, EmailCopyGenerator, GenerationError
from .models import Brief


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="emailcopy", description="Generate on-brand email copy from a brief.")
    p.add_argument("brief", help="Path to a brief TOML file.")
    p.add_argument("--brand", required=True, help="Path to the brand voice guide (Markdown or text).")
    p.add_argument("-n", "--variants", type=int, default=1, help="Number of drafts to write (default 1).")
    p.add_argument("--json", action="store_true", help="Print JSON instead of Markdown.")
    p.add_argument("-o", "--out", help="Write output to this file instead of stdout.")
    p.add_argument("--model", default=DEFAULT_MODEL)
    p.add_argument("--effort", default=DEFAULT_EFFORT, choices=["low", "medium", "high", "xhigh", "max"])
    args = p.parse_args(argv)

    try:
        brief = Brief.from_toml(args.brief)
        gen = EmailCopyGenerator.from_file(args.brand, model=args.model, effort=args.effort)
        drafts = gen.generate_variants(brief, max(1, args.variants))
    except (OSError, ValueError) as e:
        print(f"error: {e}", file=sys.stderr)
        return 2
    except GenerationError as e:
        print(f"error: {e}", file=sys.stderr)
        return 1
    except TypeError as e:
        # The SDK raises TypeError before sending when it finds no credentials at all.
        if "authentication" not in str(e):
            raise
        print("error: no credentials found. Run `ant auth login` or set ANTHROPIC_API_KEY.", file=sys.stderr)
        return 1
    except anthropic.AuthenticationError:
        print("error: not authenticated. Run `ant auth login` or set ANTHROPIC_API_KEY.", file=sys.stderr)
        return 1
    except anthropic.RateLimitError:
        print("error: rate limited after retries; try again shortly.", file=sys.stderr)
        return 1
    except anthropic.APIStatusError as e:
        print(f"error: API returned {e.status_code}: {e.message}", file=sys.stderr)
        return 1
    except anthropic.APIConnectionError:
        print("error: could not reach the Anthropic API.", file=sys.stderr)
        return 1

    if args.json:
        text = json.dumps([d.model_dump() for d in drafts], indent=2, ensure_ascii=False) + "\n"
    else:
        parts = [(f"<!-- Draft {i} -->\n" if len(drafts) > 1 else "") + d.to_markdown() for i, d in enumerate(drafts, 1)]
        text = "\n\n".join(parts)

    if args.out:
        Path(args.out).write_text(text, encoding="utf-8")
        print(f"Wrote {len(drafts)} draft(s) to {args.out}", file=sys.stderr)
    else:
        sys.stdout.write(text)
    return 0


if __name__ == "__main__":
    sys.exit(main())
