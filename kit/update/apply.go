package update

import (
	"context"
	"fmt"
)

func (u *Updater) Apply(ctx context.Context) (Result, error) {
	current, err := currentReleaseVersion(u.version)
	if err != nil {
		return Result{}, err
	}
	target, err := u.resolveTarget()
	if err != nil {
		return Result{}, err
	}
	if err := u.refuse(target); err != nil {
		return u.base(current, target), err
	}
	release, latest, err := u.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	result, err := u.compare(current, latest, release, target)
	if err != nil || !result.UpdateAvailable {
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
	if state.Drifted {
		state = State{}
	}
	if installed, err := compareVersions(state.Current, latest); state.Current != "" && err == nil && installed >= 0 {
		result.UpdateAvailable = false
		result.RestartRequired = true
		return result, nil
	}
	binary, err := u.fetchBinary(ctx, release, latest)
	if err != nil {
		return Result{}, err
	}
	if err := u.smokeTest(ctx, target, binary); err != nil {
		return Result{}, err
	}
	if err := u.installer.Replace(target, binary); err != nil {
		return Result{}, err
	}
	if err := u.installer.WriteState(target, u.nextState(state, current, latest, release, binary)); err != nil {
		return Result{}, fmt.Errorf("updated to %s but could not record it: %w", latest, err)
	}
	result.Updated = true
	result.RestartRequired = true
	return result, nil
}

func (u *Updater) nextState(old State, running, latest string, release Release, binary []byte) State {
	next := State{
		Current:    latest,
		Previous:   running,
		SHA256:     sha256Hex(binary),
		UpdatedAt:  u.now().UTC(),
		ReleaseURL: release.URL,
	}
	if old.Current != "" {
		next.Previous, next.PreviousSHA256, next.PreviousReleaseURL = old.Current, old.SHA256, old.ReleaseURL
	}
	return next
}
