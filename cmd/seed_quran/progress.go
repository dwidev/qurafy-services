package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type ProgressBar struct {
	mu        sync.Mutex
	title     string
	total     int
	current   int
	status    string
	startTime time.Time
	width     int
}

func NewProgressBar(title string, total int) *ProgressBar {
	return &ProgressBar{
		title:     title,
		total:     total,
		current:   0,
		startTime: time.Now(),
		width:     30,
	}
}

func (p *ProgressBar) Update(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.current++
	p.status = status
	p.render()
}

func (p *ProgressBar) SetStatus(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.status = status
	p.render()
}

func (p *ProgressBar) render() {
	percent := float64(p.current) / float64(p.total)
	if percent > 1.0 {
		percent = 1.0
	}
	filled := int(percent * float64(p.width))
	if filled > p.width {
		filled = p.width
	}
	empty := p.width - filled

	bar := strings.Repeat("█", filled) + strings.Repeat("░", empty)
	elapsed := time.Since(p.startTime).Seconds()

	// Truncate status if too long
	status := p.status
	if len(status) > 65 {
		status = status[:62] + "..."
	}

	// 2-line in-place terminal update:
	// Line 1: [Bar] % (cur/total) | time
	// Line 2: Status description
	fmt.Printf("\r\033[K%s\n\r\033[K  [%s] %5.1f%% (%d/%d) | %.1fs\n\r\033[K  ↳ %s\033[2A",
		p.title, bar, percent*100, p.current, p.total, elapsed, status)
}

func (p *ProgressBar) Finish(message string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	elapsed := time.Since(p.startTime).Seconds()
	// Clear the 2 lines and print completion summary
	fmt.Printf("\r\033[K%s\n\r\033[K  [%s] 100.0%% (%d/%d) | %.1fs\n\r\033[K  ✅ %s\n\n",
		p.title, strings.Repeat("█", p.width), p.total, p.total, elapsed, message)
}
