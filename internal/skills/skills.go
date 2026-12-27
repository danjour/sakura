package skills

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sakura/internal/envstr"
	"sakura/internal/userdirs"
)

type Skill struct {
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Content      string   `json:"content,omitempty"`
	Path         string   `json:"path"`
	Environments []string `json:"environments,omitempty"`
}

const skillFileName = "SKILL.md"

var (
	errNotDirectory = errors.New("not a directory")
	errNotRegular   = errors.New("not a regular file")
)

func DefaultDir(env map[string]string) string {
	if override := strings.TrimSpace(envstr.Value(env, "SAKURA_SKILLS_DIR")); override != "" {
		return override
	}
	dataHome, _ := userdirs.DataHome(userdirs.MapEnvironment(env), userdirs.DataModeXDGUnvalidatedEmpty)
	if dataHome == "" {
		return ""
	}
	return filepath.Join(dataHome, "sakura", "skills")
}

func AgentsDir(env map[string]string) string {
	home, err := userdirs.HomePreferringEnv(userdirs.MapEnvironment(env))
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	dir := filepath.Join(home, ".agents", "skills")
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return ""
	}
	return dir
}

func collectRoots(primary string, agents string, pluginRoots []string) []string {
	roots := make([]string, 0, 2+len(pluginRoots))
	if primary = strings.TrimSpace(primary); primary != "" {
		roots = append(roots, primary)
	}
	if agents = strings.TrimSpace(agents); agents != "" {
		roots = append(roots, agents)
	}
	for _, root := range pluginRoots {
		if root = strings.TrimSpace(root); root != "" {
			roots = append(roots, root)
		}
	}
	return roots
}

func GlobalRoots(primary string) []Root {
	paths := collectRoots(primary, AgentsDir(nil), nil)
	roots := make([]Root, 0, len(paths))
	for _, path := range paths {
		roots = append(roots, UserRoot(path))
	}
	return roots
}

type DuplicateName struct {
	Name   string
	Winner string
	Loser  string
}

type Root struct {
	Path      string
	UserOwned bool
}

func UserRoot(path string) Root {
	return Root{Path: path, UserOwned: true}
}

func ConfinedRoot(path string) Root {
	return Root{Path: path}
}

func LoadUser(dir string) ([]Skill, error) {
	skills, _, err := load(dir, true, true)
	return skills, err
}

// LoadFromRoots loads skills including their body Content.
func LoadFromRoots(dirs []Root) ([]Skill, []DuplicateName, error) {
	return loadFromRoots(dirs, true)
}

func loadFromRoots(dirs []Root, keepContent bool) ([]Skill, []DuplicateName, error) {
	merged := make([]Skill, 0)
	duplicates := []DuplicateName{}
	byName := map[string]int{}
	primary := true

	for _, root := range dirs {
		dir := root.Path
		if strings.TrimSpace(dir) == "" {
			continue
		}
		loaded, rootDups, err := load(dir, root.UserOwned, keepContent)
		if err != nil {
			if primary {
				return nil, nil, err
			}
			continue
		}
		primary = false
		duplicates = append(duplicates, rootDups...)
		for _, skill := range loaded {
			if winnerIdx, clash := byName[skill.Name]; clash {
				duplicates = append(duplicates, DuplicateName{
					Name:   skill.Name,
					Winner: merged[winnerIdx].Path,
					Loser:  skill.Path,
				})
				continue
			}
			byName[skill.Name] = len(merged)
			merged = append(merged, skill)
		}
	}

	sort.Slice(merged, func(left int, right int) bool {
		return merged[left].Name < merged[right].Name
	})
	return merged, duplicates, nil
}

// ListFromRoots lists skills without body Content. Manifests are read only
// up to the end of their frontmatter; bodies are never read or parsed.
func ListFromRoots(dirs []Root) ([]Skill, []DuplicateName, error) {
	return loadFromRoots(dirs, false)
}

func manifestPathInRoot(rootReal string, manifestPath string) (string, bool) {
	real, err := filepath.EvalSymlinks(manifestPath)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(rootReal, real)
	if err != nil {
		return "", false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

func load(dir string, userOwned bool, keepContent bool) ([]Skill, []DuplicateName, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return []Skill{}, nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if info, statErr := os.Stat(dir); statErr == nil && !info.IsDir() {
				return nil, nil, &os.PathError{
					Op:   "readdir",
					Path: dir,
					Err:  errNotDirectory,
				}
			}
			return []Skill{}, nil, nil
		}
		return nil, nil, err
	}

	var confined *os.Root
	rootReal := dir
	if !userOwned {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, nil, err
		}
		defer root.Close()
		confined = root
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			rootReal = resolved
		} else if abs, err := filepath.Abs(dir); err == nil {
			rootReal = abs
		}
	}

	skills := make([]Skill, 0, len(entries))
	byName := make(map[string]int, len(entries))
	duplicates := []DuplicateName{}
	for _, entry := range entries {
		info, statErr := os.Stat(filepath.Join(dir, entry.Name()))
		if statErr != nil || !info.IsDir() {
			continue
		}
		manifestPath := filepath.Join(dir, entry.Name(), skillFileName)
		absPath := manifestPath
		if resolved, absErr := filepath.Abs(manifestPath); absErr == nil {
			absPath = resolved
		}
		var skill Skill
		if keepContent {
			var data []byte
			var err error
			if userOwned {
				data, err = readUserManifest(manifestPath)
			} else {
				data, err = readConfinedManifest(confined, rootReal, manifestPath)
			}
			if err != nil {
				continue
			}
			skill = parseSkill(entry.Name(), absPath, string(data))
		} else {
			var file *os.File
			var err error
			if userOwned {
				file, err = openUserManifest(manifestPath)
			} else {
				file, err = openConfinedManifest(confined, rootReal, manifestPath)
			}
			if err != nil {
				continue
			}
			skill, err = parseListedManifest(file, entry.Name(), absPath)
			file.Close()
			if err != nil {
				continue
			}
		}
		if winnerIdx, clash := byName[skill.Name]; clash {
			duplicates = append(duplicates, DuplicateName{
				Name:   skill.Name,
				Winner: skills[winnerIdx].Path,
				Loser:  skill.Path,
			})
			continue
		}
		byName[skill.Name] = len(skills)
		skills = append(skills, skill)
	}

	sort.Slice(skills, func(left int, right int) bool {
		return skills[left].Name < skills[right].Name
	})
	return skills, duplicates, nil
}

func openUserManifest(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|manifestOpenFlags, 0)
}

func readUserManifest(path string) ([]byte, error) {
	file, err := openUserManifest(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readRegularManifest(file)
}

func openConfinedManifest(root *os.Root, rootReal string, manifestPath string) (*os.File, error) {
	path, ok := manifestPathInRoot(rootReal, manifestPath)
	if !ok {
		return nil, errNotRegular
	}
	return root.OpenFile(path, os.O_RDONLY|manifestOpenFlags, 0)
}

func readConfinedManifest(root *os.Root, rootReal string, manifestPath string) ([]byte, error) {
	file, err := openConfinedManifest(root, rootReal, manifestPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readRegularManifest(file)
}

func readConfinedRegularFile(root *os.Root, path string) ([]byte, error) {
	file, err := root.OpenFile(path, os.O_RDONLY|manifestOpenFlags, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readRegularManifest(file)
}

func checkRegularManifest(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errNotRegular
	}
	return nil
}

func readRegularManifest(file *os.File) ([]byte, error) {
	if err := checkRegularManifest(file); err != nil {
		return nil, err
	}
	return io.ReadAll(file)
}

func parseListedManifest(file *os.File, dirName string, path string) (Skill, error) {
	if err := checkRegularManifest(file); err != nil {
		return Skill{}, err
	}
	return parseListedSkill(dirName, path, file)
}

// parseListedSkill extracts only the metadata listing needs (name,
// description, environments) and never reads the skill body. It mirrors
// parseSkill's frontmatter rules exactly: the opener must be a lone "---"
// line, the first later lone "---" line closes the frontmatter, and without
// a closing delimiter there is no frontmatter at all. Because a closing
// delimiter can appear arbitrarily late, an unterminated or giant
// frontmatter is scanned to its end (or EOF) line by line, retaining only
// the first name/description/environment values; a manifest without the
// opener is rejected from its first bytes alone.
func parseListedSkill(dirName string, path string, reader io.Reader) (Skill, error) {
	skill := Skill{Name: dirName, Path: path}
	buffered := bufio.NewReaderSize(reader, 4096)
	prefix, err := buffered.Peek(5)
	opener := 0
	switch {
	case len(prefix) >= 4 && string(prefix[:4]) == "---\n":
		opener = 4
	case len(prefix) >= 5 && string(prefix[:5]) == "---\r\n":
		opener = 5
	}
	if opener == 0 {
		if err != nil && !errors.Is(err, io.EOF) {
			return Skill{}, err
		}
		return skill, nil
	}
	if _, err := buffered.Discard(opener); err != nil {
		return Skill{}, err
	}

	var name, description, environment string
	var nameFound, descriptionFound, environmentFound bool
	scanner := bufio.NewScanner(buffered)
	// Frontmatter lines may be arbitrarily long; grow as needed instead of
	// failing on a fixed cap the full parse does not have.
	scanner.Buffer(make([]byte, 0, 4096), math.MaxInt)
	for scanner.Scan() {
		line := scanner.Bytes()
		trimmed := bytes.TrimSpace(line)
		if string(trimmed) == "---" {
			if nameFound && name != "" {
				skill.Name = name
			}
			skill.Description = description
			if environmentFound {
				skill.Environments = parseEnvironmentList(environment)
			}
			return skill, nil
		}
		// The byte pre-filter keeps scanning a giant or unterminated
		// frontmatter allocation-free per line; possible matches still go
		// through the exact string helpers the full parse uses.
		if !nameFound && couldMatchFrontmatterKey(trimmed, "name") {
			name, nameFound = frontmatterLineValue(string(line), "name")
		}
		if !descriptionFound && couldMatchFrontmatterKey(trimmed, "description") {
			description, descriptionFound = frontmatterLineValue(string(line), "description")
		}
		if !environmentFound && len(line) > 0 && line[0] != ' ' && line[0] != '\t' &&
			couldMatchFrontmatterKey(trimmed, "environment") {
			environment, environmentFound = frontmatterTopLevelLineValue(string(line), "environment")
		}
	}
	if err := scanner.Err(); err != nil {
		return Skill{}, err
	}
	// No closing delimiter: not frontmatter, discard anything extracted.
	return skill, nil
}

func parseSkill(dirName string, path string, raw string) Skill {
	body := raw
	name := dirName
	description := ""
	var environments []string

	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if frontmatter, remainder, ok := splitFrontmatter(normalized); ok {
		body = remainder
		if parsedName := frontmatterValue(frontmatter, "name"); parsedName != "" {
			name = parsedName
		}
		description = frontmatterValue(frontmatter, "description")
		environments = parseEnvironmentList(frontmatterTopLevelValue(frontmatter, "environment"))
	}

	return Skill{
		Name:         name,
		Description:  description,
		Environments: environments,
		Content:      strings.TrimSpace(body),
		Path:         path,
	}
}

func splitFrontmatter(normalized string) (string, string, bool) {
	if !strings.HasPrefix(normalized, "---\n") && normalized != "---" {
		return "", "", false
	}
	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", false
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == "---" {
			frontmatter := strings.Join(lines[1:index], "\n")
			body := strings.Join(lines[index+1:], "\n")
			return frontmatter, body, true
		}
	}
	return "", "", false
}

func parseEnvironmentList(value string) []string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "[")
	value = strings.TrimSuffix(value, "]")
	var out []string
	for _, part := range strings.Split(value, ",") {
		name := strings.Trim(strings.TrimSpace(part), `"'`)
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

func frontmatterTopLevelValue(frontmatter string, key string) string {
	for line := range strings.SplitSeq(frontmatter, "\n") {
		if value, ok := frontmatterTopLevelLineValue(line, key); ok {
			return value
		}
	}
	return ""
}

func frontmatterTopLevelLineValue(line string, key string) (string, bool) {
	if line == "" || line[0] == ' ' || line[0] == '\t' {
		return "", false
	}
	return frontmatterLineValue(line, key)
}

func frontmatterValue(frontmatter string, key string) string {
	for line := range strings.SplitSeq(frontmatter, "\n") {
		if value, ok := frontmatterLineValue(line, key); ok {
			return value
		}
	}
	return ""
}

// couldMatchFrontmatterKey reports whether a trimmed line could match key
// under frontmatterLineValue's case-insensitive prefix rule. It only rules
// out lines that provably cannot match: an ASCII first byte that is not the
// key's initial (lowercasing ASCII cannot change it into the initial), or
// an all-ASCII line too short to hold "key:". Anything non-ASCII is left
// for the exact string helper to decide.
func couldMatchFrontmatterKey(trimmed []byte, key string) bool {
	if len(trimmed) == 0 {
		return false
	}
	first := trimmed[0]
	if first >= 0x80 {
		return true
	}
	if 'A' <= first && first <= 'Z' {
		first += 'a' - 'A'
	}
	if first != key[0] {
		return false
	}
	if len(trimmed) < len(key)+1 {
		for _, c := range trimmed {
			if c >= 0x80 {
				return true
			}
		}
		return false
	}
	return true
}

func frontmatterLineValue(line string, key string) (string, bool) {
	prefix := strings.ToLower(key) + ":"
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(strings.ToLower(trimmed), prefix) {
		value := strings.TrimSpace(trimmed[len(prefix):])
		return strings.Trim(value, `"'`), true
	}
	return "", false
}
