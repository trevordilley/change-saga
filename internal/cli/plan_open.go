package cli

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/gitdiff"
)

// Plan destinations are navigation only: they never change server identity or
// require an operator to send viewer notifications after ordinary Saga edits.
func planOpenPath(root, value string, tasks, live bool, rng gitdiff.Range) (string, error) {
	if value == "" {
		if tasks || live {
			return "", fmt.Errorf("--tasks and --live require --plan")
		}
		return "", nil
	}
	if live && !tasks {
		return "", fmt.Errorf("--live requires --tasks")
	}
	_, plan, err := planOf(root, value)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(value, "urn:") && value != plan.Target {
		return "", fmt.Errorf("--plan must identify a Plan in this Saga")
	}
	if live && (rng.HeadRevision() != "HEAD" || plan.Delivered()) {
		return "", fmt.Errorf("Live updates require a working-tree HEAD opening and an undelivered Plan")
	}
	path := "/plans/" + url.PathEscape(plan.ID)
	if tasks {
		path += "/tasks"
	}
	if live {
		path += "?live=1"
	}
	return path, nil
}
