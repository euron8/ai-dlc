"""One finding of one check. The caller decides how it is printed. Construct it by keyword; new fields get defaults."""
from dataclasses import dataclass
from typing import Optional


@dataclass(frozen=True)
class Finding:
    code: str
    message: str
    path: Optional[str] = None
    line: Optional[int] = None
    severity: str = "error"
