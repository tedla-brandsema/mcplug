package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRunFixture(t *testing.T) {
	start := slices.Index(os.Args, "--")
	if start < 0 || start+1 >= len(os.Args) {
		return
	}
	switch os.Args[start+1] {
	case "output":
		fmt.Fprint(os.Stdout, strings.Repeat("a", 32*1024))
		fmt.Fprint(os.Stderr, strings.Repeat("b", 32*1024))
		os.Exit(9)
	case "wait":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
}

func TestRunBoundsOutputAndKeepsExitStatus(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Run(t.Context(), exe, []string{"-test.run=^TestRunFixture$", "--", "output"}, "", 5*time.Second, 128)
	if err == nil || got.ExitCode != 9 || !got.Truncated || len(got.Stdout)+len(got.Stderr) != 128 {
		t.Fatalf("Run = %+v, %v", got, err)
	}
}

func TestRunTimesOut(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Run(t.Context(), exe, []string{"-test.run=^TestRunFixture$", "--", "wait"}, "", 50*time.Millisecond, 128)
	if !errors.Is(err, context.DeadlineExceeded) || !got.TimedOut || got.ExitCode != -1 {
		t.Fatalf("Run = %+v, %v", got, err)
	}
}
