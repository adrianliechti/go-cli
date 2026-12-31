package tui

// Scroll is a window onto rows that do not all fit. Call Resize before
// drawing, then draw the rows from Offset on.
type Scroll struct {
	Offset int // the first visible row
	Rows   int // how many are visible
	Total  int // how many there are
}

// Resize sets the number of rows and keeps the window within them.
func (s *Scroll) Resize(rows, total int) {
	s.Rows, s.Total = max(rows, 0), total
	s.By(0)
}

// By moves the window down, or up for a negative number of rows.
func (s *Scroll) By(rows int) {
	s.Offset = max(min(s.Offset+rows, s.Total-s.Rows), 0)
}

// Show moves the window as little as possible to make a row visible.
func (s *Scroll) Show(row int) {
	s.Offset = max(min(s.Offset, row), row-s.Rows+1, 0)
	s.By(0)
}

// AtEnd reports whether the last row is visible.
func (s Scroll) AtEnd() bool { return s.Offset >= s.Total-s.Rows }

// HandleKey moves the window and reports whether the key does that.
func (s *Scroll) HandleKey(ev KeyEvent) bool {
	by, ok := movement(ev, s.Rows, s.Total)
	s.By(by)
	return ok
}

// movement gives the number of rows that a key moves by.
func movement(ev KeyEvent, page, total int) (rows int, ok bool) {
	switch ev.Key {
	case KeyUp:
		return -1, true
	case KeyDown:
		return 1, true
	case KeyPgUp:
		return -max(page, 1), true
	case KeyPgDn:
		return max(page, 1), true
	case KeyHome:
		return -total, true
	case KeyEnd:
		return total, true
	}
	return 0, false
}

// HandleMouse moves the window with the wheel.
func (s *Scroll) HandleMouse(ev MouseEvent) bool {
	if ev.Kind != MouseWheel {
		return false
	}
	s.By(3 * ev.WheelDelta)
	return true
}

// Thumb returns the part of the visible rows that a scrollbar fills. Both
// are zero if everything fits.
func (s Scroll) Thumb() (from, to int) {
	if s.Total <= s.Rows || s.Rows == 0 {
		return 0, 0
	}
	size := max(1, s.Rows*s.Rows/s.Total)
	from = s.Offset * (s.Rows - size) / (s.Total - s.Rows)
	return from, from + size
}
