// notifications.go: notices to people, implemented by Notifications.
//
// Contract   Binding key        Implemented by  Used by
// Notifier   NotifierBinding    Notify          modules that tell people something
// NoticeBatch (Notifier, optional) Notify       senders of several notices via NotifyEach/CancelEach
// Inbox      InboxBinding       Notify          the shell (unread count)
// InboxPreview (Inbox, optional) Notify         the Home Updates card (type-asserted)
// Channel    (registered)       Notify, products  delivery adapters (email, SMS, push)
// Mailer     MailerBinding      Notify          Access (sign-in links that must not be stored)
// Types and resolvers are declared with core/module.NotificationTypes and
// module.NotificationResolvers by the module that owns the event.
package contracts

import (
	"context"
	"errors"
	"time"
)

const (
	NotifierBinding = "notify.notifier"
	InboxBinding    = "notify.inbox"
	MailerBinding   = "notify.mailer"
)

// Mailer sends one email now through the configured transport, without
// recording a notification: for messages that must never be stored or
// shown in an inbox, such as password reset and verification links.
type Mailer interface {
	Send(ctx context.Context, to, subject, text string) error
}

// MailDeliveryStatus is an optional Mailer capability for actions that need
// real delivery. A development log transport is not configured delivery.
type MailDeliveryStatus interface {
	DeliveryConfigured(context.Context) (bool, error)
}

var ErrMailDeliveryUnavailable = errors.New("email delivery is not configured")

// SentMail is one email kept by the development transport.
type SentMail struct{ To, Subject, Text string }

// MailLog is implemented by the Mailer when no mail server is configured:
// emails are written to the log and the latest are kept for inspection.
type MailLog interface {
	Sent() []SentMail
}

// Notification categories. Security notices cannot be switched off and
// ignore quiet hours.
const (
	NoticeSecurity = "security"
	NoticeService  = "service"
	NoticeActivity = "activity"
	NoticeReminder = "reminder"
)

// Channels.
const (
	ChannelInApp = "in_app"
	ChannelEmail = "email"
)

// NotificationType declares a notice. Title, Body and Link are templates:
// Title and Body are catalogue keys rendered in the recipient's language
// with the notice's parameters; Link is a path with {param} placeholders.
// NotificationEvidence identifies the owner state that authorized a notice.
// It is persisted separately from rendered parameters and is never client input.
type NotificationEvidence struct {
	Membership string
	Resource   string
	Revision   int
	Occurrence string
}

// ErrNotificationObsolete means a notice is no longer authorized. Other guard
// errors are transient and must fail closed without being treated as denial.
// ErrNotificationOwnerUnavailable is retryable; delivery must remain queued.
// ErrNotificationEvidenceUnproven requires explicit owner reconciliation, not retry.
var ErrNotificationEvidenceUnproven = errors.New("notification membership evidence is unproven")

var ErrNotificationOwnerUnavailable = errors.New("notification owner validation unavailable")

var ErrNotificationObsolete = errors.New("notification owner state is obsolete")

// NotificationGuard validates and locks owner state in the supplied tenant
// transaction. The lock must serialize with every relevant owner mutation.
// The guard must not open an independent transaction or perform network I/O.
type NotificationGuard func(context.Context, TenantTransaction, NotificationEvidence, uint) error

// NotificationProjection is current owner-authorized content, generated under
// the same lock as the claim. DedupeKey identifies one membership/intent.
type NotificationProjection struct {
	Evidence  NotificationEvidence
	Params    map[string]string
	DedupeKey string
}
type NotificationProjector func(context.Context, TenantTransaction, NotificationEvidence, uint) (NotificationProjection, error)

type NotificationType struct {
	// RestoreUnsent permits owner-authorized restoration only of obsolete deliveries
	// that have never been claimed. Requires both Project and Guard.
	RestoreUnsent bool
	Project       NotificationProjector
	// LegacyEvidence permits explicit owner reconciliation of queued, evidence-less
	// records only. It is never called to upgrade already-sent history.
	LegacyEvidence func(string, map[string]string) (NotificationEvidence, bool)

	Guard NotificationGuard

	Key      string // "<module>.<name>"
	Category string
	Channels []string // default channels; in_app is always included
	// Ability, when set, must be held by each recipient when sent.
	Ability string
	Title   string
	Body    string
	Link    string
}

// Notice asks for a notification to some people.
type Notice struct {
	Evidence *NotificationEvidence

	Type       string
	Recipients []uint
	Params     map[string]string // shown in templates; no secrets
	// DedupeKey makes a repeat for the same recipient a no-op.
	DedupeKey string
	// Source names what the notice is about (e.g. "files.file:<id>"), so
	// Cancel can withdraw pending reminders for it.
	Source string
	// SendAt delays external delivery (reminders); zero is now.
	SendAt time.Time
}

// Notifier records notifications in the realm of the context (a tenant, or
// the platform) and schedules their delivery.
type Notifier interface {
	Notify(ctx context.Context, notice Notice) error
	// Cancel withdraws deliveries not yet sent for a source.
	Cancel(ctx context.Context, source string) error
}

// NoticeBatch is the optional batch form of Notifier (PERF-F15a, PA-13),
// implemented by the NotifierBinding value: several notices in one call, so
// the lookups they share (available channels, permissions, preferences,
// contacts, recipients) are read once per call instead of once per
// recipient. NotifyEach returns one error per notice: len(errs) ==
// len(notices), and errs[i] is what Notify(notices[i]) would return.
// CancelEach is Cancel for several sources; it ignores empty and repeated
// sources.
type NoticeBatch interface {
	NotifyEach(ctx context.Context, notices []Notice) []error
	CancelEach(ctx context.Context, sources []string) error
}

// NotifyEach sends notices through n: one call when n implements
// NoticeBatch, otherwise one Notify per notice. errs[i] belongs to
// notices[i].
func NotifyEach(ctx context.Context, n Notifier, notices []Notice) []error {
	if batch, ok := n.(NoticeBatch); ok {
		return aligned(batch.NotifyEach(ctx, notices), len(notices))
	}
	errs := make([]error, len(notices))
	for i := range notices {
		errs[i] = n.Notify(ctx, notices[i])
	}
	return errs
}

// CancelEach withdraws pending deliveries of every distinct non-empty
// source through n: one call when n implements NoticeBatch, otherwise one
// Cancel per source, stopping at the first error.
func CancelEach(ctx context.Context, n Notifier, sources []string) error {
	seen := make(map[string]bool, len(sources))
	distinct := make([]string, 0, len(sources))
	for _, source := range sources {
		if source != "" && !seen[source] {
			seen[source] = true
			distinct = append(distinct, source)
		}
	}
	if len(distinct) == 0 {
		return nil
	}
	if batch, ok := n.(NoticeBatch); ok {
		return batch.CancelEach(ctx, distinct)
	}
	for _, source := range distinct {
		if err := n.Cancel(ctx, source); err != nil {
			return err
		}
	}
	return nil
}

// errMisaligned answers every notice when a batch implementation broke the
// one-error-per-notice rule.
var errMisaligned = errors.New("notifier returned a result count that does not match the notices")

func aligned(errs []error, n int) []error {
	if len(errs) == n {
		return errs
	}
	out := make([]error, n)
	for i := range out {
		out[i] = errMisaligned
	}
	return out
}

// Inbox answers what the shell shows.
type Inbox interface {
	Unread(ctx context.Context, userID uint) (int, error)
}

// InboxItem is one row of the person's inbox as the Home Updates card shows
// it: rendered title, the sender or source as meta, a same-origin link when
// one exists, when it happened and whether it has been read.
type InboxItem struct {
	Title string
	Meta  string
	Href  string
	At    time.Time
	Read  bool
}

// InboxPreview is an optional capability of the Inbox binding: the latest
// items of the person's inbox (notices, and messages on a tenant host), newest
// first. Consumers type-assert the Inbox; no separate binding exists.
type InboxPreview interface {
	Latest(ctx context.Context, userID uint, limit int) ([]InboxItem, error)
}

// Message is one rendered notification for an external channel.
type Message struct {
	UserID  uint
	Email   string
	Locale  string
	Subject string
	Body    string
	Link    string // absolute path on the realm's host
}

// Channel delivers messages; it returns the provider's message ID.
type Channel interface {
	Key() string
	Deliver(ctx context.Context, message Message) (string, error)
}

// NotificationResolver turns an outbox event into notices. Modules declare
// resolvers so that events reach people only when Notify is installed.
type NotificationResolver struct {
	Key     string // "<module>.<name>"
	Events  []string
	Resolve func(ctx context.Context, event DeliveredEvent) ([]Notice, error)
}

type localeKey struct{}

// WithLocale asks translations in ctx to use a locale (for example a
// notification rendered for its recipient outside any request).
func WithLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, localeKey{}, locale)
}

// LocaleFrom returns a locale set with WithLocale.
func LocaleFrom(ctx context.Context) (string, bool) {
	locale, ok := ctx.Value(localeKey{}).(string)
	return locale, ok && locale != ""
}

// Optional external delivery, owned by Notifications.
//
// Contract                 Binding                         Implemented by  Used by
// NotificationChannels     NotificationChannelsBinding     Notifications   Messages and future consumers
// NotificationContentRules NotificationContentRulesBinding Notifications   notification type owners
// NotificationChannelsBatch (NotificationChannels, optional) Notifications Messages via NotifyChannelsEach
const (
	ChannelSMS                      = "sms"
	ChannelWhatsApp                 = "whatsapp"
	ChannelPush                     = "push"
	NotificationChannelsBinding     = "notifications.channels"
	NotificationContentRulesBinding = "notifications.content_rules"
)

type NotificationChannelResult struct {
	UserID  uint
	Channel string
	Status  string
	Reason  string
}

// NotificationChannels narrows a type's declared allowed channels for one notice.
// Callers authorize the sender; Notifications rechecks recipients and preferences.
type NotificationChannels interface {
	Available(context.Context) ([]string, error)
	NotifyChannels(context.Context, Notice, []string) ([]NotificationChannelResult, error)
	ChannelResults(context.Context, string) ([]NotificationChannelResult, error)
}

// NotificationChannelsBatch is the optional batch form of NotifyChannels
// (PERF-F15a): several notices on the same selected channels in one call.
// results[i] and errs[i] are what NotifyChannels(notices[i], selected)
// would return; both slices have len(notices) entries.
type NotificationChannelsBatch interface {
	NotifyChannelsEach(ctx context.Context, notices []Notice, selected []string) ([][]NotificationChannelResult, []error)
}

// NotifyChannelsEach sends notices on the selected channels through c: one
// call when c implements NotificationChannelsBatch, otherwise one
// NotifyChannels per notice.
func NotifyChannelsEach(ctx context.Context, c NotificationChannels, notices []Notice, selected []string) ([][]NotificationChannelResult, []error) {
	if batch, ok := c.(NotificationChannelsBatch); ok {
		results, errs := batch.NotifyChannelsEach(ctx, notices, selected)
		if len(results) != len(notices) {
			results = make([][]NotificationChannelResult, len(notices))
		}
		return results, aligned(errs, len(notices))
	}
	results := make([][]NotificationChannelResult, len(notices))
	errs := make([]error, len(notices))
	for i := range notices {
		results[i], errs[i] = c.NotifyChannels(ctx, notices[i], selected)
	}
	return results, errs
}

// Type owners explicitly opt in to body text on SMS/WhatsApp. The default is
// title and link only; registration happens during application composition.
type NotificationContentRules interface {
	AllowBody(typeKey string) error
}
