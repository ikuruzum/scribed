// Command scribed is a self-hosted transcription pipeline: it watches a folder
// (or takes files on the CLI), transcribes audio with whisper.cpp, stores the
// results in SQLite, and makes them full-text searchable. An optional LLM pass
// can summarize each transcript.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"text/tabwriter"

	"github.com/ikuruzum/scribed/internal/config"
	"github.com/ikuruzum/scribed/internal/store"
	"github.com/ikuruzum/scribed/internal/summarize"
	"github.com/ikuruzum/scribed/internal/transcribe"
	"github.com/ikuruzum/scribed/internal/watch"
)

// version is overridable at build time: -ldflags "-X main.version=v0.1.0".
var version = "dev"

const usage = `scribed — self-hosted speech-to-text pipeline

Usage:
  scribed [-config path] <command> [args]

Commands:
  transcribe <file|dir>   Transcribe one file or every audio file in a directory
  watch                   Watch the configured directory and transcribe new audio
  search <query>          Full-text search stored transcripts
  list                    List recent transcripts
  init                    Write a starter config file (scribed.yaml)
  version                 Print the version

Flags:
  -config path            Config file (default: scribed.yaml)
  -summarize              Run the optional LLM summary pass (transcribe/watch)
`

func main() {
	configPath := flag.String("config", "scribed.yaml", "path to config file")
	summarizeFlag := flag.Bool("summarize", false, "run the optional LLM summary pass")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	if err := run(args[0], args[1:], *configPath, *summarizeFlag); err != nil {
		fmt.Fprintln(os.Stderr, "scribed: "+err.Error())
		os.Exit(1)
	}
}

func run(cmd string, args []string, configPath string, doSummarize bool) error {
	// `init` and `version` do not need a valid config.
	switch cmd {
	case "version":
		fmt.Println("scribed " + version)
		return nil
	case "init":
		return writeExampleConfig(configPath)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	switch cmd {
	case "transcribe":
		if len(args) != 1 {
			return fmt.Errorf("usage: scribed transcribe <file|dir>")
		}
		return cmdTranscribe(cfg, args[0], doSummarize)
	case "watch":
		return cmdWatch(cfg, doSummarize)
	case "search":
		if len(args) != 1 {
			return fmt.Errorf("usage: scribed search <query>")
		}
		return cmdSearch(cfg, args[0])
	case "list":
		return cmdList(cfg)
	default:
		return fmt.Errorf("unknown command %q (try `scribed` for help)", cmd)
	}
}

// pipeline wires the transcriber, optional summarizer and store together.
type pipeline struct {
	tr        *transcribe.Transcriber
	sum       *summarize.Summarizer
	st        *store.Store
	summarize bool
}

func newPipeline(cfg config.Config, doSummarize bool) (*pipeline, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	return &pipeline{
		tr:        transcribe.New(cfg.Whisper, cfg.OutputDir),
		sum:       summarize.New(cfg.Summarize),
		st:        st,
		summarize: doSummarize,
	}, nil
}

// process transcribes one file, optionally summarizes it, and stores the result.
func (p *pipeline) process(ctx context.Context, path string) error {
	fmt.Printf("→ transcribing %s\n", path)
	res, err := p.tr.Transcribe(ctx, path)
	if err != nil {
		return err
	}

	var summary string
	if p.summarize {
		if !p.sum.Enabled() {
			return fmt.Errorf("-summarize set but summarize is not configured (need enabled + api key)")
		}
		if summary, err = p.sum.Summarize(ctx, res.Text); err != nil {
			return err
		}
	}

	id, err := p.st.Save(store.Record{
		SourcePath: path,
		Language:   res.Language,
		Text:       res.Text,
		Summary:    summary,
	})
	if err != nil {
		return err
	}
	fmt.Printf("  saved #%d (%s, %d chars)\n", id, res.Language, len(res.Text))
	if summary != "" {
		fmt.Printf("  summary: %s\n", summary)
	}
	return nil
}

func cmdTranscribe(cfg config.Config, target string, doSummarize bool) error {
	p, err := newPipeline(cfg, doSummarize)
	if err != nil {
		return err
	}
	defer p.st.Close()

	info, err := os.Stat(target)
	if err != nil {
		return err
	}

	ctx := context.Background()
	if !info.IsDir() {
		return p.process(ctx, target)
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return err
	}
	var failures int
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		path := filepath.Join(target, e.Name())
		if !transcribe.IsAudio(path) {
			continue
		}
		if err := p.process(ctx, path); err != nil {
			fmt.Fprintf(os.Stderr, "  ! %s: %v\n", path, err)
			failures++
		}
	}
	if failures > 0 {
		return fmt.Errorf("%d file(s) failed", failures)
	}
	return nil
}

func cmdWatch(cfg config.Config, doSummarize bool) error {
	p, err := newPipeline(cfg, doSummarize)
	if err != nil {
		return err
	}
	defer p.st.Close()

	if err := os.MkdirAll(cfg.WatchDir, 0o755); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	handler := func(ctx context.Context, path string) {
		if err := p.process(ctx, path); err != nil {
			fmt.Fprintf(os.Stderr, "  ! %s: %v\n", path, err)
		}
	}
	return watch.Dir(ctx, cfg.WatchDir, handler)
}

func cmdSearch(cfg config.Config, query string) error {
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	results, err := st.Search(query, 20)
	if err != nil {
		return err
	}
	if len(results) == 0 {
		fmt.Println("no matches")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tWHEN\tSOURCE\tMATCH")
	for _, r := range results {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n",
			r.ID, r.CreatedAt.Format("2006-01-02 15:04"), filepath.Base(r.SourcePath), r.Snippet)
	}
	return tw.Flush()
}

func cmdList(cfg config.Config) error {
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	records, err := st.List(50)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		fmt.Println("no transcripts yet")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tWHEN\tLANG\tSOURCE")
	for _, r := range records {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n",
			r.ID, r.CreatedAt.Format("2006-01-02 15:04"), r.Language, filepath.Base(r.SourcePath))
	}
	return tw.Flush()
}
