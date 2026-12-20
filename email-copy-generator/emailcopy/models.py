"""Input (brief) and output (draft) data models."""

from __future__ import annotations

import tomllib
from pathlib import Path

from pydantic import BaseModel, Field


class Brief(BaseModel):
    """What the marketer wants this email to do. Loaded from a TOML file."""

    campaign: str = Field(description="Campaign or email name.")
    goal: str = Field(description="What the email should get the reader to do or feel.")
    audience: str = Field(description="Who receives it and what they care about.")
    key_messages: list[str] = Field(default_factory=list, description="Points that must come across.")
    call_to_action: str = Field(description="The single action the reader should take.")
    cta_url: str | None = None
    offer: str | None = Field(default=None, description="Discount, deadline or other offer details, verbatim.")
    email_type: str = Field(default="promotional", description="promotional, newsletter, onboarding, announcement...")
    length: str = Field(default="short", description="short (~100 words), medium (~200), long (~350).")
    must_include: list[str] = Field(default_factory=list, description="Exact phrases or facts to include.")
    avoid: list[str] = Field(default_factory=list, description="Campaign-specific things to leave out.")
    notes: str | None = None

    @classmethod
    def from_toml(cls, path: str | Path) -> "Brief":
        with open(path, "rb") as f:
            return cls.model_validate(tomllib.load(f))

    def to_prompt(self) -> str:
        """Render the brief as labelled sections for the user turn."""
        lines = [
            f"Campaign: {self.campaign}",
            f"Email type: {self.email_type}",
            f"Target length: {self.length}",
            f"Goal: {self.goal}",
            f"Audience: {self.audience}",
            f"Call to action: {self.call_to_action}",
        ]
        if self.cta_url:
            lines.append(f"CTA URL: {self.cta_url}")
        if self.offer:
            lines.append(f"Offer (use these terms exactly): {self.offer}")
        for label, items in (
            ("Key messages", self.key_messages),
            ("Must include", self.must_include),
            ("Avoid in this email", self.avoid),
        ):
            if items:
                lines.append(f"{label}:")
                lines.extend(f"- {item}" for item in items)
        if self.notes:
            lines.append(f"Notes: {self.notes}")
        return "\n".join(lines)


class EmailDraft(BaseModel):
    """One finished email, returned by Claude as structured output."""

    subject_lines: list[str] = Field(description="3 subject line options, strongest first, each under 60 characters.")
    preheader: str = Field(description="Preview text shown after the subject, under 100 characters.")
    headline: str = Field(description="Headline at the top of the email body.")
    body: str = Field(description="Email body in plain text with blank lines between paragraphs. No headline, no CTA button text.")
    cta_text: str = Field(description="Button or link text for the call to action, 2-5 words.")
    brand_notes: list[str] = Field(description="Short notes on how the copy applies the brand guide (voice, terms used).")
    review_flags: list[str] = Field(description="Claims, numbers, or wording a human should verify before sending. Empty if none.")

    def to_markdown(self) -> str:
        out = ["## Subject lines"]
        out += [f"{i}. {s}" for i, s in enumerate(self.subject_lines, 1)]
        out += ["", f"**Preheader:** {self.preheader}", "", f"# {self.headline}", "", self.body, "", f"**[{self.cta_text}]**"]
        out += ["", "---", "### Brand notes"] + [f"- {n}" for n in self.brand_notes]
        if self.review_flags:
            out += ["", "### Check before sending"] + [f"- {f}" for f in self.review_flags]
        return "\n".join(out) + "\n"
