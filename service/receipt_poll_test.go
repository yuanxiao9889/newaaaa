package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReceiptCooldown(t *testing.T) {
	id := receiptIdentity{17, "test-late-registration"}
	defer ResetReceiptPoll(id.user, id.key)
	base := time.Now()
	read := func(second, expected int) ReceiptPoll {
		t.Helper()
		w, retry := receiptReads.begin(id, base.Add(time.Duration(second)*time.Second))
		require.Equal(t, expected, retry)
		return ReceiptPoll{w}
	}
	for _, s := range []int{0, 3, 8, 15, 30, 60} {
		read(s, 0).Finish(true)
	}
	read(61, 29)
	read(89, 1)
	late := read(90, 0)
	ResetReceiptPoll(id.user, id.key)
	for range 5 {
		read(91, 0).Finish(true)
	}
	late.Finish(true)
	read(92, 0).Finish(true)
	read(93, 29)
	read(212, 0).Finish(true)
	read(213, 0).Finish(false)
	for range 10 {
		read(214, 0).Finish(false)
	}
}
