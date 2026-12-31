// Package apollon is the binding of the diagram renderer for iOS and Android.
// It is a separate module so that the renderer itself stays free of mobile tooling.
package apollon

import (
	"encoding/json"
	"fmt"

	diagram "github.com/ls1intum/Apollon/go-renderer"
)

// Diagram is a rendered model. It is immutable and safe for concurrent use.
type Diagram struct {
	view    *diagram.View
	regions []byte
}

// Render draws the JSON of an Apollon model of version 2, 3 or 4.
func Render(model []byte, dark bool) (*Diagram, error) {
	return guard(func() (*Diagram, error) { return render(model, dark) })
}

// guard reports a panic as an error. A panic in a library ends the whole app.
func guard(draw func() (*Diagram, error)) (d *Diagram, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			d, err = nil, fmt.Errorf("renderer failed: %v", cause)
		}
	}()
	return draw()
}

func render(model []byte, dark bool) (*Diagram, error) {
	view, err := diagram.Options{}.RenderView(model, dark)
	if err != nil {
		return nil, err
	}
	regions, err := json.Marshal(view.Regions)
	if err != nil {
		return nil, err
	}
	return &Diagram{view: view, regions: regions}, nil
}

// PDF returns a document with a single page.
func (d *Diagram) PDF() []byte { return d.view.PDF }

// Width returns the width of the page in points.
func (d *Diagram) Width() float64 { return d.view.Width }

// Height returns the height of the page in points.
func (d *Diagram) Height() float64 { return d.view.Height }

// Regions returns a JSON array with the ID, kind, label and area of each element
// in points. The origin is the top left corner of the page.
func (d *Diagram) Regions() []byte { return d.regions }

// ElementAt returns the ID of the element at a point, or an empty string.
func (d *Diagram) ElementAt(x, y, tolerance float64) string {
	return d.view.HitTest(x, y, tolerance)
}
