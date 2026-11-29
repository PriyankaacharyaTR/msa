// main is the entry point for the Dashboard Service.
// It serves the Datastar frontend and proxies to the platform APIs.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"text/template"
	"time"

	"observability/dashboard/internal/api"
	"observability/dashboard/internal/config"
	"observability/dashboard/internal/handler"
)

func main() {
	cfg := config.Load()
	log.Printf("[dashboard] starting on port %s", cfg.HTTPPort)

	// Templates are loaded from the filesystem so they can be hot-reloaded.
	// In production, embed them with //go:embed.
	tmpl, err := loadTemplates()
	if err != nil {
		log.Fatalf("[dashboard] parse templates: %v", err)
	}

	client := api.New(cfg.QueryAPIURL, cfg.AnomalyAPIURL, cfg.LogsAPIURL, cfg.MetricsAPIURL)
	h := handler.New(client, tmpl)

	mux := http.NewServeMux()

	// Static assets served from ./static/ directory
	staticDir := resolveStaticDir()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	// HTML pages
	mux.HandleFunc("/", h.Index)
	mux.HandleFunc("/overview", h.Overview)
	mux.HandleFunc("/services", h.Services)
	mux.HandleFunc("/logs", h.Logs)
	mux.HandleFunc("/metrics", h.Metrics)
	mux.HandleFunc("/traces", h.Traces)
	mux.HandleFunc("/alerts", h.Alerts)

	// JSON API (used by Datastar fragments and SSE)
	mux.HandleFunc("/api/overview", h.APIOverview)
	mux.HandleFunc("/api/logs", h.APILogs)
	mux.HandleFunc("/api/metrics", h.APIMetrics)
	mux.HandleFunc("/api/anomalies", h.APIAnomalies)
	mux.HandleFunc("/api/alerts", h.APIAlerts)
	mux.HandleFunc("/api/alerts/", h.APIUpdateAlert)
	mux.HandleFunc("/api/services", h.APIServices)
	mux.HandleFunc("/api/sse", h.SSEStream)
	mux.HandleFunc("/health", h.Health)

	srv := &http.Server{
		Addr:         ":" + cfg.HTTPPort,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 0, // 0 = no timeout, required for SSE
		IdleTimeout:  120 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("[dashboard] HTTP listening on http://localhost:%s", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[dashboard] server error: %v", err)
		}
	}()

	<-quit
	log.Println("[dashboard] shutting down...")
}

// loadTemplates parses each page template alongside layout.html.
func loadTemplates() (map[string]*template.Template, error) {
	dir := resolveTemplatesDir()
	layoutPath := filepath.Join(dir, "layout.html")
	layoutContent, err := os.ReadFile(layoutPath)
	if err != nil {
		return nil, fmt.Errorf("read layout.html: %w", err)
	}

	pagesDir := filepath.Join(dir, "pages")
	entries, err := os.ReadDir(pagesDir)
	if err != nil {
		return nil, fmt.Errorf("read pages dir: %w", err)
	}

	templates := make(map[string]*template.Template)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".html" {
			continue
		}
		pagePath := filepath.Join(pagesDir, entry.Name())
		pageContent, readErr := os.ReadFile(pagePath)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), readErr)
		}

		t := template.New("layout").Funcs(templateFuncs())
		if _, parseErr := t.Parse(string(layoutContent)); parseErr != nil {
			return nil, fmt.Errorf("parse layout for %s: %w", entry.Name(), parseErr)
		}
		if _, parseErr := t.Parse(string(pageContent)); parseErr != nil {
			return nil, fmt.Errorf("parse page %s: %w", entry.Name(), parseErr)
		}
		templates[entry.Name()] = t
	}

	return templates, nil
}

func resolveTemplatesDir() string {
	if v := os.Getenv("TEMPLATES_DIR"); v != "" {
		return v
	}
	// When running from the binary inside /app (Docker), look at ./templates
	// When running from cmd/ during development, look at ../templates
	if _, err := os.Stat("../templates"); err == nil {
		return "../templates"
	}
	return "templates"
}

func resolveStaticDir() string {
	if v := os.Getenv("STATIC_DIR"); v != "" {
		return v
	}
	if _, err := os.Stat("../static"); err == nil {
		return "../static"
	}
	return "static"
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"timeAgo": func(t time.Time) string {
			d := time.Since(t)
			switch {
			case d < time.Minute:
				return "just now"
			case d < time.Hour:
				return fmt.Sprintf("%dm ago", int(d.Minutes()))
			case d < 24*time.Hour:
				return fmt.Sprintf("%dh ago", int(d.Hours()))
			default:
				return t.Format("Jan 02 15:04")
			}
		},
		"severityClass": func(s string) string {
			switch s {
			case "critical":
				return "severity-critical"
			case "high":
				return "severity-high"
			case "medium":
				return "severity-medium"
			default:
				return "severity-low"
			}
		},
		"statusClass": func(s string) string {
			switch s {
			case "open":
				return "status-open"
			case "acknowledged":
				return "status-ack"
			case "resolved":
				return "status-resolved"
			default:
				return ""
			}
		},
		"healthClass": func(reachable bool) string {
			if reachable {
				return "health-ok"
			}
			return "health-down"
		},
		"levelClass": func(l string) string {
			switch l {
			case "error", "fatal":
				return "log-error"
			case "warning":
				return "log-warning"
			default:
				return "log-info"
			}
		},
		"formatTime": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.UTC().Format("2006-01-02 15:04:05")
		},
		"formatMs": func(ms float64) string {
			return fmt.Sprintf("%.0f ms", ms)
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
		"mul": func(a, b float64) float64 { return a * b },
		"div": func(a, b float64) float64 {
			if b == 0 {
				return 0
			}
			return a / b
		},
	}
}
