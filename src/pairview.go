package main

// The two upper finder marks identify the centered pairing graphic without
// decoding, recording, or copying its contents. Work directly on the frame
// already being drawn to the panel, and never keep any of the pixels.
func pairingGraphic(frame []byte) bool {
	if len(frame) != width*height*4 {
		return false
	}
	sample := func(x, y int) int {
		i := (y*width + x) * 4
		b, g, r := frame[i], frame[i+1], frame[i+2]
		if b < 25 && g < 25 && r < 25 {
			return -1
		}
		if b > 230 && g > 230 && r > 230 {
			return 1
		}
		return 0
	}
	for y := 70; y < 405; y += 2 {
		for x := 345; x < 435; x++ {
			if sample(x, y) != -1 {
				continue
			}
			for step := 2; step <= 5; step++ {
				if finderMark(sample, x, y, step, false) && finderMark(sample, x, y, step, true) {
					for rx := width - 1 - x - 3; rx <= width-1-x+3; rx++ {
						if finderMark(sample, rx, y, step, false) && finderMark(sample, rx, y, step, true) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func finderMark(sample func(int, int) int, x, y, step int, vertical bool) bool {
	cross := func(offset int) int {
		if vertical {
			return sample(x, y+offset)
		}
		return sample(x+offset, y)
	}
	return cross(-3*step) == -1 && cross(-2*step) == 1 && cross(-step) == -1 && cross(0) == -1 && cross(step) == -1 && cross(2*step) == 1 && cross(3*step) == -1 && cross(-4*step) == 1
}
