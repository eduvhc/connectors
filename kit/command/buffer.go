package command

import (
	"bytes"
	"io"
)

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
	over   bool
	onOver func()
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	room := b.limit - b.buffer.Len()
	if len(p) <= room {
		return b.buffer.Write(p)
	}
	if room > 0 {
		_, _ = b.buffer.Write(p[:room])
	}
	if !b.over {
		b.over = true
		if b.onOver != nil {
			b.onOver()
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte {
	return b.buffer.Bytes()
}

func (b *limitedBuffer) String() string {
	return b.buffer.String()
}

var _ io.Writer = (*limitedBuffer)(nil)
