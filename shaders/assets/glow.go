//go:build ignore

//kage:unit pixels

package main

var Strength float

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	clr := imageSrc2UnsafeAt(srcPos)

	weights := [...]float{
		0.398942280401, 0.386668116803, 0.352065326764, 0.301137432155, 0.241970724519, 0.182649085389, 0.129517595666, 0.0862773188265, 0.0539909665132,
	}
	// The centre pixel is gathered once: by the sample at distance 0 of each of
	// the 8 directions, and by all 9 samples of the zero direction.
	sum := clr * 6.324757090245
	for bx := 0; bx < 3; bx++ {
		for by := 0; by < 3; by++ {
			if bx != 1 || by != 1 {
				dir := vec2(float(bx-1), float(by-1))
				for i := 1; i < 9; i++ {
					sum += imageSrc2At(srcPos+dir*float(i)) * weights[i]
				}
			}
		}
	}
	sum = (1-Strength)*clr + Strength*sum

	return sum
}
