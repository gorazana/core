package contracts

// DeviceCapabilitiesBinding is an optional target-owned capability. A regular
// web application need not bind it; pages must hide actions when it is absent.
// Availability describes target support and does not replace authorization.
const DeviceCapabilitiesBinding = "target.device"

type DeviceFeatures struct {
	OpenExternal bool `json:"open_external"`
	FileDialog   bool `json:"file_dialog"`
	Notification bool `json:"notification"`
	Tray         bool `json:"tray"`
	Menu         bool `json:"menu"`
}

type DeviceCapabilities interface {
	Capabilities() DeviceFeatures
}
