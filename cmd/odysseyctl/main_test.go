package main

import (
	"context"
	"errors"
	"flag"
	"testing"
)

func TestRunRequiresCommand(t *testing.T) {
	err := run(context.Background(), []string{"--store", t.TempDir()})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("expected help error, got %v", err)
	}
}
