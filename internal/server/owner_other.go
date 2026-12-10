//go:build !unix

package server

import "os"

// ownedHere reports whether a file belongs to the user this process runs as; known is
// false where the system cannot say, as here: on Windows a file's mode bits do not say
// who may read it either, and the directory is the user's own profile.
//
// This is a documented limitation, not a check that passed: with known=false the
// secret, epoch and known-callers files are trusted as the state directory the
// operator configured holds them, where on Unix a file another user could read would
// be replaced or refused (see loadSecret). There is no portable ACL query in the
// standard library to do better here, and inventing one from mode bits would only
// pretend. Keep the state directory in the user's own profile, as app.StateDir does.
func ownedHere(os.FileInfo) (owned, known bool) { return false, false }
