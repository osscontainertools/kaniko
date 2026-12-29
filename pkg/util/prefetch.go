/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package util

import (
	"context"
	"io"
	"sync"

	v1 "github.com/google/go-containerregistry/pkg/v1"
)

const (
	prefetchWindow     = 4
	prefetchChunkSize  = 256 * 1024
	prefetchQueueDepth = 16
)

var prefetchBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, prefetchChunkSize)
		return &b
	},
}

// prefetchChunk carries either data (buf != nil, n > 0) or a terminal error (buf == nil).
type prefetchChunk struct {
	buf *[]byte
	n   int
	err error
}

type prefetchedLayer struct {
	opened   chan struct{}
	openErr  error
	chunks   chan prefetchChunk
	cancel   context.CancelFunc
	consumed bool
}

type layerPrefetcher struct {
	layers       []v1.Layer
	slots        []*prefetchedLayer
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	nextToLaunch int
}

func newLayerPrefetcher(layers []v1.Layer) *layerPrefetcher {
	ctx, cancel := context.WithCancel(context.Background())
	slots := make([]*prefetchedLayer, len(layers))
	for i := range slots {
		slots[i] = &prefetchedLayer{
			opened: make(chan struct{}),
			chunks: make(chan prefetchChunk, prefetchQueueDepth),
		}
	}
	p := &layerPrefetcher{
		layers: layers,
		slots:  slots,
		ctx:    ctx,
		cancel: cancel,
	}
	for range min(prefetchWindow, len(layers)) {
		p.advance()
	}
	return p
}

func (p *layerPrefetcher) advance() {
	if p.nextToLaunch >= len(p.layers) || p.ctx.Err() != nil {
		return
	}
	idx := p.nextToLaunch
	p.nextToLaunch++
	p.launch(idx)
}

func (p *layerPrefetcher) launch(i int) {
	slot := p.slots[i]
	layerCtx, layerCancel := context.WithCancel(p.ctx)
	slot.cancel = layerCancel
	p.wg.Add(1)
	go func(l v1.Layer, s *prefetchedLayer) {
		defer p.wg.Done()
		defer layerCancel()
		defer close(s.chunks)
		if layerCtx.Err() != nil {
			s.openErr = layerCtx.Err()
			close(s.opened)
			return
		}
		rc, err := l.Uncompressed()
		if err != nil {
			s.openErr = err
			close(s.opened)
			return
		}
		close(s.opened)
		// Close stays on this goroutine so it never races with rc.Read on abort.
		defer rc.Close()
		send := func(c prefetchChunk) bool {
			select {
			case s.chunks <- c:
				return true
			case <-layerCtx.Done():
				if c.buf != nil {
					prefetchBufPool.Put(c.buf)
				}
				return false
			}
		}
		for {
			bufPtr := prefetchBufPool.Get().(*[]byte)
			n, readErr := rc.Read(*bufPtr)
			if n > 0 {
				if !send(prefetchChunk{buf: bufPtr, n: n}) {
					return
				}
			} else {
				prefetchBufPool.Put(bufPtr)
			}
			if readErr == nil {
				continue
			}
			send(prefetchChunk{err: readErr})
			return
		}
	}(p.layers[i], slot)
}

func (p *layerPrefetcher) Open(i int) (io.ReadCloser, error) {
	slot := p.slots[i]
	<-slot.opened
	if slot.openErr != nil {
		slot.consumed = true
		drainPrefetchChunks(slot.chunks)
		return nil, slot.openErr
	}
	return &prefetchedReader{slot: slot, onClose: p.advance}, nil
}

func (p *layerPrefetcher) Close() {
	p.cancel()
	for i := range p.nextToLaunch {
		slot := p.slots[i]
		if slot.consumed {
			continue
		}
		slot.consumed = true
		drainPrefetchChunks(slot.chunks)
	}
	p.wg.Wait()
}

func drainPrefetchChunks(ch <-chan prefetchChunk) {
	for chunk := range ch {
		if chunk.buf != nil {
			prefetchBufPool.Put(chunk.buf)
		}
	}
}

type prefetchedReader struct {
	slot    *prefetchedLayer
	onClose func()
	cur     prefetchChunk
	off     int
	eofErr  error
	closed  bool
}

func (r *prefetchedReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, io.EOF
	}
	if r.cur.buf == nil {
		if r.eofErr != nil {
			return 0, r.eofErr
		}
		chunk, ok := <-r.slot.chunks
		switch {
		case !ok:
			r.eofErr = io.EOF
			return 0, io.EOF
		case chunk.buf == nil:
			r.eofErr = io.EOF
			if chunk.err != nil {
				r.eofErr = chunk.err
			}
			return 0, r.eofErr
		default:
			r.cur = chunk
			r.off = 0
		}
	}
	n := copy(p, (*r.cur.buf)[r.off:r.cur.n])
	r.off += n
	if r.off >= r.cur.n {
		prefetchBufPool.Put(r.cur.buf)
		r.cur = prefetchChunk{}
		r.off = 0
	}
	return n, nil
}

func (r *prefetchedReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	if r.cur.buf != nil {
		prefetchBufPool.Put(r.cur.buf)
		r.cur = prefetchChunk{}
		r.off = 0
	}
	r.slot.consumed = true
	r.slot.cancel()
	drainPrefetchChunks(r.slot.chunks)
	r.onClose()
	return nil
}
