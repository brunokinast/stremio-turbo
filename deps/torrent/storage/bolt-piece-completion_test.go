package storage

import (
	"testing"

	g "github.com/anacrolix/generics"
	"github.com/go-quicktest/qt"

	"github.com/anacrolix/torrent/metainfo"
)

func TestBoltPieceCompletion(t *testing.T) {
	td := t.TempDir()

	pc, err := NewBoltPieceCompletion(td)
	qt.Assert(t, qt.IsNil(err))
	defer pc.Close()

	pk := metainfo.PieceKey{}

	b, err := pc.Get(pk)
	qt.Assert(t, qt.IsNil(err))
	qt.Check(t, qt.IsFalse(b.Ok))

	qt.Check(t, qt.IsNil(pc.Set(pk, g.Some(false))))

	b, err = pc.Get(pk)
	qt.Assert(t, qt.IsNil(err))
	qt.Check(t, qt.Equals(b, Completion{Complete: false, Ok: true}))

	qt.Check(t, qt.IsNil(pc.Set(pk, g.Some(true))))

	b, err = pc.Get(pk)
	qt.Assert(t, qt.IsNil(err))
	qt.Check(t, qt.Equals(b, Completion{Complete: true, Ok: true}))

	// Setting None forgets the state rather than recording not-complete.
	qt.Check(t, qt.IsNil(pc.Set(pk, g.None[bool]())))

	b, err = pc.Get(pk)
	qt.Assert(t, qt.IsNil(err))
	qt.Check(t, qt.Equals(b, Completion{}))

	// Setting unknown when it's already unknown is a no-op, not an error.
	qt.Check(t, qt.IsNil(pc.Set(pk, g.None[bool]())))
}

// ForgetTorrent forgets every piece of one torrent and leaves the others.
func TestBoltPieceCompletionForgetTorrent(t *testing.T) {
	pc, err := NewBoltPieceCompletion(t.TempDir())
	qt.Assert(t, qt.IsNil(err))
	defer pc.Close()
	a, b := metainfo.Hash{1}, metainfo.Hash{2}
	for i := 0; i < 3; i++ {
		qt.Check(t, qt.IsNil(pc.Set(metainfo.PieceKey{InfoHash: a, Index: i}, g.Some(true))))
	}
	qt.Check(t, qt.IsNil(pc.Set(metainfo.PieceKey{InfoHash: b, Index: 0}, g.Some(true))))

	qt.Assert(t, qt.IsNil(pc.(PieceCompletionTorrentForgetter).ForgetTorrent(a)))
	for i := 0; i < 3; i++ {
		c, err := pc.Get(metainfo.PieceKey{InfoHash: a, Index: i})
		qt.Assert(t, qt.IsNil(err))
		qt.Check(t, qt.IsFalse(c.Ok))
	}
	c, err := pc.Get(metainfo.PieceKey{InfoHash: b, Index: 0})
	qt.Assert(t, qt.IsNil(err))
	qt.Check(t, qt.Equals(c, Completion{Complete: true, Ok: true}))
}
