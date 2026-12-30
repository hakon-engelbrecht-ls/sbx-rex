package main

import "time"

const (
	DEFAULT_KIT     = ""
	NAME_LIMIT      = 40
	CREATE_ATTEMPTS = 3
)

type Status string

const (
	StatusRunning Status = "running"
	StatusStopped Status = "stopped"
)

type Attach string

const (
	AttachAuto  Attach = "auto"
	AttachBlock Attach = "block"
	AttachHere  Attach = "here"
	AttachNone  Attach = "none"
	AttachHost  Attach = "host"
)

// Sandbox is one row of `sbx ls`. Domain type: no wire keys, no None-vs-missing.
//
// Invariants: name is non-empty and is the only handle sbx accepts;
// workspaces are absolute host paths and may be empty (unbound); mounts keep
// sbx's raw "HOST:TARGET[:ro]" form because `mirrors` needs the target.
type Sandbox struct {
	Name                string
	SandboxID           string
	Agent               string
	Status              Status
	Workspaces          []string
	LastUsedAt          time.Time
	EffectiveWorkingDir *string
	Mounts              []string
}

// Checkout is where the user stands, and which project that means.
//
// root: git top-level (worktrees included: `.git` may be a file) or cwd.
// cwd:  absolute resolved invocation directory, never rewritten.
// Invariant: root == cwd or root is an ancestor of cwd.
type Checkout struct {
	Root string
	Cwd  string
}

type Match interface {
	isMatch()
}

type Unique struct {
	Sandbox *Sandbox
}

func (*Unique) isMatch() {}

type Ambiguous struct {
	Candidates []*Sandbox // >= 2, already ranked, best first
}

func (*Ambiguous) isMatch() {}

// Unbound means no sandbox covers this checkout. Creating one is a legal next step.
type Unbound struct{}

func (*Unbound) isMatch() {}

// Config is policy only. Invariant: nothing in here names a sandbox or a path.
type Config struct {
	DefaultKit string
	Attach     Attach
	NamePrefix string
	RexHost    bool
}

func defaultConfig() *Config {
	return &Config{DefaultKit: DEFAULT_KIT, Attach: AttachAuto}
}

type Plan interface {
	isPlan()
}

type RexBlock struct {
	Argv  []string // the sbx argv the block runs
	Cwd   string
	Label string
}

func (*RexBlock) isPlan() {}

type RexHostEntry struct {
	Label     string
	Endpoints []string
}

type ExecHere struct {
	Argv []string
}

func (*ExecHere) isPlan() {}

type SbxOutputError struct{ Msg string }

func (e *SbxOutputError) Error() string { return e.Msg }

// ConfigError: the config file is unreadable or names a key sbx-rex does not have.
type ConfigError struct{ Msg string }

func (e *ConfigError) Error() string { return e.Msg }

// NameCollision: every candidate name belongs to a foreign workspace.
type NameCollision struct{ Msg string }

func (e *NameCollision) Error() string { return e.Msg }

// SbxFailed: sbx or rex exited non-zero. The message carries the retry command.
type SbxFailed struct{ Msg string }

func (e *SbxFailed) Error() string { return e.Msg }
