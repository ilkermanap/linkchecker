"""Report generators for link check results."""

import json
from datetime import datetime
from pathlib import Path

from jinja2 import Template
from rich.console import Console
from rich.progress import (
    BarColumn,
    MofNCompleteColumn,
    Progress,
    SpinnerColumn,
    TaskProgressColumn,
    TextColumn,
    TimeElapsedColumn,
)
from rich.table import Table

from models import CrawlResult, LinkResult, LinkStatus, LinkType


class ConsoleReporter:
    """Reports results to the console using rich."""

    def __init__(self, verbose: bool = False):
        """Initialize console reporter.

        Args:
            verbose: If True, show all links; if False, show only broken
        """
        self.console = Console()
        self.verbose = verbose
        self.progress: Progress | None = None
        self.task_id = None

    def create_progress(self) -> Progress:
        """Create and return a progress bar."""
        self.progress = Progress(
            SpinnerColumn(),
            TextColumn("[bold blue]{task.description}"),
            BarColumn(),
            MofNCompleteColumn(),
            TaskProgressColumn(),
            TimeElapsedColumn(),
            console=self.console,
            transient=False,
        )
        return self.progress

    def start_progress(self, total: int | None = None):
        """Start the progress bar."""
        if self.progress:
            self.task_id = self.progress.add_task(
                "Checking links...",
                total=total
            )

    def update_progress(self, result: LinkResult):
        """Update progress with a new result."""
        if self.progress and self.task_id is not None:
            self.progress.update(self.task_id, advance=1)

            # Show broken links immediately
            if result.is_broken:
                status_icon = "[red]X[/red]"
                self.progress.console.print(
                    f"  {status_icon} {result.status_code or result.status.value}: "
                    f"[dim]{result.url}[/dim]"
                )

    def set_progress_total(self, total: int):
        """Update the total for progress bar."""
        if self.progress and self.task_id is not None:
            self.progress.update(self.task_id, total=total)

    def print_summary(self, result: CrawlResult):
        """Print a summary of the crawl results."""
        self.console.print()
        self.console.print("[bold]Crawl Summary[/bold]")
        self.console.print("=" * 50)

        stats = result.stats

        # Stats table
        stats_table = Table(show_header=False, box=None)
        stats_table.add_column("Metric", style="dim")
        stats_table.add_column("Value")

        stats_table.add_row("Base URL", result.base_url)
        stats_table.add_row("Pages crawled", str(stats.total_pages))
        stats_table.add_row("Links checked", str(stats.checked_links))
        stats_table.add_row(
            "Broken links",
            f"[red]{stats.broken_links}[/red]" if stats.broken_links > 0 else "[green]0[/green]"
        )
        stats_table.add_row("Success rate", f"{stats.success_rate:.1f}%")
        stats_table.add_row("Duration", f"{stats.duration:.2f}s")

        self.console.print(stats_table)
        self.console.print()

    def print_broken_links(self, result: CrawlResult):
        """Print table of broken links."""
        broken = result.broken_links

        if not broken:
            self.console.print("[green]No broken links found![/green]")
            return

        self.console.print(f"[bold red]Found {len(broken)} broken links:[/bold red]")
        self.console.print()

        for i, link in enumerate(broken, 1):
            status = str(link.status_code) if link.status_code else link.status.value

            self.console.print(f"[bold red]#{i}[/bold red] [red]{status}[/red] - {link.url}")
            self.console.print()

            # Element details table
            details = Table(show_header=False, box=None, padding=(0, 2))
            details.add_column("Label", style="dim", width=15)
            details.add_column("Value")

            details.add_row("Source Page", f"[blue]{link.source_page}[/blue]")

            if link.line_number:
                details.add_row("Line Number", f"[yellow]{link.line_number}[/yellow]")

            details.add_row("Element", f"[cyan]<{link.tag_name}>[/cyan] [{link.attribute}]")

            if link.element_id:
                details.add_row("Element ID", f"#{link.element_id}")

            if link.element_classes:
                details.add_row("CSS Classes", link.element_classes)

            if link.anchor_text:
                details.add_row("Link Text", link.anchor_text[:80])

            if link.parent_context:
                details.add_row("Parent", f"[dim]{link.parent_context}[/dim]")

            if link.html_tag:
                # Truncate long HTML tags
                html_display = link.html_tag[:120] + "..." if len(link.html_tag) > 120 else link.html_tag
                details.add_row("HTML Tag", f"[dim]{html_display}[/dim]")

            if link.error:
                details.add_row("Error", f"[red]{link.error}[/red]")

            self.console.print(details)
            self.console.print("-" * 60)
            self.console.print()

    def print_all_links(self, result: CrawlResult):
        """Print table of all links."""
        if not self.verbose:
            return

        self.console.print()
        self.console.print(f"[bold]All {len(result.results)} links:[/bold]")
        self.console.print()

        table = Table(show_header=True, header_style="bold")
        table.add_column("Status", width=8)
        table.add_column("Type", width=8)
        table.add_column("Time", width=8)
        table.add_column("URL", overflow="fold")

        for link in result.results:
            if link.status_code:
                status = str(link.status_code)
            else:
                status = link.status.value

            if link.is_broken:
                status_style = "red"
            else:
                status_style = "green"

            table.add_row(
                f"[{status_style}]{status}[/{status_style}]",
                link.link_type.value,
                f"{link.response_time:.2f}s",
                link.url
            )

        self.console.print(table)

    def report(self, result: CrawlResult):
        """Generate full console report."""
        self.print_summary(result)
        self.print_broken_links(result)
        self.print_all_links(result)


class JSONReporter:
    """Reports results as JSON."""

    def __init__(self, output_path: str | Path):
        """Initialize JSON reporter.

        Args:
            output_path: Path to write JSON file
        """
        self.output_path = Path(output_path)

    def report(self, result: CrawlResult) -> Path:
        """Generate JSON report.

        Args:
            result: Crawl result to report

        Returns:
            Path to generated report
        """
        data = {
            "meta": {
                "base_url": result.base_url,
                "generated_at": datetime.now().isoformat(),
                "generator": "LinkChecker/1.0"
            },
            "stats": {
                "total_pages": result.stats.total_pages,
                "total_links": result.stats.total_links,
                "checked_links": result.stats.checked_links,
                "broken_links": result.stats.broken_links,
                "success_rate": round(result.stats.success_rate, 2),
                "duration_seconds": round(result.stats.duration, 2)
            },
            "broken_links": [
                {
                    "url": r.url,
                    "source_page": r.source_page,
                    "link_type": r.link_type.value,
                    "status_code": r.status_code,
                    "status": r.status.value,
                    "error": r.error,
                    "response_time": round(r.response_time, 3),
                    "anchor_text": r.anchor_text,
                    "element": {
                        "tag_name": r.tag_name,
                        "attribute": r.attribute,
                        "line_number": r.line_number,
                        "html_tag": r.html_tag,
                        "element_id": r.element_id,
                        "element_classes": r.element_classes,
                        "parent_context": r.parent_context
                    }
                }
                for r in result.broken_links
            ],
            "all_links": [
                {
                    "url": r.url,
                    "source_page": r.source_page,
                    "link_type": r.link_type.value,
                    "status_code": r.status_code,
                    "status": r.status.value,
                    "error": r.error,
                    "response_time": round(r.response_time, 3),
                    "element": {
                        "tag_name": r.tag_name,
                        "attribute": r.attribute,
                        "line_number": r.line_number
                    }
                }
                for r in result.results
            ]
        }

        self.output_path.parent.mkdir(parents=True, exist_ok=True)
        with open(self.output_path, 'w', encoding='utf-8') as f:
            json.dump(data, f, indent=2, ensure_ascii=False)

        return self.output_path


class HTMLReporter:
    """Reports results as HTML."""

    def __init__(self, output_path: str | Path, template_path: str | Path | None = None):
        """Initialize HTML reporter.

        Args:
            output_path: Path to write HTML file
            template_path: Optional custom template path
        """
        self.output_path = Path(output_path)
        self.template_path = Path(template_path) if template_path else None

    def _get_template(self) -> Template:
        """Get the Jinja2 template."""
        if self.template_path and self.template_path.exists():
            template_str = self.template_path.read_text(encoding='utf-8')
        else:
            # Use default template from templates directory
            default_path = Path(__file__).parent / 'templates' / 'report.html'
            if default_path.exists():
                template_str = default_path.read_text(encoding='utf-8')
            else:
                template_str = self._get_fallback_template()

        return Template(template_str)

    def _get_fallback_template(self) -> str:
        """Get a simple fallback template."""
        return """
<!DOCTYPE html>
<html>
<head>
    <title>Link Check Report - {{ base_url }}</title>
    <style>
        body { font-family: sans-serif; margin: 20px; }
        .broken { color: red; }
        .ok { color: green; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background: #f4f4f4; }
    </style>
</head>
<body>
    <h1>Link Check Report</h1>
    <p>Base URL: {{ base_url }}</p>
    <p>Generated: {{ generated_at }}</p>
    <h2>Summary</h2>
    <ul>
        <li>Pages crawled: {{ stats.total_pages }}</li>
        <li>Links checked: {{ stats.checked_links }}</li>
        <li>Broken links: <span class="broken">{{ stats.broken_links }}</span></li>
        <li>Success rate: {{ stats.success_rate }}%</li>
    </ul>
    <h2>Broken Links</h2>
    <table>
        <tr><th>Status</th><th>Type</th><th>URL</th><th>Source</th><th>Error</th></tr>
        {% for link in broken_links %}
        <tr class="broken">
            <td>{{ link.status_code or link.status }}</td>
            <td>{{ link.link_type }}</td>
            <td>{{ link.url }}</td>
            <td>{{ link.source_page }}</td>
            <td>{{ link.error or '' }}</td>
        </tr>
        {% endfor %}
    </table>
</body>
</html>
"""

    def report(self, result: CrawlResult) -> Path:
        """Generate HTML report.

        Args:
            result: Crawl result to report

        Returns:
            Path to generated report
        """
        template = self._get_template()

        html = template.render(
            base_url=result.base_url,
            generated_at=datetime.now().strftime("%Y-%m-%d %H:%M:%S"),
            stats={
                "total_pages": result.stats.total_pages,
                "checked_links": result.stats.checked_links,
                "broken_links": result.stats.broken_links,
                "success_rate": f"{result.stats.success_rate:.1f}",
                "duration": f"{result.stats.duration:.2f}"
            },
            broken_links=[
                {
                    "url": r.url,
                    "source_page": r.source_page,
                    "link_type": r.link_type.value,
                    "status_code": r.status_code,
                    "status": r.status.value,
                    "error": r.error,
                    "anchor_text": r.anchor_text,
                    "tag_name": r.tag_name,
                    "attribute": r.attribute,
                    "line_number": r.line_number,
                    "html_tag": r.html_tag,
                    "element_id": r.element_id,
                    "element_classes": r.element_classes,
                    "parent_context": r.parent_context
                }
                for r in result.broken_links
            ],
            all_links=[
                {
                    "url": r.url,
                    "source_page": r.source_page,
                    "link_type": r.link_type.value,
                    "status_code": r.status_code,
                    "status": r.status.value,
                    "is_broken": r.is_broken,
                    "response_time": f"{r.response_time:.3f}",
                    "tag_name": r.tag_name,
                    "line_number": r.line_number
                }
                for r in result.results
            ]
        )

        self.output_path.parent.mkdir(parents=True, exist_ok=True)
        with open(self.output_path, 'w', encoding='utf-8') as f:
            f.write(html)

        return self.output_path
