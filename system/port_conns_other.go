//go:build !windows

package system

import "github.com/shirou/gopsutil/v4/net"

// defaultConnections omits uids, which Syver never reads; on Linux Connections
// would read them for every connection.
var defaultConnections = net.ConnectionsWithoutUids

// osTablesLikeWindows is false: Linux lists a dual-stack [::] socket in its
// IPv6 table only, so GetPorts asks sock_diag and adds it (addDualStack).
const osTablesLikeWindows = false
