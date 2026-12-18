// Package hostinfo discovers the host facts Syver writes in the host block of
// its json, structured and junit output: an id, a fingerprint, the host name,
// the OS and architecture, and whether it runs in a container.
//
// Discovery makes no network calls and never fails: a source that cannot be
// read is skipped. Every rule here (the id order, the fingerprint text, the
// host name rule, which MAC addresses count, the placeholder identifiers) is
// in an untagged file, so it is tested on every OS; only the thin collectors
// that read the OS are build-tagged.
package hostinfo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/krameff/syver/util"
)

// AppID is Syver's application id for the app-specific derivation of an OS
// machine identifier: HMAC-SHA256 keyed with the identifier's 16 bytes over
// these 16 bytes, as systemd's sd_id128_get_machine_app_specific does. It is
// published so anyone can reproduce an id from the identifier, and it never
// changes: changing it would change every host's id.
const AppID = "46a4608f00424c5b970a10d856676a20"

// The id-source values. They are a public contract: a consumer stores them.
const (
	SourceOverride     = "override"
	SourceMachineID    = "machine-id"
	SourceMachineGUID  = "machine-guid"
	SourcePlatformUUID = "platform-uuid"
	SourceDMIUUID      = "dmi-uuid"
	SourceHostname     = "hostname"
	SourceNone         = "none"
)

// fingerprintVersion is the first line of the fingerprint text. A later
// release that changes the recipe changes this line, so an old and a new
// fingerprint can never be equal by accident.
const fingerprintVersion = "syver-fingerprint-v1"

// Signals is everything a host reports, gathered once. Collectors fill it;
// resolve and fingerprint are pure functions of it, tested on every OS.
type Signals struct {
	// MachineID is the OS machine identifier, validated and lowercased: the
	// Linux machine-id, the Windows MachineGuid or the macOS platform UUID.
	// "" when absent.
	MachineID string
	// MachineIDSource is the id-source MachineID gives: machine-id,
	// machine-guid or platform-uuid.
	MachineIDSource string
	// DMIUUID is the SMBIOS system UUID, validated and lowercased, for the id
	// chain only. "" when unreadable, not needed, or in a container.
	DMIUUID string
	// MACs are the counted interfaces' addresses, already filtered by the
	// hardware rule and countsMAC.
	MACs []string
	// Hostname is the validated host name; "" when invalid or unavailable.
	Hostname  string
	Container bool

	// notes says, for each source tried and not used, why; Discover logs
	// them at DEBUG. failures is the subset whose read failed, rather than
	// finding nothing usable, for the fallback WARN. invalidHostname is the
	// rejected system host name, for its WARN.
	notes           []note
	failures        []note
	invalidHostname string
}

// note is one source that was tried and not used.
type note struct {
	source, reason string
}

// skip records a source that is absent or holds no usable value: no file, no
// registry value, an empty or placeholder value, a container. That is a
// steady state of the host (a container has no machine-id on every run), so
// it is logged at DEBUG only.
func (s *Signals) skip(source, reason string) {
	s.notes = append(s.notes, note{source, reason})
}

// fail records a source whose read failed: an I/O or registry error, a
// subprocess that timed out or exited non-zero. It is logged at DEBUG like
// any source not used and, when the id or the fingerprint had to do without
// it, once at WARN: the same host can read it on the next run and get a
// different id.
func (s *Signals) fail(source, reason string) {
	s.skip(source, reason)
	s.failures = append(s.failures, note{source, reason})
}

// notUsed records a source not used, as a failure when failed is set.
func (s *Signals) notUsed(source, reason string, failed bool) {
	if failed {
		s.fail(source, reason)
		return
	}
	s.skip(source, reason)
}

// collector gathers Signals for one OS. Each build-tagged file has one
// implementation and nothing else.
type collector interface {
	collect(ctx context.Context) Signals
}

// portable is what every collector may use; tests replace each func.
type portable struct {
	getenv     func(string) string
	hostname   func() (string, error)
	interfaces func() ([]net.Interface, error)
}

func defaultPortable() portable {
	return portable{
		getenv:     os.Getenv,
		hostname:   Hostname,
		interfaces: net.Interfaces,
	}
}

// hostnameSignal reads the host name through p and records it on s, or why it
// was not used.
func (s *Signals) hostnameSignal(p portable) {
	name, err := p.hostname()
	if err == nil {
		s.Hostname = name
		return
	}
	var invalid *InvalidHostnameError
	if errors.As(err, &invalid) {
		s.invalidHostname = invalid.Name
		s.skip(SourceHostname, "not a valid host name")
		return
	}
	s.skip(SourceHostname, "unavailable")
}

// Discover gathers Signals with the collector for runtime.GOOS and resolves
// them. It never returns an error: a failing source is skipped, and each
// source tried and not used is logged once at DEBUG, without its value.
func Discover(ctx context.Context, override string, labels map[string]string) util.HostInfo {
	return discover(ctx, newCollector(), override, labels, runtime.GOOS, runtime.GOARCH)
}

func discover(ctx context.Context, c collector, override string, labels map[string]string, goos, goarch string) util.HostInfo {
	s := safeCollect(ctx, c)
	h := resolve(s, override, labels, goos, goarch)
	report(s, h)
	return h
}

// safeCollect runs a collector, and if it panics (a parser bug on firmware
// input nobody foresaw) keeps going with no signals: discovery must never be
// what stops a run.
func safeCollect(ctx context.Context, c collector) (s Signals) {
	defer func() {
		if r := recover(); r != nil {
			s = Signals{}
			s.skip("collector", "internal error")
		}
	}()
	return c.collect(ctx)
}

// invalidHostnameWarned makes the invalid host name WARN once per process.
var invalidHostnameWarned sync.Once

// report logs the diagnostics: one WARN for an invalid system host name, once
// per process; one WARN when reading an OS identifier failed and the id or the
// fingerprint did without it, once per discovery (validate and serve each
// discover once per run); and one DEBUG line per source not used plus a
// summary. No line carries an identifier's value.
func report(s Signals, h util.HostInfo) {
	if s.invalidHostname != "" {
		invalidHostnameWarned.Do(func() {
			log.Printf("[WARN] the system host name %q is not a valid host name; not used", s.invalidHostname)
		})
	}
	if w := fallbackWarning(s, h); w != "" {
		log.Print(w)
	}
	for _, n := range s.notes {
		log.Print(debugLine(n))
	}
	log.Printf("[DEBUG] host identity: id-source %s, fingerprint signals [%s], container %t",
		h.IDSource, strings.Join(h.FingerprintSignals, " "), h.Container)
}

// machineIDSources are the sources of the id chain's OS machine identifier
// step, the one the fingerprint's machine-id signal comes from.
var machineIDSources = []string{SourceMachineID, "dbus-machine-id", SourceMachineGUID, SourcePlatformUUID}

// fallbackWarning is the WARN for OS identifiers whose read failed, or "" when
// nothing had to do without them: another source gave the same identifier
// (the dbus copy of the machine-id), or the override set the id and the failed
// source never enters the fingerprint (the DMI UUID). It names each failed
// source with its reason, then what changed: the id-source the id fell back
// to, unless the override set it, and the machine-id signal missing from the
// fingerprint, when the OS machine identifier was the one lost.
func fallbackWarning(s Signals, h util.HostInfo) string {
	var failed []string
	machineLost, dmiLost := false, false
	for _, f := range s.failures {
		switch {
		case slices.Contains(machineIDSources, f.source) && s.MachineID == "":
			machineLost = true
		case f.source == SourceDMIUUID && s.MachineID == "" && s.DMIUUID == "":
			dmiLost = true
		default:
			continue
		}
		failed = append(failed, f.source+" could not be read: "+f.reason)
	}
	var effects []string
	if (machineLost || dmiLost) && h.IDSource != SourceOverride {
		effects = append(effects, "id-source falls back to "+h.IDSource)
	}
	if machineLost {
		effects = append(effects, "fingerprint-signals has no machine-id")
	}
	if len(effects) == 0 {
		return ""
	}
	return "[WARN] host identity: " + strings.Join(failed, "; ") + "; " + strings.Join(effects, ", and ")
}

// debugLine is the DEBUG diagnostic for one source not used.
func debugLine(n note) string {
	return fmt.Sprintf("[DEBUG] host identity: %s not used: %s", n.source, n.reason)
}

// resolve turns Signals into the host block. The id chain is: override, the OS
// machine identifier, the DMI UUID (never in a container), the host name,
// none. OS identifiers are written only as their app-specific derivation.
func resolve(s Signals, override string, labels map[string]string, goos, goarch string) util.HostInfo {
	// Collectors only pass a validated name; checked again here because the
	// name reaches the id and the line-based fingerprint text.
	if !validHostname(s.Hostname) {
		s.Hostname = ""
	}
	fp, sigs := fingerprint(s)
	h := util.HostInfo{
		Fingerprint:        fp,
		FingerprintSignals: sigs,
		Hostname:           s.Hostname,
		OS:                 goos,
		Arch:               goarch,
		Container:          s.Container,
		Labels:             map[string]string{},
	}
	maps.Copy(h.Labels, labels)
	switch {
	case override != "":
		h.ID, h.IDSource = override, SourceOverride
	case s.MachineID != "":
		h.ID, h.IDSource = appSpecificID(s.MachineID), s.MachineIDSource
	case s.DMIUUID != "" && !s.Container:
		h.ID, h.IDSource = appSpecificID(s.DMIUUID), SourceDMIUUID
	case s.Hostname != "":
		h.ID, h.IDSource = s.Hostname, SourceHostname
	default:
		h.ID, h.IDSource = "", SourceNone
	}
	if h.ID == "" {
		h.IDSource = SourceNone
	}
	return h
}

// fingerprintText is the canonical text the fingerprint hashes: a version
// line, then the machine identifier, one line per counted MAC (sorted,
// deduplicated) and the host name, each lowercased, with "\n" after every
// line. A missing signal is an empty value, so the shape never changes. The
// DMI UUID and the override never enter it.
func fingerprintText(s Signals) string {
	var b strings.Builder
	b.WriteString(fingerprintVersion + "\n")
	b.WriteString("machine-id=" + strings.ToLower(s.MachineID) + "\n")
	macs := make([]string, 0, len(s.MACs))
	for _, m := range s.MACs {
		macs = append(macs, strings.ToLower(m))
	}
	slices.Sort(macs)
	macs = slices.Compact(macs)
	if len(macs) == 0 {
		b.WriteString("mac=\n")
	}
	for _, m := range macs {
		b.WriteString("mac=" + m + "\n")
	}
	b.WriteString("hostname=" + strings.ToLower(s.Hostname) + "\n")
	return b.String()
}

// fingerprint returns the fingerprint and the signals that contributed to it,
// in the fixed order machine-id, mac, hostname. It never reads DMIUUID.
func fingerprint(s Signals) (sum string, signals []string) {
	h := sha256.Sum256([]byte(fingerprintText(s)))
	signals = []string{}
	if s.MachineID != "" {
		signals = append(signals, "machine-id")
	}
	if len(s.MACs) > 0 {
		signals = append(signals, "mac")
	}
	if s.Hostname != "" {
		signals = append(signals, "hostname")
	}
	return hex.EncodeToString(h[:]), signals
}

// appSpecificID derives an id from an OS identifier as systemd's
// sd_id128_get_machine_app_specific does: HMAC-SHA256 keyed with the
// identifier's 16 bytes (its canonical lowercase text, dashes removed,
// hex-decoded in textual order) over AppID's 16 bytes; the first 16 bytes of
// the result, marked as a version 4, variant 1 UUID; written as 32 lowercase
// hex. For a Linux machine-id it equals
// `systemd-id128 machine-id --app-specific=<AppID>`. It returns "" for text
// that is not 16 bytes of hex, which the validity filters never let through.
func appSpecificID(sourceText string) string {
	key, err := hex.DecodeString(strings.ToLower(strings.ReplaceAll(sourceText, "-", "")))
	if err != nil || len(key) != 16 {
		return ""
	}
	app, _ := hex.DecodeString(AppID)
	m := hmac.New(sha256.New, key)
	m.Write(app)
	b := m.Sum(nil)[:16]
	b[6] = (b[6] & 0x0F) | 0x40
	b[8] = (b[8] & 0x3F) | 0x80
	return hex.EncodeToString(b)
}

// validMachineID returns a Linux machine-id, trimmed and lowercased, or "" if
// it is not exactly 32 hex digits or is all zero. That rejects an empty file
// (how an image asks for one to be generated) and systemd's "uninitialized"
// first-boot marker.
func validMachineID(text string) (string, string) {
	t := strings.ToLower(strings.TrimSpace(text))
	switch {
	case t == "":
		return "", "empty"
	case t == "uninitialized":
		return "", "placeholder value"
	case len(t) != 32 || !isHex(t):
		return "", "not 32 hexadecimal digits"
	case strings.Trim(t, "0") == "":
		return "", "placeholder value"
	}
	return t, ""
}

// placeholderUUIDs are firmware UUIDs that do not identify a machine: SMBIOS
// says all FF means not present and all 00 not settable, and the third is a
// common OEM template value. Extend this list as more turn up.
var placeholderUUIDs = []string{
	"00000000-0000-0000-0000-000000000000",
	"ffffffff-ffff-ffff-ffff-ffffffffffff",
	"03000200-0400-0500-0006-000700080009",
}

// validUUID returns a canonical 8-4-4-4-12 UUID, trimmed and lowercased, or ""
// with a reason if it is not one or is a placeholder. It is the filter for
// the Windows MachineGuid, the macOS platform UUID and the DMI UUID.
func validUUID(text string) (string, string) {
	t := strings.ToLower(strings.TrimSpace(text))
	if !isCanonicalUUID(t) {
		if t == "" {
			return "", "empty"
		}
		return "", "not a UUID"
	}
	if slices.Contains(placeholderUUIDs, t) {
		return "", "placeholder value"
	}
	return t, ""
}

// isCanonicalUUID reports whether s is 8-4-4-4-12 hex digits.
func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch i {
		case 8, 13, 18, 23:
			if s[i] != '-' {
				return false
			}
		default:
			if !isHexByte(s[i]) {
				return false
			}
		}
	}
	return true
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHexByte(s[i]) {
			return false
		}
	}
	return true
}

func isHexByte(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}

// countsMAC reports whether a hardware-backed interface's MAC enters the
// fingerprint: wired always; wireless, and every macOS interface, only with a
// globally administered address. A locally administered address (bit 0x02 of
// the first octet) is what randomised Wi-Fi addresses use, and also what
// QEMU, libvirt and many clouds give wired virtual NICs, which do identify a
// machine. The address must be 6 bytes and not all zero.
func countsMAC(goos string, wireless bool, mac net.HardwareAddr) bool {
	if len(mac) != 6 {
		return false
	}
	zero := true
	for _, b := range mac {
		if b != 0 {
			zero = false
		}
	}
	if zero {
		return false
	}
	global := mac[0]&0x02 == 0
	if goos == "darwin" || wireless {
		return global
	}
	return true
}

// darwinInterfaceRe is which interfaces are hardware-backed on macOS: en0,
// en1 and so on. bridge*, utun*, awdl*, llw*, anpi*, ap*, gif* and stf* are
// not.
var darwinInterfaceRe = regexp.MustCompile(`^en[0-9]+$`)

// t2BridgeMAC is the address every Mac with an Apple T2 chip gives the
// internal interface to that chip, which is an en* interface. Every such Mac
// has the same one, so it identifies nothing.
const t2BridgeMAC = "ac:de:48:00:11:22"

// darwinCountsInterface is the macOS rule: an en* interface with a globally
// administered address, other than the T2 chip's shared one.
func darwinCountsInterface(name string, mac net.HardwareAddr) bool {
	return darwinInterfaceRe.MatchString(name) && mac.String() != t2BridgeMAC && countsMAC("darwin", false, mac)
}

// validHostname is the host name rule: 1 to 253 bytes of A-Z a-z 0-9 . _ -,
// in dot-separated labels of 1 to 63 bytes, none starting or ending with "-".
// That is RFC 1123 plus "_", which Windows computer names may contain. The
// set holds no YAML indicator, space or newline, so a valid name cannot add
// keys to a spec it is rendered into, nor lines to the fingerprint text.
func validHostname(name string) bool {
	if len(name) < 1 || len(name) > 253 {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			if !hostnameByte(label[i]) {
				return false
			}
		}
	}
	return true
}

// hostnameByte reports whether c may appear in a host name label.
func hostnameByte(c byte) bool {
	return ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') || c == '_' || c == '-'
}

// InvalidHostnameError is Hostname's error for a system host name that fails
// the host name rule. The message is the one the hostname template function
// fails the render with.
type InvalidHostnameError struct {
	Name string
}

func (e *InvalidHostnameError) Error() string {
	return fmt.Sprintf("hostname: the system host name %q is not a valid host name (1 to 253 characters from A-Z a-z 0-9 . _ -)", e.Name)
}

// NewHostnameFunc returns a func that calls src once, ever, and then returns
// its name if it passes the host name rule, or an error: an
// *InvalidHostnameError for an invalid name, or src's own error wrapped. The
// name is returned as the OS gave it, case included.
func NewHostnameFunc(src func() (string, error)) func() (string, error) {
	once := sync.OnceValues(src)
	return func() (string, error) {
		name, err := once()
		if err != nil {
			return "", fmt.Errorf("hostname: cannot read the system host name: %w", err)
		}
		if !validHostname(name) {
			return "", &InvalidHostnameError{Name: name}
		}
		return name, nil
	}
}

// systemHostname is Hostname's memo of os.Hostname.
var systemHostname = NewHostnameFunc(os.Hostname)

// Hostname returns the validated system host name, read once per process:
// the value host.hostname carries and the hostname template function renders.
func Hostname() (string, error) {
	return systemHostname()
}
