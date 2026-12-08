// Package version holds the release version of this build (spec 17.6, S1).
package version

// Release is the release version, MAJOR.MINOR.PATCH. The release build sets it with
// -ldflags -X from the file VERSION (#484). A build with no stamp has this default.
var Release = "0.5.0"
