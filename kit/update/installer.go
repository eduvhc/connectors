package update

type Installer interface {
	Resolve() (Target, error)
	Replace(target Target, binary []byte) error
	Restore(target Target) error
	ReadState(target Target) (State, error)
	WriteState(target Target, state State) error
}
