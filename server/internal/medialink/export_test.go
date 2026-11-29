package medialink

import "testing"

func SetProcessUID(t *testing.T, uid int) {
	previous := processUID
	processUID = func() int { return uid }
	t.Cleanup(func() { processUID = previous })
}
