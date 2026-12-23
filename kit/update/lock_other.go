//go:build !unix

package update

import "context"

func (i *FileInstaller) Lock(context.Context, Target) (func(), error) {
	return func() {}, nil
}
