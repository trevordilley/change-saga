package applayout

const DefinitionOfDoneDir = WaysOfWorkingDir + "/definition-of-done"

// WorkKindIDs is the defined reading order of workflow guidance beneath Definition of Done.
var WorkKindIDs = []string{"features", "tasks", "bugs"}

func WorkKindTitle(id string) (string, bool) {
	switch id {
	case "features":
		return "Features", true
	case "tasks":
		return "Tasks", true
	case "bugs":
		return "Bugs", true
	}
	return "", false
}

// WaysOfWorkingDeckTitle identifies the three defined process guidance pages.
// Their bundle names and IDs are fixed; slide content and evidence are authored data.
func WaysOfWorkingDeckTitle(id string) (string, bool) {
	switch id {
	case "version-control-strategy":
		return "Version Control Strategy", true
	case "reviewing-work":
		return "Reviewing Work", true
	case "releasing-work":
		return "Releasing Work", true
	}
	return "", false
}

var WaysOfWorkingDeckIDs = []string{"version-control-strategy", "reviewing-work", "releasing-work"}
