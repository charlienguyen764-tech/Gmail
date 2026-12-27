package emailcopy

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// templateMarker stays in guidelines.md until someone fills the template in.
// While it is there the file is ignored, so its prompts never reach the model.
const templateMarker = "TEMPLATE-NOT-FILLED-IN"

// Document is one piece of brand source material.
type Document struct {
	Name string
	Text string
}

// Brand is everything the tool knows about how the brand sounds.
type Brand struct {
	Guidelines string     // guidelines.md: the rules, which win over the samples
	Emails     []Document // examples/: past emails that sound right
	Web        []Document // web/: website and other published copy
	Banned     []string   // banned.txt: phrases that must never appear
	Skipped    []string   // files present but not used, with the reason
}

// HasVoice reports whether there is any material to learn a voice from.
func (b Brand) HasVoice() bool {
	return b.Guidelines != "" || b.HasSamples()
}

// HasSamples reports whether there is any real copy to learn from.
func (b Brand) HasSamples() bool {
	return len(b.Emails) > 0 || len(b.Web) > 0
}

// LoadBrand reads a brand directory. Every file in it is optional, but the
// directory itself must exist.
func LoadBrand(dir string) (Brand, error) {
	var b Brand
	if info, err := os.Stat(dir); err != nil {
		return b, fmt.Errorf("brand directory: %w", err)
	} else if !info.IsDir() {
		return b, fmt.Errorf("brand directory: %s is not a directory", dir)
	}

	path := filepath.Join(dir, "guidelines.md")
	text, err := readOptional(path)
	if err != nil {
		return b, err
	}
	if strings.Contains(text, templateMarker) {
		b.Skipped = append(b.Skipped, path+": still the unfilled template")
	} else {
		b.Guidelines = strings.TrimSpace(text)
	}

	if b.Emails, err = b.loadDocs(filepath.Join(dir, "examples")); err != nil {
		return b, err
	}
	if b.Web, err = b.loadDocs(filepath.Join(dir, "web")); err != nil {
		return b, err
	}

	banned, err := readOptional(filepath.Join(dir, "banned.txt"))
	if err != nil {
		return b, err
	}
	sc := bufio.NewScanner(strings.NewReader(banned))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			b.Banned = append(b.Banned, line)
		}
	}
	return b, sc.Err()
}

func readOptional(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

// loadDocs reads the .md and .txt files in dir. os.ReadDir sorts by name, which
// keeps the prompt identical between runs so that it can be cached.
func (b *Brand) loadDocs(dir string) ([]Document, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var docs []Document
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.EqualFold(name, "README.md") {
			continue
		}
		path := filepath.Join(dir, name)
		ext := strings.ToLower(filepath.Ext(name))
		if e.IsDir() || (ext != ".md" && ext != ".txt") {
			b.Skipped = append(b.Skipped, path+": only .md and .txt files are read")
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if text := strings.TrimSpace(string(data)); text != "" {
			docs = append(docs, Document{Name: name, Text: text})
		}
	}
	return docs, nil
}
