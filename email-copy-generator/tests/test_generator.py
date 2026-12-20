"""Offline tests: the Anthropic client is replaced with a stub, so no API calls are made."""

from pathlib import Path
from types import SimpleNamespace

import pytest

from emailcopy import Brief, EmailCopyGenerator, EmailDraft, GenerationError
from emailcopy.cli import main

ROOT = Path(__file__).resolve().parent.parent
DRAFT = EmailDraft(
    subject_lines=["Winter blend is back", "Dark cherry, cocoa, orange peel", "400 bags, then it's gone"],
    preheader="Add it to your next box. 15% off with WINTER15.",
    headline="The winter blend is back",
    body="Huila meets Guji.\n\nUse code WINTER15 until January 15.\n\n— The Fernleaf roasters",
    cta_text="Add to my box",
    brand_notes=["Used 'roasted to order'"],
    review_flags=[],
)


class StubMessages:
    def __init__(self, stop_reason="end_turn", parsed=DRAFT):
        self.calls = []
        self.stop_reason, self.parsed = stop_reason, parsed

    def parse(self, **kwargs):
        self.calls.append(kwargs)
        return SimpleNamespace(stop_reason=self.stop_reason, parsed_output=self.parsed,
                               stop_details=SimpleNamespace(category="other"))


def make_gen(**stub_kwargs):
    stub = StubMessages(**stub_kwargs)
    client = SimpleNamespace(beta=SimpleNamespace(messages=stub))
    return EmailCopyGenerator.from_file(ROOT / "brands/example-brand.md", client=client), stub


def test_brief_loads_and_renders():
    brief = Brief.from_toml(ROOT / "briefs/example-brief.toml")
    text = brief.to_prompt()
    assert "WINTER15" in text and "Call to action:" in text


def test_request_shape():
    gen, stub = make_gen()
    draft = gen.generate(Brief.from_toml(ROOT / "briefs/example-brief.toml"))
    assert draft == DRAFT
    call = stub.calls[0]
    assert call["model"] == "claude-opus-5-5"
    assert call["output_format"] is EmailDraft
    assert call["output_config"] == {"effort": "medium"}
    assert call["fallbacks"] == "default"
    system = call["system"][0]
    assert "Fernleaf" in system["text"] and system["cache_control"] == {"type": "ephemeral"}
    assert "WINTER15" in call["messages"][0]["content"]


def test_system_prompt_is_identical_across_briefs():
    gen, stub = make_gen()
    brief = Brief.from_toml(ROOT / "briefs/example-brief.toml")
    gen.generate_variants(brief, 3)
    assert len(stub.calls) == 3
    assert all(c["system"] == stub.calls[0]["system"] for c in stub.calls)


@pytest.mark.parametrize("stop_reason", ["refusal", "max_tokens"])
def test_bad_stop_reasons_raise(stop_reason):
    gen, _ = make_gen(stop_reason=stop_reason)
    with pytest.raises(GenerationError):
        gen.generate(Brief.from_toml(ROOT / "briefs/example-brief.toml"))


def test_markdown_output():
    md = DRAFT.to_markdown()
    assert md.startswith("## Subject lines") and "**[Add to my box]**" in md


def test_cli_missing_file_returns_2(capsys):
    assert main(["nope.toml", "--brand", "nope.md"]) == 2
