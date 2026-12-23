package update

import "flag"

const FlagsUsage = "[--allow-update] [--update-max VERSION]"

type Flags struct {
	program Program
	allow   *bool
	max     *string
}

func BindFlags(fs *flag.FlagSet, program Program) *Flags {
	env := Config{Binary: program.Binary}
	return &Flags{
		program: program,
		allow:   fs.Bool("allow-update", false, "expose update_apply and update_rollback (or set "+env.envName(allowSuffix)+"=1)"),
		max:     fs.String("update-max", "", "refuse releases above MAJOR or MAJOR.MINOR (or set "+env.envName(updateMaxSuffix)+")"),
	}
}

func (f *Flags) ValueFlags() map[string]bool {
	return map[string]bool{"update-max": true}
}

func (f *Flags) Config(version string) Config {
	cfg := f.program.Config(version)
	cfg.AllowWrite = *f.allow
	cfg.Max = *f.max
	return cfg
}
