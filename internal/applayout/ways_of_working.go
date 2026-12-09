package applayout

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
