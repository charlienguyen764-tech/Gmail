"""Generate on-brand email copy from briefs with Claude."""

from .generator import EmailCopyGenerator, GenerationError
from .models import Brief, EmailDraft

__all__ = ["Brief", "EmailDraft", "EmailCopyGenerator", "GenerationError"]
