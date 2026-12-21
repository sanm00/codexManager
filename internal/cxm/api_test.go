package cxm

import (
	"errors"
	"testing"
)

func TestResolveInstance(t *testing.T) {
	rs := []Instance{{ID: "abcdef11111111111111111111111111", PID: 100}, {ID: "abcdef22222222222222222222222222", PID: 101}, {ID: "12345678901234567890123456789012", PID: 103}}
	for _, k := range []string{"100", "abcdef11", rs[0].ID} {
		r, err := resolveInstance(rs, k)
		if err != nil || r.PID != 100 {
			t.Fatal(k, r, err)
		}
	}
	for _, k := range []string{shortID(rs[2].ID), rs[2].ID} {
		r, err := resolveInstance(rs, k)
		if err != nil || r.PID != 103 {
			t.Fatal(k, r, err)
		}
	}
	for k, want := range map[string]string{"abcdef": "instance_ambiguous", "a": "invalid_argument", "104": "instance_not_found", "0": "invalid_argument"} {
		_, e := resolveInstance(rs, k)
		if e == nil || publicError(e)["code"] != want {
			t.Fatal(k, e)
		}
	}
}
func TestEffectiveCapacity(t *testing.T) {
	total, u := counts([]Instance{{Account: "one", Mode: "login"}, {Account: "two", Mode: "run", Orphan: true}})
	a := Account{Enabled: true, MaxConcurrency: 4}
	if total != 1 || u["one"].available(a, 3) != 0 || u["two"].available(a, 1) != 1 {
		t.Fatal(total, u)
	}
	a.Enabled = false
	if u["two"].available(a, 3) != 0 {
		t.Fatal("disabled account has capacity")
	}
}
func TestPublicError(t *testing.T) {
	if publicError(coded("launch_failed", errors.New("sensitive")))["message"] != "launch failed" {
		t.Fatal("raw diagnostic leaked")
	}
}
