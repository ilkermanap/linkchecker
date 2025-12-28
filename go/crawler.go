package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CrawlerConfig holds crawler configuration
type CrawlerConfig struct {
	Concurrency int
	Timeout     time.Duration
	MaxDepth    int
	MaxRetries  int
	UserAgent   string
}

// DefaultCrawlerConfig returns default configuration
func DefaultCrawlerConfig() CrawlerConfig {
	return CrawlerConfig{
		Concurrency: 10,
		Timeout:     10 * time.Second,
		MaxDepth:    0, // 0 = unlimited
		MaxRetries:  3,
		UserAgent:   "LinkChecker/1.0",
	}
}

// Crawler is the async web crawler
type Crawler struct {
	config     CrawlerConfig
	baseURL    string
	baseDomain string
	client     *http.Client

	visitedURLs sync.Map
	checkedURLs sync.Map
	results     []*LinkResult
	resultsMu   sync.Mutex

	stats      CrawlStats
	statsMu    sync.Mutex
	totalLinks int64

	OnResult func(*LinkResult)
}

// NewCrawler creates a new crawler instance
func NewCrawler(baseURL string, config CrawlerConfig) (*Crawler, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	client := &http.Client{
		Timeout: config.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}

	return &Crawler{
		config:     config,
		baseURL:    strings.TrimRight(baseURL, "/"),
		baseDomain: parsed.Host,
		client:     client,
		stats:      CrawlStats{StartTime: time.Now()},
	}, nil
}

// linkTask represents a link to be checked
type linkTask struct {
	link  *Link
	depth int
}

// checkURL checks if a URL is accessible
func (c *Crawler) checkURL(ctx context.Context, link *Link) *LinkResult {
	startTime := time.Now()
	status := StatusOK
	var statusCode int
	var errMsg string

	var lastErr error
	for attempt := 0; attempt < c.config.MaxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(1<<attempt) * time.Second) // Exponential backoff
		}

		var req *http.Request
		var err error

		// Use HEAD for non-page resources, GET for pages
		if link.LinkType == LinkTypePage {
			req, err = http.NewRequestWithContext(ctx, "GET", link.URL, nil)
		} else {
			req, err = http.NewRequestWithContext(ctx, "HEAD", link.URL, nil)
		}

		if err != nil {
			lastErr = err
			continue
		}

		req.Header.Set("User-Agent", c.config.UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.5")

		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				status = StatusTimeout
				errMsg = "Request timed out"
				break
			}
			continue
		}

		statusCode = resp.StatusCode
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		if statusCode >= 400 {
			status = StatusBroken
		} else {
			status = StatusOK
		}
		lastErr = nil
		break
	}

	if lastErr != nil {
		if status != StatusTimeout {
			status = StatusError
			errMsg = lastErr.Error()
			if len(errMsg) > 200 {
				errMsg = errMsg[:200]
			}
		}
	}

	responseTime := time.Since(startTime).Seconds()

	return &LinkResult{
		URL:            link.URL,
		SourcePage:     link.SourcePage,
		LinkType:       link.LinkType,
		Status:         status,
		StatusCode:     statusCode,
		Error:          errMsg,
		ResponseTime:   responseTime,
		AnchorText:     link.AnchorText,
		HTMLTag:        link.HTMLTag,
		TagName:        link.TagName,
		Attribute:      link.Attribute,
		LineNumber:     link.LineNumber,
		ParentContext:  link.ParentContext,
		ElementID:      link.ElementID,
		ElementClasses: link.ElementClasses,
	}
}

// crawlPage fetches a page and extracts links
func (c *Crawler) crawlPage(ctx context.Context, pageURL string, depth int) []*Link {
	if c.config.MaxDepth > 0 && depth > c.config.MaxDepth {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, "GET", pageURL, nil)
	if err != nil {
		return nil
	}

	req.Header.Set("User-Agent", c.config.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil
	}

	contentType := resp.Header.Get("Content-Type")
	if !IsHTMLContent(contentType) {
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	return ExtractLinks(string(body), pageURL, c.baseURL)
}

// worker processes links from the task channel
func (c *Crawler) worker(ctx context.Context, taskCh <-chan linkTask, resultCh chan<- *LinkResult, wg *sync.WaitGroup) {
	defer wg.Done()

	for task := range taskCh {
		// Check if already processed
		if _, loaded := c.checkedURLs.LoadOrStore(task.link.URL, true); loaded {
			continue
		}

		// Check the link
		result := c.checkURL(ctx, task.link)

		// Update stats
		c.statsMu.Lock()
		c.stats.CheckedLinks++
		if result.IsBroken() {
			c.stats.BrokenLinks++
		}
		c.statsMu.Unlock()

		// Send result
		resultCh <- result
	}
}

// Crawl starts crawling from the base URL
func (c *Crawler) Crawl(ctx context.Context) *CrawlResult {
	c.stats = CrawlStats{StartTime: time.Now()}
	c.results = nil

	taskCh := make(chan linkTask, c.config.Concurrency*10)
	resultCh := make(chan *LinkResult, c.config.Concurrency*10)

	// Start workers
	var workerWg sync.WaitGroup
	for i := 0; i < c.config.Concurrency; i++ {
		workerWg.Add(1)
		go c.worker(ctx, taskCh, resultCh, &workerWg)
	}

	// Result collector
	var collectorWg sync.WaitGroup
	collectorWg.Add(1)
	go func() {
		defer collectorWg.Done()
		for result := range resultCh {
			c.resultsMu.Lock()
			c.results = append(c.results, result)
			c.resultsMu.Unlock()

			if c.OnResult != nil {
				c.OnResult(result)
			}
		}
	}()

	// Queue for pages to crawl
	type crawlTask struct {
		url   string
		depth int
	}
	crawlQueue := make(chan crawlTask, 1000)
	var crawlWg sync.WaitGroup

	// Page crawler goroutines
	crawlerDone := make(chan struct{})
	go func() {
		defer close(crawlerDone)
		for task := range crawlQueue {
			// Mark as visited
			if _, loaded := c.visitedURLs.LoadOrStore(task.url, true); loaded {
				crawlWg.Done()
				continue
			}

			c.statsMu.Lock()
			c.stats.TotalPages++
			c.statsMu.Unlock()

			// Crawl the page
			links := c.crawlPage(ctx, task.url, task.depth)

			for _, link := range links {
				// Check if URL already seen
				if _, exists := c.checkedURLs.Load(link.URL); exists {
					continue
				}

				atomic.AddInt64(&c.totalLinks, 1)
				c.statsMu.Lock()
				c.stats.TotalLinks++
				c.statsMu.Unlock()

				// Send to workers
				select {
				case taskCh <- linkTask{link: link, depth: task.depth + 1}:
				case <-ctx.Done():
					crawlWg.Done()
					return
				}

				// If it's a page link, queue for crawling
				if link.LinkType == LinkTypePage {
					if _, exists := c.visitedURLs.Load(link.URL); !exists {
						crawlWg.Add(1)
						select {
						case crawlQueue <- crawlTask{url: link.URL, depth: task.depth + 1}:
						default:
							crawlWg.Done() // Queue full, skip
						}
					}
				}
			}

			crawlWg.Done()
		}
	}()

	// Start with base URL
	initialLink := &Link{
		URL:      c.baseURL,
		LinkType: LinkTypePage,
	}

	atomic.AddInt64(&c.totalLinks, 1)
	c.statsMu.Lock()
	c.stats.TotalLinks = 1
	c.statsMu.Unlock()

	taskCh <- linkTask{link: initialLink, depth: 0}

	crawlWg.Add(1)
	crawlQueue <- crawlTask{url: c.baseURL, depth: 0}

	// Wait for all crawling to complete
	crawlWg.Wait()
	close(crawlQueue)
	<-crawlerDone

	// Close task channel and wait for workers
	close(taskCh)
	workerWg.Wait()

	// Close result channel and wait for collector
	close(resultCh)
	collectorWg.Wait()

	c.stats.EndTime = time.Now()

	return &CrawlResult{
		BaseURL: c.baseURL,
		Stats:   c.stats,
		Results: c.results,
	}
}

// GetStats returns current stats
func (c *Crawler) GetStats() CrawlStats {
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	return c.stats
}

// GetTotalLinks returns total links count
func (c *Crawler) GetTotalLinks() int {
	return int(atomic.LoadInt64(&c.totalLinks))
}
