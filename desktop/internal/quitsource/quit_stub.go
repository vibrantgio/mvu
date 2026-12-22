//go:build !darwin

package quitsource

func quit(int) bool { return false }

func pressQuit() bool { return false }

func holdView(uintptr) {}
