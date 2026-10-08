package worker

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestLaunchDiagnosticsNeverExposeRawOutput(t *testing.T) {
	for _, tc := range []struct {
		output, code string
		service      bool
	}{
		{"bwrap: creating namespace: Operation not permitted; password=private", "SANDBOX_PERMISSION_DENIED", false},
		{"No usable sandbox! token=private", "SERVICE_SANDBOX_RESTRICTION", true},
		{"User namespaces are not enabled; cookie=private", "USER_NAMESPACE_UNAVAILABLE", false},
		{"Read-only file system: /private/path", "RUNTIME_DIRECTORY_UNWRITABLE", false},
		{"Unknown error, https://secret.example/?password=private", "BROWSER_LAUNCH_FAILED", false},
	} {
		err := classifyLaunch(tc.output, tc.service)
		if err.Code != tc.code || !errors.Is(err, ErrLaunch) {
			t.Fatalf("wrong category: %v", err)
		}
		if strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "https://") {
			t.Fatal("diagnostic leaked subprocess output")
		}
	}
}

func TestLaunchOutputIsBoundedAndConcurrent(t *testing.T) {
	output := &launchOutput{}
	var group sync.WaitGroup
	for i := 0; i < 10; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			data := []byte(strings.Repeat("x", 4096))
			n, err := output.Write(data)
			if err != nil || n != len(data) {
				t.Error("subprocess writer failed")
			}
			_ = output.diagnosis()
		}()
	}
	group.Wait()
	if len(output.text) != 8192 {
		t.Fatal("subprocess diagnostic buffer is not bounded")
	}
}
