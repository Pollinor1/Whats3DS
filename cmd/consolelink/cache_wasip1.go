//go:build wasip1

package main

import (
	"context"
	"time"

	"whats3ds/internal/inbox"
)

const (
	chatWindowRows     = 24
	chatWindowSyncRows = 8
)

// Scrolling asks for one row at a time. Keep a longer run of the list in
// memory and only go back to the SD card at its edges or after a change.
type chatWindow struct {
	rows          []inbox.Chat
	start, filter int
	search        string
	version       uint64
	loaded, end   bool
}

type chatLoader func(ctx context.Context, offset, limit, filter int, search string) ([]inbox.Chat, error)

// page returns the visible rows, and whether there are more below them.
func (w *chatWindow) page(ctx context.Context, load chatLoader, version uint64, offset, filter int, search string, syncing bool) ([]inbox.Chat, bool, error) {
	fits := w.loaded && w.version == version && w.filter == filter && w.search == search && offset >= w.start &&
		(w.end || offset+inbox.ViewRows < w.start+len(w.rows))
	if !fits {
		limit := chatWindowRows
		if syncing {
			// The list changes with every imported batch. A long run would be
			// thrown away before anybody scrolls through it.
			limit = chatWindowSyncRows
		}
		start := max(0, offset-(limit-inbox.ViewRows)/2)
		rows, err := load(ctx, start, limit, filter, search)
		if err != nil {
			return nil, false, err
		}
		*w = chatWindow{rows: rows, start: start, filter: filter, search: search, version: version, loaded: true, end: len(rows) < limit}
	}
	from := min(offset-w.start, len(w.rows))
	to := min(from+inbox.ViewRows, len(w.rows))
	return w.rows[from:to], to < len(w.rows) || !w.end, nil
}

// messagePage remembers the messages on the top screen. A status change or a
// step in the chat list redraws them without another query.
type messagePage struct {
	rows    []inbox.Message
	chat    string
	older   int
	version uint64
	loaded  bool
}

func (p *messagePage) load(ctx context.Context, s inbox.Store, version uint64, chat string, older int) ([]inbox.Message, error) {
	if p.loaded && p.version == version && p.chat == chat && p.older == older {
		return p.rows, nil
	}
	rows, err := s.Messages(ctx, chat, older)
	if err != nil {
		return nil, err
	}
	*p = messagePage{rows: rows, chat: chat, older: older, version: version, loaded: true}
	return rows, nil
}

const sendingID = "sending"

// withSending puts the text being sent below the newest message right away.
// WhatsApp's answer replaces it with the stored copy.
func withSending(msgs []inbox.Message, chat, text string, stamp int64) []inbox.Message {
	if len(msgs) > 0 && msgs[0].Outgoing && msgs[0].Body == text && msgs[0].Stamp >= stamp-5 {
		return msgs
	}
	body := []rune(text)
	entry := inbox.Message{JID: chat, ID: sendingID, Body: string(body[:min(len(body), inbox.ViewBodyRunes)]),
		BodyRunes: len(body), Stamp: stamp, Outgoing: true, Receipt: inbox.ReceiptSending}
	out := append(make([]inbox.Message, 0, inbox.ViewMessages), entry)
	return append(out, msgs[:min(len(msgs), inbox.ViewMessages-1)]...)
}

// The console only knows local time. WhatsApp's clock tells how far it is from
// UTC, so messages show the same time as the HOME Menu in every country.
var localZone = time.UTC

func setLocalZone(seconds int) bool {
	if _, current := time.Unix(0, 0).In(localZone).Zone(); current == seconds {
		return false
	}
	localZone = time.FixedZone("3DS", seconds)
	return true
}

// clockZone rounds to 15 minutes, the finest time zone step. A console with
// the wrong date has no usable zone.
func clockZone(serverOffset time.Duration) (int, bool) {
	const step = 15 * time.Minute
	zone := (-serverOffset).Round(step)
	if zone < -14*time.Hour || zone > 14*time.Hour {
		return 0, false
	}
	return int(zone / time.Second), true
}

// serverNow is the current time as WhatsApp stamps it.
func serverNow(now time.Time) int64 {
	_, zone := now.In(localZone).Zone()
	return now.Unix() - int64(zone)
}
