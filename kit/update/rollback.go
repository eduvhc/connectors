package update

import "context"

func (u *Updater) Rollback(ctx context.Context) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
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
	unlock, err := u.lock(ctx, target)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	state, err := u.installer.ReadState(target)
	if err != nil {
		return Result{}, err
	}
	if err := u.installer.Restore(target); err != nil {
		return Result{}, err
	}
	result.RolledBack = true
	result.RestartRequired = true
	if state.Drifted {
		return result, u.installer.WriteState(target, State{UpdatedAt: u.now().UTC()})
	}
	result.RestoredVersion = state.Previous
	if state.Current == "" && state.Previous == "" {
		return result, nil
	}
	swapped := State{
		Current:            state.Previous,
		Previous:           state.Current,
		SHA256:             state.PreviousSHA256,
		PreviousSHA256:     state.SHA256,
		UpdatedAt:          u.now().UTC(),
		ReleaseURL:         state.PreviousReleaseURL,
		PreviousReleaseURL: state.ReleaseURL,
	}
	if err := u.installer.WriteState(target, swapped); err != nil {
		return Result{}, err
	}
	return result, nil
}
