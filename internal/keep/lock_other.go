//go:build !unix

package keep

// lockSettings takes no lock where the system has no flock to take, as here: the atomic
// Save still keeps a reader from finding half-written settings, only two writers at once
// may lose a change — the behavior before the lock existed.
func lockSettings(string) (func(), error) {
	return func() {}, nil
}
