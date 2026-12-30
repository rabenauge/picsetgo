package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	inlineLink = regexp.MustCompile(`\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	heading    = regexp.MustCompile(`^#{1,6}\s+(.+)$`)
)

// Follow the Markdown subset used in the guides: inline links, ATX headings
// and fenced examples. Local fragments use GitHub-style heading IDs.
func slug(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		default:
			return -1
		}
	}, strings.TrimSpace(title))
}

func checkLinks(root string) error {
	files := os.DirFS(root)
	type link struct {
		file, target string
		line         int
	}
	var links []link
	ids := map[string]map[string]bool{}
	err := fs.WalkDir(files, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if file != "." && file != "examples" && file != "docs" && !strings.HasPrefix(file, "docs/") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".md") || (!strings.HasPrefix(file, "docs/") && file != "README.md" && file != "examples/README.md" && file != "Changelog.md") {
			return nil
		}
		b, err := fs.ReadFile(files, file)
		if err != nil {
			return err
		}
		ids[file] = map[string]bool{}
		var fence string
		for i, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if fence != "" {
				if strings.HasPrefix(line, fence) {
					fence = ""
				}
				continue
			}
			if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				fence = line[:3]
				continue
			}
			if m := heading.FindStringSubmatch(line); m != nil {
				base := slug(m[1])
				id := base
				for n := 1; ids[file][id]; n++ {
					id = fmt.Sprintf("%s-%d", base, n)
				}
				ids[file][id] = true
			}
			for _, m := range inlineLink.FindAllStringSubmatch(line, -1) {
				links = append(links, link{file, m[1], i + 1})
			}
		}
		if fence != "" {
			return fmt.Errorf("%s: unclosed code fence", file)
		}
		return nil
	})
	if err != nil {
		return err
	}
	var problems []error
	edges := map[string][]string{}
	for _, l := range links {
		u, err := url.Parse(l.target)
		if err == nil {
			if u.IsAbs() || u.Host != "" {
				continue
			}
			dest := l.file
			if strings.HasPrefix(u.Path, "/") {
				dest = path.Clean(strings.TrimPrefix(u.Path, "/"))
			} else if u.Path != "" {
				dest = path.Join(path.Dir(l.file), u.Path)
			}
			var info fs.FileInfo
			info, err = fs.Stat(files, dest)
			if err == nil {
				if info.IsDir() {
					dest = path.Join(dest, "README.md")
				}
				if _, ok := ids[dest]; ok {
					edges[l.file] = append(edges[l.file], dest)
				}
				if u.Fragment != "" && strings.HasSuffix(dest, ".md") && !ids[dest][u.Fragment] {
					err = errors.New("missing heading")
				}
			}
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s:%d: %s: %w", l.file, l.line, l.target, err))
		}
	}
	// Incoming links alone cannot detect an isolated group of guides.
	seen := map[string]bool{}
	queue := []string{"README.md"}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		if seen[file] {
			continue
		}
		seen[file] = true
		queue = append(queue, edges[file]...)
	}
	for _, file := range slices.Sorted(maps.Keys(ids)) {
		if (strings.HasPrefix(file, "docs/") || file == "examples/README.md") && !seen[file] {
			problems = append(problems, fmt.Errorf("%s is unreachable from README.md", file))
		}
	}
	return errors.Join(problems...)
}
