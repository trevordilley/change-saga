package prototypes

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/currentrecord"
)

// ResolvePin selects exact authored content from the registered prototype or
// its Git history. It never substitutes current content for a missing digest.
// Resolved historical values join this in-memory document only, so resource
// serving uses the same selection and containment checks as the full viewer.
func (d *Document) ResolvePin(target, digest string) (*Prototype, *Revision, error) {
	return d.resolvePin(target, digest, nil)
}

// ResolvePinAt retains the original Git history when files are captured from a
// selected tree. The source commit bounds lookup; no temporary path discovers Git.
func (d *Document) ResolvePinAt(target, digest string, source currentrecord.GitSource) (*Prototype, *Revision, error) {
	return d.resolvePin(target, digest, &source)
}

func (d *Document) resolvePin(target, digest string, source *currentrecord.GitSource) (*Prototype, *Revision, error) {
	id, err := parsePrototypeURN(target, d.SagaID)
	if err != nil {
		return nil, nil, err
	}
	p := d.Find(id)
	if p == nil {
		return nil, nil, fmt.Errorf("prototype %s is missing", id)
	}
	if !currentrecord.ValidDigest(digest) {
		return p, nil, fmt.Errorf("prototype source requires an exact content digest")
	}
	for i := range p.Revisions {
		got, err := currentrecord.Digest(p.Revisions[i])
		if err == nil && got == digest {
			return p, &p.Revisions[i], nil
		}
	}
	var saved currentrecord.GitContent
	if source == nil {
		saved, err = currentrecord.FindGitContent(d.Root, prototypePath(p.Feature, id), digest)
	} else {
		saved, err = currentrecord.FindGitContentAt(*source, prototypePath(p.Feature, id), digest)
	}
	if err != nil {
		return p, nil, err
	}
	value := Revision{Schema: RevisionSchemaURL, Version: Version, ID: "sha256-" + strings.TrimPrefix(digest, "sha256:"), Parents: []string{}, CreatedAt: p.Identity.CreatedAt}
	if err := currentrecord.Project(saved.Content, &value); err != nil {
		return p, nil, err
	}
	if err := validateRevision(value, d.SagaID, id); err != nil {
		return p, nil, err
	}
	// Retained content-addressed packages are independent of the current pin.
	// If an older legacy package was removed, disclose that absence explicitly.
	p.Revisions = append(p.Revisions, value)
	return p, &p.Revisions[len(p.Revisions)-1], nil
}

// CheckFiles verifies the selected HTML package before a viewer or author uses
// it. Repository files are read from their pinned commit by ReadRepoFile.
func (d Document) CheckFiles(p Prototype, revision Revision) error {
	if revision.Source.Kind != SourceHTML {
		return nil
	}
	dir, err := d.RevisionDir(p, revision.ID)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(d.Root, dir)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("prototype package escapes Saga")
	}
	checked := d.Root
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		checked = filepath.Join(checked, part)
		if present, err := realDirectory(checked); err != nil || !present {
			return fmt.Errorf("saved prototype package is missing or unsafe")
		}
	}
	if present, err := realDirectory(filepath.Join(dir, "html")); err != nil || !present {
		return fmt.Errorf("saved prototype HTML is missing or unsafe")
	}
	actual, err := digestTree(filepath.Join(dir, "html"))
	if err != nil {
		return fmt.Errorf("saved prototype HTML package is missing or unsafe: %w", err)
	}
	if actual != revision.Source.ContentDigest {
		return fmt.Errorf("saved prototype HTML package digest mismatch")
	}
	info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(revision.Source.Entrypoint)))
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("saved prototype entrypoint is missing or unsafe")
	}
	return nil
}
