package main

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

var cssURLRegex = regexp.MustCompile(`url\(["']?([^"'()]+)["']?\)`)

// getElementInfo extracts detailed information about an HTML element
func getElementInfo(s *goquery.Selection, attribute string) (htmlTag, tagName, parentContext, elementID, elementClasses string, lineNumber int) {
	node := s.Get(0)
	if node == nil {
		return
	}

	tagName = node.Data

	// Get element ID and classes
	elementID, _ = s.Attr("id")
	if classes, exists := s.Attr("class"); exists {
		elementClasses = classes
	}

	// Build opening tag HTML
	var sb strings.Builder
	sb.WriteString("<")
	sb.WriteString(tagName)
	for _, attr := range node.Attr {
		sb.WriteString(" ")
		sb.WriteString(attr.Key)
		sb.WriteString(`="`)
		val := attr.Val
		if len(val) > 100 {
			val = val[:100] + "..."
		}
		sb.WriteString(html.EscapeString(val))
		sb.WriteString(`"`)
	}
	sb.WriteString(">")
	htmlTag = sb.String()
	if len(htmlTag) > 500 {
		htmlTag = htmlTag[:500] + "..."
	}

	// Get parent context
	parent := s.Parent()
	if parent.Length() > 0 {
		parentNode := parent.Get(0)
		if parentNode != nil && parentNode.Type == html.ElementNode {
			var psb strings.Builder
			psb.WriteString("<")
			psb.WriteString(parentNode.Data)
			if pid, exists := parent.Attr("id"); exists && pid != "" {
				psb.WriteString(` id="`)
				psb.WriteString(pid)
				psb.WriteString(`"`)
			}
			if pclass, exists := parent.Attr("class"); exists && pclass != "" {
				psb.WriteString(` class="`)
				psb.WriteString(pclass)
				psb.WriteString(`"`)
			}
			psb.WriteString(">")
			parentContext = psb.String()
		}
	}

	// Line number (approximate - goquery doesn't provide exact line numbers)
	lineNumber = 0

	return
}

// normalizeURL normalizes a URL, converting relative to absolute
func normalizeURL(rawURL, baseURL string) string {
	rawURL = strings.TrimSpace(rawURL)

	// Skip invalid URLs
	if rawURL == "" ||
		strings.HasPrefix(rawURL, "javascript:") ||
		strings.HasPrefix(rawURL, "mailto:") ||
		strings.HasPrefix(rawURL, "tel:") ||
		strings.HasPrefix(rawURL, "data:") {
		return ""
	}

	// Parse base URL
	base, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}

	// Handle protocol-relative URLs
	if strings.HasPrefix(rawURL, "//") {
		rawURL = base.Scheme + ":" + rawURL
	}

	// Parse and resolve the URL
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	resolved := base.ResolveReference(parsed)

	// Only allow http(s) URLs
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return ""
	}

	// Normalize: lowercase host, remove fragment
	resolved.Host = strings.ToLower(resolved.Host)
	resolved.Fragment = ""

	if resolved.Path == "" {
		resolved.Path = "/"
	}

	return resolved.String()
}

// isSameDomain checks if URL is on the same domain as base URL
func isSameDomain(urlStr, baseURL string) bool {
	u, err := url.Parse(urlStr)
	if err != nil {
		return false
	}

	b, err := url.Parse(baseURL)
	if err != nil {
		return false
	}

	return strings.EqualFold(u.Host, b.Host)
}

// ExtractLinks extracts all links from HTML content
func ExtractLinks(htmlContent, pageURL, baseDomain string) []*Link {
	var links []*Link
	seenURLs := make(map[string]bool)

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return links
	}

	// Extract <a href> links
	doc.Find("a[href]").Each(func(i int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if !exists {
			return
		}

		normalizedURL := normalizeURL(href, pageURL)
		if normalizedURL == "" || seenURLs[normalizedURL] {
			return
		}

		if !isSameDomain(normalizedURL, baseDomain) {
			return
		}

		seenURLs[normalizedURL] = true
		anchorText := strings.TrimSpace(s.Text())
		if len(anchorText) > 100 {
			anchorText = anchorText[:100]
		}

		htmlTag, tagName, parentContext, elementID, elementClasses, lineNumber := getElementInfo(s, "href")

		links = append(links, &Link{
			URL:            normalizedURL,
			SourcePage:     pageURL,
			LinkType:       LinkTypePage,
			AnchorText:     anchorText,
			HTMLTag:        htmlTag,
			TagName:        tagName,
			Attribute:      "href",
			LineNumber:     lineNumber,
			ParentContext:  parentContext,
			ElementID:      elementID,
			ElementClasses: elementClasses,
		})
	})

	// Extract <img src> images
	doc.Find("img[src]").Each(func(i int, s *goquery.Selection) {
		src, exists := s.Attr("src")
		if !exists {
			return
		}

		normalizedURL := normalizeURL(src, pageURL)
		if normalizedURL == "" || seenURLs[normalizedURL] {
			return
		}

		if !isSameDomain(normalizedURL, baseDomain) {
			return
		}

		seenURLs[normalizedURL] = true
		altText, _ := s.Attr("alt")
		if len(altText) > 100 {
			altText = altText[:100]
		}

		htmlTag, tagName, parentContext, elementID, elementClasses, lineNumber := getElementInfo(s, "src")

		links = append(links, &Link{
			URL:            normalizedURL,
			SourcePage:     pageURL,
			LinkType:       LinkTypeImage,
			AnchorText:     altText,
			HTMLTag:        htmlTag,
			TagName:        tagName,
			Attribute:      "src",
			LineNumber:     lineNumber,
			ParentContext:  parentContext,
			ElementID:      elementID,
			ElementClasses: elementClasses,
		})
	})

	// Extract <img srcset> images
	doc.Find("img[srcset]").Each(func(i int, s *goquery.Selection) {
		srcset, exists := s.Attr("srcset")
		if !exists {
			return
		}

		htmlTag, tagName, parentContext, elementID, elementClasses, lineNumber := getElementInfo(s, "srcset")

		for _, part := range strings.Split(srcset, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			fields := strings.Fields(part)
			if len(fields) == 0 {
				continue
			}
			src := fields[0]

			normalizedURL := normalizeURL(src, pageURL)
			if normalizedURL == "" || seenURLs[normalizedURL] {
				continue
			}

			if !isSameDomain(normalizedURL, baseDomain) {
				continue
			}

			seenURLs[normalizedURL] = true

			links = append(links, &Link{
				URL:            normalizedURL,
				SourcePage:     pageURL,
				LinkType:       LinkTypeImage,
				HTMLTag:        htmlTag,
				TagName:        tagName,
				Attribute:      "srcset",
				LineNumber:     lineNumber,
				ParentContext:  parentContext,
				ElementID:      elementID,
				ElementClasses: elementClasses,
			})
		}
	})

	// Extract <link href> (CSS, favicon, etc.)
	doc.Find("link[href]").Each(func(i int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if !exists {
			return
		}

		normalizedURL := normalizeURL(href, pageURL)
		if normalizedURL == "" || seenURLs[normalizedURL] {
			return
		}

		if !isSameDomain(normalizedURL, baseDomain) {
			return
		}

		seenURLs[normalizedURL] = true
		htmlTag, tagName, parentContext, elementID, elementClasses, lineNumber := getElementInfo(s, "href")

		links = append(links, &Link{
			URL:            normalizedURL,
			SourcePage:     pageURL,
			LinkType:       LinkTypeCSS,
			HTMLTag:        htmlTag,
			TagName:        tagName,
			Attribute:      "href",
			LineNumber:     lineNumber,
			ParentContext:  parentContext,
			ElementID:      elementID,
			ElementClasses: elementClasses,
		})
	})

	// Extract <script src>
	doc.Find("script[src]").Each(func(i int, s *goquery.Selection) {
		src, exists := s.Attr("src")
		if !exists {
			return
		}

		normalizedURL := normalizeURL(src, pageURL)
		if normalizedURL == "" || seenURLs[normalizedURL] {
			return
		}

		if !isSameDomain(normalizedURL, baseDomain) {
			return
		}

		seenURLs[normalizedURL] = true
		htmlTag, tagName, parentContext, elementID, elementClasses, lineNumber := getElementInfo(s, "src")

		links = append(links, &Link{
			URL:            normalizedURL,
			SourcePage:     pageURL,
			LinkType:       LinkTypeScript,
			HTMLTag:        htmlTag,
			TagName:        tagName,
			Attribute:      "src",
			LineNumber:     lineNumber,
			ParentContext:  parentContext,
			ElementID:      elementID,
			ElementClasses: elementClasses,
		})
	})

	// Extract background images from style attributes
	doc.Find("[style]").Each(func(i int, s *goquery.Selection) {
		style, exists := s.Attr("style")
		if !exists || !strings.Contains(style, "url(") {
			return
		}

		htmlTag, tagName, parentContext, elementID, elementClasses, lineNumber := getElementInfo(s, "style")

		matches := cssURLRegex.FindAllStringSubmatch(style, -1)
		for _, match := range matches {
			if len(match) < 2 {
				continue
			}

			normalizedURL := normalizeURL(match[1], pageURL)
			if normalizedURL == "" || seenURLs[normalizedURL] {
				continue
			}

			if !isSameDomain(normalizedURL, baseDomain) {
				continue
			}

			seenURLs[normalizedURL] = true

			links = append(links, &Link{
				URL:            normalizedURL,
				SourcePage:     pageURL,
				LinkType:       LinkTypeImage,
				HTMLTag:        htmlTag,
				TagName:        tagName,
				Attribute:      "style",
				LineNumber:     lineNumber,
				ParentContext:  parentContext,
				ElementID:      elementID,
				ElementClasses: elementClasses,
			})
		}
	})

	return links
}

// IsHTMLContent checks if content type indicates HTML content
func IsHTMLContent(contentType string) bool {
	return strings.Contains(strings.ToLower(contentType), "text/html")
}
