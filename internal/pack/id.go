package pack

import (
	"crypto/rand"
	"encoding/hex"
	"sync/atomic"
)

var idSeq atomic.Uint64

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	n := idSeq.Add(1)
	return hex.EncodeToString(b[:]) + "-" + itoa(n)
}

func itoa(n uint64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
