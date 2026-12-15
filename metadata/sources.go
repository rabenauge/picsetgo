package metadata

import "slices"

// FieldSource holds one decoded declaration before the adapter resolves
// competing values. NativeIndex, when present, indexes Metadata.Native.
// Selected marks the declaration used for the normalized field.
type FieldSource struct {
	Standard    string   `json:"standard"`
	Name        string   `json:"name,omitempty"`
	Source      string   `json:"source,omitempty"`
	NativeIndex *int     `json:"nativeIndex,omitempty"`
	Values      []string `json:"values"`
	Selected    bool     `json:"selected"`
}

// FieldSources lists declarations in adapter priority order. Repeated values
// belonging to one list are recorded together, including empty strings.
type FieldSources map[Field][]FieldSource

// Record saves values that come from an aggregate or a container declaration.
func (s *FieldSources) Record(standard, name string, fields Fields) {
	s.record(FieldSource{Standard: standard, Name: name}, fields)
}

// RecordBlock saves the fields decoded from block at index in Metadata.Native.
// The packet bytes are kept only in Native.
func (s *FieldSources) RecordBlock(index int, block NativeBlock, fields Fields) {
	s.record(FieldSource{Standard: block.Standard, Name: block.Name, Source: block.Source, NativeIndex: &index}, fields)
}

func (s *FieldSources) record(origin FieldSource, fields Fields) {
	for f, values := range fields {
		if len(values) == 0 {
			continue
		}
		if *s == nil {
			*s = make(FieldSources)
		}
		origin.Values = slices.Clone(values)
		(*s)[f] = append((*s)[f], origin)
	}
}

// SourcesFor returns an independent snapshot of the global declarations for f.
// For frame-local declarations use FrameSources[frame].For(f).
func (m *Metadata) SourcesFor(f Field) []FieldSource {
	if m == nil {
		return nil
	}
	return m.FieldSources.For(f)
}

// For returns an independent snapshot, or nil for an unknown field.
func (s FieldSources) For(f Field) []FieldSource {
	out := slices.Clone(s[f])
	for i, v := range out {
		out[i].Values = slices.Clone(v.Values)
		if v.NativeIndex != nil {
			out[i].NativeIndex = new(*v.NativeIndex)
		}
	}
	return out
}

func (m *Metadata) resolveSources() {
	m.Conflicts = m.FieldSources.resolve(m.Fields)
	m.FrameConflicts = nil
	for i, sources := range m.FrameSources {
		if i < 0 || i >= len(m.FrameFields) {
			continue
		}
		if conflicts := sources.resolve(m.FrameFields[i]); len(conflicts) != 0 {
			if m.FrameConflicts == nil {
				m.FrameConflicts = make(map[int][]Field)
			}
			m.FrameConflicts[i] = conflicts
		}
	}
}

// Preserve the adapter's normalization, including first/last occurrence
// rules. Identical declarations agree even when they use different standards.
func (s FieldSources) resolve(fields Fields) []Field {
	var conflicts []Field
	for f, list := range s {
		selected, conflict := false, false
		for i := range list {
			list[i].Selected = !selected && slices.Equal(fields[f], list[i].Values)
			selected = selected || list[i].Selected
			conflict = conflict || !slices.Equal(list[0].Values, list[i].Values)
		}
		if conflict {
			conflicts = append(conflicts, f)
		}
	}
	slices.Sort(conflicts)
	return conflicts
}
