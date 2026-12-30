package main

import (
	"testing"
	"time"
)

const sbxLsJSON = `
[
  {
    "name": "abv-sandbox",
    "id": "a3b0ce71-25a9-48aa-a796-efa93289082c",
    "agent": "opencode",
    "status": "running",
    "last_used_at": "2026-12-30T08:27:25.898863Z",
    "ports": [{"host_ip": "127.0.0.1", "host_port": 7297,
               "sandbox_port": 7297, "protocol": "tcp4"}],
    "mounts": [
      "/Users/hakon/Workspace/abv/abv-monorepo:/Users/hakon/Workspace/abv/abv-monorepo",
      "/Users/hakon/Library/Application Support/com.docker.sandboxes/sandboxes/agent-skills:/home/agent/.config/opencode/skills:ro"
    ],
    "workspaces": ["/Users/hakon/Workspace/abv/abv-monorepo"],
    "created_at": "2026-12-14T10:19:19Z",
    "effective_working_dir": "/Users/hakon/Workspace/abv/abv-monorepo",
    "detached": true
  },
  {
    "name": "erechnung-ausgang-sandbox",
    "id": "48a26e6f-eaaf-4cb2-905d-17ccee257a86",
    "agent": "opencode",
    "status": "running",
    "last_used_at": "2026-12-30T08:27:25.898728Z",
    "mounts": [
      "/Users/hakon/Workspace/abv/abv-erechnung-ausgang:/Users/hakon/Workspace/abv/abv-erechnung-ausgang",
      "/Users/hakon/Library/Application Support/com.docker.sandboxes/sandboxes/agent-skills:/home/agent/.config/opencode/skills:ro"
    ],
    "workspaces": ["/Users/hakon/Workspace/abv/abv-erechnung-ausgang"],
    "created_at": "2026-12-18T08:32:43Z",
    "effective_working_dir": "/Users/hakon/Workspace/abv/abv-erechnung-ausgang",
    "detached": true
  },
  {
    "name": "erechnung-eingang",
    "id": "cb695441-9503-481f-ac53-786b8d4422bb",
    "agent": "klaus-box",
    "status": "running",
    "last_used_at": "2026-12-30T09:35:35.91324Z",
    "mounts": [
      "/Users/hakon/Workspace/abv/abv-erechnung-eingang:/Users/hakon/Workspace/abv/abv-erechnung-eingang"
    ],
    "workspaces": ["/Users/hakon/Workspace/abv/abv-erechnung-eingang"],
    "created_at": "2026-12-30T08:23:44Z",
    "effective_working_dir": "/Users/hakon/Workspace/abv/abv-erechnung-eingang",
    "detached": true
  },
  {
    "name": "klaus-sandbox",
    "id": "5a09c11d-5a3a-416f-bb79-679344cc8f60",
    "agent": "klaus-box",
    "status": "running",
    "last_used_at": "2026-12-30T07:26:35.99608Z",
    "mounts": [
      "/Users/hakon/Workspace/tools/klaus-in-a-box:/Users/hakon/Workspace/tools/klaus-in-a-box"
    ],
    "workspaces": ["/Users/hakon/Workspace/tools/klaus-in-a-box"],
    "created_at": "2026-12-29T15:41:53Z",
    "effective_working_dir": "/Users/hakon/Workspace/tools/klaus-in-a-box",
    "detached": true
  },
  {
    "name": "sbx-kit-builder",
    "id": "59e8fcaf-263d-4cd1-ac3e-fa67b1d467f6",
    "agent": "sbx-kit-builder",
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

const ABV = "/Users/hakon/Workspace/abv"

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
		Agent:      "klaus-box",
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
