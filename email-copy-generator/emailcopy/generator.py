"""Calls Claude to turn a brief + brand guide into an EmailDraft."""

from __future__ import annotations

from pathlib import Path

import anthropic

from .models import Brief, EmailDraft
from .prompt import build_system, build_user_message

DEFAULT_MODEL = "claude-opus-5-5"
# Claude Opus 5.5 defaults to "medium"; set it explicitly so behaviour doesn't drift.
DEFAULT_EFFORT = "medium"


class GenerationError(RuntimeError):
    """The model did not return a usable draft."""


class EmailCopyGenerator:
    def __init__(
        self,
        brand_guide: str,
        *,
        client: anthropic.Anthropic | None = None,
        model: str = DEFAULT_MODEL,
        effort: str = DEFAULT_EFFORT,
    ) -> None:
        if not brand_guide.strip():
            raise ValueError("Brand guide is empty.")
        # Zero-arg client: picks up ANTHROPIC_API_KEY or an `ant auth login` profile.
        self.client = client or anthropic.Anthropic()
        self.model = model
        self.effort = effort
        self.system = build_system(brand_guide)

    @classmethod
    def from_file(cls, brand_path: str | Path, **kwargs) -> "EmailCopyGenerator":
        return cls(Path(brand_path).read_text(encoding="utf-8"), **kwargs)

    def generate(self, brief: Brief, extra_direction: str | None = None) -> EmailDraft:
        response = self.client.beta.messages.parse(
            model=self.model,
            max_tokens=16000,
            system=self.system,
            messages=[{"role": "user", "content": build_user_message(brief.to_prompt(), extra_direction)}],
            output_format=EmailDraft,
            output_config={"effort": self.effort},
            # If a safety classifier declines the request, the API retries it on
            # Anthropic's recommended fallback model inside the same call.
            betas=["server-side-fallback-2026-07-01"],
            fallbacks="default",
        )

        if response.stop_reason == "refusal":
            details = getattr(response, "stop_details", None)
            category = getattr(details, "category", None)
            raise GenerationError(f"Claude declined this brief (category: {category}). Revise the brief and retry.")
        if response.stop_reason == "max_tokens":
            raise GenerationError("The response was cut off at max_tokens; try a shorter target length.")
        if response.parsed_output is None:
            raise GenerationError(f"No structured draft returned (stop_reason={response.stop_reason}).")
        return response.parsed_output

    def generate_variants(self, brief: Brief, n: int) -> list[EmailDraft]:
        """n independent drafts, each pushed toward a different angle."""
        angles = [
            None,
            "Take a noticeably different creative angle from the most obvious one.",
            "Lead with a concrete reader scenario or story.",
            "Make it as brief and punchy as the brand voice allows.",
        ]
        return [self.generate(brief, angles[i % len(angles)]) for i in range(n)]
