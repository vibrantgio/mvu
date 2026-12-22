//go:build !darwin

package quitsource

func quit(int) bool { return false }
