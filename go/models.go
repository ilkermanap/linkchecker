package main

import (
	"time"
)

// LinkType represents the type of link found
type LinkType string

const (
	LinkTypePage   LinkType = "page"
	LinkTypeImage  LinkType = "image"
	LinkTypeCSS    LinkType = "css"
	LinkTypeScript LinkType = "script"
	LinkTypeOther  LinkType = "other"
)

// LinkStatus represents the status of a checked link
type LinkStatus string

const (
	StatusOK      LinkStatus = "ok"
	StatusBroken  LinkStatus = "broken"
	StatusTimeout LinkStatus = "timeout"
	StatusError   LinkStatus = "error"
	StatusSkipped LinkStatus = "skipped"
)

// Link represents a link found on a page
type Link struct {
	URL            string   `json:"url"`
	SourcePage     string   `json:"source_page"`
	LinkType       LinkType `json:"link_type"`
	AnchorText     string   `json:"anchor_text,omitempty"`
	HTMLTag        string   `json:"html_tag,omitempty"`
	TagName        string   `json:"tag_name,omitempty"`
	Attribute      string   `json:"attribute,omitempty"`
	LineNumber     int      `json:"line_number,omitempty"`
	ParentContext  string   `json:"parent_context,omitempty"`
	ElementID      string   `json:"element_id,omitempty"`
	ElementClasses string   `json:"element_classes,omitempty"`
}

// LinkResult represents the result of checking a link
type LinkResult struct {
	URL            string     `json:"url"`
	SourcePage     string     `json:"source_page"`
	LinkType       LinkType   `json:"link_type"`
	Status         LinkStatus `json:"status"`
	StatusCode     int        `json:"status_code,omitempty"`
	Error          string     `json:"error,omitempty"`
	ResponseTime   float64    `json:"response_time"`
	AnchorText     string     `json:"anchor_text,omitempty"`
	HTMLTag        string     `json:"html_tag,omitempty"`
	TagName        string     `json:"tag_name,omitempty"`
	Attribute      string     `json:"attribute,omitempty"`
	LineNumber     int        `json:"line_number,omitempty"`
	ParentContext  string     `json:"parent_context,omitempty"`
	ElementID      string     `json:"element_id,omitempty"`
	ElementClasses string     `json:"element_classes,omitempty"`
}

// IsBroken checks if the link is broken
func (r *LinkResult) IsBroken() bool {
	if r.Status == StatusBroken || r.Status == StatusTimeout || r.Status == StatusError {
		return true
	}
	if r.StatusCode >= 400 {
		return true
	}
	return false
}

// CrawlStats holds statistics for a crawl session
type CrawlStats struct {
	StartTime    time.Time `json:"start_time"`
	EndTime      time.Time `json:"end_time,omitempty"`
	TotalPages   int       `json:"total_pages"`
	TotalLinks   int       `json:"total_links"`
	CheckedLinks int       `json:"checked_links"`
	BrokenLinks  int       `json:"broken_links"`
	SkippedLinks int       `json:"skipped_links"`
}

// Duration returns the crawl duration
func (s *CrawlStats) Duration() time.Duration {
	if s.EndTime.IsZero() {
		return time.Since(s.StartTime)
	}
	return s.EndTime.Sub(s.StartTime)
}

// SuccessRate returns the success rate as percentage
func (s *CrawlStats) SuccessRate() float64 {
	if s.CheckedLinks == 0 {
		return 0
	}
	return float64(s.CheckedLinks-s.BrokenLinks) / float64(s.CheckedLinks) * 100
}

// CrawlResult holds complete crawl results
type CrawlResult struct {
	BaseURL string        `json:"base_url"`
	Stats   CrawlStats    `json:"stats"`
	Results []*LinkResult `json:"results"`
}

// BrokenLinks returns only broken links
func (r *CrawlResult) BrokenLinks() []*LinkResult {
	var broken []*LinkResult
	for _, result := range r.Results {
		if result.IsBroken() {
			broken = append(broken, result)
		}
	}
	return broken
}

// OKLinks returns only successful links
func (r *CrawlResult) OKLinks() []*LinkResult {
	var ok []*LinkResult
	for _, result := range r.Results {
		if !result.IsBroken() {
			ok = append(ok, result)
		}
	}
	return ok
}
