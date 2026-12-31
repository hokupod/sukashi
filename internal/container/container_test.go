package container

import "testing"

func TestBudget(t *testing.T) {
	b := Budget{Members: MaxMembers - 1, Bytes: MaxBytes - 10}
	if b.Reserve(-1) != Malformed || b.Reserve(MaxFile+1) != Limit || b.Reserve(11) != Limit ||
		b.Reserve(10) != OK || b.Reserve(0) != Limit || b.Bytes != MaxBytes || b.Members != MaxMembers {
		t.Fatal("budget accounting")
	}
}
