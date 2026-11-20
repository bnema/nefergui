package css

import "testing"

func TestCursorResizeKeywords(t *testing.T) {
	en := Compile(Sheet{}, Parse(`a{cursor:col-resize} b{cursor:row-resize} c{cursor:row-resize; cursor:grab}`))
	for _, tc := range []struct {
		typ  string
		want Keyword
	}{{"a", KeywordColResize}, {"b", KeywordRowResize}, {"c", KeywordRowResize}} {
		if got := en.Compute(&Element{Type: tc.typ}, nil).Style.Cursor; got != tc.want {
			t.Errorf("%s: cursor %v, want %v", tc.typ, got, tc.want)
		}
	}
	if keywordNames[KeywordColResize] != "col-resize" || keywordNames[KeywordRowResize] != "row-resize" {
		t.Error("keyword names")
	}
}
