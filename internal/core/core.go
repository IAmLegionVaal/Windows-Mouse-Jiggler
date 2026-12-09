package core

import "fmt"

// Validate returns a checked timer interval and movement distance.
func Validate(seconds, distance int) (uint32, int32, error) {
	if seconds < 5 || seconds > 3600 {
		return 0, 0, fmt.Errorf("interval must be 5 to 3600 seconds")
	}
	if distance < 1 || distance > 20 {
		return 0, 0, fmt.Errorf("movement must be 1 to 20 relative units")
	}
	return uint32(seconds * 1000), int32(distance), nil
}

// Direction chooses the half of the current monitor with room for movement.
func Direction(x, left, right, distance int32) int32 {
	if int64(x)-int64(left) > int64(right)-1-int64(x) {
		return -distance
	}
	return distance
}
