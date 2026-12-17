package compiledsaga

// View is the read boundary shared by buffer and mapped-file consumers. Values
// returned from it own their bytes. The owner must Close the view when finished.
type View interface {
	Lookup(string) (Entity, bool, error)
	EntityAt(uint64) (Entity, error)
	Range(string) (uint64, uint64, error)
	Relationships(string, bool, string) ([]Edge, error)
	RelationshipsByType(string) ([]Edge, error)
	DocumentationAt(string, string, uint32, uint32) ([]Location, error)
	Close() error
}

var _ View = (*Reader)(nil)

func (r *Reader) related(id, kind string, incoming bool) ([]Entity, error) {
	edges, err := r.Relationships(id, incoming, kind)
	if err != nil {
		return nil, err
	}
	values := make([]Entity, 0, len(edges))
	for _, e := range edges {
		target := e.To
		if incoming {
			target = e.From
		}
		value, ok, err := r.Lookup(target)
		if err != nil {
			return nil, err
		}
		if ok {
			values = append(values, value)
		}
	}
	return values, nil
}
func (r *Reader) Children(id string) ([]Entity, error) { return r.related(id, "contains", false) }
func (r *Reader) Parents(id string) ([]Entity, error)  { return r.related(id, "contains", true) }
func (r *Reader) Evidence(id string) ([]Entity, error) { return r.related(id, "evidence", false) }
