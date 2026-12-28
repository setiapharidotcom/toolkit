//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseCPUStatLineAndUsage(t *testing.T) {
	prev, err := parseCPUStatLine("cpu  100 0 50 800 50 0 0 0 0 0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cur, err := parseCPUStatLine("cpu  150 0 75 825 50 0 0 0 0 0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// delta total = 100, delta idle = 25 -> 75%
	usage := calcCPUUsage(prev, cur)
	if usage != 75 {
		t.Fatalf("expected 75%%, got %.2f%%", usage)
	}
}

func TestReadHwmonSensors(t *testing.T) {
	tmp := t.TempDir()
	h0 := filepath.Join(tmp, "hwmon0")
	if err := os.MkdirAll(h0, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(h0, "name"), []byte("nvme\n"), 0o644)
	_ = os.WriteFile(filepath.Join(h0, "temp1_input"), []byte("42500\n"), 0o644)
	_ = os.WriteFile(filepath.Join(h0, "temp1_label"), []byte("Composite\n"), 0o644)
	_ = os.WriteFile(filepath.Join(h0, "fan1_input"), []byte("1200\n"), 0o644)
	_ = os.WriteFile(filepath.Join(h0, "power1_input"), []byte("19500000\n"), 0o644)
	_ = os.WriteFile(filepath.Join(h0, "power1_label"), []byte("PPT\n"), 0o644)

	sensors := readHwmonSensors(tmp)
	if len(sensors) != 3 {
		t.Fatalf("expected 3 sensors, got %d: %+v", len(sensors), sensors)
	}
	if sensors[0].device != "nvme" || sensors[0].label != "Composite" || sensors[0].value != 42.5 {
		t.Fatalf("unexpected temp sensor: %+v", sensors[0])
	}
	if sensors[1].kind != "fan" || sensors[1].value != 1200 {
		t.Fatalf("unexpected fan sensor: %+v", sensors[1])
	}
	if sensors[2].kind != "power" || sensors[2].value != 19.5 {
		t.Fatalf("unexpected power sensor: %+v", sensors[2])
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := formatBytes(1536); got != "1.5 KiB" {
		t.Fatalf("expected 1.5 KiB, got %s", got)
	}
	if got := formatBytes(2 * 1024 * 1024 * 1024); got != "2.0 GiB" {
		t.Fatalf("expected 2.0 GiB, got %s", got)
	}
	if got := formatDuration(2*24*time.Hour + 3*time.Hour + 15*time.Minute); got != "2d 3h 15m" {
		t.Fatalf("expected 2d 3h 15m, got %s", got)
	}
}

func TestRunOnceAndCompletion(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"-1", "-no-color"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr: %s)", code, errBuf.String())
	}
	text := out.String()
	for _, want := range []string{"SYSMON", "CPU", "MEMORY", "TEMPS, FANS & POWER", "SSD / DISK"} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected output to contain %q, got:\n%s", want, text)
		}
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"completion", "bash"}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "_sysmon_completion") {
		t.Fatalf("unexpected completion result: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
