package rtf

import (
	"strings"
	"testing"
)

// TestPageAlign checks that \vertalc, \vertalj and \vertalb give the pages
// of a section -ivy-page-align (D82), that \vertalt keeps the top, and that
// \sectd puts the alignment back to the top.
func TestPageAlign(t *testing.T) {
	for _, tt := range []struct {
		name, section, want string
	}{
		{"none", ``, ""},
		{"top", `\vertalt`, ""},
		{"center", `\vertalc`, "-ivy-page-align: center;"},
		{"justify", `\vertalj`, "-ivy-page-align: justify;"},
		{"bottom", `\vertalb`, "-ivy-page-align: bottom;"},
		{"sectd", `\vertalc\sectd`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, sheet := convertHTML(t, []byte(`{\rtf1\ansi`+tt.section+` Text\par}`))
			if tt.want == "" {
				if strings.Contains(sheet, "-ivy-page-align") {
					t.Errorf("expected no vertical alignment:\n%s", sheet)
				}
				return
			}
			if !strings.Contains(sheet, tt.want) {
				t.Errorf("expected %q in the style sheet:\n%s", tt.want, sheet)
			}
		})
	}
}
