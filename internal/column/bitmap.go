package column

import "math/bits"

// Bitmap is a fixed-length bit set. It is used for blank markers today and
// will become the filter representation of the query engine (T-202).
type Bitmap struct {
	words []uint64
	n     int
}

// NewBitmap returns a bitmap of n cleared bits.
func NewBitmap(n int) *Bitmap {
	return &Bitmap{words: make([]uint64, (n+63)/64), n: n}
}

// Len returns the number of bits.
func (b *Bitmap) Len() int { return b.n }

// Set sets bit i.
func (b *Bitmap) Set(i int) { b.words[i>>6] |= 1 << (uint(i) & 63) }

// Get reports whether bit i is set.
func (b *Bitmap) Get(i int) bool { return b.words[i>>6]&(1<<(uint(i)&63)) != 0 }

// Count returns the number of set bits.
func (b *Bitmap) Count() int {
	c := 0
	for _, w := range b.words {
		c += bits.OnesCount64(w)
	}
	return c
}

// MemBytes returns the memory used by the bitmap payload.
func (b *Bitmap) MemBytes() int {
	if b == nil {
		return 0
	}
	return len(b.words) * 8
}

func (b *Bitmap) get(i int) bool { return b != nil && b.Get(i) }
