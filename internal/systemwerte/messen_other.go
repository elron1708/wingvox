//go:build !windows

package systemwerte

// Beginne misst nur unter Windows.
func Beginne() (ende func()) { return func() {} }
