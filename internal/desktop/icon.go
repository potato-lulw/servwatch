package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

const iconSize = 64

// NoColor draws nothing, which leaves an empty space.
const NoColor Color = -1

var fillColors = map[Color]color.NRGBA{
	Gray:   {R: 150, G: 150, B: 150, A: 255},
	Green:  {R: 46, G: 194, B: 126, A: 255},
	Yellow: {R: 245, G: 194, B: 17, A: 255},
	Red:    {R: 224, G: 27, B: 36, A: 255},
}

// Icon draws a filled circle, so there are no image files to ship.
func Icon(shade Color) ([]byte, error) {
	picture := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	center := float64(iconSize) / 2
	radius := center * 0.72

	for y := range iconSize {
		for x := range iconSize {
			distance := math.Hypot(float64(x)+0.5-center, float64(y)+0.5-center)
			// Pixels on the edge are partly see-through, which makes the circle smooth.
			coverage := min(max(radius-distance+0.5, 0), 1)

			pixel := fillColors[shade]
			if shade != NoColor {
				pixel.A = uint8(coverage * 255)
			}
			picture.SetNRGBA(x, y, pixel)
		}
	}

	var encoded bytes.Buffer
	err := png.Encode(&encoded, picture)
	return encoded.Bytes(), err
}
