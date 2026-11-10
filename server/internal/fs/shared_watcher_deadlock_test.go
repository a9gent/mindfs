package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSharedFileWatcherStaysResponsiveUnderDirectoryChurn(t *testing.T) {
	rootDir := t.TempDir()
	watcher, err := NewSharedFileWatcher(NewRootInfo("mindfs", "mindfs", rootDir), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	freshChange := make(chan struct{}, 1)
	watcher.SetOnFileChangeBatch(func(batch FileChangeBatchEvent) {
		for _, event := range batch.Events {
			if event.Path == "after-churn.txt" {
				select {
				case freshChange <- struct{}{}:
				default:
				}
			}
		}
	})

	const dirCount = 8
	dirs := make([]string, dirCount)
	for i := range dirs {
		dirs[i] = filepath.Join(rootDir, fmt.Sprintf("watched%d", i))
		if err := os.Mkdir(dirs[i], 0o755); err != nil {
			t.Fatal(err)
		}
		if err := watcher.WatchDir(filepath.Base(dirs[i])); err != nil {
			t.Fatal(err)
		}
	}

	stop := make(chan struct{})
	var stopOnce sync.Once
	var writers sync.WaitGroup
	for _, dir := range dirs {
		writers.Add(1)
		go func(dir string) {
			defer writers.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", i%8)), []byte("x"), 0o644); err != nil {
					t.Errorf("writing during directory churn: %v", err)
					return
				}
			}
		}(dir)
	}
	// Stop the writers before closing the watcher, including on failure.
	stopWriters := func() {
		stopOnce.Do(func() { close(stop) })
		writers.Wait()
	}
	defer stopWriters()
	for i := 0; i < 60; i++ {
		if err := os.MkdirAll(filepath.Join(dirs[i%dirCount], fmt.Sprintf("d%d", i), "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The callback must observe this exact new event, not an older batch from
	// the concurrent writers.
	if err := os.WriteFile(filepath.Join(rootDir, "after-churn.txt"), []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Continuous events debounce batches; stop the writers so the batch fires.
	stopWriters()
	select {
	case <-freshChange:
	case <-time.After(10 * time.Second):
		t.Fatal("watcher did not deliver after-churn.txt after directory churn")
	}
}

func TestSharedFileWatcherRetainsWatchRequestsWhileWorkerIsBusy(t *testing.T) {
	rootDir := t.TempDir()
	// Create before starting the watcher so registration depends on the queued
	// request rather than a directory creation event from the backend.
	if err := os.Mkdir(filepath.Join(rootDir, "pending"), 0o755); err != nil {
		t.Fatal(err)
	}
	watcher, err := NewSharedFileWatcher(NewRootInfo("mindfs", "mindfs", rootDir), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	func() {
		watcher.watchAddMu.Lock()
		defer watcher.watchAddMu.Unlock()
		for i := 0; i < 2*maxWatchDirs; i++ {
			watcher.enqueueWatchDir(".")
		}
		watcher.enqueueWatchDir("pending")
	}()

	deadline := time.After(5 * time.Second)
	for {
		watcher.mu.RLock()
		_, watched := watcher.watchedDirs[filepath.Join(rootDir, "pending")]
		watcher.mu.RUnlock()
		if watched {
			break
		}
		select {
		case <-deadline:
			t.Fatal("busy worker lost the pending directory watch")
		case <-time.After(time.Millisecond):
		}
	}
	changes := make(chan struct{}, 1)
	watcher.SetOnFileChangeBatch(func(batch FileChangeBatchEvent) {
		for _, event := range batch.Events {
			if event.Path == "pending/probe.txt" {
				select {
				case changes <- struct{}{}:
				default:
				}
			}
		}
	})
	if err := os.WriteFile(filepath.Join(rootDir, "pending", "probe.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
	case <-time.After(5 * time.Second):
		t.Fatal("queued directory was not monitored")
	}
}
