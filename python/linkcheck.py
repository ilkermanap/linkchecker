#!/usr/bin/env python3
"""
LinkChecker - Async web link checker tool.

Crawls a website and checks all internal links for broken references.
"""

import argparse
import asyncio
import sys
from datetime import datetime
from pathlib import Path
from urllib.parse import urlparse

from crawler import AsyncCrawler
from models import LinkResult
from reporter import ConsoleReporter, HTMLReporter, JSONReporter


def validate_url(url: str) -> str:
    """Validate and normalize the input URL."""
    if not url.startswith(('http://', 'https://')):
        url = 'https://' + url

    parsed = urlparse(url)
    if not parsed.netloc:
        raise ValueError(f"Invalid URL: {url}")

    return url


def parse_args() -> argparse.Namespace:
    """Parse command line arguments."""
    parser = argparse.ArgumentParser(
        description='Check all internal links on a website for broken references.',
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
Examples:
  %(prog)s https://example.com
  %(prog)s https://example.com --depth 3 --concurrency 20
  %(prog)s https://example.com --output ./reports --format json,html
  %(prog)s https://example.com --verbose
        """
    )

    parser.add_argument(
        'url',
        help='The URL to start checking from'
    )

    parser.add_argument(
        '-d', '--depth',
        type=int,
        default=None,
        help='Maximum crawl depth (default: unlimited)'
    )

    parser.add_argument(
        '-c', '--concurrency',
        type=int,
        default=10,
        help='Number of concurrent requests (default: 10)'
    )

    parser.add_argument(
        '-t', '--timeout',
        type=float,
        default=10.0,
        help='Request timeout in seconds (default: 10)'
    )

    parser.add_argument(
        '-o', '--output',
        type=str,
        default='.',
        help='Output directory for reports (default: current directory)'
    )

    parser.add_argument(
        '-f', '--format',
        type=str,
        default='console,json,html',
        help='Output formats: console,json,html (default: all)'
    )

    parser.add_argument(
        '-v', '--verbose',
        action='store_true',
        help='Show all links, not just broken ones'
    )

    parser.add_argument(
        '--user-agent',
        type=str,
        default='LinkChecker/1.0',
        help='User agent string for requests'
    )

    return parser.parse_args()


async def main():
    """Main entry point."""
    args = parse_args()

    # Validate URL
    try:
        url = validate_url(args.url)
    except ValueError as e:
        print(f"Error: {e}", file=sys.stderr)
        sys.exit(1)

    # Parse output formats
    formats = [f.strip().lower() for f in args.format.split(',')]
    valid_formats = {'console', 'json', 'html'}
    for fmt in formats:
        if fmt not in valid_formats:
            print(f"Error: Invalid format '{fmt}'. Valid formats: {valid_formats}", file=sys.stderr)
            sys.exit(1)

    # Setup output directory
    output_dir = Path(args.output)
    output_dir.mkdir(parents=True, exist_ok=True)

    # Create reporters
    console_reporter = ConsoleReporter(verbose=args.verbose) if 'console' in formats else None

    # Create crawler
    crawler = AsyncCrawler(
        base_url=url,
        concurrency=args.concurrency,
        timeout=args.timeout,
        max_depth=args.depth,
        user_agent=args.user_agent
    )

    # Setup progress callback
    if console_reporter:
        def on_result(result: LinkResult):
            console_reporter.update_progress(result)
            # Update total as we discover more links
            console_reporter.set_progress_total(crawler.stats.total_links)

        crawler.on_result = on_result

    # Run crawler
    print(f"\nStarting link check for: {url}")
    print(f"Concurrency: {args.concurrency}, Timeout: {args.timeout}s")
    if args.depth:
        print(f"Max depth: {args.depth}")
    print()

    if console_reporter:
        progress = console_reporter.create_progress()
        with progress:
            console_reporter.start_progress(total=1)
            result = await crawler.crawl()
    else:
        result = await crawler.crawl()

    # Generate reports
    if console_reporter:
        console_reporter.report(result)

    timestamp = datetime.now().strftime("%Y%m%d_%H%M%S")
    domain = urlparse(url).netloc.replace('.', '_')

    if 'json' in formats:
        json_path = output_dir / f"linkcheck_{domain}_{timestamp}.json"
        json_reporter = JSONReporter(json_path)
        json_reporter.report(result)
        print(f"\nJSON report saved to: {json_path}")

    if 'html' in formats:
        html_path = output_dir / f"linkcheck_{domain}_{timestamp}.html"
        html_reporter = HTMLReporter(html_path)
        html_reporter.report(result)
        print(f"HTML report saved to: {html_path}")

    # Exit with error code if broken links found
    if result.stats.broken_links > 0:
        sys.exit(1)

    sys.exit(0)


if __name__ == '__main__':
    asyncio.run(main())
