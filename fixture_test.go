package main

import (
	"testing"
	"time"
)

const sbxLsJSON = `
[
  {
    "name": "monorepo-sandbox",
    "id": "a3b0ce71-25a9-48aa-a796-efa93289082c",
    "agent": "opencode",
    "status": "running",
    "last_used_at": "2026-12-30T08:27:25.898863Z",
    "ports": [{"host_ip": "127.0.0.1", "host_port": 7297,
               "sandbox_port": 7297, "protocol": "tcp4"}],
    "mounts": [
      "/code/monorepo:/code/monorepo",
      "/home/user/Library/Application Support/com.docker.sandboxes/sandboxes/agent-skills:/home/agent/.config/opencode/skills:ro"
    ],
    "workspaces": ["/code/monorepo"],
    "created_at": "2026-12-14T10:19:19Z",
    "effective_working_dir": "/code/monorepo",
    "detached": true
  },
  {
    "name": "api-sandbox",
    "id": "48a26e6f-eaaf-4cb2-905d-17ccee257a86",
    "agent": "opencode",
    "status": "running",
    "last_used_at": "2026-12-30T08:27:25.898728Z",
    "mounts": [
      "/code/api:/code/api",
      "/home/user/Library/Application Support/com.docker.sandboxes/sandboxes/agent-skills:/home/agent/.config/opencode/skills:ro"
    ],
    "workspaces": ["/code/api"],
    "created_at": "2026-12-18T08:32:43Z",
    "effective_working_dir": "/code/api",
    "detached": true
  },
  {
    "name": "app",
    "id": "cb695441-9503-481f-ac53-786b8d4422bb",
    "agent": "my-agent",
    "status": "running",
    "last_used_at": "2026-12-30T09:35:35.91324Z",
    "mounts": [
      "/code/app:/code/app"
    ],
    "workspaces": ["/code/app"],
    "created_at": "2026-12-30T08:23:44Z",
    "effective_working_dir": "/code/app",
    "detached": true
  },
  {
    "name": "kit-sandbox",
    "id": "5a09c11d-5a3a-416f-bb79-679344cc8f60",
    "agent": "my-agent",
    "status": "running",
    "last_used_at": "2026-12-30T07:26:35.99608Z",
    "mounts": [
      "/code/kit:/code/kit"
    ],
    "workspaces": ["/code/kit"],
    "created_at": "2026-12-29T15:41:53Z",
    "effective_working_dir": "/code/kit",
    "detached": true
  },
  {
    "name": "orphan",
    "id": "59e8fcaf-263d-4cd1-ac3e-fa67b1d467f6",
    "agent": "orphan",
    "status": "stopped",
    "last_used_at": "2026-12-29T10:16:45.532099Z",
    "cpus": 4,
    "memory": "8192m",
    "memory_mib": 8192,
    "created_at": "2026-12-29T10:06:52Z",
    "effective_working_dir": "/home/agent/workspace",
    "detached": true
  }
]
`

const CODE = "/code"

func parsed(t *testing.T) []*Sandbox {
	t.Helper()
	sandboxes, err := parseSandboxes(sbxLsJSON)
	if err != nil {
		t.Fatalf("parseSandboxes: %v", err)
	}
	return sandboxes
}

func byName(t *testing.T, name string) *Sandbox {
	t.Helper()
	for _, sandbox := range parsed(t) {
		if sandbox.Name == name {
			return sandbox
		}
	}
	t.Fatalf("no sandbox named %s", name)
	return nil
}

func checkoutAt(path string) *Checkout {
	return &Checkout{Root: path, Cwd: path}
}

func defaultUsed() time.Time {
	return time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
}

func fake(name, workspace string) *Sandbox {
	return fakeAt(name, workspace, defaultUsed())
}

func fakeAt(name, workspace string, used time.Time) *Sandbox {
	sandbox := &Sandbox{
		Name:       name,
		SandboxID:  "id-" + name,
		Agent:      "my-agent",
		Status:     StatusRunning,
		LastUsedAt: used,
	}
	if workspace != "" {
		sandbox.Workspaces = []string{workspace}
		sandbox.Mounts = []string{workspace + ":" + workspace}
		workdir := workspace
		sandbox.EffectiveWorkingDir = &workdir
	}
	return sandbox
}
