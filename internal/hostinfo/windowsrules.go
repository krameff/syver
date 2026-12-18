package hostinfo

// windowsSources are the Windows reads, one func each, so the rules that
// combine them run on every OS. Each identifier read returns the validated
// value, or "" with the reason for the DEBUG line and failed set when the read
// itself failed rather than finding nothing usable.
type windowsSources struct {
	container   func() bool
	machineGUID func() (guid, reason string, failed bool)
	smbiosUUID  func() (uuid, reason string, failed bool)
	macs        func(portable) []string
}

// collectWindows gathers Windows signals: MachineGuid, then the SMBIOS system
// UUID when there is no MachineGuid and no container, and the hardware NICs.
func collectWindows(src windowsSources, p portable) Signals {
	var s Signals
	s.Container = src.container()

	if guid, reason, failed := src.machineGUID(); guid != "" {
		s.MachineID, s.MachineIDSource = guid, SourceMachineGUID
	} else {
		s.notUsed(SourceMachineGUID, reason, failed)
	}

	if s.MachineID == "" {
		if s.Container {
			s.skip(SourceDMIUUID, "in a container")
		} else if u, reason, failed := src.smbiosUUID(); u != "" {
			s.DMIUUID = u
		} else {
			s.notUsed(SourceDMIUUID, reason, failed)
		}
	}

	s.MACs = src.macs(p)
	if len(s.MACs) == 0 {
		s.skip("mac", "no counted network interface")
	}
	s.hostnameSignal(p)
	return s
}
