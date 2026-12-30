package model

import "slices"

// Network is a network profile (Phase 11, P11-2): how bad the network between
// the app and the mock is pretended to be.
type Network string

const (
	// NetworkNormal answers as the states say.
	NetworkNormal Network = "normal"
	// NetworkSlow adds 400ms ± 200ms and sends at 50KB/s, like slow 3G.
	NetworkSlow Network = "slow"
	// NetworkFlaky adds up to 1.5s and resets 1 in 10 connections.
	NetworkFlaky Network = "flaky"
	// NetworkOffline resets every connection.
	NetworkOffline Network = "offline"
)

var networks = []Network{NetworkNormal, NetworkSlow, NetworkFlaky, NetworkOffline}

// Networks lists the profiles, mildest first.
func Networks() []Network { return slices.Clone(networks) }

// Valid reports whether n is a known profile.
func (n Network) Valid() bool { return slices.Contains(networks, n) }
