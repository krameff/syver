package util

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"
)

// ConfigOption manipulates Config
type ConfigOption func(c *Config) error

// Config is the runtime configuration for syver. The CLI converts its
// cli.Command into a Config, which the add, validate, serve and render paths
// then read.
//
// NewConfig creates one with defaults modeled on the CLI's, adjusted by
// ConfigOption functions.
type Config struct {
	AllowInsecure bool
	AnnounceToCLI bool
	Cache         time.Duration
	Debug         bool
	Endpoint      string
	FormatOptions []string
	IgnoreList    []string
	ListenAddress string
	// ServeCertFile and ServeKeyFile are serve's own HTTPS certificate and key.
	// They are unrelated to CertFile/KeyFile, which are the http resource's
	// client certificate.
	ServeCertFile         string
	ServeKeyFile          string
	LocalAddress          string
	LogLevel              string
	MaxConcurrent         int
	Method                string
	NoColor               *bool
	NoFollowRedirects     bool
	OutputFormat          string
	OutputWriter          io.Writer
	PackageManager        string
	Password              string
	RequestBody           string
	Proxy                 string
	RequestHeader         []string
	RequestQueryParams    map[string][]string
	RetryTimeout          time.Duration
	RunLevel              string
	Server                string
	Sleep                 time.Duration
	Spec                  string
	Timeout               time.Duration
	Username              string
	CAFile                string
	CertFile              string
	KeyFile               string
	VarsFiles             []string
	VarsInline            string
	DiscoverSpec          string
	NoDiscover            bool // render --no-discover: declared registers are false, no check runs
	DisabledResourceTypes []string
	// PkgBaselineVersions, PkgBaselineIgnore and PkgBaselineAllow carry
	// `syver add pkg-baseline`'s --versions, --ignore and --allow.
	PkgBaselineVersions string
	PkgBaselineIgnore   []string
	PkgBaselineAllow    []string
	// ErrWriter is where validate writes errors and retry progress that must
	// not mix with a machine-readable result on OutputWriter. nil means
	// os.Stderr.
	ErrWriter io.Writer
	// HostID is --host-id / SYVER_HOST_ID: when set, the host block's id,
	// written verbatim with id-source "override".
	HostID string
	// Labels are --label / SYVER_LABELS, each "key=value".
	Labels []string
	// AppVersion is the version `syver --version` prints, written to the run
	// block. Empty falls back to Version, then "(devel)".
	AppVersion string
}

// TimeOutMilliSeconds is the timeout as milliseconds
func (c *Config) TimeOutMilliSeconds() int {
	return int(c.Timeout / time.Millisecond)
}

// NewConfig creates a default configuration modeled on the defaults the CLI sets, modified using opts
func NewConfig(opts ...ConfigOption) (rc *Config, err error) {
	rc = &Config{
		AllowInsecure:         false,
		AnnounceToCLI:         false,
		Cache:                 5 * time.Second,
		Debug:                 false,
		Endpoint:              "/healthz",
		FormatOptions:         []string{},
		IgnoreList:            []string{},
		DisabledResourceTypes: []string{},
		ListenAddress:         ":8080",
		LocalAddress:          "",
		LogLevel:              "ERROR",
		MaxConcurrent:         50,
		NoColor:               nil,
		NoFollowRedirects:     false,
		OutputFormat:          "structured", // most appropriate for package usage
		PackageManager:        "",
		Password:              "",
		Proxy:                 "",
		RequestHeader:         nil,
		RetryTimeout:          0,
		Server:                "",
		Sleep:                 time.Second,
		Spec:                  "",
		Timeout:               0,
		Username:              "",
		VarsFiles:             []string{},
		VarsInline:            "",
	}

	// Unlike the CLI, NewConfig defaults to no color.
	WithNoColor()(rc)

	for _, opt := range opts {
		err = opt(rc)
		if err != nil {
			return nil, err
		}
	}

	return rc, nil
}

// WithSpecFile sets the path to the file holding spec contents
func WithSpecFile(f string) ConfigOption {
	return func(c *Config) error {
		c.Spec = f
		return nil
	}
}

// WithOutputFormat is the formatter to use for output
func WithOutputFormat(f string) ConfigOption {
	return func(c *Config) error {
		c.OutputFormat = f

		return nil
	}
}

// WithFormatOptions sets options used by the output format plugins, valid options are output.WithFormatOptions
func WithFormatOptions(opts ...string) ConfigOption {
	return func(c *Config) error {
		c.FormatOptions = append(c.FormatOptions, opts...)
		return nil
	}
}

// WithResultWriter sets the writer to write output format to when validating
func WithResultWriter(w io.Writer) ConfigOption {
	return func(c *Config) error {
		c.OutputWriter = w
		return nil
	}
}

// WithCache sets how long results may be cached for
func WithCache(d time.Duration) ConfigOption {
	return func(c *Config) error {
		c.Cache = d
		return nil
	}
}

// WithMaxConcurrency is the maximum concurrent test that can be run. It must be
// at least 1: with no worker a run checks nothing and reports success.
func WithMaxConcurrency(mc int) ConfigOption {
	return func(c *Config) error {
		if mc < 1 {
			return fmt.Errorf("max concurrency must be at least 1, got %d", mc)
		}
		c.MaxConcurrent = mc
		return nil
	}
}

// WithNoColor disables colored output
func WithNoColor() ConfigOption {
	return func(c *Config) error {
		c.NoColor = func(b bool) *bool { return &b }(true)
		return nil
	}
}

// WithColor enables colored output
func WithColor() ConfigOption {
	return func(c *Config) error {
		c.NoColor = func(b bool) *bool { return &b }(false)
		return nil
	}
}

// WithVarsFiles are json or yaml files containing variables to pass to the validator
func WithVarsFiles(files []string) ConfigOption {
	return func(c *Config) error {
		c.VarsFiles = files
		return nil
	}
}

// WithVarsFile is a json or yaml file containing variables to pass to the validator
func WithVarsFile(file string) ConfigOption {
	return WithVarsFiles([]string{file})
}

// WithVarsData uses v as variables to pass to the Validator
func WithVarsData(v any) ConfigOption {
	return func(c *Config) error {
		jv, err := json.Marshal(v)
		if err != nil {
			return err
		}

		c.VarsInline = string(jv)

		return nil
	}
}

// WithVarsBytes is a yaml or json byte stream to use as variables passed to the Validator
func WithVarsBytes(v []byte) ConfigOption {
	return WithVarsString(string(v))
}

// WithVarsString is a yaml or json string to use as variables passed to the Validator
func WithVarsString(v string) ConfigOption {
	return func(c *Config) error {
		c.VarsInline = v
		return nil
	}
}

// WithDiscoverFile sets a gossfile whose discovery: section runs before the main -g spec
func WithDiscoverFile(f string) ConfigOption {
	return func(c *Config) error {
		c.DiscoverSpec = f
		return nil
	}
}

// WithDisabledResourceTypes ensures that any resource matching types listed will be skipped when validating
func WithDisabledResourceTypes(t ...string) ConfigOption {
	return func(c *Config) error {
		c.DisabledResourceTypes = append(c.DisabledResourceTypes, t...)
		return nil
	}
}

// OutputConfig is what a formatter is given besides the results.
type OutputConfig struct {
	FormatOptions []string
	// Host and Run are written by the json, structured and junit formats when
	// set. nil writes no host or run block, which is what every caller that
	// does not set them gets.
	Host *HostInfo
	Run  *RunInfo
}

// HostInfo is the host block: which host a run's output came from. It is
// identity the host reports about itself, not authentication. The JSON key
// order is the field order.
type HostInfo struct {
	// ID is the override verbatim, else a derivation of the OS machine
	// identifier (never the identifier itself), else the host name. Empty
	// only when IDSource is "none".
	ID string `json:"id"`
	// IDSource names where ID came from: override, machine-id,
	// machine-guid, platform-uuid, dmi-uuid, hostname or none.
	IDSource string `json:"id-source"`
	// Fingerprint is 64 lowercase hex characters: sha256 over the OS machine
	// identifier, the counted network interfaces' MAC addresses and the host
	// name. The override never enters it.
	Fingerprint string `json:"fingerprint"`
	// FingerprintSignals lists which of machine-id, mac and hostname
	// contributed to Fingerprint, in that order.
	FingerprintSignals []string `json:"fingerprint-signals"`
	// Hostname is the system host name if it is a valid host name, else "".
	Hostname  string `json:"hostname"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	Container bool   `json:"container"`
	// Labels are the operator's labels; never nil in output.
	Labels map[string]string `json:"labels"`
}

// RunInfo is what the caller knows about a run before its results exist. The
// formatters add the start and end times from the results.
type RunInfo struct {
	SyverVersion string
	// Spec is the absolute path of the spec, or "-" for stdin.
	Spec string
}

type format string

const (
	JSON format = "json"
	YAML format = "yaml"
)

func ValidateSections(unmarshal func(any) error, i any, whitelist map[string]bool) error {
	// Get generic input
	var toValidate map[string]map[string]any
	if err := unmarshal(&toValidate); err != nil {
		return err
	}

	// Run input through whitelist
	typ := reflect.TypeOf(i)
	typs := strings.Split(typ.String(), ".")[1]
	for id, v := range toValidate {
		for k := range v {
			if !whitelist[k] {
				return fmt.Errorf("invalid Attribute for %s:%s: %s", typs, id, k)
			}
		}
	}

	return nil
}

func WhitelistAttrs(i any, format format) (map[string]bool, error) {
	validAttrs := make(map[string]bool)
	t := reflect.TypeOf(i)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return validAttrs, nil
	}

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Anonymous {
			nested, err := WhitelistAttrs(reflect.New(field.Type).Elem().Interface(), format)
			if err != nil {
				return nil, err
			}
			for k, v := range nested {
				validAttrs[k] = v
			}
			continue
		}

		tag := field.Tag.Get(string(format))
		if tag == "" || tag == "-" {
			continue
		}
		validAttrs[strings.Split(tag, ",")[0]] = true
	}

	return validAttrs, nil
}

func IsValueInList(value string, list []string) bool {
	for _, v := range list {
		if strings.EqualFold(v, value) {
			return true
		}
	}
	return false
}
