package update

import (
	"context"
	"io"
)

type Program struct {
	Repo      string
	TagPrefix string
	Binary    string
}

func (p Program) Config(version string) Config {
	return Config{Repo: p.Repo, TagPrefix: p.TagPrefix, Binary: p.Binary, Version: version}
}

func (p Program) Command(version string) func(ctx context.Context, args []string, out, errOut io.Writer) int {
	return Command(New(p.Config(version)))
}
