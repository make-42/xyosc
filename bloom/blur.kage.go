//go:build ignore

//kage:unit pixels

package main

var Direction vec2

// A 9 texel gaussian, taken in 5 samples by letting linear interpolation weigh
// pairs of neighbouring texels.
func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	sum := imageSrc0At(srcPos) * 0.227027027
	for i := 0; i < 2; i++ {
		offset := 1.3846153846
		weight := 0.3162162162
		if i == 1 {
			offset = 3.2307692308
			weight = 0.0702702703
		}
		sum += (bilinear(srcPos+Direction*offset) + bilinear(srcPos-Direction*offset)) * weight
	}
	return sum
}

func bilinear(p vec2) vec4 {
	p0 := floor(p-0.5) + 0.5
	t := p - p0
	top := mix(imageSrc0At(p0), imageSrc0At(p0+vec2(1, 0)), t.x)
	bottom := mix(imageSrc0At(p0+vec2(0, 1)), imageSrc0At(p0+vec2(1, 1)), t.x)
	return mix(top, bottom, t.y)
}
