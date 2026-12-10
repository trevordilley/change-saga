package livingapp

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// Product-code diffing intentionally excludes .saga files. Inspect committed
// Quality/intent changes separately when the Saga lives in this source repo;
// never interpret another checkout's working files as historical records.
func qualityRecordChanges(ctx context.Context, checkout, root, base, head string) ([]string, error) {
	top, err := gitexec.Output(ctx, "-C", checkout, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	canonicalTop, err := filepath.EvalSymlinks(strings.TrimSpace(string(top)))
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(canonicalTop, canonicalRoot)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, nil
	}
	prefix := filepath.ToSlash(rel) + "/"
	if rel == "." {
		prefix = ""
	}
	data, err := gitexec.Output(ctx, "-C", canonicalTop, "diff", "--name-only", "--no-renames", "-z", base, head, "--", ":(literal)"+filepath.ToSlash(rel))
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, path := range strings.Split(string(data), "\x00") {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		path = strings.TrimPrefix(path, prefix)
		// Execution history and evidence metadata are not selection triggers.
		// Exact source dependencies recorded by implementation evidence are still
		// walked by the product/test-source ownership graph.
		if strings.Contains(path, ".test/runs/") || strings.Contains(path, ".test/evidence/") {
			continue
		}
		if strings.HasPrefix(path, quality.RootDir+"/") || strings.Contains(path, "/"+quality.RootDir+"/") || strings.Contains(path, "/"+applayout.RequirementsDir+"/") {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// Return stable current owners. A bank edit conservatively selects that bank's
// entries; removed/unknown records remain explicit gaps rather than a clean no-op.
func (s *session) qualityRecordOwners(path string) []string {
	owners := []string{}
	for _, bank := range s.quality.Banks {
		if path == quality.BankPath(bank.ID) {
			for _, entry := range bank.Tests {
				owners = append(owners, quality.AutomatedTestTarget(s.quality.SagaID, bank.ID, entry.ID))
			}
		}
	}
	for _, test := range s.quality.TestCases {
		dir := quality.RootDir + "/test-cases/" + test.Identity.ID + ".test/"
		if test.Feature != "" {
			dir = applayout.FeatureRel(test.Feature) + "/" + dir
		}
		if strings.HasPrefix(path, dir) {
			urn, _ := qualityid.TestCase(s.quality.SagaID, test.Identity.ID)
			owners = append(owners, urn)
		}
	}
	for _, story := range s.requirements.Stories {
		if strings.HasPrefix(path, requirements.StoryPackagePath(story.Feature, story.Identity.ID)+"/") {
			owners = append(owners, "urn:change-saga:"+s.requirements.SagaID+":story:"+story.Identity.ID)
		}
	}
	for _, relation := range s.requirements.Relations {
		if path == requirements.RelationPath(relation.Feature, relation.ID) {
			owners = append(owners, relation.From, relation.To)
		}
	}
	return uniqueSorted(owners)
}
