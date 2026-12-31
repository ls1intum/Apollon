package apollon

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestRender(t *testing.T) {
	model, err := os.ReadFile("../testdata/models/20.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Render(model, false)
	if err != nil {
		t.Fatal(err)
	}
	var regions []struct {
		ID   string
		Kind string
		Rect *struct{ X, Y, Width, Height float64 }
	}
	if err := json.Unmarshal(d.Regions(), &regions); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(d.PDF(), []byte("%PDF-")) || len(regions) == 0 || d.Width() <= 0 || d.Height() <= 0 {
		t.Fatal("incomplete diagram")
	}
	for _, r := range regions {
		if r.Kind == "member" {
			if got := d.ElementAt(r.Rect.X+r.Rect.Width/2, r.Rect.Y+r.Rect.Height/2, 10); got != r.ID {
				t.Errorf("got %q at the center of %q", got, r.ID)
			}
		}
	}
	if _, err := Render([]byte("{}"), false); err == nil {
		t.Error("expected an error for an invalid model")
	}
}

func TestPanicBecomesError(t *testing.T) {
	d, err := guard(func() (*Diagram, error) { panic("broken") })
	if d != nil || err == nil {
		t.Errorf("got %v and %v", d, err)
	}
}
