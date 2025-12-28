"""Data models for link checker."""

from dataclasses import dataclass, field
from datetime import datetime
from enum import Enum


class LinkType(str, Enum):
    """Type of link found on a page."""
    PAGE = "page"
    IMAGE = "image"
    CSS = "css"
    SCRIPT = "script"
    OTHER = "other"


class LinkStatus(str, Enum):
    """Status of a checked link."""
    OK = "ok"
    BROKEN = "broken"
    TIMEOUT = "timeout"
    ERROR = "error"
    SKIPPED = "skipped"


@dataclass
class Link:
    """A link found on a page."""
    url: str
    source_page: str
    link_type: LinkType
    anchor_text: str = ""
    # Detailed element info
    html_tag: str = ""           # Full HTML tag (e.g., <a href="..." class="btn">)
    tag_name: str = ""           # Tag name (a, img, link, script)
    attribute: str = ""          # Attribute containing URL (href, src, srcset)
    line_number: int | None = None  # Line number in source HTML
    parent_context: str = ""     # Parent element context
    element_id: str = ""         # Element's id attribute if exists
    element_classes: str = ""    # Element's class attribute


@dataclass
class LinkResult:
    """Result of checking a link."""
    url: str
    source_page: str
    link_type: LinkType
    status: LinkStatus
    status_code: int | None = None
    error: str | None = None
    response_time: float = 0.0
    anchor_text: str = ""
    # Detailed element info
    html_tag: str = ""           # Full HTML tag
    tag_name: str = ""           # Tag name (a, img, link, script)
    attribute: str = ""          # Attribute containing URL (href, src, srcset)
    line_number: int | None = None  # Line number in source HTML
    parent_context: str = ""     # Parent element context
    element_id: str = ""         # Element's id attribute
    element_classes: str = ""    # Element's class attribute

    @property
    def is_broken(self) -> bool:
        """Check if this link is broken."""
        if self.status in (LinkStatus.BROKEN, LinkStatus.TIMEOUT, LinkStatus.ERROR):
            return True
        if self.status_code and self.status_code >= 400:
            return True
        return False


@dataclass
class CrawlStats:
    """Statistics for a crawl session."""
    start_time: datetime = field(default_factory=datetime.now)
    end_time: datetime | None = None
    total_pages: int = 0
    total_links: int = 0
    checked_links: int = 0
    broken_links: int = 0
    skipped_links: int = 0

    @property
    def duration(self) -> float:
        """Get crawl duration in seconds."""
        if self.end_time:
            return (self.end_time - self.start_time).total_seconds()
        return (datetime.now() - self.start_time).total_seconds()

    @property
    def success_rate(self) -> float:
        """Get success rate as percentage."""
        if self.checked_links == 0:
            return 0.0
        return ((self.checked_links - self.broken_links) / self.checked_links) * 100


@dataclass
class CrawlResult:
    """Complete result of a crawl session."""
    base_url: str
    stats: CrawlStats
    results: list[LinkResult] = field(default_factory=list)

    @property
    def broken_links(self) -> list[LinkResult]:
        """Get only broken links."""
        return [r for r in self.results if r.is_broken]

    @property
    def ok_links(self) -> list[LinkResult]:
        """Get only successful links."""
        return [r for r in self.results if not r.is_broken]
