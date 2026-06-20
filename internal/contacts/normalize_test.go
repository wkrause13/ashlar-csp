package contacts

import "testing"

func TestSplitName(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantFirst string
		wantLast  string
	}{
		{"empty", "", "", ""},
		{"whitespace only", "   ", "", ""},
		{"single name", "Afayyaz", "", "Afayyaz"},
		{"first last", "Paul Greenstreet", "Paul", "Greenstreet"},
		{"first middle last", "Vijay Kumar Gupta", "Vijay Kumar", "Gupta"},
		{"last comma first", "Zetam, Landry", "Landry", "Zetam"},
		{"last comma first with extra spaces", "Damani,   Arshif", "Arshif", "Damani"},
		{"two-word last name with comma", "Jimenez Vega, Moises", "Moises", "Jimenez Vega"},
		{"trailing dot", "Shivanshi .", "", "Shivanshi"},
		{"parenthetical vendor suffix", "Calvo, Allan (Vendor - CR Tres Rios/Heredia - Infinite)", "Allan", "Calvo"},
		{"parenthetical without comma", "Kevin (Vendor - Something)", "", "Kevin"},
		{"parenthetical preserves first+last", "Paul Greenstreet (Contractor)", "Paul", "Greenstreet"},
		{"name then parens then trailing space", "  Allen Leigh  ", "Allen", "Leigh"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotFirst, gotLast := SplitName(tt.input)
			if gotFirst != tt.wantFirst || gotLast != tt.wantLast {
				t.Errorf("SplitName(%q) = (%q, %q); want (%q, %q)",
					tt.input, gotFirst, gotLast, tt.wantFirst, tt.wantLast)
			}
		})
	}
}
