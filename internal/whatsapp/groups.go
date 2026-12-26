package whatsapp

import (
	"context"
	"errors"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"whats3ds/internal/inbox"
)

// ErrNoGroupName means asking again won't help: the group is gone, or this
// account can no longer see it.
var ErrNoGroupName = errors.New("group name unavailable")

// RefreshGroupName asks for one group's subject. The reply also lists every
// member, so read the name from the node itself: the regular group query would
// keep all the members in memory and write their identities to the SD card.
func RefreshGroupName(ctx context.Context, c *whatsmeow.Client, s inbox.Store, jid string) error {
	group, err := types.ParseJID(jid)
	if err != nil || group.Server != types.GroupServer || group.User == "" {
		return ErrNoGroupName
	}
	reply, err := c.DangerousInternals().SendGroupIQ(ctx, whatsmeow.DangerousInfoQueryType("get"), group, waBinary.Node{
		Tag:   "query",
		Attrs: waBinary.Attrs{"request": "interactive"},
	})
	if errors.Is(err, whatsmeow.ErrIQNotFound) || errors.Is(err, whatsmeow.ErrIQForbidden) || errors.Is(err, whatsmeow.ErrIQGone) {
		return errors.Join(ErrNoGroupName, err)
	}
	if err != nil {
		return err
	}
	name := groupSubject(reply)
	if name == "" {
		return ErrNoGroupName
	}
	return s.Name(ctx, s.DB, jid, name, 4)
}

func groupSubject(reply *waBinary.Node) string {
	if reply == nil {
		return ""
	}
	group, ok := reply.GetOptionalChildByTag("group")
	if !ok {
		return ""
	}
	return group.AttrGetter().OptionalString("subject")
}
