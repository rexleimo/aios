package application

import d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"

// Configuration contains policy and availability facts, never credential values.
type Configuration struct {
	Vendor, ConfigPath, Model, OnJudgmentError    string
	Enabled, CredentialPresent, Available, Exists bool
	MaxCallsPerSession, MaxInputChars, TimeoutMS  float64
	Warnings                                      []string
}

func (a *Application) Configuration() (Configuration, error) {
	loaded := d.ReadConfig(a.options.Configuration)
	availability, err := d.Availability(a.options.Vendor, loaded.Config, a.options.Configuration)
	if err != nil {
		return Configuration{}, err
	}
	vendor := availability.Get("vendorConfig")
	return Configuration{Vendor: availability.Get("vendor").Text, ConfigPath: loaded.Path, Model: vendor.Get("model").Text, OnJudgmentError: vendor.Get("onJudgmentError").Text, Enabled: availability.Get("enabled").Bool, CredentialPresent: availability.Get("credentialPresent").Bool, Available: availability.Get("available").Bool, Exists: loaded.Exists, MaxCallsPerSession: vendor.Get("maxCallsPerSession").Num, MaxInputChars: vendor.Get("maxInputChars").Num, TimeoutMS: vendor.Get("timeoutMs").Num, Warnings: append([]string{}, loaded.Warnings...)}, nil
}
