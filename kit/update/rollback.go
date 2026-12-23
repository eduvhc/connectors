package update

import "context"

func (u *Updater) Rollback(context.Context) (Result, error) {
	current, err := currentReleaseVersion(u.version)
	if err != nil {
		return Result{}, err
	}
	target, err := u.resolveTarget()
	if err != nil {
		return Result{}, err
	}
	result := u.base(current, target)
	if err := u.refuse(target); err != nil {
		return result, err
	}
	state, err := u.installer.ReadState(target)
	if err != nil {
		return Result{}, err
	}
	if err := u.installer.Restore(target); err != nil {
		return Result{}, err
	}
	result.RolledBack = true
	result.RestartRequired = true
	result.RestoredVersion = state.Previous
	if state.Previous != "" {
		swapped := State{Current: state.Previous, Previous: state.Current, UpdatedAt: u.now().UTC(), ReleaseURL: state.ReleaseURL}
		if swapped.Previous == "" {
			swapped.Previous = current
		}
		if err := u.installer.WriteState(target, swapped); err != nil {
			return Result{}, err
		}
	}
	return result, nil
}
