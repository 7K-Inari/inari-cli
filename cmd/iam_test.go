package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/7K-Inari/inari-api/gen/go/oas"
)

func TestIAMPlanCommand(t *testing.T) {
	var request map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/tenants/acme", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"organization":{"id":"org:acme","slug":"acme","displayName":"Acme","keycloakOrgId":"kc-acme","status":"active","createdAt":"2026-01-01T00:00:00Z"}}`))
	})
	mux.HandleFunc("/api/v1/tenants/acme/iam/plan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode plan: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"orgId":"org:acme","expectedPolicySetRevision":7,"bundle":{},"documentChanges":[],"guardrail":{"allowed":true},"planHash":"sha256:plan","baseDocumentHash":"sha256:base","documentHash":"sha256:doc","publicationHash":"sha256:pub","relationships":{"adds":1,"removes":0},"resourceHash":"sha256:resources","selectorHash":"sha256:selectors","sourceGenerationHash":"sha256:generations"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	dir := t.TempDir()
	bundle := filepath.Join(dir, "bundle.yaml")
	if err := os.WriteFile(bundle, []byte("bundle:\n  policies:\n    - orgId: org:acme\n      name: reader\n      statements: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := setupAuthedContext(t, srv.URL)
	root := NewRootCmd("dev", "none", "now", out, &bytes.Buffer{})
	root.SetArgs([]string{"iam", "plan", "--file", bundle, "--expected-revision", "7", "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatalf("iam plan: %v", err)
	}
	if request["orgId"] != "org:acme" || request["expectedRevision"] != float64(7) {
		t.Fatalf("plan request = %#v", request)
	}
	bundleBody, ok := request["bundle"].(map[string]any)
	if !ok || bundleBody["policies"] == nil {
		t.Fatalf("bundle request = %#v", request["bundle"])
	}
	var response map[string]any
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("plan output is not JSON: %v\n%s", err, out.String())
	}
	if response["orgId"] != "org:acme" || response["expectedPolicySetRevision"] != float64(7) {
		t.Fatalf("plan output = %#v", response)
	}
}

func TestIAMApplyCommand(t *testing.T) {
	var request map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/tenants/acme", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"organization":{"id":"org:acme","slug":"acme","displayName":"Acme","keycloakOrgId":"kc-acme","status":"active","createdAt":"2026-01-01T00:00:00Z"}}`))
	})
	mux.HandleFunc("/api/v1/tenants/acme/iam/apply", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode apply: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"revision":8,"planHash":"sha256:plan","projectionState":"pending_projection"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	plan := filepath.Join(t.TempDir(), "plan.json")
	contents := `{"orgId":"org:acme","expectedPolicySetRevision":7,"bundle":{},"documentChanges":[],"guardrail":{"allowed":true},"planHash":"sha256:plan","baseDocumentHash":"sha256:base","documentHash":"sha256:doc","publicationHash":"sha256:pub","relationships":{"adds":1,"removes":0},"resourceHash":"sha256:resources","selectorHash":"sha256:selectors","sourceGenerationHash":"sha256:generations"}`
	if err := os.WriteFile(plan, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	out := setupAuthedContext(t, srv.URL)
	root := NewRootCmd("dev", "none", "now", out, &bytes.Buffer{})
	root.SetArgs([]string{"iam", "apply", "--file", plan, "--idempotency-key", "change-123", "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatalf("iam apply: %v", err)
	}
	if request["idempotencyKey"] != "change-123" {
		t.Fatalf("apply idempotency = %#v", request)
	}
	planBody, ok := request["plan"].(map[string]any)
	if !ok || planBody["orgId"] != "org:acme" || planBody["planHash"] != "sha256:plan" {
		t.Fatalf("apply plan = %#v", request["plan"])
	}
	var response map[string]any
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("apply output is not JSON: %v", err)
	}
	if response["revision"] != float64(8) || response["projectionState"] != "pending_projection" {
		t.Fatalf("apply output = %#v", response)
	}
}

func TestIAMApplyPrintsApprovalRequest(t *testing.T) {
	approvalID := "approval-123"
	out := &bytes.Buffer{}
	opts := &GlobalOptions{Out: out}
	outcome := &oas.IAMApplyOutcome{
		Revision:        7,
		PlanHash:        "sha256:plan",
		ProjectionState: "pending_approval",
		ApprovalId:      &approvalID,
	}
	if err := printIAMApply(opts, outcome); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Approval request: approval-123") {
		t.Fatalf("apply output = %q, want approval request ID", out.String())
	}
}

func TestIAMSimulateCommand(t *testing.T) {
	var request map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/tenants/acme", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"organization":{"id":"org:acme","slug":"acme","displayName":"Acme","keycloakOrgId":"kc-acme","status":"active","createdAt":"2026-01-01T00:00:00Z"}}`))
	})
	mux.HandleFunc("/api/v1/tenants/acme/iam/simulate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode simulation: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"allowed":false,"reason":"explicit_deny","documentHash":"sha256:doc","publicationHash":"sha256:pub","selectorHash":"sha256:selectors"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	plan := filepath.Join(t.TempDir(), "plan.json")
	contents := `{"orgId":"org:acme","expectedPolicySetRevision":7,"bundle":{},"documentChanges":[],"guardrail":{"allowed":true},"planHash":"sha256:plan","baseDocumentHash":"sha256:base","documentHash":"sha256:doc","publicationHash":"sha256:pub","relationships":{"adds":1,"removes":0},"resourceHash":"sha256:resources","selectorHash":"sha256:selectors","sourceGenerationHash":"sha256:generations"}`
	if err := os.WriteFile(plan, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	out := setupAuthedContext(t, srv.URL)
	root := NewRootCmd("dev", "none", "now", out, &bytes.Buffer{})
	root.SetArgs([]string{"iam", "simulate", "--action", "catalog.items.read", "--resource-irn", "irn:inari:tenancy:org-acme:catalog_item/core/postgres", "--subject-user-id", "alice", "--cluster-id", "cluster-1", "--proposed", plan, "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatalf("iam simulate: %v", err)
	}
	if request["orgId"] != "org:acme" || request["action"] != "catalog.items.read" || request["resourceIrn"] != "irn:inari:tenancy:org-acme:catalog_item/core/postgres" || request["subjectUserId"] != "alice" || request["clusterId"] != "cluster-1" {
		t.Fatalf("simulation request = %#v", request)
	}
	proposed, ok := request["proposed"].(map[string]any)
	if !ok || proposed["planHash"] != "sha256:plan" {
		t.Fatalf("proposed plan = %#v", request["proposed"])
	}
	var response map[string]any
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("simulation output is not JSON: %v", err)
	}
	if response["allowed"] != false || response["reason"] != "explicit_deny" {
		t.Fatalf("simulation output = %#v", response)
	}
}

func TestIAMEffectiveAccessCommand(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/tenants/acme", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"organization":{"id":"org:acme","slug":"acme","displayName":"Acme","keycloakOrgId":"kc-acme","status":"active","createdAt":"2026-01-01T00:00:00Z"}}`))
	})
	mux.HandleFunc("/api/v1/tenants/acme/iam/effective", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		query := r.URL.Query()
		for name, want := range map[string]string{"subjectUserId": "alice", "action": "catalog.items.read", "resourceIrn": "irn:inari:tenancy:org-acme:catalog_item/core/postgres", "clusterId": "cluster-1", "limit": "25", "after": "cursor-1"} {
			if got := query.Get(name); got != want {
				t.Errorf("query %s = %q, want %q", name, got, want)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"entries":[{"subjectUserId":"alice","action":"catalog.items.read","resourceIrn":"irn:inari:tenancy:org-acme:catalog_item/core/postgres","clusterId":"cluster-1","explanation":{"allowed":true,"reason":"allowed","documentHash":"sha256:doc","publicationHash":"sha256:pub","selectorHash":"sha256:selectors"}}],"nextCursor":"cursor-2"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	out := setupAuthedContext(t, srv.URL)
	root := NewRootCmd("dev", "none", "now", out, &bytes.Buffer{})
	root.SetArgs([]string{"iam", "effective-access", "--subject-user-id", "alice", "--action", "catalog.items.read", "--resource-irn", "irn:inari:tenancy:org-acme:catalog_item/core/postgres", "--cluster-id", "cluster-1", "--limit", "25", "--after", "cursor-1", "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatalf("iam effective-access: %v", err)
	}
	var response struct {
		Entries []map[string]any `json:"entries"`
		Cursor  string           `json:"nextCursor"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("effective-access output is not JSON: %v", err)
	}
	if len(response.Entries) != 1 || response.Entries[0]["subjectUserId"] != "alice" || response.Cursor != "cursor-2" {
		t.Fatalf("effective-access output = %#v", response)
	}
}

func TestIAMPlanRejectsCrossOrganizationBundle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/tenants/acme", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"organization":{"id":"org:acme","slug":"acme","displayName":"Acme","keycloakOrgId":"kc-acme","status":"active","createdAt":"2026-01-01T00:00:00Z"}}`))
	})
	mux.HandleFunc("/api/v1/tenants/acme/iam/plan", func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("cross-organization bundle reached the plan endpoint")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	bundle := filepath.Join(t.TempDir(), "bundle.yaml")
	if err := os.WriteFile(bundle, []byte("orgId: org:other\nbundle: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := setupAuthedContext(t, srv.URL)
	root := NewRootCmd("dev", "none", "now", out, &bytes.Buffer{})
	root.SetArgs([]string{"iam", "plan", "--file", bundle})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "does not match context organization") {
		t.Fatalf("cross-organization plan error = %v", err)
	}
}
