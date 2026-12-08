// Package version holds the release version of this build (spec 17.6, S1), its commit,
// and the two fixed addresses that the program prints (plan AM38).
package version

// Release is the release version, MAJOR.MINOR.PATCH. make build and make release set it
// with -ldflags -X from the file VERSION. A build with no such flag has this default.
// The stamp step writes this line from the file VERSION. Do not edit it by hand.
var Release = "0.5.0"

// Commit is the commit of this build. make build and make release set it with
// -ldflags -X. A build with no such flag has "".
var Commit = ""

// DocsBase is the address of the folder of the user documents on the branch main of
// the public repository (plan AM38). lba doctor and lba uninstall print the address
// of a guide from it.
const DocsBase = "https://github.com/cleotev/browser_agent/blob/main/docs/user/"

// QuickStart is the address of the quick start (plan AM38). GUIDE of install.sh has
// the same value.
const QuickStart = "https://github.com/cleotev/browser_agent#quick-start"
