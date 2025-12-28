package main

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func validateURL(rawURL string) (string, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	if parsed.Host == "" {
		return "", fmt.Errorf("invalid URL: missing host")
	}

	return rawURL, nil
}

func main() {
	// Command line flags
	depth := flag.Int("depth", 0, "Maximum crawl depth (0 = unlimited)")
	concurrency := flag.Int("concurrency", 10, "Number of concurrent requests")
	timeout := flag.Int("timeout", 10, "Request timeout in seconds")
	output := flag.String("output", ".", "Output directory for reports")
	format := flag.String("format", "console,json,html", "Output formats: console,json,html")
	verbose := flag.Bool("verbose", false, "Show all links, not just broken ones")
	userAgent := flag.String("user-agent", "LinkChecker/1.0", "User agent string")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <url>\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Check all internal links on a website for broken references.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s https://example.com\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s https://example.com --depth 3 --concurrency 20\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s https://example.com --output ./reports --format json,html\n", os.Args[0])
	}

	flag.Parse()

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}

	// Validate URL
	targetURL, err := validateURL(flag.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Parse formats
	formats := make(map[string]bool)
	for _, f := range strings.Split(*format, ",") {
		f = strings.TrimSpace(strings.ToLower(f))
		if f != "" {
			if f != "console" && f != "json" && f != "html" {
				fmt.Fprintf(os.Stderr, "Error: Invalid format '%s'. Valid formats: console, json, html\n", f)
				os.Exit(1)
			}
			formats[f] = true
		}
	}

	// Create output directory
	if err := os.MkdirAll(*output, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
		os.Exit(1)
	}

	// Configure crawler
	config := CrawlerConfig{
		Concurrency: *concurrency,
		Timeout:     time.Duration(*timeout) * time.Second,
		MaxDepth:    *depth,
		MaxRetries:  3,
		UserAgent:   *userAgent,
	}

	// Create crawler
	crawler, err := NewCrawler(targetURL, config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Setup console reporter
	var consoleReporter *ConsoleReporter
	if formats["console"] {
		consoleReporter = NewConsoleReporter(*verbose)
	}

	// Progress callback
	crawler.OnResult = func(result *LinkResult) {
		if consoleReporter != nil {
			stats := crawler.GetStats()
			total := crawler.GetTotalLinks()
			consoleReporter.PrintProgress(stats.CheckedLinks, total, stats.BrokenLinks)

			if result.IsBroken() {
				consoleReporter.PrintBrokenLink(result)
			}
		}
	}

	// Setup signal handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\n\nInterrupted. Finishing current tasks...")
		cancel()
	}()

	// Print header
	fmt.Printf("\nStarting link check for: %s\n", targetURL)
	fmt.Printf("Concurrency: %d, Timeout: %ds\n", *concurrency, *timeout)
	if *depth > 0 {
		fmt.Printf("Max depth: %d\n", *depth)
	}
	fmt.Println()

	// Run crawler
	result := crawler.Crawl(ctx)

	// Generate reports
	if consoleReporter != nil {
		consoleReporter.Report(result)
	}

	// Generate timestamp for filenames
	timestamp := time.Now().Format("20060102_150405")
	parsed, _ := url.Parse(targetURL)
	domain := strings.ReplaceAll(parsed.Host, ".", "_")

	if formats["json"] {
		jsonPath := filepath.Join(*output, fmt.Sprintf("linkcheck_%s_%s.json", domain, timestamp))
		jsonReporter := NewJSONReporter(jsonPath)
		if err := jsonReporter.Report(result); err != nil {
			fmt.Fprintf(os.Stderr, "Error generating JSON report: %v\n", err)
		} else {
			fmt.Printf("\nJSON report saved to: %s\n", jsonPath)
		}
	}

	if formats["html"] {
		htmlPath := filepath.Join(*output, fmt.Sprintf("linkcheck_%s_%s.html", domain, timestamp))
		htmlReporter := NewHTMLReporter(htmlPath)
		if err := htmlReporter.Report(result); err != nil {
			fmt.Fprintf(os.Stderr, "Error generating HTML report: %v\n", err)
		} else {
			fmt.Printf("HTML report saved to: %s\n", htmlPath)
		}
	}

	// Exit with error code if broken links found
	if result.Stats.BrokenLinks > 0 {
		os.Exit(1)
	}
}
