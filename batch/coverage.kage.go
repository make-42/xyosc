//go:build ignore

//kage:unit pixels

package main

// custom holds the position of the pixel along and across the shape, measured
// from its centre, followed by the shape's half length and half width.
func Fragment(dstPos vec4, srcPos vec2, color vec4, custom vec4) vec4 {
	// The overlap of a one pixel wide window with the shape on each axis.
	overlap := clamp(custom.zw+0.5-abs(custom.xy), vec2(0), min(custom.zw*2, vec2(1)))
	return color * (overlap.x * overlap.y)
}
