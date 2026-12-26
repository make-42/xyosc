//go:build ignore

//kage:unit pixels

package main

var Background vec4
var Saturation float

// Adds the halo to the frame, treating everything above the background as light.
func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	frame := imageSrc0UnsafeAt(srcPos)
	halo := imageSrc1UnsafeAt(srcPos)
	light := max(frame.rgb-Background.rgb, vec3(0)) + halo.rgb
	grey := vec3(dot(light, vec3(0.299, 0.587, 0.114)))
	light = max(mix(grey, light, Saturation), vec3(0))
	// Dim all channels together when one would overflow. Clipping them one by one
	// would wash bright areas out to white.
	ratio := light / max(vec3(1)-Background.rgb, vec3(0.001))
	light /= max(1, max(ratio.r, max(ratio.g, ratio.b)))
	alpha := min(frame.a+halo.a, 1)
	return vec4(min(min(frame.rgb, Background.rgb)+light, vec3(alpha)), alpha)
}
