package routing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Real NGINX validates the selected configuration; the fixture deliberately
// avoids requiring the unrelated routing compiler or a database connection.
func selectionFixture(t *testing.T) (Engine, activationIntent) {
	t.Helper()
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-startup-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	e := Engine{Runtime: Runtime{Root: root}, Nginx: nginx, Timeout: 3 * time.Second}
	conf := func(digit string) []byte {
		rev := strings.Repeat(digit, 32)
		return []byte(fmt.Sprintf("# npmi-revision %s\nworker_processes 1; pid %s/nginx.pid; error_log stderr; events { worker_connections 64; } http { server { listen unix:%s/revision.sock; return 200 '%s'; } }\n", rev, root, root, rev))
	}
	prior, next := conf("1"), conf("2")
	a := activationIntent{header: activationHeader{Version: 1, Node: "node-a", PriorRevision: 1, PriorPayload: sha256.Sum256([]byte("prior")), NextPayload: sha256.Sum256([]byte("next")), PriorConfig: sha256.Sum256(prior), NextConfig: sha256.Sum256(next), PriorSize: len(prior), NextSize: len(next)}, prior: prior, next: next}
	return e, a
}

func selectionWrite(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestStartupSelectionCoordinated(t *testing.T) {
	for _, tc := range []struct {
		name        string
		active      string
		rollback    string
		intent      string
		want        string
		wantErr     bool
		wantRestore bool
	}{{"clean", "prior", "", "", "prior", false, false}, {"ordinary rollback", "other", "prior", "", "prior", false, true}, {"ordinary missing active", "", "prior", "", "prior", false, true}, {"intent before activation", "prior", "", "valid", "prior", false, false}, {"intent with rollback", "next", "prior", "valid", "prior", false, true}, {"intent only", "next", "", "valid", "prior", false, true}, {"intent missing active", "", "", "valid", "prior", false, true}, {"divergent active", "other", "prior", "valid", "", true, false}, {"divergent rollback", "next", "next", "valid", "", true, false}, {"corrupt intent", "prior", "prior", "bad", "", true, false}, {"missing all", "", "", "", "", true, false}, {"invalid nginx config", "other", "", "", "", true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			e, a := selectionFixture(t)
			content := map[string][]byte{"prior": a.prior, "next": a.next, "other": []byte("# npmi-revision 33333333333333333333333333333333\ninvalid_directive;\n")}
			if tc.active != "" {
				selectionWrite(t, e.path("active.conf"), content[tc.active])
			}
			if tc.rollback != "" {
				selectionWrite(t, e.path("rollback.conf"), content[tc.rollback])
			}
			if tc.intent == "valid" {
				if err := e.writeActivationIntent(a); err != nil {
					t.Fatal(err)
				}
			} else if tc.intent == "bad" {
				selectionWrite(t, e.path(activationJournal), []byte("corrupt"))
			}
			got, err := e.selectStartup(context.Background())
			if (err != nil) != tc.wantErr {
				t.Fatalf("selection error=%v, want failure=%t", err, tc.wantErr)
			}
			if !tc.wantErr {
				if !bytes.Equal(got.config, content[tc.want]) || got.restore != tc.wantRestore || got.journal != (tc.rollback != "") || (got.intent != nil) != (tc.intent == "valid") {
					t.Fatal("wrong startup selection")
				}
				if err = e.confirmStartupIntent(got.intent); err != nil {
					t.Fatal(err)
				}
			}
			// Selection and validation must never mutate the input generations.
			for _, item := range []struct{ path, value string }{{"active.conf", tc.active}, {"rollback.conf", tc.rollback}} {
				b, err := os.ReadFile(e.path(item.path))
				if item.value == "" {
					if !os.IsNotExist(err) {
						t.Fatal("unexpected input file creation", item.path, err)
					}
				} else if err != nil || !bytes.Equal(b, content[item.value]) {
					t.Fatal("input mutated", item.path, err)
				}
			}
		})
	}
}

func TestStartupIntentChangeRejected(t *testing.T) {
	e, a := selectionFixture(t)
	if err := e.confirmStartupIntent(nil); err != nil {
		t.Fatal(err)
	}
	if err := e.writeActivationIntent(a); err != nil {
		t.Fatal(err)
	}
	if err := e.confirmStartupIntent(nil); !errors.Is(err, ErrActivationPending) {
		t.Fatal(err)
	}
	if err := e.confirmStartupIntent(&a); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.path(activationJournal)); err != nil {
		t.Fatal(err)
	}
	if err := e.confirmStartupIntent(&a); !errors.Is(err, ErrActivationPending) {
		t.Fatal(err)
	}
	a2 := a
	a2.header.PriorRevision++
	if err := e.writeActivationIntent(a2); err != nil {
		t.Fatal(err)
	}
	if err := e.confirmStartupIntent(&a); !errors.Is(err, ErrActivationConflict) {
		t.Fatal(err)
	}
}
