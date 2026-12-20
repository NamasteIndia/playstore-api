package playdevice

import (
	"context"
	"errors"
)

// Chain asks several accounts in turn. Play's store country belongs to the
// account, so an app missing from one account's country (banned there, or not
// released yet) can still be found through an account from another country.
// The first account is asked for every app; the next only when the ones
// before it found nothing or failed.
type Chain []*Client

// Version returns the first account's answer. If every account fails, it
// returns ErrNotFound only when each of them reported the app missing, so a
// broken backup account never hides as "not offered".
func (ch Chain) Version(ctx context.Context, packageID string) (Version, error) {
	var firstErr error
	allNotFound := true
	for _, c := range ch {
		v, err := c.Version(ctx, packageID)
		if err == nil {
			return v, nil
		}
		if firstErr == nil || (errors.Is(firstErr, ErrNotFound) && !errors.Is(err, ErrNotFound)) {
			firstErr = err
		}
		if !errors.Is(err, ErrNotFound) {
			allNotFound = false
		}
		if ctx.Err() != nil {
			break
		}
	}
	if firstErr == nil {
		return Version{}, errors.New("playdevice: no accounts configured")
	}
	if allNotFound {
		return Version{}, ErrNotFound
	}
	return Version{}, firstErr
}
