package server

import "strings"

// Native errors that actually appear in a panel retain their original native
// locator. A disposable extraction path is never part of portable input/output.
func deprecationNativeDiagnostics(i *deprecationReadInputs, s SelectedSnapshot) {
	replace := func(message string) string {
		for _, pair := range [][2]string{{s.SagaRoot, s.View.Owner.SagaRoot}, {s.SourceRoot, s.View.OriginalSourceRepository}} {
			if pair[0] != "" && pair[1] != "" {
				message = strings.ReplaceAll(message, pair[0], pair[1])
			}
		}
		return message
	}
	for f := range i.TargetReadFailures {
		i.TargetReadFailures[f].Reason = replace(i.TargetReadFailures[f].Reason)
	}
	for r := range i.Facts.Records {
		row := &i.Facts.Records[r]
		for a := range row.Assertions {
			assertion := &row.Assertions[a]
			assertion.RelatedCodeWarning = replace(assertion.RelatedCodeWarning)
			assertion.TargetHealth.Reason = replace(assertion.TargetHealth.Reason)
			if assertion.ReplacementHealth != nil {
				assertion.ReplacementHealth.Reason = replace(assertion.ReplacementHealth.Reason)
			}
			for c := range assertion.Code {
				assertion.Code[c].Resolution.Reason = replace(assertion.Code[c].Resolution.Reason)
			}
		}
		for st := range row.Stories {
			for reason := range row.Stories[st].Currency.Reasons {
				row.Stories[st].Currency.Reasons[reason].Message = replace(row.Stories[st].Currency.Reasons[reason].Message)
			}
		}
	}
}
