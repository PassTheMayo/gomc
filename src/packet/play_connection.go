package packet

import "main/src/protocol"

// MaxBundleSize is how many packets clients accept in one bundle.
const MaxBundleSize = 4096

// BundleDelimiter starts and ends a bundle: the client applies the packets
// between two delimiters together, in the same tick.
type BundleDelimiter struct{}

func (p *BundleDelimiter) Encode(*protocol.Writer) {}
func (p *BundleDelimiter) Decode(*protocol.Reader) {}

// StartConfiguration sends the client back to the configuration phase. It
// answers with ConfigurationAcknowledged.
type StartConfiguration struct{}

func (p *StartConfiguration) Encode(*protocol.Writer) {}
func (p *StartConfiguration) Decode(*protocol.Reader) {}

// ConfigurationAcknowledged confirms StartConfiguration: the packets that
// follow it belong to the configuration phase.
type ConfigurationAcknowledged struct{}

func (p *ConfigurationAcknowledged) Encode(*protocol.Writer) {}
func (p *ConfigurationAcknowledged) Decode(*protocol.Reader) {}
