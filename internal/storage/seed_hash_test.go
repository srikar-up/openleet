package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCanonicalSeedHashNormalizesTextLineEndings(t *testing.T) {
	dir := t.TempDir()
	lfPath := filepath.Join(dir, "problem.json")
	crlfPath := filepath.Join(dir, "description.md")
	binPath := filepath.Join(dir, "logo.png")
	if err := os.WriteFile(lfPath, []byte("{\n  \"id\": \"001\"\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(crlfPath, []byte("line one\r\nline two\rline three\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath, []byte{0, 13, 10, 255}, 0644); err != nil {
		t.Fatal(err)
	}
	lf, _ := os.ReadFile(lfPath)
	crlf := []byte("{\r\n  \"id\": \"001\"\r\n}\r\n")
	if canonicalSeedHash(lfPath, lf) != canonicalSeedHash(lfPath, crlf) {
		t.Fatal("JSON CRLF and LF must hash identically")
	}
	if canonicalSeedHash(crlfPath, []byte("line one\r\nline two\rline three\n")) != canonicalSeedHash(crlfPath, []byte("line one\nline two\nline three\n")) {
		t.Fatal("MD lone CR/CRLF must normalize to LF")
	}
	raw := []byte{0, 13, 10, 255}
	if canonicalSeedHash(binPath, raw) == canonicalSeedHash(binPath, []byte{0, 10, 255}) {
		t.Fatal("binary hashes must remain raw")
	}
}

func TestSeedUpgradeCanonicalAndLegacyRawHashes(t *testing.T) {
	path := "problems/001_two_sum/problem.json"
	embedded := []byte("{\n  \"version\": 2\n}\n")
	sameCRLF := []byte("{\r\n  \"version\": 2\r\n}\r\n")
	oldCRLF := []byte("{\r\n  \"version\": 1\r\n}\r\n")
	entry := seedManifestFile{SHA256: canonicalSeedHash(path, embedded)}

	if seedFileNeedsUpgrade(path, sameCRLF, embedded, entry) {
		t.Fatal("logically identical CRLF content must not be overwritten")
	}

	rawLegacy := seedManifestFile{
		SHA256:   canonicalSeedHash(path, embedded),
		Previous: []string{hashBytes(oldCRLF)},
	}
	if !seedFileNeedsUpgrade(path, oldCRLF, embedded, rawLegacy) {
		t.Fatal("old raw Windows previous hash must upgrade")
	}

	canonicalLegacy := seedManifestFile{
		SHA256:   canonicalSeedHash(path, embedded),
		Previous: []string{canonicalSeedHash(path, oldCRLF)},
	}
	if !seedFileNeedsUpgrade(path, oldCRLF, embedded, canonicalLegacy) {
		t.Fatal("canonical previous hash must upgrade")
	}

	userEdited := []byte("{\r\n  \"user\": true\r\n}\r\n")
	userEntry := seedManifestFile{
		SHA256:   canonicalSeedHash(path, embedded),
		Previous: []string{hashBytes(oldCRLF)},
	}
	if seedFileNeedsUpgrade(path, userEdited, embedded, userEntry) {
		t.Fatal("user-modified seed must be preserved")
	}
}
