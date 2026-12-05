// workflow.go: approvals and multi-step flows, implemented by Workflow.
//
// Contract               Binding key                   Implemented by  Used by
// WorkflowRegistry       WorkflowRegistryBinding       Workflow        modules that own a subject and define its flow (in Boot)
// ActionAdapterRegistry  ActionAdapterRegistryBinding  Workflow        modules that carry out a step's effect (in Boot)
// Workflows              WorkflowsBinding              Workflow        owning modules (Start, Cancel, Latest), the shell (Pending)
//
// Owners learn the outcome without importing Workflow: through an action
// step that runs their own adapter, and through the outbox event
// WorkflowFinishedEvent (payload WorkflowFinished), which they receive with
// module.EventSubscribers and filter by Definition. Consumers resolve these
// bindings and carry on without approvals when Workflow is absent.
package contracts

import (
	"context"
	"errors"
)

const (
	WorkflowRegistryBinding      = "workflow.registry"
	ActionAdapterRegistryBinding = "workflow.actions"
	WorkflowsBinding             = "workflow.workflows"
	// WorkflowFinishedEvent is published when an instance ends, in the same
	// transaction as its final state.
	WorkflowFinishedEvent = "workflow.instance.finished"
)

// Step kinds.
const (
	WorkflowApproval = "approval" // waits for one decision by an assignee
	WorkflowNotify   = "notify"   // tells the requester, then continues
	WorkflowAction   = "action"   // runs a registered action adapter in the background
	WorkflowEnd      = "end"      // finishes the instance with Outcome
)

// Outcomes a transition may follow, and the final outcomes of an instance.
const (
	WorkflowApproved  = "approved"
	WorkflowRejected  = "rejected"
	WorkflowDone      = "done" // notify and action steps
	WorkflowCompleted = "completed"
	WorkflowCancelled = "cancelled"
)

// Assignee kinds for approval steps.
const (
	AssignAccount      = "account" // Ref is an account ID
	AssignUnit         = "unit"    // Ref is a directory unit; its linked accounts when the task opens
	AssignOrganisation = "organisation"
	AssignSite         = "site"
	AssignTeam         = "team"
	AssignPosition     = "position" // Ref is the scope ID; ScopeKind, Title and IncludeCovering are required
	AssignAbility      = "ability"  // Ref is an ability; anyone holding it
)

// WorkflowAssignee says who may decide (or is told when a task escalates).
type WorkflowAssignee struct {
	Kind            string             `json:"kind"`
	Ref             string             `json:"ref"`
	ScopeKind       DirectoryScopeKind `json:"scope_kind,omitempty"`
	Title           string             `json:"title,omitempty"`
	IncludeCovering *bool              `json:"include_covering,omitempty"`
}

// WorkflowCondition is one guard. Comparisons read the instance's facts
// (given at start) against Value or a tenant Parameter; "requester_can"
// checks the requester's Ability. There are no scripts or expressions.
type WorkflowCondition struct {
	Fact    string `json:"fact,omitempty"`
	Op      string `json:"op"` // eq ne gt gte lt lte in present absent requester_can
	Value   string `json:"value,omitempty"`
	Param   string `json:"param,omitempty"`
	Ability string `json:"ability,omitempty"`
}

// WorkflowTransition leads from a step's outcome to the next step; the
// first transition whose conditions all hold is taken.
type WorkflowTransition struct {
	On   string              `json:"on"`
	To   string              `json:"to"`
	When []WorkflowCondition `json:"when,omitempty"`
}

// WorkflowStep is one node of a definition. Name is a catalogue key of the
// owning module.
type WorkflowStep struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Approval: the ability a decider must hold (a permission of the owner),
	// whether the requester is excluded, the default approver, due and
	// escalation hours (0: none) and who is added on escalation.
	Ability       string           `json:"ability,omitempty"`
	Independent   bool             `json:"independent,omitempty"`
	Approver      WorkflowAssignee `json:"approver"`
	DueHours      int              `json:"due_hours,omitempty"`
	EscalateHours int              `json:"escalate_hours,omitempty"`
	Escalation    WorkflowAssignee `json:"escalation"`
	// Action: the adapter key.
	Action string `json:"action,omitempty"`
	// End: approved, rejected or completed.
	Outcome string               `json:"outcome,omitempty"`
	Next    []WorkflowTransition `json:"next,omitempty"`
}

// WorkflowParameter is a value tenants may set (used by conditions).
type WorkflowParameter struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Default string `json:"default"`
}

// WorkflowSummaryField is one line of a subject summary.
type WorkflowSummaryField struct{ Label, Value string }

// WorkflowSummary is what the owning module shows a decider about a subject.
type WorkflowSummary struct {
	Title  string
	Fields []WorkflowSummaryField
	Link   string // a local path to the subject
}

// WorkflowDefinition is registered in code by the module owning Subject.
// Name, Description and step names are catalogue keys of that module.
type WorkflowDefinition struct {
	Key          string // "<module>.<name>"
	Name         string
	Description  string
	Version      int    // code version; publishing records it
	Subject      string // subject kind, e.g. "<module>.<thing>"
	StartAbility string // held by whoever starts it, when set
	Start        string // first step
	Steps        []WorkflowStep
	Parameters   []WorkflowParameter
	// Summary renders the subject for a viewer (optional); it must apply
	// the owner's own visibility rules.
	Summary func(ctx context.Context, subjectID string, viewer uint) (WorkflowSummary, error)
}

// WorkflowActionRun is what an action adapter receives, inside the tenant.
type WorkflowActionRun struct {
	Instance    string
	Definition  string
	Version     int
	Step        string
	SubjectKind string
	SubjectID   string
	Facts       map[string]string
	RequestedBy uint
	// DecidedBy is the account that took the instance's latest decision
	// (0 when no approval step was decided), so an owner can record who
	// approved the effect it carries out.
	DecidedBy uint
	// Key is stable for the instance and step across retries: adapters use it
	// to make their effect idempotent.
	Key string
}

// WorkflowActionAdapter carries out an action step. Errors are retried by
// Jobs; wrap with JobPermanent to stop at once. The instance then waits as
// failed until someone retries the step.
type WorkflowActionAdapter struct {
	Key    string // "<module>.<name>"
	Name   string // catalogue key
	Handle func(ctx context.Context, run WorkflowActionRun) error
}

// WorkflowRegistry holds definitions; register during Boot.
type WorkflowRegistry interface {
	RegisterWorkflow(definition WorkflowDefinition) error
}

// ActionAdapterRegistry holds action adapters; register during Boot.
type ActionAdapterRegistry interface {
	RegisterAction(adapter WorkflowActionAdapter) error
}

// WorkflowActor is the person acting, with their abilities in the tenant.
type WorkflowActor struct {
	UserID uint
	Allows func(ability string) bool
}

// WorkflowStart starts a flow for a subject the caller owns. Starting again
// while one is running for the same definition and subject returns it.
type WorkflowStart struct {
	Definition   string
	SubjectID    string
	SubjectLabel string
	Facts        map[string]string // read by guards; no secrets
	Actor        WorkflowActor
	// ExcludedActors is the immutable set of accounts that may not decide any approval in this instance.
	ExcludedActors []uint
}

// WorkflowDecision decides an open task.
type WorkflowDecision struct {
	Task     string
	Decision string // approved or rejected
	Reason   string // required to reject
	Actor    WorkflowActor
}

// WorkflowCancel stops the running flow of a subject (for example when the
// owner deletes it). By is recorded; the owner checks its own permissions.
type WorkflowCancel struct {
	Definition string
	SubjectID  string
	By         uint
	Reason     string
}

// WorkflowInstanceInfo is the state of an instance.
type WorkflowInstanceInfo struct {
	ID         string
	Definition string
	Version    int
	SubjectID  string
	Status     string // running, failed, approved, rejected, completed, cancelled
	Step       string
}

// WorkflowTask is an open task as its assignee sees it.
type WorkflowTask struct {
	ID           string
	Instance     string
	Definition   string
	Step         string
	SubjectKind  string
	SubjectID    string
	SubjectLabel string
	Link         string
	DueAt        int64 // UTC milliseconds; 0 when none
}

// WorkflowFinished is the payload of WorkflowFinishedEvent.
type WorkflowFinished struct {
	Instance    string `json:"instance"`
	Definition  string `json:"definition"`
	Version     int    `json:"version"`
	SubjectKind string `json:"subject_kind"`
	SubjectID   string `json:"subject_id"`
	Outcome     string `json:"outcome"`
	RequestedBy uint   `json:"requested_by"`
}

var (
	// ErrWorkflowUnknown means the definition is not registered.
	ErrWorkflowUnknown = errors.New("workflow definition is not registered")
	// ErrWorkflowDenied means the actor may not start or decide.
	ErrWorkflowDenied = errors.New("workflow action is not allowed")
	// ErrWorkflowConflict means the task or instance changed meanwhile (a
	// task completes once).
	ErrWorkflowConflict = errors.New("workflow task or instance has changed")
)

// Workflows runs flows in the tenant of the context.
type Workflows interface {
	Start(ctx context.Context, start WorkflowStart) (WorkflowInstanceInfo, error)
	Decide(ctx context.Context, decision WorkflowDecision) error
	Cancel(ctx context.Context, cancel WorkflowCancel) error
	// Pending lists the open tasks the actor may decide.
	Pending(ctx context.Context, actor WorkflowActor) ([]WorkflowTask, error)
	// Latest returns the newest instance for a subject, or nil.
	Latest(ctx context.Context, definition, subjectID string) (*WorkflowInstanceInfo, error)
}
