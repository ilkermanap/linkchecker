"""Async web crawler for checking links."""

import asyncio
import time
from datetime import datetime
from urllib.parse import urlparse

import httpx

from models import CrawlResult, CrawlStats, Link, LinkResult, LinkStatus, LinkType
from parser import extract_links, is_html_content


class AsyncCrawler:
    """Async web crawler that checks all links on a website."""

    def __init__(
        self,
        base_url: str,
        concurrency: int = 10,
        timeout: float = 10.0,
        max_depth: int | None = None,
        max_retries: int = 3,
        user_agent: str = "LinkChecker/1.0"
    ):
        """Initialize the crawler.

        Args:
            base_url: Starting URL to crawl
            concurrency: Maximum concurrent requests
            timeout: Request timeout in seconds
            max_depth: Maximum crawl depth (None for unlimited)
            max_retries: Maximum retry attempts for failed requests
            user_agent: User agent string for requests
        """
        self.base_url = base_url.rstrip('/')
        self.base_domain = urlparse(base_url).netloc.lower()
        self.concurrency = concurrency
        self.timeout = timeout
        self.max_depth = max_depth
        self.max_retries = max_retries
        self.user_agent = user_agent

        # State tracking
        self.visited_urls: set[str] = set()
        self.checked_urls: set[str] = set()
        self.results: list[LinkResult] = []
        self.stats = CrawlStats()

        # Synchronization
        self.semaphore: asyncio.Semaphore | None = None
        self.lock = asyncio.Lock()

        # Callbacks
        self.on_result: callable | None = None

    async def check_url(
        self,
        client: httpx.AsyncClient,
        link: Link
    ) -> LinkResult:
        """Check if a URL is accessible.

        Args:
            client: HTTP client to use
            link: Link to check

        Returns:
            LinkResult with check outcome
        """
        start_time = time.time()
        status = LinkStatus.OK
        status_code = None
        error = None

        for attempt in range(self.max_retries):
            try:
                # Use HEAD for non-page resources, GET for pages
                if link.link_type == LinkType.PAGE:
                    response = await client.get(
                        link.url,
                        follow_redirects=True,
                        timeout=self.timeout
                    )
                else:
                    response = await client.head(
                        link.url,
                        follow_redirects=True,
                        timeout=self.timeout
                    )

                status_code = response.status_code

                if status_code >= 400:
                    status = LinkStatus.BROKEN
                else:
                    status = LinkStatus.OK

                break  # Success, no need to retry

            except httpx.TimeoutException:
                if attempt == self.max_retries - 1:
                    status = LinkStatus.TIMEOUT
                    error = "Request timed out"
                else:
                    await asyncio.sleep(2 ** attempt)  # Exponential backoff

            except httpx.RequestError as e:
                if attempt == self.max_retries - 1:
                    status = LinkStatus.ERROR
                    error = str(e)[:200]
                else:
                    await asyncio.sleep(2 ** attempt)

            except Exception as e:
                status = LinkStatus.ERROR
                error = str(e)[:200]
                break

        response_time = time.time() - start_time

        return LinkResult(
            url=link.url,
            source_page=link.source_page,
            link_type=link.link_type,
            status=status,
            status_code=status_code,
            error=error,
            response_time=response_time,
            anchor_text=link.anchor_text,
            # Copy element details from Link
            html_tag=link.html_tag,
            tag_name=link.tag_name,
            attribute=link.attribute,
            line_number=link.line_number,
            parent_context=link.parent_context,
            element_id=link.element_id,
            element_classes=link.element_classes
        )

    async def crawl_page(
        self,
        client: httpx.AsyncClient,
        url: str,
        depth: int = 0
    ) -> list[Link]:
        """Crawl a page and extract links.

        Args:
            client: HTTP client to use
            url: URL to crawl
            depth: Current crawl depth

        Returns:
            List of links found on the page
        """
        if self.max_depth is not None and depth > self.max_depth:
            return []

        try:
            response = await client.get(
                url,
                follow_redirects=True,
                timeout=self.timeout
            )

            if not is_html_content(response.headers.get('content-type')):
                return []

            if response.status_code >= 400:
                return []

            html = response.text
            return extract_links(html, url, self.base_url)

        except Exception:
            return []

    async def process_link(
        self,
        client: httpx.AsyncClient,
        link: Link,
        depth: int,
        queue: asyncio.Queue
    ):
        """Process a single link: check it and optionally crawl if it's a page.

        Args:
            client: HTTP client to use
            link: Link to process
            depth: Current crawl depth
            queue: Queue for new links to process
        """
        async with self.semaphore:
            # Check if already processed
            async with self.lock:
                if link.url in self.checked_urls:
                    return
                self.checked_urls.add(link.url)

            # Check the link
            result = await self.check_url(client, link)

            # Store result
            async with self.lock:
                self.results.append(result)
                self.stats.checked_links += 1
                if result.is_broken:
                    self.stats.broken_links += 1

            # Notify callback
            if self.on_result:
                self.on_result(result)

            # If it's a successful page link, crawl it for more links
            if (
                link.link_type == LinkType.PAGE
                and result.status == LinkStatus.OK
                and link.url not in self.visited_urls
            ):
                async with self.lock:
                    if link.url in self.visited_urls:
                        return
                    self.visited_urls.add(link.url)
                    self.stats.total_pages += 1

                # Crawl the page for more links
                new_links = await self.crawl_page(client, link.url, depth)

                for new_link in new_links:
                    async with self.lock:
                        if new_link.url not in self.checked_urls:
                            self.stats.total_links += 1
                            await queue.put((new_link, depth + 1))

    async def crawl(self) -> CrawlResult:
        """Start crawling from the base URL.

        Returns:
            CrawlResult with all findings
        """
        self.stats = CrawlStats()
        self.visited_urls.clear()
        self.checked_urls.clear()
        self.results.clear()

        self.semaphore = asyncio.Semaphore(self.concurrency)
        queue: asyncio.Queue = asyncio.Queue()

        headers = {
            'User-Agent': self.user_agent,
            'Accept': 'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
            'Accept-Language': 'en-US,en;q=0.5',
        }

        async with httpx.AsyncClient(headers=headers) as client:
            # Start with the base URL
            initial_link = Link(
                url=self.base_url,
                source_page="",
                link_type=LinkType.PAGE,
                anchor_text=""
            )
            await queue.put((initial_link, 0))
            self.stats.total_links = 1

            # Process queue
            active_tasks: set[asyncio.Task] = set()

            while not queue.empty() or active_tasks:
                # Start new tasks from queue
                while not queue.empty() and len(active_tasks) < self.concurrency * 2:
                    try:
                        link, depth = queue.get_nowait()
                        task = asyncio.create_task(
                            self.process_link(client, link, depth, queue)
                        )
                        active_tasks.add(task)
                        task.add_done_callback(active_tasks.discard)
                    except asyncio.QueueEmpty:
                        break

                if active_tasks:
                    # Wait for at least one task to complete
                    done, _ = await asyncio.wait(
                        active_tasks,
                        timeout=0.1,
                        return_when=asyncio.FIRST_COMPLETED
                    )

                    # Handle any exceptions
                    for task in done:
                        if task.exception():
                            pass  # Log if needed

                await asyncio.sleep(0.01)  # Small delay to prevent tight loop

        self.stats.end_time = datetime.now()

        return CrawlResult(
            base_url=self.base_url,
            stats=self.stats,
            results=self.results
        )
