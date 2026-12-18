package cxm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyAndMissingIdentity(t *testing.T) {
	for _, old := range []string{"", "Thu Dec 17 16:25:48 2026     node"} {
		r := Instance{PID: os.Getpid(), Identity: old}
		if !r.stillRunning() {
			t.Errorf("discarded live PID with identity %q", old)
		}
	}
}

func TestLiteralRegistryPaths(t *testing.T) {
	for _, name := range []string{"cxm[1]", "cxm[", "cxm*?", "cxm\\home"} {
		t.Run(name, func(t *testing.T) {
			s := Store{Root: filepath.Join(t.TempDir(), name)}
			err := s.transaction(func() error {
				r := Instance{ID: id(), PID: os.Getpid(), ManagerPID: os.Getpid(), Account: "work", Mode: "run", Identity: identity(os.Getpid())}
				if err := s.record(r); err != nil {
					return err
				}
				records, err := s.instances()
				if err != nil {
					return err
				}
				if len(records) != 1 || records[0].ID != r.ID || !records[0].Orphan {
					t.Fatalf("missed live record: %+v", records)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
