// This file of ivy binds the faces of a run that the font switches of NFSS
// reach (D72). nfss.go of upstream combines a switch of the series and a
// switch of the shape, as LaTeX does, and finds the face of the pair by a
// name, such as the bold sans or the bold italic. buildEngine binds those
// faces only with the Latin Modern that upstream embeds. A run of ivy names
// its faces, so ivy binds them here, from the files that the program gives.

package engine

// bindFaces binds the faces of faces that buildEngine does not bind, under
// the names that nfss.go reads. A face that is nil stays unbound, and NFSS
// then takes the face of the nearest pair, as upstream does.
func (e *Engine) bindFaces(faces Faces, size int) error {
	for _, b := range []struct {
		name string
		data []byte
	}{
		{"sl", faces.Slant},
		{"sc", faces.Caps},
		{boldItalicName, faces.BoldItalic},
		{boldSlantName, faces.BoldSlant},
		{capsSlantName, faces.CapsSlant},
		{sansBoldName, faces.SansBold},
		{sansItalicName, faces.SansItalic},
		{sansBoldSlantName, faces.SansBoldItalic},
	} {
		if err := e.bindOptionalFont(b.name, b.data, size); err != nil {
			return err
		}
	}
	// \slshape and \scshape are copies of \sl and \sc, as buildEngine
	// makes them.
	e.aliasFontSwitches()
	return nil
}
