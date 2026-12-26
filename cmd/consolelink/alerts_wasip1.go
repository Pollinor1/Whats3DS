//go:build wasip1

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
	"unsafe"

	"go.mau.fi/whatsmeow"

	"whats3ds/internal/inbox"
	"whats3ds/internal/whatsapp"
)

// lidClosed reports whether the console is closed while the app stays awake to
// receive messages. It is always 0 with alerts turned off.
//
//go:wasmimport ctr lidclosed
func lidClosed() uint32

//go:wasmimport ctr notify
func notify(name *byte, n uint32)

// consoleClosed is refreshed by the main loop. The socket reads it too, to
// poll less often while nobody is looking.
var consoleClosed atomic.Bool

// socketPoll is the longest wait between two looks at an idle socket.
func socketPoll() time.Duration {
	if consoleClosed.Load() {
		return 60 * time.Millisecond
	}
	return 10 * time.Millisecond
}

// alertClosed tells the console about a new message that nobody is seeing.
func alertClosed(ctx context.Context, db *sql.DB, c *whatsmeow.Client) func(jid string) {
	return func(jid string) {
		if !consoleClosed.Load() || c.Store.ID == nil {
			return
		}
		s := inbox.Store{DB: db, Account: c.Store.ID.String()}
		name, err := s.AlertName(ctx, jid, time.Now().Unix())
		if err != nil {
			fmt.Printf("Message alert: %v\n", err)
			name = "Whats3DS"
		}
		if name != "" {
			notify(unsafe.StringData(name), uint32(len(name)))
		}
	}
}

const groupNamesInterval = 30 * time.Second

// groupNames fills in the names that WhatsApp left out of the synced history.
type groupNames struct {
	retry  map[string]time.Time
	paused time.Time
}

// next returns the groups worth asking for now.
func (g *groupNames) next(groups []string, now time.Time) []string {
	if now.Before(g.paused) {
		return nil
	}
	var due []string
	for _, jid := range groups {
		if !now.Before(g.retry[jid]) {
			due = append(due, jid)
		}
	}
	return due
}

// failed decides when to ask again, and reports whether to stop for now.
func (g *groupNames) failed(jid string, err error, now time.Time) bool {
	switch {
	case errors.Is(err, whatsapp.ErrNoGroupName):
		g.retry[jid] = now.Add(24 * time.Hour)
		return false
	case errors.Is(err, whatsmeow.ErrIQRateOverLimit):
		g.paused = now.Add(10 * time.Minute)
		return true
	default:
		g.retry[jid] = now.Add(time.Minute)
		return errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrIQDisconnected)
	}
}

// run asks for one group at a time, between history batches, so a long list
// neither fills the memory nor holds back messages.
func (g *groupNames) run(ctx context.Context, c *whatsmeow.Client, s inbox.Store, feed *historyFeed, wake <-chan struct{}) {
	g.retry = make(map[string]time.Time)
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		}
		groups, err := s.UnnamedGroups(ctx)
		if err != nil {
			if ctx.Err() == nil {
				fmt.Printf("Find unnamed groups: %v\n", err)
			}
			continue
		}
		var named, missing int
		for _, jid := range g.next(groups, time.Now()) {
			if ctx.Err() != nil || !c.IsLoggedIn() {
				break
			}
			var result error
			refresh := func(work context.Context) error {
				// Keep the error out of the turn, which would ask again at once.
				result = whatsapp.RefreshGroupName(work, c, s, jid)
				return nil
			}
			if err := feed.withTurn(ctx, 10*time.Second, refresh, refresh); err != nil {
				result = err
			}
			if result == nil {
				named++
			} else {
				missing++
				if g.failed(jid, result, time.Now()) {
					break
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
		if named+missing > 0 {
			fmt.Printf("Group names: loaded=%d unavailable=%d\n", named, missing)
		}
	}
}
