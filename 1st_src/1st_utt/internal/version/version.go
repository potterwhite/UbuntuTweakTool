package version

// Version is updated by release-please. It is a variable so downstream
// packagers can set it with -ldflags "-X .../internal/version.Version=...".
var Version = "0.2.0-dev" // x-release-please-version
