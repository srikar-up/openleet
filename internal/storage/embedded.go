package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"openleet/assets"
	"openleet/internal/model"
)

const seedManifestPath = "problems/.seed-manifest.json"

type seedManifestFile struct {
	SHA256   string   `json:"sha256"`
	Previous []string `json:"previous,omitempty"`
}

type seedManifest struct {
	Version int                         `json:"version"`
	Files   map[string]seedManifestFile `json:"files"`
}

type embeddedSeed struct {
	Dir         string
	Problem     *model.Problem
	Description string
}

var (
	embeddedOnce sync.Once
	embeddedErr  error
	embeddedByID map[string]*embeddedSeed
	embeddedDir  map[string]*embeddedSeed
	embeddedSlug map[string]*embeddedSeed
)

// loadEmbeddedSeeds parses every embedded problem once. It fails closed: a
// malformed seed problem is an error rather than a silently missing entry.
func loadEmbeddedSeeds() error {
	embeddedOnce.Do(func() {
		embeddedByID = make(map[string]*embeddedSeed)
		embeddedDir = make(map[string]*embeddedSeed)
		embeddedSlug = make(map[string]*embeddedSeed)

		entries, err := fs.ReadDir(assets.ProblemsFS, "problems")
		if err != nil {
			embeddedErr = fmt.Errorf("read embedded problems: %w", err)
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := entry.Name()
			problem, description, err := readEmbeddedProblem(dir)
			if err != nil {
				embeddedErr = err
				return
			}
			seed := &embeddedSeed{Dir: dir, Problem: problem, Description: description}
			embeddedDir[dir] = seed
			if problem.ID != "" {
				embeddedByID[problem.ID] = seed
			}
			if problem.Slug != "" {
				embeddedSlug[problem.Slug] = seed
			}
		}
	})
	return embeddedErr
}

func readEmbeddedProblem(dirName string) (*model.Problem, string, error) {
	problemPath := fmt.Sprintf("problems/%s/problem.json", dirName)
	data, err := assets.ProblemsFS.ReadFile(problemPath)
	if err != nil {
		return nil, "", fmt.Errorf("embedded problem %s not found: %w", dirName, err)
	}
	var p model.Problem
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, "", fmt.Errorf("parse embedded problem %s: %w", dirName, err)
	}
	description := p.Description
	if descData, err := assets.ProblemsFS.ReadFile(fmt.Sprintf("problems/%s/description.md", dirName)); err == nil {
		description = string(descData)
	}
	p.Description = description
	p.Normalize()
	return &p, description, nil
}

func findEmbeddedSeed(dir, id, slug string) *embeddedSeed {
	if seed, ok := embeddedDir[dir]; ok {
		return seed
	}
	if seed, ok := embeddedByID[id]; ok {
		return seed
	}
	if seed, ok := embeddedSlug[slug]; ok {
		return seed
	}
	return nil
}

// mergeEmbeddedDefaults fills fields that are absent from an on-disk problem
// with the current embedded defaults. Existing values, including user edits,
// always win. This lets an older install receive new starter templates and
// typed metadata without rewriting (or losing) the user's files.
func mergeEmbeddedDefaults(p *model.Problem, dir string) {
	if p == nil {
		return
	}
	if err := loadEmbeddedSeeds(); err != nil {
		p.Normalize()
		return
	}
	seed := findEmbeddedSeed(dir, p.ID, p.Slug)
	if seed == nil {
		p.Normalize()
		return
	}
	defaults := seed.Problem
	if strings.TrimSpace(p.Description) == "" {
		p.Description = defaults.Description
	}
	if strings.TrimSpace(p.SourceURL) == "" {
		p.SourceURL = defaults.SourceURL
	}
	if len(p.Examples) == 0 {
		p.Examples = append([]model.Example(nil), defaults.Examples...)
	}
	if len(p.Constraints) == 0 {
		p.Constraints = append([]string(nil), defaults.Constraints...)
	}
	if p.Driver == "" {
		p.Driver = defaults.Driver
	}
	if p.Compare == "" {
		p.Compare = defaults.Compare
	}
	if p.Epsilon == 0 {
		p.Epsilon = defaults.Epsilon
	}
	if p.Collection == "" {
		p.Collection = defaults.Collection
	}
	if len(p.Entrypoints) == 0 && len(defaults.Entrypoints) > 0 {
		p.Entrypoints = make(map[string]string, len(defaults.Entrypoints))
		for language, entry := range defaults.Entrypoints {
			p.Entrypoints[language] = entry
		}
	}
	if p.Signature.Function == "" && p.Signature.ClassName == "" &&
		len(p.Signature.Parameters) == 0 && len(p.Signature.Methods) == 0 {
		p.Signature = defaults.Signature
	}
	if len(defaults.Templates) > 0 {
		if p.Templates == nil {
			p.Templates = make(map[string]string, len(defaults.Templates))
		}
		for language, template := range defaults.Templates {
			if strings.TrimSpace(p.Templates[language]) == "" {
				p.Templates[language] = template
			}
		}
	}
	p.Normalize()
}

// ExtractEmbeddedProblems extracts seed problems from the embedded filesystem
// into the problems directory. Files that do not exist are written. Existing
// files are only replaced when their hash matches a canonical seed hash from
// the manifest; an edited user file is preserved.
func ExtractEmbeddedProblems(problemsDir string) error {
	return extractEmbeddedProblems(problemsDir, loadSeedManifest())
}

func extractEmbeddedProblems(problemsDir string, manifest seedManifest) error {
	if err := os.MkdirAll(problemsDir, 0755); err != nil {
		return fmt.Errorf("create problems directory: %w", err)
	}

	return fs.WalkDir(assets.ProblemsFS, "problems", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "problems" || path == seedManifestPath {
			return nil
		}

		relPath, err := filepath.Rel("problems", path)
		if err != nil {
			return err
		}
		if relPath == "." || strings.HasPrefix(relPath, "..") {
			return fmt.Errorf("unsafe embedded problem path %q", path)
		}
		destPath := filepath.Join(problemsDir, relPath)

		if d.IsDir() {
			return os.MkdirAll(destPath, 0755)
		}

		embedded, err := assets.ProblemsFS.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", path, err)
		}

		existing, err := os.ReadFile(destPath)
		if err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("read existing %s: %w", destPath, err)
			}
			return writeSeedFile(destPath, embedded)
		}

		entry, known := manifest.Files[path]
		if !known || entry.SHA256 == "" {
			// A file without canonical metadata is user-owned.
			return nil
		}
		if seedFileNeedsUpgrade(path, existing, embedded, entry) {
			return writeSeedFile(destPath, embedded)
		}
		// Modified by the user or already logically current: preserve local edits.
		return nil
	})
}

func writeSeedFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".seed-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp seed file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp seed file %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp seed file %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("install seed file %s: %w", path, err)
	}
	return nil
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func seedFileIsText(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json", ".md", ".txt":
		return true
	default:
		return false
	}
}

// canonicalSeedBytes normalizes line endings for text seed files. Binary assets
// retain their exact bytes so the hash stays representation-sensitive.
func canonicalSeedBytes(path string, data []byte) []byte {
	if !seedFileIsText(path) {
		return data
	}
	normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(normalized, []byte("\r"), []byte("\n"))
}

func canonicalSeedHash(path string, data []byte) string {
	return hashBytes(canonicalSeedBytes(path, data))
}

// seedFileNeedsUpgrade decides whether an untouched canonical seed file should
// be refreshed. Previous hashes may be raw Windows hashes from older manifests,
// so both canonical and raw existing hashes are accepted.
func seedFileNeedsUpgrade(path string, existing, embedded []byte, entry seedManifestFile) bool {
	canonicalExisting := canonicalSeedHash(path, existing)
	if canonicalExisting == canonicalSeedHash(path, embedded) {
		return false
	}
	rawExisting := hashBytes(existing)
	if canonicalExisting == entry.SHA256 || rawExisting == entry.SHA256 {
		return false
	}
	for _, previous := range entry.Previous {
		if canonicalExisting == previous || rawExisting == previous {
			return true
		}
	}
	return false
}

func loadSeedManifest() seedManifest {
	manifest := seedManifest{Files: map[string]seedManifestFile{}}
	data, err := assets.ProblemsFS.ReadFile(seedManifestPath)
	if err != nil {
		return manifest
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return seedManifest{Files: map[string]seedManifestFile{}}
	}
	if manifest.Files == nil {
		manifest.Files = map[string]seedManifestFile{}
	}
	return manifest
}

// LoadEmbeddedProblem loads a problem directly from the embedded binary assets.
func LoadEmbeddedProblem(dirName string) (*model.Problem, error) {
	problem, description, err := readEmbeddedProblem(dirName)
	if err != nil {
		return nil, err
	}
	problem.Description = description
	problem.Normalize()
	return problem, nil
}

// EmbeddedProblemDirs returns the sorted embedded problem folder names. Tests
// and validators use it to assert the catalog shape without touching disk.
func EmbeddedProblemDirs() ([]string, error) {
	entries, err := fs.ReadDir(assets.ProblemsFS, "problems")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}
