package buildver

// The unexported names buildver_test.go (package buildver_test, outside
// the package, since its test images import asm, and asm imports
// bootdata, which imports buildver) needs.
var (
	GenerateWith = generate
	VersionForm  = versionForm
)
