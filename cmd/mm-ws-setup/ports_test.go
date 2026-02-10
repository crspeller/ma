package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAllocatePorts_First(t *testing.T) {
	dir := t.TempDir()

	ports, err := allocatePorts(dir)
	if err != nil {
		t.Fatal(err)
	}

	if ports.Offset != 1 {
		t.Errorf("offset = %d, want 1", ports.Offset)
	}
	if ports.HTTP != 8075 {
		t.Errorf("HTTP = %d, want 8075", ports.HTTP)
	}
	if ports.Metrics != 8077 {
		t.Errorf("Metrics = %d, want 8077", ports.Metrics)
	}
	if ports.Gossip != 8084 {
		t.Errorf("Gossip = %d, want 8084", ports.Gossip)
	}
}

func TestAllocatePorts_Sequential(t *testing.T) {
	dir := t.TempDir()

	p1, err := allocatePorts(dir)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := allocatePorts(dir)
	if err != nil {
		t.Fatal(err)
	}
	p3, err := allocatePorts(dir)
	if err != nil {
		t.Fatal(err)
	}

	if p1.Offset != 1 || p2.Offset != 2 || p3.Offset != 3 {
		t.Errorf("offsets = %d, %d, %d; want 1, 2, 3", p1.Offset, p2.Offset, p3.Offset)
	}
	if p2.HTTP != 8085 {
		t.Errorf("second HTTP = %d, want 8085", p2.HTTP)
	}
	if p3.HTTP != 8095 {
		t.Errorf("third HTTP = %d, want 8095", p3.HTTP)
	}
}

func TestAllocatePorts_Concurrent(t *testing.T) {
	dir := t.TempDir()

	const n = 10
	results := make([]*portAllocation, n)
	errs := make([]error, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = allocatePorts(dir)
		}(i)
	}
	wg.Wait()

	seen := make(map[int]bool)
	for i, r := range results {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		if seen[r.Offset] {
			t.Errorf("duplicate offset %d", r.Offset)
		}
		seen[r.Offset] = true
	}

	if len(seen) != n {
		t.Errorf("got %d unique offsets, want %d", len(seen), n)
	}
}

func TestAllocatePorts_WrapsAtMax(t *testing.T) {
	dir := t.TempDir()

	// Set offset past maximum so next allocation wraps to 1.
	if err := os.WriteFile(filepath.Join(dir, "next_port_offset"), []byte("5747\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ports, err := allocatePorts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ports.Offset != 1 {
		t.Errorf("offset = %d, want 1 (wrapped)", ports.Offset)
	}
	if ports.HTTP != 8075 {
		t.Errorf("HTTP = %d, want 8075", ports.HTTP)
	}
}

func TestAllocatePorts_CorruptFile(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "next_port_offset"), []byte("garbage\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ports, err := allocatePorts(dir)
	if err != nil {
		t.Fatal(err)
	}

	if ports.Offset != 1 {
		t.Errorf("offset = %d, want 1 (fallback from corrupt file)", ports.Offset)
	}
}
