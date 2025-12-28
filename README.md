# LinkChecker

A fast, async website link checker that crawls a website and reports broken links, images, and other resources.

## Features

- **Async/Concurrent** - Fast parallel checking with configurable concurrency
- **Internal links only** - Stays within the target domain
- **Comprehensive scanning** - Checks `<a>`, `<img>`, `<link>`, `<script>` tags
- **Detailed reports** - Console, JSON, and HTML output formats
- **Element details** - Reports line numbers, HTML tags, CSS classes for broken links
- **Retry logic** - Automatic retries with exponential backoff

## Implementations

This project includes two implementations:

| Feature | Python | Go |
|---------|--------|-----|
| Directory | `python/` | `go/` |
| Concurrency | asyncio | goroutines |
| Deployment | Requires Python | Single binary |
| Best for | Quick scripts | Production use |

## Installation

### Go (Recommended)

Download the latest release from [Releases](https://github.com/ilkermanap/linkchecker/releases) or build from source:

```bash
cd go
go build -o linkcheck .
```

### Python

```bash
cd python
pip install -r requirements.txt
```

## Usage

### Go

```bash
./linkcheck https://example.com [options]

Options:
  -depth int        Maximum crawl depth (0 = unlimited)
  -concurrency int  Number of concurrent requests (default 10)
  -timeout int      Request timeout in seconds (default 10)
  -output string    Output directory for reports (default ".")
  -format string    Output formats: console,json,html (default "console,json,html")
  -verbose          Show all links, not just broken ones
  -user-agent       Custom user agent string
```

### Python

```bash
python linkcheck.py https://example.com [options]

Options:
  -d, --depth       Maximum crawl depth
  -c, --concurrency Number of concurrent requests (default 10)
  -t, --timeout     Request timeout in seconds (default 10)
  -o, --output      Output directory for reports
  -f, --format      Output formats: console,json,html
  -v, --verbose     Show all links, not just broken ones
```

## Examples

```bash
# Basic usage
./linkcheck https://example.com

# With options
./linkcheck https://example.com -concurrency 20 -depth 3 -output ./reports

# Only JSON and HTML reports
./linkcheck https://example.com -format json,html
```

## Output

### Console
Real-time progress with detailed broken link information including:
- HTTP status code
- Source page URL
- Line number in HTML
- HTML element details (tag, id, classes)
- Parent element context

### JSON
Complete machine-readable report with all links and statistics.

### HTML
Interactive report with search and filtering capabilities.

## License

GPL v3 - See LICENSE file for details.
