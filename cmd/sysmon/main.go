//go:build linux

package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type cpuStat struct {
	idle  uint64
	total uint64
}

type memInfo struct {
	totalBytes     uint64
	availableBytes uint64
	usedBytes      uint64
	swapTotalBytes uint64
	swapFreeBytes  uint64
	swapUsedBytes  uint64
}

type sensorReading struct {
	device string
	label  string
	kind   string // "temp", "fan", "power"
	value  float64
	unit   string
}

type diskUsage struct {
	device     string
	mountPoint string
	totalBytes uint64
	usedBytes  uint64
	freeBytes  uint64
	usedPct    float64
}

type netStat struct {
	rxBytes uint64
	txBytes uint64
}

type netRate struct {
	iface  string
	rxRate float64
	txRate float64
	rxTot  uint64
	txTot  uint64
}

type snapshot struct {
	timestamp time.Time
	hostname  string
	uptime    time.Duration
	loadAvg   string
	cpuPct    float64
	cpuCores  int
	cpuMHz    float64
	mem       memInfo
	sensors   []sensorReading
	disks     []diskUsage
	nets      []netRate
}

type options struct {
	interval time.Duration
	once     bool
	noColor  bool
}

func main() {
	exitCode := run(os.Args[1:], os.Stdout, os.Stderr)
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "completion":
			return runCompletion(args[1:], stdout, stderr)
		case "help", "-h", "--help":
			printUsage(stdout)
			return 0
		}
	}

	opts, help, ok := parseFlags(args, stdout, stderr)
	if help {
		return 0
	}
	if !ok {
		return 1
	}

	if opts.interval <= 0 {
		fmt.Fprintln(stderr, "error: interval must be greater than 0")
		return 1
	}

	if opts.once {
		prevCPU, _ := readCPUStat()
		prevNet, _ := readNetStats()
		prevTime := time.Now()
		time.Sleep(200 * time.Millisecond)
		curCPU, _ := readCPUStat()
		curNet, _ := readNetStats()
		curTime := time.Now()

		snap := collectSnapshot(prevCPU, curCPU, prevNet, curNet, curTime.Sub(prevTime))
		fmt.Fprint(stdout, renderSnapshot(snap, opts))
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	useAltScreen := isTerminal(stdout)
	if useAltScreen {
		fmt.Fprint(stdout, "\x1b[?1049h\x1b[?25l")
		defer fmt.Fprint(stdout, "\x1b[?25h\x1b[?1049l")
	}

	prevCPU, _ := readCPUStat()
	prevNet, _ := readNetStats()
	prevTime := time.Now()

	// Brief initial sample so the first rendered frame has accurate CPU/net rates.
	select {
	case <-time.After(200 * time.Millisecond):
	case <-ctx.Done():
		return 0
	}

	renderFrame := func() {
		curCPU, _ := readCPUStat()
		curNet, _ := readNetStats()
		curTime := time.Now()
		elapsed := curTime.Sub(prevTime)
		snap := collectSnapshot(prevCPU, curCPU, prevNet, curNet, elapsed)
		prevCPU, prevNet, prevTime = curCPU, curNet, curTime

		if useAltScreen {
			fmt.Fprint(stdout, "\x1b[H\x1b[2J")
		}
		fmt.Fprint(stdout, renderSnapshot(snap, opts))
	}

	renderFrame()

	ticker := time.NewTicker(opts.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return 0
		case <-ticker.C:
			renderFrame()
		}
	}
}

func parseFlags(args []string, stdout, stderr io.Writer) (options, bool, bool) {
	fs := flag.NewFlagSet("sysmon", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(stdout) }

	var opts options
	var intervalShort time.Duration
	var onceShort bool

	fs.DurationVar(&opts.interval, "interval", time.Second, "refresh interval (e.g. 500ms, 1s, 2s)")
	fs.DurationVar(&intervalShort, "i", 0, "alias for -interval")
	fs.BoolVar(&opts.once, "once", false, "print one snapshot and exit")
	fs.BoolVar(&onceShort, "1", false, "alias for -once")
	fs.BoolVar(&opts.noColor, "no-color", false, "disable ANSI colors")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, true, true
		}
		return options{}, false, false
	}

	if intervalShort > 0 {
		opts.interval = intervalShort
	}
	if onceShort {
		opts.once = true
	}

	return opts, false, true
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func collectSnapshot(prevCPU, curCPU cpuStat, prevNet, curNet map[string]netStat, elapsed time.Duration) snapshot {
	host, _ := os.Hostname()
	up, _ := readUptime()
	load, _ := readLoadAvg()
	cores, mhz := readCPUInfo()
	mem, _ := readMemInfo()
	sensors := readHwmonSensors("/sys/class/hwmon")
	disks := readDiskUsages("/proc/mounts")

	return snapshot{
		timestamp: time.Now(),
		hostname:  host,
		uptime:    up,
		loadAvg:   load,
		cpuPct:    calcCPUUsage(prevCPU, curCPU),
		cpuCores:  cores,
		cpuMHz:    mhz,
		mem:       mem,
		sensors:   sensors,
		disks:     disks,
		nets:      calcNetRates(prevNet, curNet, elapsed),
	}
}

func calcCPUUsage(prev, cur cpuStat) float64 {
	if cur.total <= prev.total {
		return 0
	}
	totalDelta := float64(cur.total - prev.total)
	idleDelta := float64(0)
	if cur.idle >= prev.idle {
		idleDelta = float64(cur.idle - prev.idle)
	}
	pct := (1 - idleDelta/totalDelta) * 100
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func readCPUStat() (cpuStat, error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuStat{}, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	if !scanner.Scan() {
		return cpuStat{}, errors.New("empty /proc/stat")
	}
	return parseCPUStatLine(scanner.Text())
}

func parseCPUStatLine(line string) (cpuStat, error) {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuStat{}, fmt.Errorf("invalid cpu stat line: %q", line)
	}
	var total, idle uint64
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		// field 4 is idle, field 5 is iowait
		if i == 4 || i == 5 {
			idle += v
		}
	}
	return cpuStat{idle: idle, total: total}, nil
}

func readCPUInfo() (cores int, avgMHz float64) {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()

	var sumMHz float64
	var mhzCount int
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "processor") {
			cores++
		} else if strings.HasPrefix(line, "cpu MHz") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				if v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err == nil {
					sumMHz += v
					mhzCount++
				}
			}
		}
	}
	if mhzCount > 0 {
		avgMHz = sumMHz / float64(mhzCount)
	}
	return cores, avgMHz
}

func readUptime() (time.Duration, error) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return 0, errors.New("empty /proc/uptime")
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, err
	}
	return time.Duration(secs * float64(time.Second)), nil
}

func readLoadAvg() (string, error) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(b))
	if len(fields) < 3 {
		return strings.TrimSpace(string(b)), nil
	}
	return fmt.Sprintf("%s  %s  %s", fields[0], fields[1], fields[2]), nil
}

func readMemInfo() (memInfo, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return memInfo{}, err
	}
	defer f.Close()

	var m memInfo
	var freeBytes uint64
	hasAvailable := false

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		key := strings.TrimSuffix(fields[0], ":")
		valKB, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		valBytes := valKB * 1024
		switch key {
		case "MemTotal":
			m.totalBytes = valBytes
		case "MemFree":
			freeBytes = valBytes
		case "MemAvailable":
			m.availableBytes = valBytes
			hasAvailable = true
		case "SwapTotal":
			m.swapTotalBytes = valBytes
		case "SwapFree":
			m.swapFreeBytes = valBytes
		}
	}

	if !hasAvailable {
		m.availableBytes = freeBytes
	}
	if m.totalBytes >= m.availableBytes {
		m.usedBytes = m.totalBytes - m.availableBytes
	}
	if m.swapTotalBytes >= m.swapFreeBytes {
		m.swapUsedBytes = m.swapTotalBytes - m.swapFreeBytes
	}
	return m, scanner.Err()
}

func readHwmonSensors(baseDir string) []sensorReading {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	var out []sensorReading
	for _, entry := range entries {
		dir := filepath.Join(baseDir, entry.Name())
		name := readTrimmed(filepath.Join(dir, "name"))
		if name == "" {
			name = entry.Name()
		}

		out = append(out, readPatternSensors(dir, name, "temp*_input", "temp", "°C", 1000.0)...)
		out = append(out, readPatternSensors(dir, name, "fan*_input", "fan", "RPM", 1.0)...)
		powers := readPatternSensors(dir, name, "power*_input", "power", "W", 1_000_000.0)
		if len(powers) == 0 {
			powers = readPatternSensors(dir, name, "power*_average", "power", "W", 1_000_000.0)
		}
		out = append(out, powers...)
	}
	return out
}

func readPatternSensors(dir, devName, pattern, kind, unit string, scale float64) []sensorReading {
	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return nil
	}
	sort.Strings(matches)

	var out []sensorReading
	for _, path := range matches {
		raw := readTrimmed(path)
		if raw == "" {
			continue
		}
		val, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		base := filepath.Base(path)
		prefix := base
		if idx := strings.LastIndex(base, "_"); idx > 0 {
			prefix = base[:idx]
		}
		label := readTrimmed(filepath.Join(dir, prefix+"_label"))
		if label == "" {
			label = prefix
		}
		out = append(out, sensorReading{
			device: devName,
			label:  label,
			kind:   kind,
			value:  val / scale,
			unit:   unit,
		})
	}
	return out
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readDiskUsages(mountsPath string) []diskUsage {
	f, err := os.Open(mountsPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	skipFS := map[string]bool{
		"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true,
		"tmpfs": true, "securityfs": true, "cgroup": true, "cgroup2": true,
		"pstore": true, "bpf": true, "debugfs": true, "tracefs": true,
		"hugetlbfs": true, "mqueue": true, "configfs": true, "fusectl": true,
		"squashfs": true, "overlay": true, "efivarfs": true, "autofs": true,
		"nsfs": true, "rpc_pipefs": true, "binfmt_misc": true, "fuse.portal": true,
		"fuse.gvfsd-fuse": true,
	}

	seen := map[string]bool{}
	var out []diskUsage

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		dev, mount, fstype := fields[0], fields[1], fields[2]
		if skipFS[fstype] || !strings.HasPrefix(dev, "/dev/") {
			continue
		}
		if seen[mount] {
			continue
		}
		seen[mount] = true

		var st syscall.Statfs_t
		if err := syscall.Statfs(mount, &st); err != nil {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		if total == 0 {
			continue
		}
		avail := st.Bavail * uint64(st.Bsize)
		free := st.Bfree * uint64(st.Bsize)
		used := total - free
		usedPct := (float64(used) / float64(total)) * 100

		out = append(out, diskUsage{
			device:     dev,
			mountPoint: mount,
			totalBytes: total,
			usedBytes:  used,
			freeBytes:  avail,
			usedPct:    usedPct,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].mountPoint < out[j].mountPoint
	})
	return out
}

func readNetStats() (map[string]netStat, error) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return nil, err
	}
	defer f.Close()

	stats := make(map[string]netStat)
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		if lineNo <= 2 {
			continue
		}
		parts := strings.SplitN(scanner.Text(), ":", 2)
		if len(parts) != 2 {
			continue
		}
		iface := strings.TrimSpace(parts[0])
		if iface == "lo" || iface == "" {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 10 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		stats[iface] = netStat{rxBytes: rx, txBytes: tx}
	}
	return stats, scanner.Err()
}

func calcNetRates(prev, cur map[string]netStat, elapsed time.Duration) []netRate {
	secs := elapsed.Seconds()
	if secs <= 0 {
		secs = 1
	}
	var out []netRate
	for iface, c := range cur {
		if c.rxBytes == 0 && c.txBytes == 0 {
			continue
		}
		p, ok := prev[iface]
		var rxRate, txRate float64
		if ok {
			if c.rxBytes >= p.rxBytes {
				rxRate = float64(c.rxBytes-p.rxBytes) / secs
			}
			if c.txBytes >= p.txBytes {
				txRate = float64(c.txBytes-p.txBytes) / secs
			}
		}
		out = append(out, netRate{
			iface:  iface,
			rxRate: rxRate,
			txRate: txRate,
			rxTot:  c.rxBytes,
			txTot:  c.txBytes,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].iface < out[j].iface
	})
	return out
}

func renderSnapshot(s snapshot, opts options) string {
	color := !opts.noColor
	c := func(code, text string) string {
		if !color {
			return text
		}
		return code + text + "\x1b[0m"
	}

	const (
		bold   = "\x1b[1m"
		dim    = "\x1b[2m"
		cyan   = "\x1b[36m"
		green  = "\x1b[32m"
		yellow = "\x1b[33m"
		red    = "\x1b[31m"
	)

	var b strings.Builder

	// Header
	title := fmt.Sprintf("SYSMON  %s  |  %s  |  up %s  |  load %s",
		s.hostname, s.timestamp.Format("15:04:05"), formatDuration(s.uptime), s.loadAvg)
	b.WriteString(c(bold+cyan, title))
	b.WriteString("\n")
	if !opts.once {
		b.WriteString(c(dim, fmt.Sprintf("Refresh: %s  |  Press Ctrl+C to quit", opts.interval)))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// CPU
	b.WriteString(c(bold, "CPU"))
	b.WriteString("\n")
	cpuColor := green
	if s.cpuPct >= 80 {
		cpuColor = red
	} else if s.cpuPct >= 50 {
		cpuColor = yellow
	}
	fmt.Fprintf(&b, "  Usage  %s %s  (%d cores, %.0f MHz)\n\n",
		renderBar(s.cpuPct, 24, color, cpuColor),
		c(cpuColor, fmt.Sprintf("%5.1f%%", s.cpuPct)),
		s.cpuCores, s.cpuMHz)

	// Memory
	b.WriteString(c(bold, "MEMORY"))
	b.WriteString("\n")
	memPct := percent(s.mem.usedBytes, s.mem.totalBytes)
	memColor := green
	if memPct >= 85 {
		memColor = red
	} else if memPct >= 65 {
		memColor = yellow
	}
	fmt.Fprintf(&b, "  RAM    %s %s  %s / %s  (avail %s)\n",
		renderBar(memPct, 24, color, memColor),
		c(memColor, fmt.Sprintf("%5.1f%%", memPct)),
		formatBytes(s.mem.usedBytes), formatBytes(s.mem.totalBytes), formatBytes(s.mem.availableBytes))
	if s.mem.swapTotalBytes > 0 {
		swapPct := percent(s.mem.swapUsedBytes, s.mem.swapTotalBytes)
		fmt.Fprintf(&b, "  Swap   %s %5.1f%%  %s / %s\n",
			renderBar(swapPct, 24, color, cyan),
			swapPct, formatBytes(s.mem.swapUsedBytes), formatBytes(s.mem.swapTotalBytes))
	}
	b.WriteString("\n")

	// Sensors
	b.WriteString(c(bold, "TEMPS, FANS & POWER"))
	b.WriteString("\n")
	if len(s.sensors) == 0 {
		b.WriteString("  (no hwmon sensors detected)\n")
	} else {
		for _, r := range s.sensors {
			valStr := ""
			col := ""
			switch r.kind {
			case "temp":
				valStr = fmt.Sprintf("%5.1f %s", r.value, r.unit)
				col = green
				if r.value >= 80 {
					col = red
				} else if r.value >= 60 {
					col = yellow
				}
			case "fan":
				valStr = fmt.Sprintf("%5.0f %s", r.value, r.unit)
				col = cyan
			case "power":
				valStr = fmt.Sprintf("%5.1f %s", r.value, r.unit)
				col = cyan
			default:
				valStr = fmt.Sprintf("%.1f %s", r.value, r.unit)
			}
			fmt.Fprintf(&b, "  %-10s %-14s : %s\n", r.device, r.label, c(col, valStr))
		}
	}
	b.WriteString("\n")

	// Disk
	b.WriteString(c(bold, "SSD / DISK"))
	b.WriteString("\n")
	if len(s.disks) == 0 {
		b.WriteString("  (no disks detected)\n")
	} else {
		for _, d := range s.disks {
			dCol := green
			if d.usedPct >= 90 {
				dCol = red
			} else if d.usedPct >= 75 {
				dCol = yellow
			}
			mount := d.mountPoint
			if len(mount) > 16 {
				mount = "…" + mount[len(mount)-15:]
			}
			fmt.Fprintf(&b, "  %-16s %s %s  %s / %s\n",
				mount,
				renderBar(d.usedPct, 18, color, dCol),
				c(dCol, fmt.Sprintf("%5.1f%%", d.usedPct)),
				formatBytes(d.usedBytes), formatBytes(d.totalBytes))
		}
	}
	b.WriteString("\n")

	// Network
	if len(s.nets) > 0 {
		b.WriteString(c(bold, "NETWORK"))
		b.WriteString("\n")
		for _, n := range s.nets {
			fmt.Fprintf(&b, "  %-16s  ↓ %10s/s  ↑ %10s/s  (total ↓ %s  ↑ %s)\n",
				n.iface,
				formatBytes(uint64(n.rxRate)),
				formatBytes(uint64(n.txRate)),
				formatBytes(n.rxTot),
				formatBytes(n.txTot))
		}
		b.WriteString("\n")
	}

	return b.String()
}

func renderBar(pct float64, width int, color bool, ansiColor string) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int((pct / 100.0) * float64(width))
	if filled > width {
		filled = width
	}
	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	if !color {
		return "[" + bar + "]"
	}
	return "[" + ansiColor + bar + "\x1b[0m]"
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return (float64(used) / float64(total)) * 100
}

func formatBytes(b uint64) string {
	const unit = 1024.0
	f := float64(b)
	switch {
	case f >= unit*unit*unit*unit:
		return fmt.Sprintf("%.1f TiB", f/(unit*unit*unit*unit))
	case f >= unit*unit*unit:
		return fmt.Sprintf("%.1f GiB", f/(unit*unit*unit))
	case f >= unit*unit:
		return fmt.Sprintf("%.1f MiB", f/(unit*unit))
	case f >= unit:
		return fmt.Sprintf("%.1f KiB", f/unit)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatDuration(d time.Duration) string {
	total := int64(d.Seconds())
	days := total / 86400
	hours := (total % 86400) / 3600
	mins := (total % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func runCompletion(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "bash" {
		fmt.Fprintln(stderr, "error: usage: sysmon completion bash")
		return 1
	}
	fmt.Fprintln(stdout, `_sysmon_completion() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local opts="-i -interval -1 -once -no-color -h --help completion"
  if [[ "${COMP_CWORD}" -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
    return 0
  fi
  if [[ "${COMP_WORDS[1]}" == "completion" && "${COMP_CWORD}" -eq 2 ]]; then
    COMPREPLY=( $(compgen -W "bash" -- "${cur}") )
    return 0
  fi
}
complete -F _sysmon_completion sysmon`)
	return 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `Usage: sysmon [flags]
       sysmon completion bash

Monitor CPU, GPU, and SSD temperatures, memory, disk, and network in real time.

Flags:
  -i, -interval <duration>  Refresh interval (default: 1s)
  -1, -once                 Print a single snapshot and exit
  -no-color                 Disable ANSI colors
  -h, --help                Show this help message

Examples:
  sysmon                    Monitor in real time every 1 second
  sysmon -i 2s              Monitor in real time every 2 seconds
  sysmon -1                 Print a single snapshot
  sysmon -1 -no-color       Snapshot without colors (for logs/pipes)`)
}
