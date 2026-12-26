//go:build ignore

//kage:unit pixels

package main

var Decay float
var Seed float

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	old := imageSrc0UnsafeAt(srcPos)
	cur := imageSrc1UnsafeAt(srcPos)
	// Round up or down at random, in proportion to the remainder. Rounding to the
	// nearest level would leave faint pixels stuck forever at high frame rates.
	noise := fract(sin(dot(floor(dstPos.xy)+vec2(Seed*7, Seed*13), vec2(12.9898, 78.233))) * 43758.5453)
	faded := floor(old*Decay*255+noise) / 255
	return max(faded, cur)
}
