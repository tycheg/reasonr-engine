package conformance

import (
	"context"
	"slices"
	"testing"

	reasonr "github.com/tycheg/reasonr-compiler"
)

// testText: a word search over an @text index (compiler plan 0026): every
// word of the term begins a word of the field, ignoring case and accents. A
// store that searches words answers it; otherwise the engine matches the
// rows it reads, with the same result.
func testText(t *testing.T, sf Factory) {
	f := newFixture(t, sf, options{})
	for i, l := range []string{"Café Central", "central station", "North Gate", "Gate-7 Central", ""} {
		f.exec(admin, f.id("Memo"), "Write", f.a.String(l), reasonr.Int(int64(i)))
	}
	memo, labelF, rankF := f.typ("Memo"), f.fieldRef("Memo", "label"), f.fieldRef("Memo", "rank")
	for _, c := range []struct {
		term reasonr.Value
		want []int64
	}{
		{f.a.String("cent"), []int64{0, 1, 3}},
		{f.a.String("CAFE"), []int64{0}},
		{f.a.String("gate cen"), []int64{3}},
		{f.a.String("7"), []int64{3}},
		{f.a.String("ral"), nil},
		{f.a.String("north, gate!"), []int64{2}},
		{f.a.String(" "), []int64{0, 1, 2, 3, 4}},
		{reasonr.None, []int64{0, 1, 2, 3, 4}},
	} {
		q := reasonr.FindSpec{Type: memo, Index: reasonr.NoIndex, Limit: 10, Cursor: reasonr.None,
			Where: []reasonr.Cond{{Field: reasonr.FieldPath{labelF}, Op: reasonr.OpMatches, Value: c.term}}}
		rows, err := f.st.Unit.Find(context.Background(), f.tenant, f.a, &q)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, r := range f.a.Elems(rows.Records) {
			got = append(got, f.a.Elems(r)[rankF].Int())
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("matches %s: %v, want %v", f.a.Format(c.term), got, c.want)
		}
	}
}
