package server

import (
	"fmt"
	"maps"
	"unicode/utf8"

	"main/src/packet"
)

// reportDetailsPacket returns the packet that adds the configured details
// to the crash reports of clients that crash while connected, or nil when
// there are none. It fails for details clients wouldn't accept.
func reportDetailsPacket(details map[string]string) (*packet.CustomReportDetails, error) {
	if len(details) == 0 {
		return nil, nil
	}

	if len(details) > packet.MaxReportDetails {
		return nil, fmt.Errorf("server: report_details may have at most %d details", packet.MaxReportDetails)
	}

	for name, value := range details {
		if utf8.RuneCountInString(name) > packet.MaxReportDetailKey {
			return nil, fmt.Errorf("server: the report detail name %q is longer than %d characters", name, packet.MaxReportDetailKey)
		}

		if utf8.RuneCountInString(value) > packet.MaxReportDetailValue {
			return nil, fmt.Errorf("server: the report detail %q is longer than %d characters", name, packet.MaxReportDetailValue)
		}
	}

	return &packet.CustomReportDetails{Details: maps.Clone(details)}, nil
}
