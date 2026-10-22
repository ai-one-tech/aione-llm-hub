package domain

import "testing"

func TestCanTransition(t *testing.T) {
	ok := [][2]string{{TaskPending, TaskRunning}, {TaskPending, TaskCancelled}, {TaskRunning, TaskCompleted}, {TaskRunning, TaskFailed}, {TaskRunning, TaskCancelled}}
	for _, c := range ok {
		if !CanTransition(c[0], c[1]) {
			t.Errorf("%s→%s 应允许", c[0], c[1])
		}
	}
	bad := [][2]string{{TaskPending, TaskCompleted}, {TaskCompleted, TaskRunning}, {TaskFailed, TaskRunning}, {TaskCancelled, TaskRunning}, {TaskRunning, TaskPending}}
	for _, c := range bad {
		if CanTransition(c[0], c[1]) {
			t.Errorf("%s→%s 不应允许", c[0], c[1])
		}
	}
}

func TestInputHashKeyOrder(t *testing.T) {
	a := InputHash(map[string]any{"a": 1, "b": "x"})
	b := InputHash(map[string]any{"b": "x", "a": 1})
	if a != b {
		t.Fatal("哈希应与键序无关")
	}
	if a == InputHash(map[string]any{"a": 2, "b": "x"}) {
		t.Fatal("不同输入哈希应不同")
	}
}
