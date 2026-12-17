package requirements

// ReadState preserves the distinction between a current.json record and a
// legacy revision graph when a compiled read projection is restored. It is
// derived compiler metadata, never an authored record or mutation interface.
type ReadState struct{ CurrentStories, CurrentPersonas, CurrentFlags, CurrentTerms, CurrentDeprecations []string }

func (d Document) ReadState() ReadState {
	s := ReadState{}
	for _, v := range d.Stories {
		if v.current {
			s.CurrentStories = append(s.CurrentStories, v.Identity.ID)
		}
	}
	for _, v := range d.Personas {
		if v.current {
			s.CurrentPersonas = append(s.CurrentPersonas, v.Identity.ID)
		}
	}
	for _, v := range d.Flags {
		if v.current {
			s.CurrentFlags = append(s.CurrentFlags, v.Identity.ID)
		}
	}
	for _, v := range d.Terms {
		if v.current {
			s.CurrentTerms = append(s.CurrentTerms, v.Identity.ID)
		}
	}
	for _, v := range d.Deprecations {
		if v.current {
			s.CurrentDeprecations = append(s.CurrentDeprecations, v.Identity.ID)
		}
	}
	return s
}
func (d *Document) RestoreReadState(s ReadState) {
	makeSet := func(ids []string) map[string]bool {
		set := make(map[string]bool, len(ids))
		for _, id := range ids {
			set[id] = true
		}
		return set
	}
	stories, personas, flags, terms, deprecations := makeSet(s.CurrentStories), makeSet(s.CurrentPersonas), makeSet(s.CurrentFlags), makeSet(s.CurrentTerms), makeSet(s.CurrentDeprecations)
	for i := range d.Stories {
		d.Stories[i].current = stories[d.Stories[i].Identity.ID]
	}
	for i := range d.Personas {
		d.Personas[i].current = personas[d.Personas[i].Identity.ID]
	}
	for i := range d.Flags {
		d.Flags[i].current = flags[d.Flags[i].Identity.ID]
	}
	for i := range d.Terms {
		d.Terms[i].current = terms[d.Terms[i].Identity.ID]
	}
	for i := range d.Deprecations {
		d.Deprecations[i].current = deprecations[d.Deprecations[i].Identity.ID]
	}
}
