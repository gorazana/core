// messages.go: a participant's message inbox, implemented by Messages.
//
// Contract       Binding key           Implemented by  Used by
// MessagesInbox  MessagesInboxBinding  Messages        Notifications unified inbox
package contracts

import (
	"context"
	"errors"
	"time"
)

const MessagesInboxBinding = "messages.inbox"

// MessagesAppKey is the Messages workspace app key; the shell reuses its
// sidebar counter (messages-only unread) for the bell's unified count.
const MessagesAppKey = "messages"

const (
	MessagesInboxFolder  = "messages"
	MessagesDraftsFolder = "drafts"
	MessagesSentFolder   = "sent"
)

var (
	ErrMessagesInboxNotFound    = errors.New("message inbox item not found")
	ErrMessagesInboxForbidden   = errors.New("message inbox access forbidden")
	ErrMessagesInboxUnavailable = errors.New("message inbox unavailable")
	ErrMessagesInboxInvalid     = errors.New("invalid message inbox operation")
)

// MessageInboxCursor is an exclusive keyset cursor. Sources sort At descending,
// then ID descending; they must not skip items sharing the cursor's timestamp.
type MessageInboxCursor struct {
	At time.Time
	ID string
}

type MessagesInboxQuery struct {
	Folder string
	Before MessageInboxCursor
	Limit  int // 1..100; implementations apply a bounded default
}

// MessageInboxItem is safe display data. BodyText and Preview are plain text,
// never HTML. URL opens the owning module's conversation, draft or sent entry.
// IDs identify a conversation in messages, a draft in drafts, and an entry in
// sent; callers must retain Folder when opening or changing an item.
type MessageInboxItem struct {
	ID          string
	Folder      string
	Sender      string
	Subject     string
	Preview     string
	BodyText    string
	URL         string
	At          time.Time
	Read        bool
	CanMarkRead bool
	CanArchive  bool
}

type MessagesInboxResult struct {
	Items   []MessageInboxItem
	HasMore bool
}

// Counts are unread counts, not folder totals. Drafts and Sent normally have
// no unread state and therefore report zero.
type MessagesInboxCounts struct{ Messages, Drafts, Sent int }

// MessagesInbox is optional. Every operation must enforce messages.conversations.use in the
// resolved tenant and the supplied person's ownership/active membership. Reads
// must exclude content sent before that participant joined. Get is read-only;
// read state changes only through SetRead. Archive hides a conversation for this
// person without ending membership or removing other participants' access.
type MessagesInbox interface {
	List(ctx context.Context, userID uint, query MessagesInboxQuery) (MessagesInboxResult, error)
	Get(ctx context.Context, userID uint, folder, id string) (MessageInboxItem, error)
	Unread(ctx context.Context, userID uint) (MessagesInboxCounts, error)
	SetRead(ctx context.Context, userID uint, folder, id string, read bool) error
	Archive(ctx context.Context, userID uint, folder, id string) error
}
