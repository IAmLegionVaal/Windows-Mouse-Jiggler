package core

import "testing"

func TestValidate(t *testing.T) {
	for _, c := range []struct {
		s, d int
		ok   bool
	}{{5, 1, true}, {3600, 20, true}, {30, 2, true}, {4, 2, false}, {3601, 2, false}, {30, 0, false}, {30, 21, false}, {-1, 2, false}} {
		ms, d, e := Validate(c.s, c.d)
		if (e == nil) != c.ok || (c.ok && (ms != uint32(c.s*1000) || d != int32(c.d))) {
			t.Fatalf("%+v: %d %d %v", c, ms, d, e)
		}
	}
}
func TestDirection(t *testing.T) {
	for _, c := range []struct{ x, l, r, w int32 }{{0, 0, 1920, 2}, {1919, 0, 1920, -2}, {-1920, -1920, 0, 2}, {-1, -1920, 0, -2}, {500, 0, 1000, -2}} {
		if got := Direction(c.x, c.l, c.r, 2); got != c.w {
			t.Fatalf("%+v: got %d", c, got)
		}
	}
}
