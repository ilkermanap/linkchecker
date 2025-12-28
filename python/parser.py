"""HTML parser for extracting links and resources."""

import re
from urllib.parse import urljoin, urlparse, urlunparse

from bs4 import BeautifulSoup, Tag

from models import Link, LinkType


def get_element_info(tag: Tag, attribute: str) -> dict:
    """Extract detailed information about an HTML element.

    Args:
        tag: BeautifulSoup tag object
        attribute: The attribute containing the URL (href, src, etc.)

    Returns:
        Dictionary with element details
    """
    # Get the opening tag HTML (without content)
    tag_str = str(tag)
    # Limit tag HTML to first 500 chars to avoid huge inline content
    if '>' in tag_str:
        opening_tag = tag_str[:tag_str.index('>') + 1]
        if len(opening_tag) > 500:
            opening_tag = opening_tag[:500] + '...'
    else:
        opening_tag = tag_str[:500]

    # Get parent context
    parent = tag.parent
    parent_context = ""
    if parent and parent.name:
        parent_id = parent.get('id', '')
        parent_class = ' '.join(parent.get('class', [])) if parent.get('class') else ''
        parent_context = f"<{parent.name}"
        if parent_id:
            parent_context += f' id="{parent_id}"'
        if parent_class:
            parent_context += f' class="{parent_class}"'
        parent_context += ">"

    # Get line number from sourceline attribute (if available)
    line_number = getattr(tag, 'sourceline', None)

    return {
        'html_tag': opening_tag,
        'tag_name': tag.name,
        'attribute': attribute,
        'line_number': line_number,
        'parent_context': parent_context,
        'element_id': tag.get('id', '') or '',
        'element_classes': ' '.join(tag.get('class', [])) if tag.get('class') else ''
    }


def normalize_url(url: str, base_url: str) -> str | None:
    """Normalize a URL, converting relative to absolute.

    Args:
        url: The URL to normalize (can be relative or absolute)
        base_url: The base URL to resolve relative URLs against

    Returns:
        Normalized absolute URL, or None if invalid
    """
    if not url or url.startswith(('javascript:', 'mailto:', 'tel:', 'data:')):
        return None

    url = url.strip()

    # Handle protocol-relative URLs
    if url.startswith('//'):
        parsed_base = urlparse(base_url)
        url = f"{parsed_base.scheme}:{url}"

    # Convert relative to absolute
    absolute_url = urljoin(base_url, url)

    # Parse and normalize
    parsed = urlparse(absolute_url)

    # Skip non-http(s) URLs
    if parsed.scheme not in ('http', 'https'):
        return None

    # Remove fragment
    normalized = urlunparse((
        parsed.scheme,
        parsed.netloc.lower(),
        parsed.path or '/',
        parsed.params,
        parsed.query,
        ''  # Remove fragment
    ))

    return normalized


def is_same_domain(url: str, base_url: str) -> bool:
    """Check if URL is on the same domain as base URL.

    Args:
        url: URL to check
        base_url: Base URL to compare against

    Returns:
        True if same domain, False otherwise
    """
    parsed_url = urlparse(url)
    parsed_base = urlparse(base_url)

    return parsed_url.netloc.lower() == parsed_base.netloc.lower()


def extract_links(html: str, page_url: str, base_domain: str) -> list[Link]:
    """Extract all links from HTML content.

    Args:
        html: HTML content to parse
        page_url: URL of the page being parsed
        base_domain: Base domain URL for filtering internal links

    Returns:
        List of Link objects found on the page
    """
    links: list[Link] = []
    seen_urls: set[str] = set()

    soup = BeautifulSoup(html, 'lxml')

    # Extract <a href> links
    for tag in soup.find_all('a', href=True):
        url = normalize_url(tag['href'], page_url)
        if url and url not in seen_urls:
            # Only include internal links
            if is_same_domain(url, base_domain):
                seen_urls.add(url)
                anchor_text = tag.get_text(strip=True)[:100]  # Limit anchor text
                elem_info = get_element_info(tag, 'href')
                links.append(Link(
                    url=url,
                    source_page=page_url,
                    link_type=LinkType.PAGE,
                    anchor_text=anchor_text,
                    **elem_info
                ))

    # Extract <img src> images
    for tag in soup.find_all('img', src=True):
        url = normalize_url(tag['src'], page_url)
        if url and url not in seen_urls:
            if is_same_domain(url, base_domain):
                seen_urls.add(url)
                alt_text = tag.get('alt', '')[:100]
                elem_info = get_element_info(tag, 'src')
                links.append(Link(
                    url=url,
                    source_page=page_url,
                    link_type=LinkType.IMAGE,
                    anchor_text=alt_text,
                    **elem_info
                ))

    # Extract <img srcset> images
    for tag in soup.find_all('img', srcset=True):
        srcset = tag['srcset']
        elem_info = get_element_info(tag, 'srcset')
        for part in srcset.split(','):
            src = part.strip().split()[0] if part.strip() else None
            if src:
                url = normalize_url(src, page_url)
                if url and url not in seen_urls:
                    if is_same_domain(url, base_domain):
                        seen_urls.add(url)
                        links.append(Link(
                            url=url,
                            source_page=page_url,
                            link_type=LinkType.IMAGE,
                            anchor_text="",
                            **elem_info
                        ))

    # Extract <link href> (CSS, favicon, etc.)
    for tag in soup.find_all('link', href=True):
        url = normalize_url(tag['href'], page_url)
        if url and url not in seen_urls:
            if is_same_domain(url, base_domain):
                seen_urls.add(url)
                elem_info = get_element_info(tag, 'href')
                links.append(Link(
                    url=url,
                    source_page=page_url,
                    link_type=LinkType.CSS,
                    anchor_text="",
                    **elem_info
                ))

    # Extract <script src>
    for tag in soup.find_all('script', src=True):
        url = normalize_url(tag['src'], page_url)
        if url and url not in seen_urls:
            if is_same_domain(url, base_domain):
                seen_urls.add(url)
                elem_info = get_element_info(tag, 'src')
                links.append(Link(
                    url=url,
                    source_page=page_url,
                    link_type=LinkType.SCRIPT,
                    anchor_text="",
                    **elem_info
                ))

    # Extract background images from style attributes
    for tag in soup.find_all(style=True):
        style = tag['style']
        if 'url(' in style:
            urls = re.findall(r'url\(["\']?([^"\'()]+)["\']?\)', style)
            elem_info = get_element_info(tag, 'style')
            for u in urls:
                url = normalize_url(u, page_url)
                if url and url not in seen_urls:
                    if is_same_domain(url, base_domain):
                        seen_urls.add(url)
                        links.append(Link(
                            url=url,
                            source_page=page_url,
                            link_type=LinkType.IMAGE,
                            anchor_text="",
                            **elem_info
                        ))

    return links


def is_html_content(content_type: str | None) -> bool:
    """Check if content type indicates HTML content.

    Args:
        content_type: Content-Type header value

    Returns:
        True if HTML content, False otherwise
    """
    if not content_type:
        return False
    return 'text/html' in content_type.lower()
