package ubuntupro

import (
	"context"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "ubuntu-pro"

type Module struct{}

func New() *Module {
	return &Module{}
}

func (m *Module) Name() string {
	return name
}

func (m *Module) ManualSteps() []string {
	return []string{
		"Ubuntu Pro is an authorization decision, not an automated package setting; check `pro status` yourself",
		"if attachment is wanted, run `sudo pro attach` interactively and enter the token at Ubuntu's prompt; never put the token in host JSON, shell history, UTT arguments, or logs",
		"after attachment, verify the enabled services with `pro status` and `pro security-status`",
	}
}

func (m *Module) ManualOnly() bool {
	return true
}

func (m *Module) Plan(context.Context) (module.Change, error) {
	return module.Change{
		Module:   name,
		Current:  "not inspected or changed by UTT",
		Target:   "human-controlled attachment and service enablement",
		Guidance: m.ManualSteps(),
	}, nil
}

func (m *Module) Apply(context.Context, module.Change) error {
	return nil
}

func (m *Module) Verify(context.Context) error {
	return nil
}
