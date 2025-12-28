package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fatih/color"
)

//go:embed templates/*.html
var templateFS embed.FS

// ConsoleReporter outputs results to console
type ConsoleReporter struct {
	Verbose bool
}

// NewConsoleReporter creates a new console reporter
func NewConsoleReporter(verbose bool) *ConsoleReporter {
	return &ConsoleReporter{Verbose: verbose}
}

// PrintProgress prints progress update
func (r *ConsoleReporter) PrintProgress(checked, total, broken int) {
	fmt.Printf("\r  Checking links... %d/%d (broken: %d)", checked, total, broken)
}

// PrintBrokenLink prints a broken link immediately
func (r *ConsoleReporter) PrintBrokenLink(result *LinkResult) {
	red := color.New(color.FgRed).SprintFunc()
	status := fmt.Sprintf("%d", result.StatusCode)
	if result.StatusCode == 0 {
		status = string(result.Status)
	}
	fmt.Printf("\n  %s %s: %s", red("X"), red(status), result.URL)
}

// Report prints the full report
func (r *ConsoleReporter) Report(result *CrawlResult) {
	fmt.Println()
	fmt.Println()

	// Summary
	bold := color.New(color.Bold).SprintFunc()
	cyan := color.New(color.FgCyan).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	red := color.New(color.FgRed).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	dim := color.New(color.Faint).SprintFunc()

	fmt.Println(bold("Crawl Summary"))
	fmt.Println(strings.Repeat("=", 50))
	fmt.Printf("  %-18s %s\n", dim("Base URL"), result.BaseURL)
	fmt.Printf("  %-18s %d\n", dim("Pages crawled"), result.Stats.TotalPages)
	fmt.Printf("  %-18s %d\n", dim("Links checked"), result.Stats.CheckedLinks)

	if result.Stats.BrokenLinks > 0 {
		fmt.Printf("  %-18s %s\n", dim("Broken links"), red(result.Stats.BrokenLinks))
	} else {
		fmt.Printf("  %-18s %s\n", dim("Broken links"), green("0"))
	}

	fmt.Printf("  %-18s %.1f%%\n", dim("Success rate"), result.Stats.SuccessRate())
	fmt.Printf("  %-18s %.2fs\n", dim("Duration"), result.Stats.Duration().Seconds())
	fmt.Println()

	// Broken links
	broken := result.BrokenLinks()
	if len(broken) == 0 {
		fmt.Println(green("No broken links found!"))
		return
	}

	fmt.Println(red(fmt.Sprintf("Found %d broken links:", len(broken))))
	fmt.Println()

	for i, link := range broken {
		status := fmt.Sprintf("%d", link.StatusCode)
		if link.StatusCode == 0 {
			status = string(link.Status)
		}

		fmt.Printf("%s %s - %s\n", bold(red(fmt.Sprintf("#%d", i+1))), red(status), link.URL)
		fmt.Println()

		fmt.Printf("  %-15s %s\n", dim("Source Page"), cyan(link.SourcePage))

		if link.LineNumber > 0 {
			fmt.Printf("  %-15s %s\n", dim("Line Number"), yellow(link.LineNumber))
		}

		fmt.Printf("  %-15s %s [%s]\n", dim("Element"), cyan(fmt.Sprintf("<%s>", link.TagName)), link.Attribute)

		if link.ElementID != "" {
			fmt.Printf("  %-15s #%s\n", dim("Element ID"), link.ElementID)
		}

		if link.ElementClasses != "" {
			fmt.Printf("  %-15s %s\n", dim("CSS Classes"), link.ElementClasses)
		}

		if link.AnchorText != "" {
			text := link.AnchorText
			if len(text) > 80 {
				text = text[:80] + "..."
			}
			fmt.Printf("  %-15s %s\n", dim("Link Text"), text)
		}

		if link.ParentContext != "" {
			fmt.Printf("  %-15s %s\n", dim("Parent"), dim(link.ParentContext))
		}

		if link.HTMLTag != "" {
			htmlDisplay := link.HTMLTag
			if len(htmlDisplay) > 120 {
				htmlDisplay = htmlDisplay[:120] + "..."
			}
			fmt.Printf("  %-15s %s\n", dim("HTML Tag"), dim(htmlDisplay))
		}

		if link.Error != "" {
			fmt.Printf("  %-15s %s\n", dim("Error"), red(link.Error))
		}

		fmt.Println(strings.Repeat("-", 60))
		fmt.Println()
	}

	// Verbose: all links
	if r.Verbose {
		fmt.Println()
		fmt.Printf("%s\n", bold(fmt.Sprintf("All %d links:", len(result.Results))))
		fmt.Println()

		for _, link := range result.Results {
			status := fmt.Sprintf("%d", link.StatusCode)
			if link.StatusCode == 0 {
				status = string(link.Status)
			}

			statusColor := green
			if link.IsBroken() {
				statusColor = red
			}

			fmt.Printf("  %s %-8s %.2fs %s\n",
				statusColor(fmt.Sprintf("%-6s", status)),
				link.LinkType,
				link.ResponseTime,
				link.URL,
			)
		}
	}
}

// JSONReporter outputs results as JSON
type JSONReporter struct {
	OutputPath string
}

// NewJSONReporter creates a new JSON reporter
func NewJSONReporter(outputPath string) *JSONReporter {
	return &JSONReporter{OutputPath: outputPath}
}

// Report generates JSON report
func (r *JSONReporter) Report(result *CrawlResult) error {
	type elementInfo struct {
		TagName        string `json:"tag_name"`
		Attribute      string `json:"attribute"`
		LineNumber     int    `json:"line_number,omitempty"`
		HTMLTag        string `json:"html_tag,omitempty"`
		ElementID      string `json:"element_id,omitempty"`
		ElementClasses string `json:"element_classes,omitempty"`
		ParentContext  string `json:"parent_context,omitempty"`
	}

	type brokenLinkJSON struct {
		URL          string      `json:"url"`
		SourcePage   string      `json:"source_page"`
		LinkType     string      `json:"link_type"`
		StatusCode   int         `json:"status_code,omitempty"`
		Status       string      `json:"status"`
		Error        string      `json:"error,omitempty"`
		ResponseTime float64     `json:"response_time"`
		AnchorText   string      `json:"anchor_text,omitempty"`
		Element      elementInfo `json:"element"`
	}

	type allLinkJSON struct {
		URL          string      `json:"url"`
		SourcePage   string      `json:"source_page"`
		LinkType     string      `json:"link_type"`
		StatusCode   int         `json:"status_code,omitempty"`
		Status       string      `json:"status"`
		Error        string      `json:"error,omitempty"`
		ResponseTime float64     `json:"response_time"`
		Element      elementInfo `json:"element"`
	}

	type reportJSON struct {
		Meta struct {
			BaseURL     string `json:"base_url"`
			GeneratedAt string `json:"generated_at"`
			Generator   string `json:"generator"`
		} `json:"meta"`
		Stats struct {
			TotalPages      int     `json:"total_pages"`
			TotalLinks      int     `json:"total_links"`
			CheckedLinks    int     `json:"checked_links"`
			BrokenLinks     int     `json:"broken_links"`
			SuccessRate     float64 `json:"success_rate"`
			DurationSeconds float64 `json:"duration_seconds"`
		} `json:"stats"`
		BrokenLinks []brokenLinkJSON `json:"broken_links"`
		AllLinks    []allLinkJSON    `json:"all_links"`
	}

	report := reportJSON{}
	report.Meta.BaseURL = result.BaseURL
	report.Meta.GeneratedAt = time.Now().Format(time.RFC3339)
	report.Meta.Generator = "LinkChecker/1.0 (Go)"
	report.Stats.TotalPages = result.Stats.TotalPages
	report.Stats.TotalLinks = result.Stats.TotalLinks
	report.Stats.CheckedLinks = result.Stats.CheckedLinks
	report.Stats.BrokenLinks = result.Stats.BrokenLinks
	report.Stats.SuccessRate = result.Stats.SuccessRate()
	report.Stats.DurationSeconds = result.Stats.Duration().Seconds()

	for _, r := range result.BrokenLinks() {
		report.BrokenLinks = append(report.BrokenLinks, brokenLinkJSON{
			URL:          r.URL,
			SourcePage:   r.SourcePage,
			LinkType:     string(r.LinkType),
			StatusCode:   r.StatusCode,
			Status:       string(r.Status),
			Error:        r.Error,
			ResponseTime: r.ResponseTime,
			AnchorText:   r.AnchorText,
			Element: elementInfo{
				TagName:        r.TagName,
				Attribute:      r.Attribute,
				LineNumber:     r.LineNumber,
				HTMLTag:        r.HTMLTag,
				ElementID:      r.ElementID,
				ElementClasses: r.ElementClasses,
				ParentContext:  r.ParentContext,
			},
		})
	}

	for _, r := range result.Results {
		report.AllLinks = append(report.AllLinks, allLinkJSON{
			URL:          r.URL,
			SourcePage:   r.SourcePage,
			LinkType:     string(r.LinkType),
			StatusCode:   r.StatusCode,
			Status:       string(r.Status),
			Error:        r.Error,
			ResponseTime: r.ResponseTime,
			Element: elementInfo{
				TagName:    r.TagName,
				Attribute:  r.Attribute,
				LineNumber: r.LineNumber,
			},
		})
	}

	// Create directory if needed
	dir := filepath.Dir(r.OutputPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	file, err := os.Create(r.OutputPath)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

// HTMLReporter outputs results as HTML
type HTMLReporter struct {
	OutputPath string
}

// NewHTMLReporter creates a new HTML reporter
func NewHTMLReporter(outputPath string) *HTMLReporter {
	return &HTMLReporter{OutputPath: outputPath}
}

// Report generates HTML report
func (r *HTMLReporter) Report(result *CrawlResult) error {
	type linkData struct {
		URL            string
		SourcePage     string
		LinkType       string
		StatusCode     int
		Status         string
		Error          string
		ResponseTime   string
		AnchorText     string
		TagName        string
		Attribute      string
		LineNumber     int
		HTMLTag        string
		ElementID      string
		ElementClasses string
		ParentContext  string
		IsBroken       bool
	}

	type templateData struct {
		BaseURL     string
		GeneratedAt string
		Stats       struct {
			TotalPages   int
			CheckedLinks int
			BrokenLinks  int
			SuccessRate  string
			Duration     string
		}
		BrokenLinks []linkData
		AllLinks    []linkData
	}

	data := templateData{
		BaseURL:     result.BaseURL,
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	data.Stats.TotalPages = result.Stats.TotalPages
	data.Stats.CheckedLinks = result.Stats.CheckedLinks
	data.Stats.BrokenLinks = result.Stats.BrokenLinks
	data.Stats.SuccessRate = fmt.Sprintf("%.1f", result.Stats.SuccessRate())
	data.Stats.Duration = fmt.Sprintf("%.2f", result.Stats.Duration().Seconds())

	for _, r := range result.BrokenLinks() {
		data.BrokenLinks = append(data.BrokenLinks, linkData{
			URL:            r.URL,
			SourcePage:     r.SourcePage,
			LinkType:       string(r.LinkType),
			StatusCode:     r.StatusCode,
			Status:         string(r.Status),
			Error:          r.Error,
			ResponseTime:   fmt.Sprintf("%.3f", r.ResponseTime),
			AnchorText:     r.AnchorText,
			TagName:        r.TagName,
			Attribute:      r.Attribute,
			LineNumber:     r.LineNumber,
			HTMLTag:        r.HTMLTag,
			ElementID:      r.ElementID,
			ElementClasses: r.ElementClasses,
			ParentContext:  r.ParentContext,
			IsBroken:       true,
		})
	}

	for _, r := range result.Results {
		data.AllLinks = append(data.AllLinks, linkData{
			URL:          r.URL,
			SourcePage:   r.SourcePage,
			LinkType:     string(r.LinkType),
			StatusCode:   r.StatusCode,
			Status:       string(r.Status),
			ResponseTime: fmt.Sprintf("%.3f", r.ResponseTime),
			TagName:      r.TagName,
			LineNumber:   r.LineNumber,
			IsBroken:     r.IsBroken(),
		})
	}

	// Parse template
	tmpl, err := template.ParseFS(templateFS, "templates/report.html")
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	// Create directory if needed
	dir := filepath.Dir(r.OutputPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	file, err := os.Create(r.OutputPath)
	if err != nil {
		return err
	}
	defer file.Close()

	return tmpl.Execute(file, data)
}
