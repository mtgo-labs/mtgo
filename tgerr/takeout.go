package tgerr

import "time"

// AsTakeoutInitDelay checks whether err wraps a TAKEOUT_INIT_DELAY Error. If
// so, it returns the wait the server requires before
// account.initTakeoutSession may be retried and true. Otherwise it returns
// zero and false.
func AsTakeoutInitDelay(err error) (d time.Duration, ok bool) {
	rpcErr, ok := AsType(err, ErrTakeoutInitDelay)
	if !ok || rpcErr.Argument <= 0 {
		return 0, false
	}
	return time.Second * time.Duration(rpcErr.Argument), true
}
