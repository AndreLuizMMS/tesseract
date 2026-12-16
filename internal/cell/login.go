package cell

import "os"

func init() {
	Register(Descriptor{Type: "login", Order: 50}, func() Cell { return &Login{} })
}

// Login is `ts account add` in a terminal: the engine opens it from the
// account picker, and the login's link and code come up in the cell.
type Login struct {
	Process
}

func (l *Login) Spawn(cfg Config) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return l.start(cfg, self, []string{"account", "add"}, terminalEnvironment())
}
