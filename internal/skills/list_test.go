package skills

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ListFromRoots must return exactly what LoadFromRoots returns with Content
// stripped, for every manifest shape, without depending on the body.
func TestListFromRootsMatchesLoadWithoutContent(t *testing.T) {
	largeBody := strings.Repeat("body line with some instructions to follow here\n", 3000) // ~144KB
	giantFrontmatter := "---\n" + strings.Repeat("# filler comment line\n", 8000) +
		"name: giant\ndescription: after the filler\nenvironment: [GIANT_SOCKET]\n---\n" + largeBody
	cases := map[string]string{
		"frontmatter and large body": "---\nname: demo\ndescription: a demo skill\nenvironment: [DEMO_SOCKET, DEMO_CLI]\n---\n" + largeBody,
		"no frontmatter large body":  "# Title\n\nname: not-frontmatter\n\n---\n\n" + largeBody,
		"unterminated frontmatter":   "---\nname: ghost\ndescription: never closed\n" + largeBody,
		"opener with trailing space": "--- \nname: ghost\n---\nbody\n",
		"four dashes opener":         "----\nname: ghost\n---\nbody\n",
		"empty file":                 "",
		"only dashes":                "---",
		"dashes and newline":         "---\n",
		"empty frontmatter":          "---\n---\nbody\n",
		"closing without body":       "---\nname: demo\ndescription: d\n---",
		"crlf":                       "---\r\nname: crlf\r\ndescription: windows lines\r\nenvironment: [CRLF_SOCKET]\r\n---\r\nbody\r\nmore\r\n",
		"crlf unterminated":          "---\r\nname: ghost\r\nbody\r\n",
		"closing with spaces":        "---\nname: demo\n  ---  \nbody\n",
		"duplicate keys first wins":  "---\nname: first\nname: second\ndescription: one\ndescription: two\n---\nbody\n",
		"empty first name wins":      "---\nname:\nname: second\n---\nbody\n",
		"indented name counts":       "---\n  name: indented\n\tdescription: tabbed\n---\nbody\n",
		"indented environment only":  "---\nname: demo\nmetadata:\n  environment: nested\n---\nbody\n",
		"environment after nested":   "---\nname: demo\n  environment: nested\nenvironment: [TOP_SOCKET]\n---\nbody\n",
		"quoted values":              "---\nname: 'quoted'\ndescription: \"double quoted\"\n---\nbody\n",
		"case insensitive keys":      "---\nName: Mixed\nDESCRIPTION: Loud\nEnvironment: [MIX_SOCKET]\n---\nbody\n",
		"giant frontmatter":          giantFrontmatter,
		"long frontmatter line":      "---\nnote: " + strings.Repeat("x", 100_000) + "\nname: after-long-line\n---\nbody\n",
		"long description value":     "---\nname: demo\ndescription: " + strings.Repeat("y", 100_000) + "\n---\nbody\n",
		"name deep in pseudo body":   "---\nintro text\n" + largeBody + "name: deep\n---\nreal body\n",
		"no trailing newline":        "---\nname: demo\ndescription: d\n---\nbody without newline",
		"frontmatter only crlf body": "---\nname: demo\n---\r\nbody\n",
	}
	rootKinds := map[string]func(string) Root{
		"user":     UserRoot,
		"confined": ConfinedRoot,
	}
	for name, content := range cases {
		for kind, root := range rootKinds {
			t.Run(name+"/"+kind, func(t *testing.T) {
				dir := t.TempDir()
				writeSkill(t, dir, "case-dir", content)

				loaded, loadedDups, err := LoadFromRoots([]Root{root(dir)})
				if err != nil {
					t.Fatalf("LoadFromRoots: %v", err)
				}
				listed, listedDups, err := ListFromRoots([]Root{root(dir)})
				if err != nil {
					t.Fatalf("ListFromRoots: %v", err)
				}
				for i := range loaded {
					loaded[i].Content = ""
				}
				if !reflect.DeepEqual(listed, loaded) {
					t.Fatalf("listed = %#v, want loaded without content %#v", listed, loaded)
				}
				if !reflect.DeepEqual(listedDups, loadedDups) {
					t.Fatalf("listed dups = %#v, want %#v", listedDups, loadedDups)
				}
			})
		}
	}
}

func TestListFromRootsDuplicatesAndRootErrorsMatchLoad(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "aaa", "---\nname: same\ndescription: winner\n---\nbody\n")
	writeSkill(t, dir, "bbb", "---\nname: same\ndescription: loser\n---\nbody\n")

	loaded, loadedDups, err := LoadFromRoots([]Root{UserRoot(dir)})
	if err != nil {
		t.Fatalf("LoadFromRoots: %v", err)
	}
	listed, listedDups, err := ListFromRoots([]Root{UserRoot(dir)})
	if err != nil {
		t.Fatalf("ListFromRoots: %v", err)
	}
	for i := range loaded {
		loaded[i].Content = ""
	}
	if !reflect.DeepEqual(listed, loaded) || !reflect.DeepEqual(listedDups, loadedDups) {
		t.Fatalf("listed = %#v dups %#v, want %#v dups %#v", listed, listedDups, loaded, loadedDups)
	}
	if len(listedDups) != 1 {
		t.Fatalf("expected 1 duplicate, got %#v", listedDups)
	}

	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, loadErr := LoadFromRoots([]Root{UserRoot(notDir), UserRoot(dir)})
	_, _, listErr := ListFromRoots([]Root{UserRoot(notDir), UserRoot(dir)})
	if loadErr == nil || listErr == nil || loadErr.Error() != listErr.Error() {
		t.Fatalf("primary root errors differ: load %v, list %v", loadErr, listErr)
	}

	// Optional (non-primary) root failure stays fail-open for listing too.
	listed, _, err = ListFromRoots([]Root{UserRoot(dir), UserRoot(notDir)})
	if err != nil || len(listed) != 1 {
		t.Fatalf("optional root fail-open: listed %#v err %v", listed, err)
	}
}

// Differential check against the full parse over generated manifest shapes.
func TestParseListedSkillMatchesParseSkillGenerated(t *testing.T) {
	tokens := []string{
		"---\n", "---\r\n", "--- \n", "----\n", "  ---\n", "\t---\t\n", "---",
		"name: alpha\n", "name:\n", "Name: Beta\n", "  name: indented\n",
		"description: some words\n", "DESCRIPTION: loud\n", "description:\n",
		"environment: [A_SOCKET, B_CLI]\n", "  environment: nested\n",
		"Environment: single\n", "note: filler\n", "body text here\n",
		"\n", "\r\n", "éclair: unicode\n", " name: nbsp\n",
		"name: 'quoted'\n", "description: \"dq\"\r\n", "# comment\n",
		strings.Repeat("long", 500) + "\n",
	}
	state := uint32(0x5eed)
	next := func(n int) int {
		state = state*1664525 + 1013904223
		return int(state>>16) % n
	}
	for i := 0; i < 2000; i++ {
		var manifest strings.Builder
		for j, count := 0, next(13); j < count; j++ {
			manifest.WriteString(tokens[next(len(tokens))])
		}
		raw := manifest.String()
		want := parseSkill("dir-name", "path", raw)
		want.Content = ""
		got, err := parseListedSkill("dir-name", "path", strings.NewReader(raw))
		if err != nil {
			t.Fatalf("case %d %q: %v", i, raw, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("case %d %q:\n got %#v\nwant %#v", i, raw, got, want)
		}
	}
}

type countingReader struct {
	reader io.Reader
	read   int
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.read += n
	return n, err
}

type scriptedReader struct {
	chunks [][]byte
	err    error
}

func (r *scriptedReader) Read(p []byte) (int, error) {
	if len(r.chunks) == 0 {
		return 0, r.err
	}
	n := copy(p, r.chunks[0])
	r.chunks[0] = r.chunks[0][n:]
	if len(r.chunks[0]) == 0 {
		r.chunks = r.chunks[1:]
	}
	return n, nil
}

func TestParseListedSkillDoesNotReadBody(t *testing.T) {
	body := strings.Repeat("body line\n", 20000) // 200KB
	manifest := "---\nname: demo\ndescription: d\n---\n" + body
	counting := &countingReader{reader: strings.NewReader(manifest)}
	skill, err := parseListedSkill("demo-dir", "path", counting)
	if err != nil {
		t.Fatalf("parseListedSkill: %v", err)
	}
	if skill.Name != "demo" || skill.Description != "d" || skill.Content != "" {
		t.Fatalf("unexpected skill: %#v", skill)
	}
	if counting.read >= len(body)/4 {
		t.Fatalf("read %d bytes of a %d byte manifest; body must not be read", counting.read, len(manifest))
	}

	// No frontmatter: rejected from the first bytes, body untouched.
	counting = &countingReader{reader: strings.NewReader("# Title\n\n" + body)}
	skill, err = parseListedSkill("plain-dir", "path", counting)
	if err != nil {
		t.Fatalf("parseListedSkill no frontmatter: %v", err)
	}
	if skill.Name != "plain-dir" {
		t.Fatalf("unexpected skill: %#v", skill)
	}
	if counting.read >= len(body)/4 {
		t.Fatalf("read %d bytes without frontmatter; body must not be read", counting.read)
	}
}

func TestParseListedSkillReadErrors(t *testing.T) {
	boom := errors.New("boom")

	// Error after the closing delimiter is never reached.
	skill, err := parseListedSkill("demo-dir", "path", &scriptedReader{
		chunks: [][]byte{[]byte("---\nname: demo\n---\nbody\n")},
		err:    boom,
	})
	if err != nil || skill.Name != "demo" {
		t.Fatalf("error after frontmatter: skill %#v err %v", skill, err)
	}

	// Error inside the frontmatter propagates (caller skips the skill, as
	// the full read did).
	if _, err := parseListedSkill("demo-dir", "path", &scriptedReader{
		chunks: [][]byte{[]byte("---\nname: demo\n")},
		err:    boom,
	}); !errors.Is(err, boom) {
		t.Fatalf("error inside frontmatter: err %v, want boom", err)
	}

	// Error before the opener can be decided propagates too.
	if _, err := parseListedSkill("demo-dir", "path", &scriptedReader{
		chunks: [][]byte{[]byte("--")},
		err:    boom,
	}); !errors.Is(err, boom) {
		t.Fatalf("error in prefix: err %v, want boom", err)
	}
}

func BenchmarkListFromRootsLargeBodies(b *testing.B) {
	body := strings.Repeat("body line with some instructions to follow here\n", 2200) // ~105KB
	variants := map[string]func(name string) string{
		"frontmatter": func(name string) string {
			return fmt.Sprintf("---\nname: %s\ndescription: benchmark skill %s\nenvironment: [BENCH_SOCKET]\n---\n%s", name, name, body)
		},
		"no-frontmatter": func(name string) string {
			return "# " + name + "\n\n" + body
		},
		"unterminated-frontmatter": func(name string) string {
			return fmt.Sprintf("---\nname: %s\ndescription: never closed\n%s", name, body)
		},
	}
	for variant, manifest := range variants {
		b.Run(variant, func(b *testing.B) {
			dir := b.TempDir()
			for i := 0; i < 50; i++ {
				name := fmt.Sprintf("skill-%02d", i)
				skillDir := filepath.Join(dir, name)
				if err := os.MkdirAll(skillDir, 0o755); err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(skillDir, skillFileName), []byte(manifest(name)), 0o644); err != nil {
					b.Fatal(err)
				}
			}
			roots := []Root{UserRoot(dir)}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				listed, _, err := ListFromRoots(roots)
				if err != nil {
					b.Fatal(err)
				}
				if len(listed) != 50 || listed[0].Content != "" {
					b.Fatalf("unexpected listing: %d skills", len(listed))
				}
			}
		})
	}
}
