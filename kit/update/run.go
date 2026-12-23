package update

func Run(program Program, version string, run func(version string) int) int {
	cfg := program.Config(version)
	_ = Prefer(cfg)
	return run(ResolveVersion(cfg.Version))
}
