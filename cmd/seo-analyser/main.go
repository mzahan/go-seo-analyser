package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/mzahan/go-seo-analyser/internal/app"
	"github.com/mzahan/go-seo-analyser/internal/report"
)

func main() {
	cfg := app.Config{}
	flag.BoolVar(&cfg.Crawl, "crawl", false, "enable same-host BFS crawl")
	flag.IntVar(&cfg.MaxPages, "max-pages", 20, "maximum pages when -crawl is set")
	flag.IntVar(&cfg.MaxDepth, "max-depth", 2, "maximum link depth from seed when -crawl is set")
	flag.IntVar(&cfg.Timeout, "timeout", 30, "per-request timeout in seconds")
	flag.StringVar(&cfg.UserAgent, "user-agent", "", "override User-Agent (default: go-seo-analyser/0.1)")
	flag.BoolVar(&cfg.JSON, "json", false, "print JSON report")
	flag.BoolVar(&cfg.RespectRobots, "respect-robots", false, "skip disallowed URLs (User-agent: *)")
	flag.BoolVar(&cfg.RenderJS, "render-js", false, "after static crawl, analyze pages with headless Chromium (Rod)")
	flag.IntVar(&cfg.RenderWorkers, "render-workers", 3, "concurrent Rod renders when -render-js is set")
	flag.IntVar(&cfg.RenderTimeout, "render-timeout", 30, "per-page Rod render timeout in seconds")
	flag.IntVar(&cfg.RenderWaitMs, "render-wait-ms", 500, "extra wait in ms after window.onload for SPAs")
	flag.Parse()
	args := flag.Args()
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: seo-analyser [flags] <url>  (put flags before the URL)")
		flag.PrintDefaults()
		os.Exit(1)
	}
	cfg.SeedURL = args[0]

	rep, err := app.Run(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := os.Stdout
	if cfg.JSON {
		if err := report.WriteJSON(out, rep); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	} else {
		if err := report.WriteText(out, rep); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if rep.FetchFatal != "" {
		os.Exit(1)
	}
}
