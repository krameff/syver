package system

import "strings"

// darwinLongName is a macOS process's name, from its kernel name comm and two
// ways of reading a longer one: argv0, the base name of argv[0] (readable as
// root, or for one's own processes), and exe, the base name of the
// executable's path (readable for every process).
//
// A comm shorter than 15 characters cannot have been cut short and is the
// name. Otherwise the first candidate that can be read and is not empty is
// used, but only when it starts with comm: the rule gopsutil applies on Linux,
// where the kernel name is likewise cut short. A candidate that does not start
// with comm (a program started under another argv[0]), or no readable
// candidate, leaves comm.
//
// Untagged and pure, so its tests run on every platform.
func darwinLongName(comm string, argv0, exe func() (string, error)) string {
	if len(comm) < 15 {
		return comm
	}
	for _, read := range []func() (string, error){argv0, exe} {
		candidate, err := read()
		if err != nil || candidate == "" {
			continue
		}
		if strings.HasPrefix(candidate, comm) {
			return candidate
		}
		return comm
	}
	return comm
}
