package diagram

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

func authoredAbstractionLevels(d Document, e Element) []AbstractionLevel {
	if d.Abstraction == nil {
		return nil
	}
	r, err := d.Abstraction.elementRange(e)
	if err != nil {
		return nil
	}
	return append([]AbstractionLevel{}, d.Abstraction.Levels[r.From:r.Through+1]...)
}
func WriteAbstractionRegistry(out io.Writer, a *Abstraction) {
	if a == nil {
		return
	}
	fmt.Fprintln(out, "Levels of abstraction (abstract to concrete):")
	for i, l := range a.Levels {
		opening := ""
		if i == a.openingIndex() {
			opening = " (opening)"
		}
		fmt.Fprintf(out, "  %s: %q zoom=%g%s\n", l.ID, l.Name, l.Zoom, opening)
	}
}
func WriteElementAbstraction(out io.Writer, a *ElementAbstraction) {
	if a == nil {
		return
	}
	from, through := a.From, a.Through
	if from == "" {
		from = "first"
	}
	if through == "" {
		through = "last"
	}
	fmt.Fprintf(out, "    abstraction: %s through %s\n", from, through)
	if a.Expands != "" {
		fmt.Fprintf(out, "    expands: %s\n", a.Expands)
	}
	if a.LevelMap != nil {
		keys := make([]string, 0, len(a.LevelMap))
		for k := range a.LevelMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(out, "    level_map: %s -> %s\n", k, a.LevelMap[k])
		}
	}
}
func WriteAbstractionScopes(out io.Writer, scopes []AbstractionScope) {
	for _, s := range scopes {
		label := s.Path
		if label == "" {
			label = "root"
		}
		fmt.Fprintf(out, "Abstraction scope %s: %s", label, s.Mode)
		if len(s.Levels) > 0 {
			fmt.Fprintf(out, "; opening=%s (%s)", s.Levels[s.Initial].ID, s.Levels[s.Initial].Name)
		}
		if s.Mode == "mapped" {
			for i, host := range s.HostLevels {
				for _, parent := range scopes {
					if parent.Path == s.Parent {
						fmt.Fprintf(out, "; %s -> %s", s.Levels[i].ID, parent.Levels[host].ID)
					}
				}
			}
			fmt.Fprint(out, "; clamps at first/last child level")
		}
		fmt.Fprintln(out)
		for _, l := range s.Levels {
			fmt.Fprintf(out, "  %s: %q zoom=%g\n", l.ID, l.Name, l.Zoom)
		}
	}
}
func WriteAbstractionInstance(out io.Writer, v *AbstractionInstance) {
	if v == nil {
		return
	}
	fmt.Fprintf(out, "    effective root levels: %s\n", strings.Join(v.Membership, ", "))
	if len(v.Membership) == 0 {
		fmt.Fprintln(out, "    no active root named-level membership (local authored range remains inspectable)")
	}
	if len(v.Gates) > 0 {
		fmt.Fprintf(out, "    source gates: %s\n", strings.Join(v.Gates, ", "))
	}
	if v.Expands != "" {
		fmt.Fprintf(out, "    resolved expansion target: %s\n", v.Expands)
	}
	if v.Suppressed {
		fmt.Fprintln(out, "    legacy overview-only paint suppressed by fixed detailed presentation")
	}
}
