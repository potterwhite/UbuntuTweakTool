package module

import "context"

// Runner executes system commands. Tests can replace it with a fake runner.
type Runner interface {
	Output(ctx context.Context, name string, args ...string) (string, error)
	Run(ctx context.Context, name string, args ...string) error
}

// Change is the result of probing one module. Needed is false when the system
// already matches the requested state.
type Change struct {
	Module  string
	Current string
	Target  string
	Needed  bool

	// Pending contains module-specific values that Apply should act on, such
	// as the package names missing during planning.
	Pending []string

	// Fingerprint identifies the exact pre-apply state for modules that edit
	// files. Apply refuses to continue if the file changed after planning.
	Fingerprint string

	// Recovery is an optional human-readable recovery hint.
	Recovery string

	// NeedsReboot tells the caller that a reboot is required before the change
	// can be fully confirmed.
	NeedsReboot bool
}

// Module is the small contract shared by every UTT capability.
type Module interface {
	Name() string
	Plan(ctx context.Context) (Change, error)
	Apply(ctx context.Context, change Change) error
	Verify(ctx context.Context) error
}
