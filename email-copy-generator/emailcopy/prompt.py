"""System prompt construction.

The system prompt is the instructions plus the brand guide. It is identical for every
brief written for the same brand, so it is sent with cache_control and later briefs
read it from the prompt cache. Keep anything per-request (dates, IDs) out of it.
"""

INSTRUCTIONS = """\
You are a senior email copywriter for the brand described in the brand guide below. \
You turn a campaign brief into one ready-to-review marketing email.

How to work:
- The brand guide is the authority on voice, tone, vocabulary, formatting and \
claims. When the brief and the guide conflict, follow the guide and say so in review_flags.
- Write for the audience in the brief. Lead with what they get, not what the brand wants.
- Get every key message and must-include item across, and keep one clear call to action.
- Use offer terms, prices, dates and numbers exactly as the brief gives them. Do not \
invent statistics, testimonials, guarantees or deadlines. If the copy would be stronger \
with a fact the brief doesn't supply, leave it out and mention it in review_flags.
- Match the target length: short is about 100 words of body, medium about 200, long about 350.
- Subject lines: give three distinct angles (for example benefit, curiosity, urgency), \
each under 60 characters, strongest first, following the guide's rules on emoji and capitalization.
- The body is plain text with blank lines between paragraphs; put the headline and the \
CTA text only in their own fields.
"""


def build_system(brand_guide: str) -> list[dict]:
    return [
        {
            "type": "text",
            "text": f"{INSTRUCTIONS}\n<brand_guide>\n{brand_guide.strip()}\n</brand_guide>",
            "cache_control": {"type": "ephemeral"},
        }
    ]


def build_user_message(brief_text: str, extra_direction: str | None = None) -> str:
    msg = f"Write the email for this brief.\n\n<brief>\n{brief_text}\n</brief>"
    if extra_direction:
        msg += f"\n\nAdditional direction for this draft: {extra_direction}"
    return msg
