package sysmon

import (
	"cmp"
	"fmt"

	"ofam.dev/o-hostkit/sysstats"
)

// Meters turns a sysstats snapshot into the three CPU, Memory, and Disk meters using the default
// application label ("Mabuchii").
func Meters(s sysstats.Snapshot, warn, high int) []Meter {
	return MetersFor(s, "Mabuchii", warn, high)
}

// MetersFor turns a sysstats snapshot into the three CPU, Memory, and Disk meters with a custom
// application label for the CPU note.
func MetersFor(s sysstats.Snapshot, appName string, warn, high int) []Meter {
	appName = cmp.Or(appName, "Mabuchii")
	level := func(percent float64) string {
		switch {
		case percent >= float64(high):
			return "error"
		case percent >= float64(warn):
			return "warn"
		}
		return ""
	}
	return []Meter{
		{
			Part: PartCPU, Name: "CPU", Percent: s.SysCPUPct, Known: s.HasCPU, Level: level(s.SysCPUPct),
			Note: fmt.Sprintf("%d cores, %s %s", s.CPUCores, appName, FormatPercent(s.AppCPUPct)),
		},
		{
			Part: PartMemory, Name: "Memory", Percent: s.SysRAMPct, Known: s.HasRAM, Level: level(s.SysRAMPct),
			Note: fmt.Sprintf("%s of %s", FormatSize(s.SysRAMBytes), FormatSize(s.RAMTotalBytes)),
		},
		{
			Part: PartDisk, Name: "Disk", Percent: s.DiskUsedPct, Known: s.HasDisk, Level: level(s.DiskUsedPct),
			Note: fmt.Sprintf("%s free of %s", FormatSize(s.DiskFreeBytes), FormatSize(s.DiskTotalBytes)),
		},
	}
}
