// Command emailcopy writes on-brand email copy from a brief.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/charlienguyen764-tech/gmail/emailcopy"
)

const usage = `Usage:
  emailcopy write [flags] <brief.md>   write email copy from a brief ("-" reads stdin)
  emailcopy guide [flags]              draft a voice guide from your past emails and web copy

Run "emailcopy write -h" or "emailcopy guide -h" for the flags.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, emailcopy.New())
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "emailcopy:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, gen *emailcopy.Generator) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("no command given")
	}
	switch args[0] {
	case "write":
		return write(ctx, args[1:], stdin, stdout, stderr, gen)
	case "guide":
		return guide(ctx, args[1:], stderr, gen)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func write(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, gen *emailcopy.Generator) error {
	fs := flag.NewFlagSet("write", flag.ContinueOnError)
	fs.SetOutput(stderr)
	brandDir := fs.String("brand", "brand", "brand material `directory`")
	kind := fs.String("type", "auto", "email type: auto, campaign, newsletter, outreach or lifecycle")
	asJSON := fs.Bool("json", false, "print JSON instead of Markdown")
	noBrand := fs.Bool("allow-no-brand", false, "write neutral copy if there is no brand material")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("write needs exactly one brief, after any flags")
	}
	emailType, err := emailcopy.ParseType(*kind)
	if err != nil {
		return err
	}
	var brief []byte
	if fs.Arg(0) == "-" {
		brief, err = io.ReadAll(stdin)
	} else {
		brief, err = os.ReadFile(fs.Arg(0))
	}
	if err != nil {
		return fmt.Errorf("reading the brief: %w", err)
	}
	brand, err := loadBrand(*brandDir, stderr)
	if err != nil {
		return err
	}

	fmt.Fprintln(stderr, "Writing copy...")
	result, err := gen.Generate(ctx, emailcopy.Request{
		Brief: string(brief), Type: emailType, Brand: brand, AllowNoBrand: *noBrand,
	})
	if errors.Is(err, emailcopy.ErrNoBrand) {
		return fmt.Errorf("%w in %s: fill in guidelines.md or add samples to examples/ or web/ (or pass -allow-no-brand)", err, *brandDir)
	}
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	_, err = io.WriteString(stdout, result.Markdown())
	return err
}

func guide(ctx context.Context, args []string, stderr io.Writer, gen *emailcopy.Generator) error {
	fs := flag.NewFlagSet("guide", flag.ContinueOnError)
	fs.SetOutput(stderr)
	brandDir := fs.String("brand", "brand", "brand material `directory`")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("guide takes no arguments, got %q", fs.Arg(0))
	}
	// Check before the paid request, so that an existing draft is never lost.
	out := filepath.Join(*brandDir, "guidelines.draft.md")
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("%s already exists; rename or delete it first", out)
	}
	brand, err := loadBrand(*brandDir, stderr)
	if err != nil {
		return err
	}
	fmt.Fprintln(stderr, "Drafting the voice guide...")
	text, err := gen.DraftGuide(ctx, brand)
	if errors.Is(err, emailcopy.ErrNoBrand) {
		return fmt.Errorf("no samples to learn from: add .md or .txt files to %s or %s",
			filepath.Join(*brandDir, "examples"), filepath.Join(*brandDir, "web"))
	}
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, []byte(text+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "Wrote %s. Review it, then save it as guidelines.md to put it in use.\n", out)
	return nil
}

func loadBrand(dir string, stderr io.Writer) (emailcopy.Brand, error) {
	brand, err := emailcopy.LoadBrand(dir)
	for _, s := range brand.Skipped {
		fmt.Fprintln(stderr, "note: skipped", s)
	}
	return brand, err
}
