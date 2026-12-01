package judgment

import (
	"fmt"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
)

func Availability(vendor string, config Value, o Options) (Value, error) {
	if vendor == "" {
		vendor = "typesafe"
	}
	entry, e := ResolveVendor(vendor)
	if e != nil {
		return Value{}, e
	}
	loaded := Loaded{Path: o.ResolvePath(), Exists: true, Config: config, Warnings: []string{}}
	if !config.Truthy() {
		loaded = ReadConfig(o)
	}
	vc := VendorConfig(loaded.Config, vendor)
	enabled, credential := vc.Get("enabled").Bool, HasCredential(o)
	reason := ""
	if !enabled {
		reason = "judgment-disabled"
	} else if !credential {
		reason = "credential-missing"
	}
	return c.O("available", enabled && credential, "enabled", enabled, "credentialPresent", credential, "reason", reason, "vendor", vendor, "vendorConfig", vc, "vendorEntry", entry, "configPath", loaded.Path, "configExists", loaded.Exists, "warnings", loaded.Warnings), nil
}
func DescribeAvailability(a Value) string {
	vendor, file := a.Get("vendor").JSString(), a.Get("configPath").JSString()
	if !a.Get("enabled").Truthy() {
		return fmt.Sprintf("judgment disabled for \"%s\" (config: %s)", vendor, file)
	}
	if !a.Get("credentialPresent").Truthy() {
		return fmt.Sprintf("judgment enabled for \"%s\" but %s is not set in this process", vendor, a.Get("vendorEntry").Get("credentialEnvVar").JSString())
	}
	return fmt.Sprintf("judgment enabled for \"%s\" (model %s, config: %s)", vendor, a.Get("vendorConfig").Get("model").JSString(), file)
}
